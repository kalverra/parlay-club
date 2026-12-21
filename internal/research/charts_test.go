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
