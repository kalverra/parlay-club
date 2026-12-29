package db_test

import (
	"errors"
	"math"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestSameSelection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		left  db.SelectionKey
		right db.SelectionKey
		want  bool
	}{
		{
			name: "player prop matches by player ID across name and empty team",
			left: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", PlayerID: "espn-1", Side: "OVER",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "",
				PlayerName: "Ollie Gordon II (MIA)", PlayerID: "espn-1", Side: "OVER",
			},
			want: true,
		},
		{
			name: "player prop matches by normalized name and team when ID missing",
			left: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", Side: "OVER",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon II (MIA)", PlayerID: "espn-1", Side: "OVER",
			},
			want: true,
		},
		{
			name: "player prop allows empty team when normalized name matches",
			left: db.SelectionKey{
				GameID: "401", MarketType: "PASS_YDS", Team: "",
				PlayerName: "Bryce Young", Side: "OVER",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "PASS_YDS", Team: "CAR",
				PlayerName: "Bryce Young", Side: "OVER",
			},
			want: true,
		},
		{
			name: "player prop rejects differing player IDs",
			left: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", PlayerID: "espn-1", Side: "OVER",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", PlayerID: "espn-2", Side: "OVER",
			},
			want: false,
		},
		{
			name: "player prop rejects differing non-empty teams without IDs",
			left: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Josh Allen", Side: "OVER",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "BUF",
				PlayerName: "Josh Allen", Side: "OVER",
			},
			want: false,
		},
		{
			name: "player prop rejects differing sides",
			left: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", PlayerID: "espn-1", Side: "OVER",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", PlayerID: "espn-1", Side: "UNDER",
			},
			want: false,
		},
		{
			name: "player prop rejects differing markets",
			left: db.SelectionKey{
				GameID: "401", MarketType: "RUSH_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", PlayerID: "espn-1", Side: "OVER",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "REC_YDS", Team: "MIA",
				PlayerName: "Ollie Gordon", PlayerID: "espn-1", Side: "OVER",
			},
			want: false,
		},
		{
			name: "empty game ID never matches",
			left: db.SelectionKey{
				GameID: "", MarketType: "SPREAD", Team: "BUF", Side: "TEAM",
			},
			right: db.SelectionKey{
				GameID: "", MarketType: "SPREAD", Team: "BUF", Side: "TEAM",
			},
			want: false,
		},
		{
			name: "game market matches on game, market, team, side",
			left: db.SelectionKey{
				GameID: "401", MarketType: "SPREAD", Team: "BUF", Side: "TEAM",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "SPREAD", Team: "BUF", Side: "TEAM",
			},
			want: true,
		},
		{
			name: "game market rejects differing teams",
			left: db.SelectionKey{
				GameID: "401", MarketType: "SPREAD", Team: "BUF", Side: "TEAM",
			},
			right: db.SelectionKey{
				GameID: "401", MarketType: "SPREAD", Team: "MIA", Side: "TEAM",
			},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, db.SameSelection(tc.left, tc.right))
		})
	}
}

func TestOddsMatchesSelectionCanonicalAndMovedLine(t *testing.T) {
	t.Parallel()

	leg := db.Leg{
		GameID:     new("401"),
		MarketType: "RUSH_YDS",
		Team:       new("MIA"),
		PlayerName: new("Ollie Gordon"),
		Side:       new("OVER"),
		Line:       new(17.5),
	}
	row := db.Odds{
		GameID:     "401",
		Book:       "draftkings",
		MarketType: "RUSH_YDS",
		Team:       "MIA",
		PlayerName: "Ollie Gordon II",
		Side:       "OVER",
		Line:       new(19.5),
		Price:      -115,
	}
	assert.True(t, row.MatchesSelection(leg))

	otherSide := row
	otherSide.Side = "UNDER"
	assert.False(t, otherSide.MatchesSelection(leg))
}

func TestSamePlayer(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		left  db.SelectionKey
		right db.SelectionKey
		want  bool
	}{
		{
			name:  "matches by player ID across name variants",
			left:  db.SelectionKey{PlayerID: "espn-1", PlayerName: "Ollie Gordon", Team: "MIA"},
			right: db.SelectionKey{PlayerID: "espn-1", PlayerName: "Ollie Gordon II", Team: ""},
			want:  true,
		},
		{
			name:  "rejects differing player IDs",
			left:  db.SelectionKey{PlayerID: "espn-1", PlayerName: "Ollie Gordon", Team: "MIA"},
			right: db.SelectionKey{PlayerID: "espn-2", PlayerName: "Ollie Gordon", Team: "MIA"},
			want:  false,
		},
		{
			name:  "matches by normalized name and tag when one ID is missing",
			left:  db.SelectionKey{PlayerName: "Ollie Gordon", Team: "MIA"},
			right: db.SelectionKey{PlayerID: "espn-1", PlayerName: "Ollie Gordon II (MIA)", Team: "MIA"},
			want:  true,
		},
		{
			name:  "rejects conflicting non-empty teams without IDs",
			left:  db.SelectionKey{PlayerName: "Josh Allen", Team: "BUF"},
			right: db.SelectionKey{PlayerName: "Josh Allen", Team: "JAX"},
			want:  false,
		},
		{
			name:  "empty player names do not match",
			left:  db.SelectionKey{Team: "BUF"},
			right: db.SelectionKey{Team: "BUF"},
			want:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, db.SamePlayer(tc.left, tc.right))
		})
	}
}

