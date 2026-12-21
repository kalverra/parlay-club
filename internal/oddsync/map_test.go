package oddsync

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

func TestMatchGames(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC)
	got := MatchGames([]db.Game{
		{
			ID:       "401",
			HomeTeam: "BUF",
			AwayTeam: "MIA",
			HomeName: "Buffalo Bills",
			AwayName: "Miami Dolphins",
			Kickoff:  kickoff,
		},
	})

	require.Len(t, got, 1)
	assert.Equal(t, odds.MatchGame{
		ID:       "401",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  kickoff,
	}, got[0])
}

func TestMapLine(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 7, 16, 0, 0, 0, time.UTC)
	game := db.Game{
		ID:       "401",
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  now.Add(24 * time.Hour),
		Status:   db.GameScheduled,
	}

	tests := []struct {
		name    string
		line    odds.Line
		want    db.Odds
		wantErr string
	}{
		{
			name: "moneyline by full name",
			line: odds.Line{
				EventID: "ev-1", Book: "draftkings", MarketType: odds.MarketML,
				Team: "Buffalo Bills", Side: odds.SideTeam, Price: -155,
				Link: "https://dk.example/ml", Sid: "sid-1", EventSid: "evsid-1",
			},
			want: db.Odds{
				GameID: "401", Book: "draftkings", MarketType: odds.MarketML,
				Team: "BUF", Side: odds.SideTeam, Price: -155,
				Link: new("https://dk.example/ml"), Sid: new("sid-1"), EventSid: new("evsid-1"),
				FetchedAt: now,
			},
		},
		{
			name: "spread by abbreviation",
			line: odds.Line{
				EventID: "ev-1", Book: "fanduel", MarketType: odds.MarketSpread,
				Team: "MIA", Side: odds.SideTeam, Line: new(3.5), Price: -110,
			},
			want: db.Odds{
				GameID: "401", Book: "fanduel", MarketType: odds.MarketSpread,
				Team: "MIA", Side: odds.SideTeam, Line: new(3.5), Price: -110,
				FetchedAt: now,
			},
		},
		{
			name: "total",
			line: odds.Line{
				EventID: "ev-1", Book: "draftkings", MarketType: odds.MarketTotal,
				Side: odds.SideOver, Line: new(46.5), Price: -108,
			},
			want: db.Odds{
				GameID: "401", Book: "draftkings", MarketType: odds.MarketTotal,
				Side: odds.SideOver, Line: new(46.5), Price: -108,
				FetchedAt: now,
			},
		},
		{
			name: "invalid team",
			line: odds.Line{
				EventID: "ev-1", Book: "draftkings", MarketType: odds.MarketML,
				Team: "New York Jets", Side: odds.SideTeam, Price: 200,
			},
			wantErr: "matches neither",
		},
		{
			name: "empty team rejected",
			line: odds.Line{
				EventID: "ev-1", Book: "draftkings", MarketType: odds.MarketML,
				Team: "", Side: odds.SideTeam, Price: 200,
			},
			wantErr: "matches neither",
		},
		{
			name: "total naming team rejected",
			line: odds.Line{
				EventID: "ev-1", Book: "draftkings", MarketType: odds.MarketTotal,
				Team: "BUF", Side: odds.SideOver, Line: new(46.5), Price: -110,
			},
			wantErr: "total event",
		},
		{
			name: "unknown market rejected",
			line: odds.Line{
				EventID: "ev-1", Book: "draftkings", MarketType: "BOGUS",
			},
			wantErr: "unknown market",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := MapLine(game, tc.line, now)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestMapLinesFiltersOtherWeeksAndStartedGames(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 17, 0, 0, 0, time.UTC)
	byID := map[string]db.Game{
		"upcoming": {
			ID: "upcoming", HomeTeam: "BUF", AwayTeam: "MIA",
			HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
			Kickoff: now.Add(time.Hour), Status: db.GameScheduled,
		},
		"started": {
			ID: "started", HomeTeam: "KC", AwayTeam: "LV",
			HomeName: "Kansas City Chiefs", AwayName: "Las Vegas Raiders",
			Kickoff: now, Status: db.GameScheduled,
		},
		"live": {
			ID: "live", HomeTeam: "PHI", AwayTeam: "DAL",
			HomeName: "Philadelphia Eagles", AwayName: "Dallas Cowboys",
			Kickoff: now.Add(time.Hour), Status: db.GameLive,
		},
	}
	matches := map[string]string{
		"upcoming": "ev-up",
		"started":  "ev-st",
		"live":     "ev-lv",
	}
	lines := []odds.Line{
		{EventID: "ev-other", Book: "draftkings", MarketType: odds.MarketTotal, Side: odds.SideOver, Line: new(44.5)},
		{EventID: "ev-st", Book: "draftkings", MarketType: odds.MarketTotal, Side: odds.SideOver, Line: new(45.5)},
		{EventID: "ev-lv", Book: "draftkings", MarketType: odds.MarketTotal, Side: odds.SideOver, Line: new(46.5)},
		{
			EventID: "ev-up", Book: "draftkings", MarketType: odds.MarketML,
			Team: "Buffalo Bills", Side: odds.SideTeam, Price: -155,
		},
	}

	got, err := MapLines(lines, matches, byID, now)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "upcoming", got[0].GameID)
	assert.Equal(t, "BUF", got[0].Team)
}

