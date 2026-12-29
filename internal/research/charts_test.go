package research_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/research"
)

func TestLastFiveChartWeatherAndHistoricalLines(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 13, 0, 0, 0, time.UTC)

	w7, err := store.UpsertWeek(ctx, 2026, 2, 7)
	require.NoError(t, err)
	w8, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)
	w9, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	w10, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)
	w11, err := store.UpsertWeek(ctx, 2026, 2, 11)
	require.NoError(t, err)

	// Upcoming week 11 game: CIN vs BAL.
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g11", WeekID: w11.ID, HomeTeam: "CIN", AwayTeam: "BAL",
		Kickoff: now.Add(2 * time.Hour), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	// Past games for player chart:
	// - g9: indoor + two books (DraftKings 241.5, FanDuel 245.5 -> median 243.5, DK when homeBook=draftkings)
	// - g8: outdoor 48°F · 18 mph + alias match via player_matches ("J. Burrow")
	// - g7: present in games without weather or odds
	// - g6 (missing from games completely)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g9", WeekID: w9.ID, HomeTeam: "CIN", AwayTeam: "LV",
		Kickoff: now.Add(-7 * 24 * time.Hour), Status: db.GameFinal, Indoor: true,
	})
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g8", WeekID: w8.ID, HomeTeam: "PHI", AwayTeam: "CIN",
		Kickoff: now.Add(-14 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)
	_, err = store.SetGameWeather(ctx, "g8", 48.0, 18.0, 0, 0, now)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g7", WeekID: w7.ID, HomeTeam: "CIN", AwayTeam: "CLE",
		Kickoff: now.Add(-21 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)

	// Opposing defense L5 games vs BAL:
	// - w9: CLE @ BAL (has weather + odds for Jameis Winston)
	// - w10: PIT @ BAL (missing from games -> omitted cleanly)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "opp-w9", WeekID: w9.ID, HomeTeam: "BAL", AwayTeam: "CLE",
		Kickoff: now.Add(-7 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)
	_, err = store.SetGameWeather(ctx, "opp-w9", 52.0, 11.0, 0, 0, now)
	require.NoError(t, err)

	require.NoError(t, store.UpsertPlayerMatches(ctx, []db.PlayerMatch{
		{OddsName: "J. Burrow", Team: "CIN", ESPNAthleteID: "3915511", Manual: true},
	}))

	fetched := now.Add(-2 * time.Hour)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: "g9", Book: "draftkings", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(241.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "g9", Book: "draftkings", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "UNDER",
			Line: new(241.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "g9", Book: "fanduel", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(245.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "g8", Book: "fanduel", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "J. Burrow", Side: "OVER",
			Line: new(252.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "opp-w9", Book: "draftkings", MarketType: "PASS_YDS",
			Team: "CLE", PlayerName: "Jameis Winston", Side: "OVER",
			Line: new(219.5), Price: -110, FetchedAt: fetched,
		},
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "3915511",
			Team:      "CIN",
			FullName:  "Joe Burrow",
			Position:  "QB",
			UpdatedAt: now,
		},
	}))

	statsJSON, err := json.Marshal(map[string][]float64{
		"PASS_YDS": {285, 250, 210, 195},
	})
	require.NoError(t, err)
	gamesJSON, err := json.Marshal([]map[string]any{
		{"eventId": "g9", "week": 9, "opponent": "LV", "atVs": "vs"},
		{"eventId": "g8", "week": 8, "opponent": "PHI", "atVs": "@"},
		{"eventId": "g7", "week": 7, "opponent": "CLE", "atVs": "vs"},
		{"eventId": "g6-missing", "week": 6, "opponent": "NYG", "atVs": "@"},
	})
	require.NoError(t, err)
	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "3915511",
		GamesPlayed: 4,
		StatsJSON:   string(statsJSON),
		GamesJSON:   string(gamesJSON),
		UpdatedAt:   now,
	}))

	require.NoError(t, store.RecordSync(ctx, "nflverse:season:2026", now, nil))
	_, err = store.UpsertNFLverseTeamWeeks(ctx, []db.NFLverseTeamWeek{
		{
			Season: 2026, SeasonType: 2, WeekNum: 10, Team: "BAL",
			DefPassEPAAllowed: 0.05, DefRushEPAAllowed: 0.05, UpdatedAt: now,
		},
	})
	require.NoError(t, err)
	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			Season: 2026, SeasonType: 2, WeekNum: 9, ESPNID: "3915511", Team: "CIN",
			Opponent: "LV", PlayerName: "Joe Burrow", Position: "QB",
			PassYds: 285, UpdatedAt: now,
		},
		{
			Season: 2026, SeasonType: 2, WeekNum: 9, ESPNID: "opp-qb-1", Team: "CLE",
			Opponent: "BAL", PlayerName: "Jameis Winston", Position: "QB",
			PassYds: 260, UpdatedAt: now,
		},
		{
			Season: 2026, SeasonType: 2, WeekNum: 10, ESPNID: "opp-qb-2", Team: "PIT",
			Opponent: "BAL", PlayerName: "Russell Wilson", Position: "QB",
			PassYds: 205, UpdatedAt: now,
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())

	// 1. Without a home book, multi-book g9 uses the median line (243.5).
	report, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
	})
	require.NoError(t, err)
	require.Len(t, report.PlayerChart.Bars, 4)

	// Chronological order: g6-missing, g7, g8, g9.
	assert.Empty(t, report.PlayerChart.Bars[0].Weather)
	assert.Nil(t, report.PlayerChart.Bars[0].Line)
	assert.Empty(t, report.PlayerChart.Bars[1].Weather)
	assert.Nil(t, report.PlayerChart.Bars[1].Line)
	assert.Equal(t, "48°F · 18 mph", report.PlayerChart.Bars[2].Weather)
	require.NotNil(t, report.PlayerChart.Bars[2].Line)
	assert.InDelta(t, 252.5, *report.PlayerChart.Bars[2].Line, 0.001)
	assert.Equal(t, "Indoor", report.PlayerChart.Bars[3].Weather)
	require.NotNil(t, report.PlayerChart.Bars[3].Line)
	assert.InDelta(t, 243.5, *report.PlayerChart.Bars[3].Line, 0.001)

	require.NotNil(t, report.OppDefenseChart)
	require.Len(t, report.OppDefenseChart.Bars, 2)
	assert.Equal(t, "52°F · 11 mph", report.OppDefenseChart.Bars[0].Weather)
	require.NotNil(t, report.OppDefenseChart.Bars[0].Line)
	assert.InDelta(t, 219.5, *report.OppDefenseChart.Bars[0].Line, 0.001)
	assert.Empty(t, report.OppDefenseChart.Bars[1].Weather)
	assert.Nil(t, report.OppDefenseChart.Bars[1].Line)

	// 2. With HomeBook = draftkings, g9 resolves DraftKings' line (241.5).
	reportHome, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
		HomeBook:  "draftkings",
	})
	require.NoError(t, err)
	require.Len(t, reportHome.PlayerChart.Bars, 4)
	require.NotNil(t, reportHome.PlayerChart.Bars[3].Line)
	assert.InDelta(t, 241.5, *reportHome.PlayerChart.Bars[3].Line, 0.001)
	// g8 only has FanDuel stored, so it falls back to median (FanDuel 252.5).
	require.NotNil(t, reportHome.PlayerChart.Bars[2].Line)
	assert.InDelta(t, 252.5, *reportHome.PlayerChart.Bars[2].Line, 0.001)

	_ = w10
}