func TestSameLineGroup(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		left  db.SelectionKey
		right db.SelectionKey
		want  bool
	}{
		{
			name:  "spread matches across teams",
			left:  db.SelectionKey{GameID: "g1", MarketType: "SPREAD", Team: "BUF", Side: "TEAM"},
			right: db.SelectionKey{GameID: "g1", MarketType: "SPREAD", Team: "MIA", Side: "TEAM"},
			want:  true,
		},
		{
			name:  "total matches across sides",
			left:  db.SelectionKey{GameID: "g1", MarketType: "TOTAL", Side: "OVER"},
			right: db.SelectionKey{GameID: "g1", MarketType: "TOTAL", Side: "UNDER"},
			want:  true,
		},
		{
			name:  "team total requires matching team",
			left:  db.SelectionKey{GameID: "g1", MarketType: "TEAM_TOTAL", Team: "BUF", Side: "OVER"},
			right: db.SelectionKey{GameID: "g1", MarketType: "TEAM_TOTAL", Team: "MIA", Side: "UNDER"},
			want:  false,
		},
		{
			name:  "team total matches same team across sides",
			left:  db.SelectionKey{GameID: "g1", MarketType: "TEAM_TOTAL", Team: "BUF", Side: "OVER"},
			right: db.SelectionKey{GameID: "g1", MarketType: "TEAM_TOTAL", Team: "BUF", Side: "UNDER"},
			want:  true,
		},
		{
			name: "player prop matches same player across sides and suffix",
			left: db.SelectionKey{
				GameID:     "g1",
				MarketType: "RUSH_YDS",
				Team:       "MIA",
				PlayerName: "Ollie Gordon",
				Side:       "OVER",
			},
			right: db.SelectionKey{
				GameID:     "g1",
				MarketType: "RUSH_YDS",
				Team:       "MIA",
				PlayerName: "Ollie Gordon II",
				Side:       "UNDER",
			},
			want: true,
		},
		{
			name: "player prop rejects different players",
			left: db.SelectionKey{
				GameID:     "g1",
				MarketType: "RUSH_YDS",
				Team:       "MIA",
				PlayerName: "Ollie Gordon",
				Side:       "OVER",
			},
			right: db.SelectionKey{
				GameID:     "g1",
				MarketType: "RUSH_YDS",
				Team:       "MIA",
				PlayerName: "De'Von Achane",
				Side:       "OVER",
			},
			want: false,
		},
		{
			name: "different markets do not match",
			left: db.SelectionKey{
				GameID:     "g1",
				MarketType: "RUSH_YDS",
				Team:       "MIA",
				PlayerName: "Ollie Gordon",
				Side:       "OVER",
			},
			right: db.SelectionKey{
				GameID:     "g1",
				MarketType: "REC_YDS",
				Team:       "MIA",
				PlayerName: "Ollie Gordon",
				Side:       "OVER",
			},
			want: false,
		},
		{
			name:  "empty game ID never matches",
			left:  db.SelectionKey{MarketType: "TOTAL", Side: "OVER"},
			right: db.SelectionKey{MarketType: "TOTAL", Side: "UNDER"},
			want:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, db.SameLineGroup(tc.left, tc.right))
		})
	}
}

func TestMatchBookOdds(t *testing.T) {
	t.Parallel()

	leg := db.Leg{
		GameID:     new("401"),
		MarketType: "RUSH_YDS",
		Team:       new("MIA"),
		PlayerName: new("Ollie Gordon"),
		Side:       new("OVER"),
		Line:       new(17.5),
	}

	moved := db.Odds{
		GameID: "401", Book: "draftkings", MarketType: "RUSH_YDS",
		Team: "MIA", PlayerName: "Ollie Gordon II", Side: "OVER",
		Line: new(18.0), Price: -120,
	}
	exact := db.Odds{
		GameID: "401", Book: "draftkings", MarketType: "RUSH_YDS",
		Team: "MIA", PlayerName: "Ollie Gordon II", Side: "OVER",
		Line: new(17.5), Price: -110,
	}
	otherBook := db.Odds{
		GameID: "401", Book: "fanduel", MarketType: "RUSH_YDS",
		Team: "MIA", PlayerName: "Ollie Gordon II", Side: "OVER",
		Line: new(17.5), Price: -105,
	}
	otherSide := db.Odds{
		GameID: "401", Book: "draftkings", MarketType: "RUSH_YDS",
		Team: "MIA", PlayerName: "Ollie Gordon II", Side: "UNDER",
		Line: new(17.5), Price: -115,
	}

	got, ok := db.MatchBookOdds(leg, []db.Odds{otherBook, otherSide, moved, exact}, "DraftKings")
	assert.True(t, ok)
	assert.Equal(t, exact, got)

	gotMoved, ok := db.MatchBookOdds(leg, []db.Odds{otherBook, otherSide, moved}, "draftkings")
	assert.True(t, ok)
	assert.Equal(t, moved, gotMoved)

	_, ok = db.MatchBookOdds(leg, []db.Odds{otherBook, otherSide}, "draftkings")
	assert.False(t, ok)

	_, ok = db.MatchBookOdds(leg, []db.Odds{exact}, "")
	assert.False(t, ok)

	// Primary leg ignores alt rows even when an alt row has an exact line match.
	altExact := exact
	altExact.IsAlt = true
	altExact.Price = -102
	got, ok = db.MatchBookOdds(leg, []db.Odds{altExact, moved}, "draftkings")
	assert.True(t, ok)
	assert.Equal(t, moved, got)

	_, ok = db.MatchBookOdds(leg, []db.Odds{altExact}, "draftkings")
	assert.False(t, ok)

	// Alt leg matches exact line across all rows with no fallback.
	altLeg := leg
	altLeg.IsAlt = true
	altLeg.Line = new(24.5)
	altRung := exact
	altRung.IsAlt = true
	altRung.Line = new(24.5)
	altRung.Price = 140
	got, ok = db.MatchBookOdds(altLeg, []db.Odds{exact, moved, altRung}, "draftkings")
	assert.True(t, ok)
	assert.Equal(t, altRung, got)

	// Alt leg can also match a primary row if it happens to quote the exact line.
	altLegOnPrim := leg
	altLegOnPrim.IsAlt = true
	got, ok = db.MatchBookOdds(altLegOnPrim, []db.Odds{exact, altRung}, "draftkings")
	assert.True(t, ok)
	assert.Equal(t, exact, got)

	// Missing alt rung returns false instead of falling back to primary or another rung.
	_, ok = db.MatchBookOdds(altLeg, []db.Odds{exact, moved}, "draftkings")
	assert.False(t, ok)
}

func TestIsPlayerMarket(t *testing.T) {
	t.Parallel()

	for _, market := range []string{
		"PASS_YDS", "PASS_TDS", "PASS_COMP", "PASS_ATT", "PASS_INT", "PASS_RUSH_YDS",
		"RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS", "LONGEST_RUSH", "RUSH_TDS",
		"REC_YDS", "RECEPTIONS", "TARGETS", "LONGEST_REC", "REC_TDS",
		"ANYTIME_TD", "KICKER_PTS", "FG_MADE", "XP_MADE",
		"SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS",
	} {
		assert.True(t, db.IsPlayerMarket(market), market)
	}

	for _, market := range []string{"SPREAD", "ML", "TOTAL", "TEAM_TOTAL", "OTHER", ""} {
		assert.False(t, db.IsPlayerMarket(market), market)
	}
}