func TestMatchTeamTotalSubject(t *testing.T) {
	t.Parallel()

	game := db.Game{
		HomeTeam: "PHI",
		HomeName: "Philadelphia Eagles",
		AwayTeam: "SEA",
		AwayName: "Seattle Seahawks",
	}

	cases := []struct {
		subject string
		want    string
		wantOK  bool
	}{
		{subject: "Philadelphia Eagles", want: "PHI", wantOK: true},
		{subject: "Seattle Seahawks", want: "SEA", wantOK: true},
		{subject: "PHI", want: "PHI", wantOK: true},
		{subject: "sea", want: "SEA", wantOK: true},
		{subject: "PHI Eagles", want: "PHI", wantOK: true},
		{subject: "SEA Seahawks", want: "SEA", wantOK: true},
		{subject: "phi eagles", want: "PHI", wantOK: true},
		{subject: "", want: "", wantOK: false},
		{subject: "DAL Cowboys", want: "", wantOK: false},
	}

	for _, tc := range cases {
		got, ok := MatchTeamTotalSubject(tc.subject, game)
		assert.Equal(t, tc.wantOK, ok, "subject=%q", tc.subject)
		assert.Equal(t, tc.want, got, "subject=%q", tc.subject)
	}
}

func TestMapPropsTeamTotalsAndCandidateDeduplication(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	game := db.Game{
		ID:       "401",
		HomeTeam: "PHI",
		HomeName: "Philadelphia Eagles",
		AwayTeam: "SEA",
		AwayName: "Seattle Seahawks",
	}
	roster := []db.RosterPlayer{
		{AthleteID: "1", Team: "PHI", FullName: "Jalen Hurts", Position: "QB"},
	}
	resolver := db.NewBatchPlayerResolver(roster, nil)

	assert.Nil(t, MapProps(game, nil, resolver, now, nil))

	var unmatched []string
	props := []odds.Prop{
		{
			Book: "draftkings", MarketType: odds.MarketTeamTotal,
			Team: "PHI Eagles", Side: odds.SideOver, Line: new(24.5), Price: -110,
		},
		{
			Book: "draftkings", MarketType: odds.MarketTeamTotal,
			Team: "DAL Cowboys", Side: odds.SideOver, Line: new(20.5), Price: -110,
		},
		// Same player/line collision: richer linked row must win.
		{
			Book: "bovada", MarketType: odds.MarketPassYds,
			PlayerName: "Jalen Hurts", Side: odds.SideOver, Line: new(225.5), Price: -115,
		},
		{
			Book: "bovada", MarketType: odds.MarketPassYds,
			PlayerName: "jalen hurts", Side: odds.SideOver, Line: new(225.5), Price: -110,
			Link: "https://bovada.example/hurts", Sid: "bov-1",
		},
	}

	got := MapProps(game, props, resolver, now, func(subject string) {
		unmatched = append(unmatched, subject)
	})

	assert.Equal(t, []string{"DAL Cowboys"}, unmatched)
	require.Len(t, got, 2)

	assert.Equal(t, odds.MarketTeamTotal, got[0].MarketType)
	assert.Equal(t, "PHI", got[0].Team)

	assert.Equal(t, odds.MarketPassYds, got[1].MarketType)
	assert.Equal(t, "Jalen Hurts", got[1].PlayerName)
	assert.Equal(t, "PHI", got[1].Team)
	assert.Equal(t, -110, got[1].Price)
	assert.Equal(t, new("https://bovada.example/hurts"), got[1].Link)
}