func TestPlayerChartFallsBackToHistoricalLines(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 13, 0, 0, 0, time.UTC)

	w7, err := store.UpsertWeek(ctx, 2026, 2, 7)
	require.NoError(t, err)
	w8, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)
	w9, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	w10, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)
	w11, err := store.UpsertWeek(ctx, 2026, 2, 11)
	require.NoError(t, err)

	// g7 and g8 are settled games with no odds (missing lines).
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g7", WeekID: w7.ID, HomeTeam: "CIN", AwayTeam: "CLE",
		Kickoff: now.Add(-28 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g8", WeekID: w8.ID, HomeTeam: "PHI", AwayTeam: "CIN",
		Kickoff: now.Add(-21 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)
	// g9 is settled, so pruning moves its raw odds into historical_lines.
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g9", WeekID: w9.ID, HomeTeam: "CIN", AwayTeam: "LV",
		Kickoff: now.Add(-14 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)
	// g10 is in a week that is not fully settled, so its raw odds survive.
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g10", WeekID: w10.ID, HomeTeam: "CIN", AwayTeam: "BAL",
		Kickoff: now.Add(-7 * 24 * time.Hour), Status: db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g11", WeekID: w11.ID, HomeTeam: "KC", AwayTeam: "BUF",
		Kickoff: now.Add(2 * time.Hour), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	fetched := now.Add(-2 * time.Hour)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: "g9", Book: "draftkings", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(238.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "g9", Book: "fanduel", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(246.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "g10", Book: "draftkings", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(248.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "g10", Book: "fanduel", MarketType: "PASS_YDS",
			Team: "CIN", PlayerName: "Joe Burrow", Side: "OVER",
			Line: new(256.5), Price: -110, FetchedAt: fetched,
		},
	})
	require.NoError(t, err)

	changed, err := store.PruneSettledWeeks(ctx, w11.ID)
	require.NoError(t, err)
	assert.True(t, changed)

	prunedOdds, err := store.OddsForGame(ctx, "g9")
	require.NoError(t, err)
	assert.Empty(t, prunedOdds, "settled odds are deleted after snapshotting")
	currentOdds, err := store.OddsForGame(ctx, "g10")
	require.NoError(t, err)
	assert.NotEmpty(t, currentOdds, "unsettled odds remain for current-game lookup")

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "3915511",
			Team:      "CIN",
			FullName:  "Joe Burrow",
			Position:  "QB",
			UpdatedAt: now,
		},
	}))

	// Most recent first in the game log; chronological bars are g7, g8, g9, g10.
	statsJSON := `{"PASS_YDS":[240,260,200,180]}`
	gamesJSON := `[
		{"eventId":"g10","week":10,"opponent":"BAL","atVs":"vs"},
		{"eventId":"g9","week":9,"opponent":"LV","atVs":"vs"},
		{"eventId":"g8","week":8,"opponent":"PHI","atVs":"@"},
		{"eventId":"g7","week":7,"opponent":"CLE","atVs":"vs"}
	]`
	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "3915511",
		GamesPlayed: 4,
		StatsJSON:   statsJSON,
		GamesJSON:   gamesJSON,
		UpdatedAt:   now,
	}))

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())

	// Without a home book, g9 uses the historical consensus (242.5) and g10
	// uses the median of its current raw odds (252.5). Comparison line 250.5.
	report, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
		Line:      new(250.5),
	})
	require.NoError(t, err)
	require.Len(t, report.PlayerChart.Bars, 4)
	assert.Equal(t, 96, report.PlayerChart.LinePct)
	assert.Equal(t, 1, report.OwnLineHits)
	assert.Equal(t, 2, report.OwnLineTotal)

	// Chronological order: g7, g8, g9, g10. maxVal = 260.
	// Missing-line bars carry no tick and no BeatOwnLine result.
	assert.Nil(t, report.PlayerChart.Bars[0].Line)
	assert.Nil(t, report.PlayerChart.Bars[0].BeatOwnLine)
	assert.Equal(t, 0, report.PlayerChart.Bars[0].LinePct)
	assert.Equal(t, 69, report.PlayerChart.Bars[0].HeightPct)
	assert.Nil(t, report.PlayerChart.Bars[1].Line)
	assert.Nil(t, report.PlayerChart.Bars[1].BeatOwnLine)
	assert.Equal(t, 0, report.PlayerChart.Bars[1].LinePct)
	assert.Equal(t, 77, report.PlayerChart.Bars[1].HeightPct)

	require.NotNil(t, report.PlayerChart.Bars[2].Line)
	assert.InDelta(t, 242.5, *report.PlayerChart.Bars[2].Line, 0.001)
	assert.Equal(t, 93, report.PlayerChart.Bars[2].LinePct)
	require.NotNil(t, report.PlayerChart.Bars[2].BeatOwnLine)
	assert.True(t, *report.PlayerChart.Bars[2].BeatOwnLine)
	require.NotNil(t, report.PlayerChart.Bars[3].Line)
	assert.InDelta(t, 252.5, *report.PlayerChart.Bars[3].Line, 0.001)
	assert.Equal(t, 97, report.PlayerChart.Bars[3].LinePct)
	require.NotNil(t, report.PlayerChart.Bars[3].BeatOwnLine)
	assert.False(t, *report.PlayerChart.Bars[3].BeatOwnLine)

	// With a home book, both historical and current lookups use that book.
	reportDK, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
		Line:      new(250.5),
		HomeBook:  "draftkings",
	})
	require.NoError(t, err)
	require.Len(t, reportDK.PlayerChart.Bars, 4)
	require.NotNil(t, reportDK.PlayerChart.Bars[2].Line)
	assert.InDelta(t, 238.5, *reportDK.PlayerChart.Bars[2].Line, 0.001)
	assert.Equal(t, 92, reportDK.PlayerChart.Bars[2].LinePct)
	require.NotNil(t, reportDK.PlayerChart.Bars[3].Line)
	assert.InDelta(t, 248.5, *reportDK.PlayerChart.Bars[3].Line, 0.001)
	assert.Equal(t, 96, reportDK.PlayerChart.Bars[3].LinePct)

	reportFD, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
		Line:      new(250.5),
		HomeBook:  "fanduel",
	})
	require.NoError(t, err)
	require.Len(t, reportFD.PlayerChart.Bars, 4)
	require.NotNil(t, reportFD.PlayerChart.Bars[2].Line)
	assert.InDelta(t, 246.5, *reportFD.PlayerChart.Bars[2].Line, 0.001)
	assert.Equal(t, 95, reportFD.PlayerChart.Bars[2].LinePct)
	require.NotNil(t, reportFD.PlayerChart.Bars[3].Line)
	assert.InDelta(t, 256.5, *reportFD.PlayerChart.Bars[3].Line, 0.001)
	assert.Equal(t, 99, reportFD.PlayerChart.Bars[3].LinePct)
	assert.Equal(t, 1, reportFD.OwnLineHits)
	assert.Equal(t, 2, reportFD.OwnLineTotal)
}