func TestMarketLabel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		market string
		want   string
	}{
		{"PASS_YDS", "Pass Yds"},
		{"PASS_TDS", "Pass TDs"},
		{"PASS_COMP", "Pass Comp"},
		{"PASS_ATT", "Pass Att"},
		{"PASS_INT", "Pass INT"},
		{"PASS_RUSH_YDS", "Pass + Rush Yds"},
		{"RUSH_YDS", "Rush Yds"},
		{"RUSH_ATT", "Rush Att"},
		{"RUSH_REC_YDS", "Rush + Rec Yds"},
		{"LONGEST_RUSH", "Longest Rush"},
		{"RUSH_TDS", "Rush TDs"},
		{"REC_YDS", "Rec Yds"},
		{"RECEPTIONS", "Receptions"},
		{"TARGETS", "Targets"},
		{"LONGEST_REC", "Longest Rec"},
		{"REC_TDS", "Rec TDs"},
		{"ANYTIME_TD", "Anytime TD"},
		{"KICKER_PTS", "Kicking Pts"},
		{"FG_MADE", "FG Made"},
		{"XP_MADE", "XP Made"},
		{"SACKS", "Sacks"},
		{"SOLO_TACKLES", "Solo Tackles"},
		{"TACKLES_ASSISTS", "Tackles + Ast"},
		{"SPREAD", ""},
		{"OTHER", ""},
		{"", ""},
	}

	for _, tc := range cases {
		assert.Equal(t, tc.want, db.MarketLabel(tc.market), tc.market)
	}
}

func TestFormatSelection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		market string
		team   string
		player string
		side   string
		line   *float64
		want   string
	}{
		{
			name: "positive spread", market: "SPREAD", team: "MIA", line: new(3.5),
			want: "MIA +3.5",
		},
		{
			name: "negative spread", market: "SPREAD", team: "BUF", line: new(-3.5),
			want: "BUF -3.5",
		},
		{
			name: "spread without line omits line", market: "SPREAD", team: "BUF",
			want: "BUF",
		},
		{
			name: "moneyline", market: "ML", team: "BUF",
			want: "BUF ML",
		},
		{
			name: "total with line", market: "TOTAL", side: "OVER", line: new(48.5),
			want: "Over 48.5",
		},
		{
			name: "total without line", market: "TOTAL", side: "UNDER",
			want: "Under",
		},
		{
			name: "team total with line", market: "TEAM_TOTAL", team: "BUF", side: "OVER", line: new(24.5),
			want: "BUF Team Total Over 24.5",
		},
		{
			name: "team total without line", market: "TEAM_TOTAL", team: "BUF", side: "OVER",
			want: "BUF Team Total Over",
		},
		{
			name: "anytime td", market: "ANYTIME_TD", player: "Josh Allen",
			want: "Josh Allen Anytime TD",
		},
		{
			name: "player prop with line", market: "PASS_YDS", player: "Josh Allen", side: "OVER", line: new(245.5),
			want: "Josh Allen Over 245.5 Pass Yds",
		},
		{
			name: "combined rushing and receiving prop", market: "RUSH_REC_YDS", player: "Bijan Robinson",
			side: "UNDER", line: new(99.5),
			want: "Bijan Robinson Under 99.5 Rush + Rec Yds",
		},
		{
			name: "player prop without line", market: "KICKER_PTS", player: "Tyler Bass", side: "UNDER",
			want: "Tyler Bass Under Kicking Pts",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, db.FormatSelection(tc.market, tc.team, tc.player, tc.side, tc.line))
		})
	}
}

func TestBuildLegSelection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		market string
		team   string
		player string
		side   string
		line   *float64
		want   string
	}{
		{
			name: "valid spread", market: "SPREAD", team: " BUF ", line: new(-3.5),
			want: "BUF -3.5",
		},
		{
			name: "spread missing line rejected", market: "SPREAD", team: "BUF",
			want: "",
		},
		{
			name: "spread missing team rejected", market: "SPREAD", line: new(-3.5),
			want: "",
		},
		{
			name: "valid moneyline", market: "ML", team: "BUF",
			want: "BUF ML",
		},
		{
			name: "moneyline missing team rejected", market: "ML",
			want: "",
		},
		{
			name: "valid total", market: "TOTAL", side: "over", line: new(48.5),
			want: "Over 48.5",
		},
		{
			name: "total invalid side rejected", market: "TOTAL", side: "TEAM", line: new(48.5),
			want: "",
		},
		{
			name: "valid team total", market: "TEAM_TOTAL", team: "BUF", side: "UNDER", line: new(24.5),
			want: "BUF Team Total Under 24.5",
		},
		{
			name: "team total missing line rejected", market: "TEAM_TOTAL", team: "BUF", side: "OVER",
			want: "",
		},
		{
			name: "valid anytime td", market: "ANYTIME_TD", player: "Josh Allen",
			want: "Josh Allen Anytime TD",
		},
		{
			name: "anytime td missing player rejected", market: "ANYTIME_TD",
			want: "",
		},
		{
			name:   "other market always rejected",
			market: "OTHER",
			team:   "BUF",
			player: "Josh Allen",
			side:   "OVER",
			line:   new(1.5),
			want:   "",
		},
		{
			name: "valid player prop", market: "PASS_YDS", player: "Josh Allen", side: "OVER", line: new(245.5),
			want: "Josh Allen Over 245.5 Pass Yds",
		},
		{
			name: "player prop missing line rejected", market: "PASS_YDS", player: "Josh Allen", side: "OVER",
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, db.BuildLegSelection(tc.market, tc.team, tc.player, tc.side, tc.line))
		})
	}
}

func TestCurrentOddsKeepsBothSyncGroups(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 11, 7, 14, 0, 0, 0, time.UTC)

	rows := []db.Odds{
		// Stale game line
		{MarketType: "ML", FetchedAt: t1},
		// Current game line
		{MarketType: "ML", FetchedAt: t2},
		// Stale prop
		{MarketType: "PASS_YDS", PlayerName: "Josh Allen", FetchedAt: t1},
		// Current prop (newer than game line)
		{MarketType: "PASS_YDS", PlayerName: "Josh Allen", FetchedAt: t3},
		// Current team total prop
		{MarketType: "TEAM_TOTAL", FetchedAt: t3},
	}

	result := db.CurrentOdds(rows)
	require.Len(t, result, 3)
	assert.Equal(t, t2, result[0].FetchedAt)
	assert.Equal(t, "ML", result[0].MarketType)
	assert.Equal(t, t3, result[1].FetchedAt)
	assert.Equal(t, "PASS_YDS", result[1].MarketType)
	assert.Equal(t, t3, result[2].FetchedAt)
	assert.Equal(t, "TEAM_TOTAL", result[2].MarketType)
}