func TestMergeOddsLinkPriorityAndBackfill(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.November, 7, 16, 0, 0, 0, time.UTC)
	non42 := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.100&selectionId=old"
	pref42 := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.200&selectionId=new"

	primary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -155,
			Link: &non42, Sid: new("fd-old"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -150, FetchedAt: now,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "MIA", Side: odds.SideTeam, Line: new(3.0), Price: -110, FetchedAt: now,
		},
	}
	secondary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -160,
			Link: &pref42, Sid: new("fd-new"), EventSid: new("fd-ev"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "MIA", Side: odds.SideTeam, Line: new(3.5), Price: -105,
			Link: new("https://dk.example/mia"), Sid: new("dk-mia"),
			EventSid: new("34118128"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "betmgm", MarketType: odds.MarketML,
			Team: "MIA", Side: odds.SideTeam, Price: 130,
			Link: new("https://mgm.example/mia"), Sid: new("mgm-mia"),
			EventSid: new("mgm-ev"), FetchedAt: now,
		},
	}

	rows := MergeOdds(primary, secondary)
	require.Len(t, rows, 4)

	assert.Equal(t, &pref42, rows[0].Link, "42.* FanDuel link beats non-42 prefix")
	assert.Equal(t, new("fd-new"), rows[0].Sid)
	assert.Equal(t, new("fd-ev"), rows[0].EventSid)

	assert.Nil(t, rows[1].Link, "another selection does not link DraftKings ML")
	assert.Equal(t, new("34118128"), rows[1].EventSid, "event sid backfills per game and book")

	assert.Equal(t, new(3.5), rows[2].Line, "adopted link carries its own line and price")
	assert.Equal(t, -105, rows[2].Price)
	assert.Equal(t, new("https://dk.example/mia"), rows[2].Link)

	assert.Equal(t, "betmgm", rows[3].Book, "secondary-only selection is appended")

	single := db.Odds{GameID: "401", Book: "draftkings", MarketType: odds.MarketML, Team: "BUF"}
	assert.Equal(t, []db.Odds{single}, MergeOdds(nil, []db.Odds{single}))
	assert.Equal(t, []db.Odds{single}, MergeOdds([]db.Odds{single}, nil))
	assert.Empty(t, MergeOdds(nil, nil))
}

func TestMergeOddsDropsCollidingAltRows(t *testing.T) {
	t.Parallel()

	primLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.1&selectionId=1"
	secLink := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.50&selectionId=50"
	alt249 := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.4&selectionId=4"
	alt199 := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.2&selectionId=2"

	primary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(239.5), IsAlt: false,
			Price: -115, Link: &primLink, Sid: new("1"),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(249.5), IsAlt: true,
			Price: 125, Link: &alt249, Sid: new("4"),
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(199.5), IsAlt: true,
			Price: -280, Link: &alt199, Sid: new("2"),
		},
	}
	secondary := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketPassYds, Team: "BUF",
			PlayerName: "Josh Allen", Side: odds.SideOver, Line: new(249.5), IsAlt: false,
			Price: -110, Link: &secLink, Sid: new("50"),
		},
	}

	merged := MergeOdds(primary, secondary)
	require.Len(t, merged, 2, "colliding alt at 249.5 must be dropped while 199.5 alt stays")
	assert.False(t, merged[0].IsAlt)
	assert.Equal(t, new(249.5), merged[0].Line)
	assert.Equal(t, -110, merged[0].Price)
	assert.Equal(t, &secLink, merged[0].Link)

	assert.True(t, merged[1].IsAlt)
	assert.Equal(t, new(199.5), merged[1].Line)
}

func TestMergeEnrichedOddsPrefersFreshRowExcept42FanDuelDowngrade(t *testing.T) {
	t.Parallel()

	oldTime := time.Date(2026, time.November, 7, 10, 0, 0, 0, time.UTC)
	now := oldTime.Add(6 * time.Hour)

	keepFD := "https://sportsbook.fanduel.com/addToBetslip?marketId=42.200&selectionId=keep-fd"
	badFD := "https://sportsbook.fanduel.com/addToBetslip?marketId=734.888&selectionId=bad-fd"

	existing := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-3.5), Price: -110,
			Link: new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.100&selectionId=old-fd"),
			Sid:  new("old-fd"), FetchedAt: oldTime,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-3.5), Price: -110,
			Link: new("https://dk.example/old"), Sid: new("old-dk"), FetchedAt: oldTime,
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -155,
			Link: &keepFD, Sid: new("keep-fd"), FetchedAt: oldTime,
		},
	}
	incoming := []db.Odds{
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-4.0), Price: -112,
			Link: new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.999&selectionId=new-fd"),
			Sid:  new("new-fd"), EventSid: new("fd-ev"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "draftkings", MarketType: odds.MarketSpread,
			Team: "BUF", Side: odds.SideTeam, Line: new(-3.5), Price: -118,
			Link: new("https://dk.example/new"), Sid: new("new-dk"), EventSid: new("dk-ev"), FetchedAt: now,
		},
		{
			GameID: "401", Book: "fanduel", MarketType: odds.MarketML,
			Team: "BUF", Side: odds.SideTeam, Price: -160,
			Link: &badFD, Sid: new("bad-fd"), EventSid: new("fd-ev"), FetchedAt: now,
		},
	}

	rows := MergeEnrichedOdds(existing, incoming)
	require.Len(t, rows, 3)

	assert.Equal(t, new(-4.0), rows[0].Line)
	assert.Equal(t, -112, rows[0].Price)
	assert.Equal(t, new("new-fd"), rows[0].Sid)

	assert.Equal(t, -118, rows[1].Price)
	assert.Equal(t, new("new-dk"), rows[1].Sid)

	assert.Equal(t, &keepFD, rows[2].Link, "42.* FanDuel link must not downgrade on unchanged line")
	assert.Equal(t, new("keep-fd"), rows[2].Sid)
	assert.Equal(t, new("fd-ev"), rows[2].EventSid)
}