func TestPlayerChartHistoricalLineMatchesPlayerID(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 13, 0, 0, 0, time.UTC)

	w9, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g9", WeekID: w9.ID, HomeTeam: "CIN", AwayTeam: "LV",
		Kickoff: now.Add(-7 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "3915511",
			Team:      "CIN",
			FullName:  "Joe Burrow",
			Position:  "QB",
			UpdatedAt: now,
		},
	}))

	// The row whose name does not match any alias is still found by player ID.
	// A same-named row for another athlete ID must not win over it.
	_, err = store.UpsertHistoricalLines(ctx, []db.HistoricalLine{
		{
			GameID: "g9", MarketType: "PASS_YDS", Team: "LV", PlayerID: "other-id",
			PlayerName: "Joe Burrow", Line: 999.5, CapturedAt: now,
		},
		{
			GameID: "g9", MarketType: "PASS_YDS", Team: "", PlayerID: "3915511",
			PlayerName: "Shane Falco", Line: 250.5, CapturedAt: now,
		},
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "3915511",
		GamesPlayed: 1,
		StatsJSON:   `{"PASS_YDS":[260]}`,
		GamesJSON:   `[{"eventId":"g9","week":9,"opponent":"LV","atVs":"vs"}]`,
		UpdatedAt:   now,
	}))

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())
	report, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
		Line:      new(255.5),
	})
	require.NoError(t, err)
	require.Len(t, report.PlayerChart.Bars, 1)
	require.NotNil(t, report.PlayerChart.Bars[0].Line)
	assert.InDelta(t, 250.5, *report.PlayerChart.Bars[0].Line, 0.001)
}