func TestCurrentOddsKeepsEachGamesNewestProps(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

	rows := []db.Odds{
		// The first game's props were fetched earlier than the second game's.
		{GameID: "401772001", MarketType: "PASS_YDS", PlayerName: "Josh Allen", FetchedAt: t1},
		{GameID: "401772002", MarketType: "PASS_YDS", PlayerName: "Tua Tagovailoa", FetchedAt: t2},
	}

	result := db.CurrentOdds(rows)
	require.Len(t, result, 2, "a newer prop sync for one game leaves another game's props alone")
	assert.Equal(t, "Josh Allen", result[0].PlayerName)
	assert.Equal(t, "Tua Tagovailoa", result[1].PlayerName)
}

func TestStoreOddsForGameAndWeekFilterCurrentOdds(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	week := createTestWeek(t, store, 9)

	g1 := testSlateGame(week)
	g2 := testSlateGame(week)
	g2.ID = "401772002"
	g2.HomeTeam = "KC"
	g2.AwayTeam = "LV"
	_, err := store.UpsertGame(t.Context(), g1)
	require.NoError(t, err)
	_, err = store.UpsertGame(t.Context(), g2)
	require.NoError(t, err)

	t1 := time.Date(2026, time.November, 7, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, time.November, 7, 12, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, time.November, 7, 14, 0, 0, 0, time.UTC)

	_, err = store.UpsertOdds(t.Context(), []db.Odds{
		// Game 1 stale & current game lines (different side so both rows stay in SQLite)
		{GameID: g1.ID, Book: "draftkings", MarketType: "ML", Team: "BUF", Price: -150, FetchedAt: t1},
		{GameID: g1.ID, Book: "draftkings", MarketType: "ML", Team: "MIA", Price: 130, FetchedAt: t2},
		// Game 1 stale & current props
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Stale Player",
			Side:       "OVER",
			Line:       new(200.5),
			Price:      -110,
			FetchedAt:  t1,
		},
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(250.5),
			Price:      -110,
			FetchedAt:  t3,
		},
		// Game 2 props fetched earlier than Game 1's props
		{
			GameID:     g2.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(275.5),
			Price:      -110,
			FetchedAt:  t2,
		},
	})
	require.NoError(t, err)

	forGame, err := store.OddsForGame(t.Context(), g1.ID)
	require.NoError(t, err)
	require.Len(t, forGame, 2)
	assert.Equal(t, "MIA", forGame[0].Team)
	assert.Equal(t, "Josh Allen", forGame[1].PlayerName)

	forWeek, err := store.OddsForWeek(t.Context(), week.ID)
	require.NoError(t, err)
	require.Len(t, forWeek, 3)
	assert.Equal(t, "MIA", forWeek[0].Team)
	assert.Equal(t, "Josh Allen", forWeek[1].PlayerName)
	assert.Equal(t, "Patrick Mahomes", forWeek[2].PlayerName)
}

func TestStoreUpsertOddsLinkPreservation(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	week := createTestWeek(t, store, 12)
	game := testSlateGame(week)
	_, err := store.UpsertGame(t.Context(), game)
	require.NoError(t, err)

	t1 := time.Date(2026, time.November, 22, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, time.November, 22, 11, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
	t4 := time.Date(2026, time.November, 22, 13, 0, 0, 0, time.UTC)

	seed := []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(250.5),
			Price:      -110,
			Link:       new("https://sportsbook.draftkings.com/event/1?outcomes=s1"),
			Sid:        new("s1"),
			EventSid:   new("ev1"),
			FetchedAt:  t1,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Price:      -140,
			Link:       new("https://sportsbook.draftkings.com/event/1?outcomes=ml1"),
			Sid:        new("ml1"),
			EventSid:   new("ev1"),
			FetchedAt:  t1,
		},
	}

	changed, err := store.UpsertOdds(t.Context(), seed)
	require.NoError(t, err)
	assert.True(t, changed)

	// Re-upserting NULL links on an unchanged line with the same timestamp is a no-op.
	changed, err = store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(250.5),
			Price:      -110,
			FetchedAt:  t1,
		},
	})
	require.NoError(t, err)
	assert.False(t, changed)

	// Re-upserting NULL links on an unchanged line with a newer timestamp preserves
	// link, sid, and event_sid for both numeric-line and nil-line markets.
	changed, err = store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(250.5),
			Price:      -115,
			FetchedAt:  t2,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Price:      -145,
			FetchedAt:  t2,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	got, err := store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, -145, got[0].Price)
	assert.Equal(t, new("https://sportsbook.draftkings.com/event/1?outcomes=ml1"), got[0].Link)
	assert.Equal(t, new("ml1"), got[0].Sid)
	assert.Equal(t, new("ev1"), got[0].EventSid)

	assert.Equal(t, -115, got[1].Price)
	assert.Equal(t, new("https://sportsbook.draftkings.com/event/1?outcomes=s1"), got[1].Link)
	assert.Equal(t, new("s1"), got[1].Sid)
	assert.Equal(t, new("ev1"), got[1].EventSid)

	// Moving to a new line inserts a distinct line_key row without inheriting
	// stale link, sid, or event_sid from the old line; CurrentOdds drops the
	// older fetch timestamp for the prop group.
	changed, err = store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -110,
			FetchedAt:  t3,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	got, err = store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, new(255.5), got[1].Line)
	assert.Nil(t, got[1].Link)
	assert.Nil(t, got[1].Sid)
	assert.Nil(t, got[1].EventSid)

	// Incoming non-null links overwrite stored values.
	changed, err = store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -110,
			Link:       new("https://sportsbook.draftkings.com/event/1?outcomes=s2"),
			Sid:        new("s2"),
			EventSid:   new("ev2"),
			FetchedAt:  t4,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	got, err = store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, new("https://sportsbook.draftkings.com/event/1?outcomes=s2"), got[1].Link)
	assert.Equal(t, new("s2"), got[1].Sid)
	assert.Equal(t, new("ev2"), got[1].EventSid)
}

func TestOddsForGamesMarketAndPlayerOddsNames(t *testing.T) {
	t.Parallel()
	store, _ := openTestStore(t)
	ctx := t.Context()

	w8, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)
	g1, err := store.UpsertGame(ctx, db.Game{
		ID: "g1", WeekID: w8.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff: time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC), Status: db.GameScheduled,
	})
	require.NoError(t, err)
	g2, err := store.UpsertGame(ctx, db.Game{
		ID: "g2", WeekID: w8.ID, HomeTeam: "KC", AwayTeam: "BAL",
		Kickoff: time.Date(2026, 11, 1, 21, 0, 0, 0, time.UTC), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	tOld := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: g1.ID, Book: "draftkings", MarketType: "PASS_YDS",
			Team: "BUF", PlayerName: "Josh Allen", Side: "OVER",
			Line: new(240.5), Price: -110, FetchedAt: tOld,
		},
		{
			GameID: g1.ID, Book: "draftkings", MarketType: "PASS_YDS",
			Team: "BUF", PlayerName: "Josh Allen", Side: "OVER",
			Line: new(245.5), Price: -115, FetchedAt: tNew,
		},
		{
			GameID: g1.ID, Book: "draftkings", MarketType: "ANYTIME_TD",
			Team: "BUF", PlayerName: "Josh Allen", Side: "YES",
			Line: nil, Price: 120, FetchedAt: tNew,
		},
		{
			GameID: g2.ID, Book: "fanduel", MarketType: "PASS_YDS",
			Team: "KC", PlayerName: "Patrick Mahomes", Side: "OVER",
			Line: new(265.5), Price: -110, FetchedAt: tNew,
		},
		{
			GameID: g2.ID, Book: "fanduel", MarketType: "RUSH_YDS",
			Team: "KC", PlayerName: "Patrick Mahomes", Side: "OVER",
			Line: new(24.5), Price: -110, FetchedAt: tNew,
		},
	})
	require.NoError(t, err)

	allForG1, err := store.OddsForGames(ctx, []string{"", " " + g1.ID + " ", g1.ID, "missing"})
	require.NoError(t, err)
	require.Len(t, allForG1, 2)
	assert.Equal(t, "ANYTIME_TD", allForG1[0].MarketType)
	assert.Nil(t, allForG1[0].Line)
	assert.Equal(t, "PASS_YDS", allForG1[1].MarketType)
	assert.Equal(t, new(245.5), allForG1[1].Line)

	emptyAll, err := store.OddsForGames(ctx, []string{"", "   "})
	require.NoError(t, err)
	assert.Nil(t, emptyAll)

	got, err := store.OddsForGamesMarket(ctx, []string{"", g1.ID, g1.ID, g2.ID, "missing"}, "PASS_YDS")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, g1.ID, got[0].GameID)
	assert.Equal(t, new(245.5), got[0].Line)
	assert.Equal(t, g2.ID, got[1].GameID)
	assert.Equal(t, new(265.5), got[1].Line)

	emptyOdds, err := store.OddsForGamesMarket(ctx, nil, "PASS_YDS")
	require.NoError(t, err)
	assert.Nil(t, emptyOdds)

	require.NoError(t, store.UpsertPlayerMatches(ctx, []db.PlayerMatch{
		{OddsName: "J. Allen", Team: "BUF", ESPNAthleteID: "3918298", Manual: true},
	}))
	names, err := store.PlayerOddsNames(ctx, "3918298")
	require.NoError(t, err)
	assert.Equal(t, []string{"J. Allen"}, names)

	noNames, err := store.PlayerOddsNames(ctx, "")
	require.NoError(t, err)
	assert.Nil(t, noNames)
}

func TestUpsertOddsPreservesFanDuel42LinkOnSameLine(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := openTestStore(t)
	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "401772999",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC),
		Status:    db.GameScheduled,
		UpdatedAt: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	t0 := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	t1 := t0.Add(15 * time.Minute)
	t2 := t1.Add(15 * time.Minute)

	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "fanduel",
		MarketType: "SPREAD",
		Team:       "BUF",
		Side:       "TEAM",
		Line:       new(-3.5),
		Price:      -110,
		Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.1001&selectionId=fd-42"),
		Sid:        new("fd-42"),
		FetchedAt:  t0,
	}})
	require.NoError(t, err)

	// Same line with a non-42 link (e.g. 734.* from Parlay API) must keep the 42.* link and sid.
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "fanduel",
		MarketType: "SPREAD",
		Team:       "BUF",
		Side:       "TEAM",
		Line:       new(-3.5),
		Price:      -112,
		Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=734.2002&selectionId=fd-734"),
		Sid:        new("fd-734"),
		FetchedAt:  t1,
	}})
	require.NoError(t, err)

	rows, err := store.OddsForGame(ctx, game.ID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, new("https://sportsbook.fanduel.com/addToBetslip?marketId=42.1001&selectionId=fd-42"), rows[0].Link)
	assert.Equal(t, new("fd-42"), rows[0].Sid)
	assert.Equal(t, -112, rows[0].Price)

	// Moved line must replace the stale 42.* link with the new line's link and sid.
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "fanduel",
		MarketType: "SPREAD",
		Team:       "BUF",
		Side:       "TEAM",
		Line:       new(-4.0),
		Price:      -110,
		Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=734.3003&selectionId=fd-moved"),
		Sid:        new("fd-moved"),
		FetchedAt:  t2,
	}})
	require.NoError(t, err)

	rows, err = store.OddsForGame(ctx, game.ID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, new(-4.0), rows[0].Line)
	assert.Equal(
		t,
		new("https://sportsbook.fanduel.com/addToBetslip?marketId=734.3003&selectionId=fd-moved"),
		rows[0].Link,
	)
	assert.Equal(t, new("fd-moved"), rows[0].Sid)
}

func TestOddsForWeekCacheHitInvalidationAndRollback(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, database := openTestStore(t)
	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "401773001",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   time.Date(2026, 11, 15, 18, 0, 0, 0, time.UTC),
		Status:    db.GameScheduled,
		UpdatedAt: time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	t0 := time.Date(2026, 11, 15, 15, 0, 0, 0, time.UTC)
	initialVer := store.OddsVersion()

	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "draftkings",
		MarketType: "SPREAD",
		Team:       "BUF",
		Side:       "TEAM",
		Line:       new(-3.5),
		Price:      -110,
		FetchedAt:  t0,
	}})
	require.NoError(t, err)
	assert.Greater(t, store.OddsVersion(), initialVer)

	// Warm the cache and verify WithLogger shares it.
	rows, err := store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, -110, rows[0].Price)

	// Mutating the returned slice must not affect cached state.
	rows[0].Price = 999

	// Rollback inside Tx must not leak uncommitted writes or bump OddsVersion.
	verBeforeRollback := store.OddsVersion()
	rollbackErr := errors.New("abort tx")
	err = store.Tx(ctx, func(tx *db.Store) error {
		_, err := tx.UpsertOdds(ctx, []db.Odds{{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -125,
			FetchedAt:  t0.Add(5 * time.Minute),
		}})
		require.NoError(t, err)

		// Inside the open tx, OddsForWeek bypasses the cache and sees -125.
		inTxRows, err := tx.OddsForWeek(ctx, week.ID)
		require.NoError(t, err)
		require.Len(t, inTxRows, 1)
		assert.Equal(t, -125, inTxRows[0].Price)

		// Outside the tx, OddsForWeek still serves the committed cached -110.
		outsideRows, err := store.OddsForWeek(ctx, week.ID)
		require.NoError(t, err)
		require.Len(t, outsideRows, 1)
		assert.Equal(t, -110, outsideRows[0].Price)

		return rollbackErr
	})
	require.ErrorIs(t, err, rollbackErr)
	assert.Equal(t, verBeforeRollback, store.OddsVersion())

	afterRollback, err := store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, afterRollback, 1)
	assert.Equal(t, -110, afterRollback[0].Price)

	// Committed UpsertOdds invalidates the cache and bumps OddsVersion.
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "draftkings",
		MarketType: "SPREAD",
		Team:       "BUF",
		Side:       "TEAM",
		Line:       new(-3.5),
		Price:      -115,
		FetchedAt:  t0.Add(10 * time.Minute),
	}})
	require.NoError(t, err)
	assert.Greater(t, store.OddsVersion(), verBeforeRollback)

	fresh, err := store.WithLogger(zerolog.Nop()).OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, fresh, 1)
	assert.Equal(t, -115, fresh[0].Price)

	// Drop the odds table to prove subsequent OddsForWeek hits the in-memory cache.
	_, err = database.ExecContext(ctx, `DROP TABLE odds`)
	require.NoError(t, err)

	cached, err := store.WithLogger(zerolog.Nop()).OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, cached, 1)
	assert.Equal(t, -115, cached[0].Price)
}