func TestOppDefenseChartFallsBackToHistoricalLines(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 13, 0, 0, 0, time.UTC)

	w7, err := store.UpsertWeek(ctx, 2026, 2, 7)
	require.NoError(t, err)
	w8, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)

	_, err = store.UpsertGame(ctx, db.Game{
		ID: "opp-g7", WeekID: w7.ID, HomeTeam: "BAL", AwayTeam: "CLE",
		HomeName: "Baltimore Ravens", AwayName: "Cleveland Browns",
		Kickoff: now.Add(-14 * 24 * time.Hour), Status: db.GameFinal,
	})
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g8", WeekID: w8.ID, HomeTeam: "CIN", AwayTeam: "BAL",
		HomeName: "Cincinnati Bengals", AwayName: "Baltimore Ravens",
		Kickoff: now.Add(2 * time.Hour), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	fetched := now.Add(-2 * time.Hour)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: "opp-g7", Book: "draftkings", MarketType: "PASS_YDS",
			Team: "CLE", PlayerName: "Jameis Winston", Side: "OVER",
			Line: new(219.5), Price: -110, FetchedAt: fetched,
		},
		{
			GameID: "opp-g7", Book: "fanduel", MarketType: "PASS_YDS",
			Team: "CLE", PlayerName: "Jameis Winston", Side: "OVER",
			Line: new(223.5), Price: -110, FetchedAt: fetched,
		},
	})
	require.NoError(t, err)
	changed, err := store.PruneSettledWeeks(ctx, w8.ID)
	require.NoError(t, err)
	assert.True(t, changed)
	pruned, err := store.OddsForGame(ctx, "opp-g7")
	require.NoError(t, err)
	assert.Empty(t, pruned, "settled odds are pruned after snapshotting")

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "3915511",
			Team:      "CIN",
			FullName:  "Joe Burrow",
			Position:  "QB",
			UpdatedAt: now,
		},
	}))
	require.NoError(t, store.RecordSync(ctx, "nflverse:season:2026", now, nil))
	_, err = store.UpsertNFLverseTeamWeeks(ctx, []db.NFLverseTeamWeek{
		{
			Season: 2026, SeasonType: 2, WeekNum: 8, Team: "BAL",
			DefPassEPAAllowed: 0.05, DefRushEPAAllowed: 0.05, UpdatedAt: now,
		},
	})
	require.NoError(t, err)
	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			Season: 2026, SeasonType: 2, WeekNum: 7, ESPNID: "opp-qb",
			Team: "CLE", Opponent: "BAL", PlayerName: "Jameis Winston",
			Position: "QB", PassYds: 260, UpdatedAt: now,
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())
	report, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
	})
	require.NoError(t, err)
	require.NotNil(t, report.OppDefenseChart)
	require.Len(t, report.OppDefenseChart.Bars, 1)
	require.NotNil(t, report.OppDefenseChart.Bars[0].Line)
	assert.InDelta(t, 221.5, *report.OppDefenseChart.Bars[0].Line, 0.001)

	reportDK, err := svc.LoadPlayer(ctx, research.PlayerRequest{
		AthleteID: "3915511",
		Market:    "PASS_YDS",
		HomeBook:  "draftkings",
	})
	require.NoError(t, err)
	require.NotNil(t, reportDK.OppDefenseChart)
	require.Len(t, reportDK.OppDefenseChart.Bars, 1)
	require.NotNil(t, reportDK.OppDefenseChart.Bars[0].Line)
	assert.InDelta(t, 219.5, *reportDK.OppDefenseChart.Bars[0].Line, 0.001)
}