func TestOddsForWeekCacheZeroCopyAndReadOnlyContract(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := openTestStore(t)
	week, err := store.UpsertWeek(ctx, 2026, 2, 11)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "401773099",
		WeekID:    week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "LAC",
		HomeName:  "Kansas City Chiefs",
		AwayName:  "Los Angeles Chargers",
		Kickoff:   time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC),
		Status:    db.GameScheduled,
		UpdatedAt: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	baseTime := time.Date(2026, 11, 22, 15, 0, 0, 0, time.UTC)
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "fanduel",
		MarketType: "ML",
		Team:       "KC",
		Side:       "TEAM",
		Price:      -140,
		FetchedAt:  baseTime,
	}})
	require.NoError(t, err)

	first, err := store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, first, 1)

	second, err := store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, second, 1)

	third, err := store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, third, 1)

	// Consecutive cache hits return the exact same backing array without cloning.
	assert.Same(t, &second[0], &third[0])
}

func TestOddsForWeekCacheConcurrent(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := openTestStore(t)
	week, err := store.UpsertWeek(ctx, 2026, 2, 11)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "401773002",
		WeekID:    week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "LAC",
		HomeName:  "Kansas City Chiefs",
		AwayName:  "Los Angeles Chargers",
		Kickoff:   time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC),
		Status:    db.GameScheduled,
		UpdatedAt: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	baseTime := time.Date(2026, 11, 22, 15, 0, 0, 0, time.UTC)
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "fanduel",
		MarketType: "ML",
		Team:       "KC",
		Side:       "TEAM",
		Price:      -140,
		FetchedAt:  baseTime,
	}})
	require.NoError(t, err)

	versionBefore := store.OddsVersion()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			reader := store.WithLogger(zerolog.Nop())
			for j := range 20 {
				switch id {
				case 0:
					_, err := reader.UpsertOdds(ctx, []db.Odds{{
						GameID:     game.ID,
						Book:       "fanduel",
						MarketType: "ML",
						Team:       "KC",
						Side:       "TEAM",
						Price:      -140 - j,
						FetchedAt:  baseTime.Add(time.Duration(j+1) * time.Minute),
					}})
					assert.NoError(t, err)
				case 1:
					err := reader.SaveManualPlayerMatch(ctx, "P. Mahomes", "KC", "3139477")
					assert.NoError(t, err)
				default:
					rows, err := reader.OddsForWeek(ctx, week.ID)
					assert.NoError(t, err)
					assert.Len(t, rows, 1)
					_ = rows[0].GameID
					_ = rows[0].Price
					_ = reader.OddsVersion()
				}
			}
		}(i)
	}
	wg.Wait()
	assert.Greater(t, store.OddsVersion(), versionBefore)
}

func TestSaveManualPlayerMatchInvalidatesOddsCache(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	store, _ := openTestStore(t)

	week, err := store.UpsertWeek(ctx, 2026, 2, 12)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "espn-401999123",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC),
		Status:    db.GameScheduled,
		UpdatedAt: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID:     game.ID,
		Book:       "draftkings",
		MarketType: "REC_YDS",
		Team:       "",
		PlayerName: "Khalil Shakir",
		Side:       "OVER",
		Line:       new(52.5),
		Price:      -110,
		FetchedAt:  now,
	}})
	require.NoError(t, err)

	// Warm the OddsForWeek cache.
	cached, err := store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, cached, 1)
	assert.Empty(t, cached[0].Team)

	verBefore := store.OddsVersion()
	require.NoError(t, store.SaveManualPlayerMatch(ctx, "Khalil Shakir", "BUF", "4373678"))
	assert.Greater(t, store.OddsVersion(), verBefore)

	fresh, err := store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, fresh, 1)
	assert.Equal(t, "BUF", fresh[0].Team)
}

func TestFormatLineKeyAndTDTarget(t *testing.T) {
	t.Parallel()

	negZero := math.Copysign(0, -1)
	assert.Empty(t, db.FormatLineKey(nil))
	assert.Equal(t, "0", db.FormatLineKey(new(0.0)))
	assert.Equal(t, "0", db.FormatLineKey(&negZero))
	assert.Equal(t, "-3.5", db.FormatLineKey(new(-3.5)))
	assert.Equal(t, "250", db.FormatLineKey(new(250.0)))
	assert.Equal(t, "1.5", db.FormatLineKey(new(1.5)))

	assert.Equal(t, 1, db.TDTarget(nil))
	assert.Equal(t, 1, db.TDTarget(new(0.5)))
	assert.Equal(t, 2, db.TDTarget(new(1.5)))
	assert.Equal(t, 3, db.TDTarget(new(2.5)))

	assert.Equal(t, "Saquon Barkley Anytime TD",
		db.FormatSelection("ANYTIME_TD", "PHI", "Saquon Barkley", "YES", nil))
	assert.Equal(t, "Saquon Barkley Anytime TD",
		db.FormatSelection("ANYTIME_TD", "PHI", "Saquon Barkley", "YES", new(0.5)))
	assert.Equal(t, "Saquon Barkley 2+ TDs",
		db.FormatSelection("ANYTIME_TD", "PHI", "Saquon Barkley", "YES", new(1.5)))
	assert.Equal(t, "Saquon Barkley 3+ TDs",
		db.FormatSelection("ANYTIME_TD", "PHI", "Saquon Barkley", "YES", new(2.5)))
	assert.Equal(t, "Saquon Barkley 2+ TDs",
		db.BuildLegSelection("ANYTIME_TD", "PHI", "Saquon Barkley", "YES", new(1.5)))
	assert.Equal(t, "Saquon Barkley 3+ TDs",
		db.BuildLegSelection("ANYTIME_TD", "PHI", "Saquon Barkley", "YES", new(2.5)))
}

func TestUpsertOddsAltLinesAndLatestProp(t *testing.T) {
	t.Parallel()
	store, _ := openTestStore(t)
	ctx := t.Context()

	week, err := store.UpsertWeek(ctx, 2026, 2, 12)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID: "g1", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff: time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	t1 := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	changed, err := store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(250.5), IsAlt: false,
			Price: -115, FetchedAt: t1,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(199.5), IsAlt: true,
			Price: -320, FetchedAt: t1,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "ANYTIME_TD", Team: "BUF",
			PlayerName: "Josh Allen", Side: "YES", Line: nil, IsAlt: false,
			Price: 120, FetchedAt: t1,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "ANYTIME_TD", Team: "BUF",
			PlayerName: "Josh Allen", Side: "YES", Line: new(1.5), IsAlt: true,
			Price: 650, FetchedAt: t1,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	got, err := store.OddsForGame(ctx, game.ID)
	require.NoError(t, err)
	require.Len(t, got, 4)

	// Flipping is_alt on an existing line_key updates the row and reports changed.
	changed, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(199.5), IsAlt: false,
			Price: -320, FetchedAt: t1,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	// Restore 199.5 as alt with a newer FetchedAt, and verify LatestPropForPlayerMarket
	// still prefers the primary (is_alt = 0) row.
	t2 := t1.Add(time.Minute)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(199.5), IsAlt: true,
			Price: -320, FetchedAt: t2,
		},
	})
	require.NoError(t, err)

	latest, ok, err := store.LatestPropForPlayerMarket(ctx, "", "Josh Allen", "BUF", "PASS_YDS")
	require.NoError(t, err)
	require.True(t, ok)
	assert.False(t, latest.IsAlt)
	assert.Equal(t, new(250.5), latest.Line)
}

func TestBackfillCanonicalPlayersPreservesAltRungs(t *testing.T) {
	t.Parallel()
	store, _ := openTestStore(t)
	ctx := t.Context()

	week, err := store.UpsertWeek(ctx, 2026, 2, 12)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID: "g1", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC), Status: db.GameScheduled,
	})
	require.NoError(t, err)
	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "3918298", Team: "BUF", ESPNTeamID: "2", FullName: "Josh Allen", Position: "QB"},
	}))
	require.NoError(t, store.SaveManualPlayerMatch(ctx, "J. Allen", "BUF", "3918298"))

	t1 := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "",
			PlayerName: "J. Allen", Side: "OVER", Line: new(250.5), IsAlt: false,
			Price: -115, FetchedAt: t1,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "",
			PlayerName: "J. Allen", Side: "OVER", Line: new(199.5), IsAlt: true,
			Price: -320, FetchedAt: t1,
		},
	})
	require.NoError(t, err)

	require.NoError(t, store.BackfillCanonicalPlayers(ctx))

	got, err := store.OddsForGame(ctx, game.ID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Josh Allen", got[0].PlayerName)
	assert.Equal(t, "BUF", got[0].Team)
	assert.False(t, got[0].IsAlt)
	assert.Equal(t, new(250.5), got[0].Line)

	assert.Equal(t, "Josh Allen", got[1].PlayerName)
	assert.Equal(t, "BUF", got[1].Team)
	assert.True(t, got[1].IsAlt)
	assert.Equal(t, new(199.5), got[1].Line)
}

func TestUpsertOddsChunkingAndOuterTxAtomicity(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ctx := t.Context()

	week, err := store.UpsertWeek(ctx, 2026, 2, 13)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID: "chunk-game", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "KC",
		Kickoff: time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	fetchedAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	makeRows := func(prefix string, count, price int) []db.Odds {
		rows := make([]db.Odds, count)
		for i := range count {
			line := float64(i) + 0.5
			rows[i] = db.Odds{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "PASS_YDS",
				Team:       "BUF",
				PlayerName: prefix + "-" + strconv.Itoa(i),
				Side:       "OVER",
				Line:       &line,
				Price:      price,
				FetchedAt:  fetchedAt,
			}
		}
		return rows
	}

	// 550 rows span 3 standalone batches (250 + 250 + 50).
	rows := makeRows("player", 550, -110)
	changed, err := store.UpsertOdds(ctx, rows)
	require.NoError(t, err)
	assert.True(t, changed)

	stored, err := store.OddsForGame(ctx, game.ID)
	require.NoError(t, err)
	assert.Len(t, stored, 550)

	// Re-upserting identical rows across all batches reports changed=false.
	changed, err = store.UpsertOdds(ctx, rows)
	require.NoError(t, err)
	assert.False(t, changed)

	// Changing a single row in the final batch (index 549) reports changed=true.
	rows[549].Price = -125
	changed, err = store.UpsertOdds(ctx, rows)
	require.NoError(t, err)
	assert.True(t, changed)

	// Inside an outer transaction, >500 rows stay atomic: rolling back drops all of them.
	abortErr := errors.New("abort outer tx")
	err = store.Tx(ctx, func(tx *db.Store) error {
		txChanged, txErr := tx.UpsertOdds(ctx, makeRows("tx-player", 550, -105))
		require.NoError(t, txErr)
		assert.True(t, txChanged)
		return abortErr
	})
	require.ErrorIs(t, err, abortErr)

	afterRollback, err := store.OddsForGame(ctx, game.ID)
	require.NoError(t, err)
	assert.Len(t, afterRollback, 550)
}

func TestOddsCacheWeekScopedInvalidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	store, database := openTestStore(t)
	weekA, err := store.UpsertWeek(ctx, 2026, 2, 13)
	require.NoError(t, err)
	weekB, err := store.UpsertWeek(ctx, 2026, 2, 14)
	require.NoError(t, err)

	updatedAt := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	gameA, err := store.UpsertGame(ctx, db.Game{
		ID:        "espn-week-a-1",
		WeekID:    weekA.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC),
		Status:    db.GameFinal,
		UpdatedAt: updatedAt,
	})
	require.NoError(t, err)
	gameB, err := store.UpsertGame(ctx, db.Game{
		ID:        "espn-week-b-1",
		WeekID:    weekB.ID,
		HomeTeam:  "KC",
		AwayTeam:  "LAC",
		HomeName:  "Kansas City Chiefs",
		AwayName:  "Los Angeles Chargers",
		Kickoff:   time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC),
		Status:    db.GameScheduled,
		UpdatedAt: updatedAt,
	})
	require.NoError(t, err)

	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     gameA.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  t0,
		},
		{
			GameID:     gameA.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(52.5),
			Price:      -110,
			FetchedAt:  t0,
		},
		{
			GameID:     gameB.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       new(-6.5),
			Price:      -115,
			FetchedAt:  t0,
		},
	})
	require.NoError(t, err)

	// Warm both week A and week B caches.
	rowsA, err := store.OddsForWeek(ctx, weekA.ID)
	require.NoError(t, err)
	require.Len(t, rowsA, 2)
	rowsB, err := store.OddsForWeek(ctx, weekB.ID)
	require.NoError(t, err)
	require.Len(t, rowsB, 1)
	assert.Equal(t, -115, rowsB[0].Price)

	// Mutate week B directly in SQLite (bypassing Store cache) so any cache
	// hit on week B continues returning -115 while a reload observes -999.
	_, err = database.ExecContext(ctx, `UPDATE odds SET price = -999 WHERE game_id = ?`, gameB.ID)
	require.NoError(t, err)

	// Updating week A via UpsertOdds invalidates only week A and bumps OddsVersion.
	verBeforeWeekA := store.OddsVersion()
	changed, err := store.UpsertOdds(ctx, []db.Odds{{
		GameID:     gameA.ID,
		Book:       "draftkings",
		MarketType: "SPREAD",
		Team:       "BUF",
		Side:       "TEAM",
		Line:       new(-3.5),
		Price:      -120,
		FetchedAt:  t0.Add(5 * time.Minute),
	}})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Greater(t, store.OddsVersion(), verBeforeWeekA)

	// Week A reloads from SQLite with the new price.
	rowsA, err = store.OddsForWeek(ctx, weekA.ID)
	require.NoError(t, err)
	var spreadA db.Odds
	for _, r := range rowsA {
		if r.MarketType == "SPREAD" {
			spreadA = r
		}
	}
	assert.Equal(t, -120, spreadA.Price)

	// Week B stays warm in cache and still returns -115.
	rowsB, err = store.OddsForWeek(ctx, weekB.ID)
	require.NoError(t, err)
	require.Len(t, rowsB, 1)
	assert.Equal(t, -115, rowsB[0].Price)

	// SaveManualPlayerMatch falls back to invalidateAll, forcing week B to reload.
	verBeforeMatch := store.OddsVersion()
	require.NoError(t, store.SaveManualPlayerMatch(ctx, "Khalil Shakir", "BUF", "4373678"))
	assert.Greater(t, store.OddsVersion(), verBeforeMatch)

	rowsB, err = store.OddsForWeek(ctx, weekB.ID)
	require.NoError(t, err)
	require.Len(t, rowsB, 1)
	assert.Equal(t, -999, rowsB[0].Price)

	// Mutate week B directly in SQLite again and verify PruneSettledWeeks
	// also invalidates all weeks.
	_, err = database.ExecContext(ctx, `UPDATE odds SET price = -777 WHERE game_id = ?`, gameB.ID)
	require.NoError(t, err)

	verBeforePrune := store.OddsVersion()
	pruned, err := store.PruneSettledWeeks(ctx, weekB.ID)
	require.NoError(t, err)
	assert.True(t, pruned)
	assert.Greater(t, store.OddsVersion(), verBeforePrune)

	rowsA, err = store.OddsForWeek(ctx, weekA.ID)
	require.NoError(t, err)
	assert.Empty(t, rowsA)

	rowsB, err = store.OddsForWeek(ctx, weekB.ID)
	require.NoError(t, err)
	require.Len(t, rowsB, 1)
	assert.Equal(t, -777, rowsB[0].Price)
}

func TestPruneSupersededOdds(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, database := openTestStore(t)
	week := createTestWeek(t, store, 14)

	g1 := testSlateGame(week)
	g2 := testSlateGame(week)
	g2.ID = "401772002"
	g2.HomeTeam = "KC"
	g2.AwayTeam = "LV"
	_, err := store.UpsertGame(ctx, g1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, g2)
	require.NoError(t, err)

	tOld := time.Date(2026, time.December, 6, 10, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC)

	_, err = store.UpsertOdds(ctx, []db.Odds{
		// g1 old and new game lines (different line_key so both coexist until pruned).
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  tOld,
		},
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-4.5),
			Price:      -110,
			FetchedAt:  tNew,
		},
		// g1 old and new props (including TEAM_TOTAL which belongs to the prop bucket).
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  tOld,
		},
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(250.5),
			Price:      -110,
			FetchedAt:  tNew,
		},
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "TEAM_TOTAL",
			Team:       "BUF",
			Side:       "OVER",
			Line:       new(23.5),
			Price:      -110,
			FetchedAt:  tOld,
		},
		// g2 old game line and prop must remain untouched when pruning g1.
		{GameID: g2.ID, Book: "draftkings", MarketType: "ML", Team: "KC", Side: "TEAM", Price: -180, FetchedAt: tOld},
		{
			GameID:     g2.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  tOld,
		},
	})
	require.NoError(t, err)

	// Warm the week odds cache so we verify pruning invalidates OddsVersion.
	_, err = store.OddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	verBeforeLines := store.OddsVersion()

	deleted, err := store.PruneSupersededOdds(ctx, g1.ID, false, tNew)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted, "only g1 stale game line should be deleted")
	assert.Greater(t, store.OddsVersion(), verBeforeLines)

	// g1 stale props and TEAM_TOTAL, plus g2 rows, must survive line pruning.
	var total int
	require.NoError(t, database.QueryRowContext(ctx, `SELECT count(*) FROM odds`).Scan(&total))
	assert.Equal(t, 6, total)

	deleted, err = store.PruneSupersededOdds(ctx, g1.ID, true, tNew)
	require.NoError(t, err)
	assert.Equal(t, int64(2), deleted, "g1 stale PASS_YDS and TEAM_TOTAL should be deleted")

	// Remaining rows: g1 new SPREAD, g1 new PASS_YDS, g2 ML, g2 PASS_YDS.
	require.NoError(t, database.QueryRowContext(ctx, `SELECT count(*) FROM odds`).Scan(&total))
	assert.Equal(t, 4, total)

	// Guarded no-op cases.
	deleted, err = store.PruneSupersededOdds(ctx, "", true, tNew)
	require.NoError(t, err)
	assert.Zero(t, deleted)
	deleted, err = store.PruneSupersededOdds(ctx, g1.ID, true, time.Time{})
	require.NoError(t, err)
	assert.Zero(t, deleted)
}
