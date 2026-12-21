package web

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	assets "github.com/kalverra/parlay-club/web"
)

func openResearchUnitStore(t *testing.T) *db.Store {
	t.Helper()
	store, _ := dbtest.OpenStore(t)
	return store
}

func TestBuildPlayerResearchViewDetails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openResearchUnitStore(t)
	now := time.Date(2026, time.November, 15, 13, 0, 0, 0, time.UTC)

	week, err := store.UpsertWeek(ctx, 2026, 2, 11)
	require.NoError(t, err)

	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "g1",
		WeekID:   week.ID,
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = store.SetGameWeather(ctx, game.ID, 42.0, 14.0, 0, 0, now)
	require.NoError(t, err)

	fetched := now.Add(-time.Hour)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "CIN",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(48.5),
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "CIN",
			PlayerName: "Ja'Marr Chase",
			Side:       "OVER",
			Line:       new(80.5),
			Price:      -110,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID:    "4362628",
			Team:         "CIN",
			FullName:     "Ja'Marr Chase",
			Position:     "WR",
			InjuryStatus: "Questionable",
			UpdatedAt:    now,
		},
	}))

	// 6 games: L5 are [100, 50, 0, 120, 80.5] (100=most recent), 6th is 90.
	// Chronological L5: [80.5 (PUSH), 120 (OVER), 0 (UNDER), 50 (UNDER), 100 (OVER)].
	// L5 Hit (>80.5): 2/5. Season Hit (>80.5): 3/6. L5 Min-Max: 0–120.
	// maxVal = 120. LinePct = round(80.5/120 * 100) = 67.
	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "4362628",
		GamesPlayed: 6,
		StatsJSON:   `{"REC_YDS":[100,50,0,120,80.5,90]}`,
		GamesJSON: `[
			{"eventId":"e5","week":10,"opponent":"PIT","atVs":"@","result":"W","score":"24-17"},
			{"eventId":"e4","week":9,"opponent":"LV","atVs":"vs","result":"W","score":"31-14"},
			{"eventId":"e3","week":8,"opponent":"PHI","atVs":"vs","result":"L","score":"17-20"},
			{"eventId":"e2","week":7,"opponent":"CLE","atVs":"@","result":"W","score":"21-14"},
			{"eventId":"e1","week":6,"opponent":"NYG","atVs":"@","result":"W","score":"17-7"}
		]`,
		UpdatedAt: now,
	}))

	// Seed nflverse team & player weeks for defense ranks and opp defense L5.
	require.NoError(t, store.RecordSync(ctx, "nflverse:season:2026", now, nil))
	_, err = store.UpsertNFLverseTeamWeeks(ctx, []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "BAL",
			DefPassEPAAllowed: 0.01,
			DefRushEPAAllowed: 0.01,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "PIT",
			DefPassEPAAllowed: 0.05,
			DefRushEPAAllowed: 0.05,
			UpdatedAt:         now,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           1,
			Team:              "LV",
			DefPassEPAAllowed: 0.25,
			DefRushEPAAllowed: 0.25,
			UpdatedAt:         now,
		},
	})
	require.NoError(t, err)

	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			Season: 2026, SeasonType: 2, WeekNum: 8, ESPNID: "4362628", Team: "CIN",
			Opponent: "PHI", PlayerName: "Ja'Marr Chase", Position: "WR",
			OffensePct: 0.90, TargetShare: 0.30, AirYardsShare: 0.42, WOPR: 0.78, RecYds: 54, UpdatedAt: now,
		},
		{
			Season: 2026, SeasonType: 2, WeekNum: 9, ESPNID: "opp1", Team: "CLE",
			Opponent: "BAL", PlayerName: "Jerry Jeudy", Position: "WR",
			RecYds: 95, UpdatedAt: now,
		},
		{
			Season: 2026, SeasonType: 2, WeekNum: 10, ESPNID: "opp2", Team: "PIT",
			Opponent: "BAL", PlayerName: "George Pickens", Position: "WR",
			RecYds: 60, UpdatedAt: now,
		},
	})
	require.NoError(t, err)

	h := &researchHandlers{
		deps: Dependencies{
			Logger: zerolog.Nop(),
			Store:  store,
			Now:    func() time.Time { return now },
		},
	}

	view, err := h.loadPlayerResearch(ctx, "4362628", "", "REC_YDS", "")
	require.NoError(t, err)

	// Matchup context & injury status.
	assert.Equal(t, "Questionable", view.InjuryStatus)
	require.NotNil(t, view.Matchup)
	assert.Equal(t, "BAL", view.Matchup.Opponent)
	assert.Equal(t, "vs BAL", view.Matchup.OpponentLabel)
	assert.Equal(t, "-3.5", view.Matchup.Spread)
	assert.Equal(t, "48.5", view.Matchup.GameTotal)
	assert.Equal(t, "42°F · 14 mph", view.Matchup.Weather)

	// Hit rates, L5 min/max, proportional BarChartView.
	assert.Equal(t, "2/5", view.L5HitRate)
	assert.Equal(t, "3/6", view.SeasonHitRate)
	assert.Equal(t, "0–120", view.L5MinMax)
	assert.True(t, view.PlayerChart.HasLine)
	assert.Equal(t, "80.5", view.PlayerChart.LineStr)
	assert.Equal(t, 67, view.PlayerChart.LinePct)
	require.Len(t, view.PlayerChart.Bars, 5)
	assert.Equal(t, "@NYG", view.PlayerChart.Bars[0].OpponentLabel)
	assert.Equal(t, "PUSH", view.PlayerChart.Bars[0].ResultText)
	assert.Equal(t, 100, view.PlayerChart.Bars[1].HeightPct)
	assert.Equal(t, "OVER", view.PlayerChart.Bars[1].ResultText)
	assert.Equal(t, 0, view.PlayerChart.Bars[2].HeightPct)
	assert.Equal(t, "UNDER", view.PlayerChart.Bars[2].ResultText)
	assert.Equal(t, 42, view.PlayerChart.Bars[3].HeightPct)
	assert.Equal(t, "UNDER", view.PlayerChart.Bars[3].ResultText)
	assert.Equal(t, "@PIT", view.PlayerChart.Bars[4].OpponentLabel)
	require.NotNil(t, view.PlayerChart.Bars[4].OverallDef)
	assert.Equal(t, "Def #2", view.PlayerChart.Bars[4].OverallDef.Label)

	// Opposing defense L5 chart.
	assert.Equal(t, "BAL Defense · Last 5 vs WR1 · Rec Yds", view.OppDefenseTitle)
	require.NotNil(t, view.OppOverallBadge)
	assert.Equal(t, 1, view.OppOverallBadge.Rank)
	require.NotNil(t, view.OppDefenseChart)
	assert.True(t, view.OppDefenseChart.HasLine)
	require.Len(t, view.OppDefenseChart.Bars, 2)
	assert.Equal(t, "J. Jeudy", view.OppDefenseChart.Bars[0].Label)
	assert.Equal(t, "CLE · W9", view.OppDefenseChart.Bars[0].SubLabel)
	assert.Equal(t, "OVER", view.OppDefenseChart.Bars[0].ResultText)
	assert.Equal(t, "G. Pickens", view.OppDefenseChart.Bars[1].Label)
	assert.Equal(t, "UNDER", view.OppDefenseChart.Bars[1].ResultText)

	// WR usage tiles.
	assert.Equal(t, []UsageTileView{
		{Label: "Snap % (L3)", Value: "90%"},
		{Label: "Target share", Value: "30.0%"},
		{Label: "Air Yards %", Value: "42.0%"},
		{Label: "WOPR", Value: "0.78"},
	}, view.UsageTiles)
}

func TestNFLverseGameLogIncludesRushRecYds(t *testing.T) {
	t.Parallel()

	rows := []db.NFLversePlayerWeek{
		{WeekNum: 9, Opponent: "MIA", Position: "RB", RushYds: 74, RecYds: 21},
		{WeekNum: 10, Opponent: "NE", Position: "RB", RushYds: -3, RecYds: 8},
	}
	markets, entries := buildNFLverseResearchGameLog(rows, "RB")
	assert.Equal(t, []float64{95, 5}, markets["RUSH_REC_YDS"], "combined yards sum rushing plus receiving")
	assert.Equal(t, []float64{74, -3}, markets["RUSH_YDS"])
	assert.Equal(t, []float64{21, 8}, markets["REC_YDS"])
	require.Len(t, entries, 2)

	options := buildMarketOptions("3918298", markets, "RUSH_REC_YDS")
	var combined *MarketOptionView
	for i := range options {
		if options[i].Market == "RUSH_REC_YDS" {
			combined = &options[i]
		}
	}
	require.NotNil(t, combined, "an RB research page offers the combined market")
	assert.Equal(t, "Rush + Rec Yds", combined.Label)
	assert.True(t, combined.Active)
	assert.Equal(t, "/research/players/3918298?market=RUSH_REC_YDS", combined.Href)

	assert.Equal(t, "RUSH_REC_YDS", defaultResearchMarket("RB", map[string][]float64{
		"RUSH_REC_YDS": markets["RUSH_REC_YDS"],
	}))
}

func TestBuildUsageTilesByPosition(t *testing.T) {
	t.Parallel()

	sig := analyzer.PlayerResearchSignals{
		HasUsage:       true,
		SnapPct:        0.80,
		TargetShare:    0.15,
		AirYardsShare:  0.22,
		WOPR:           0.44,
		CarriesPerGame: 16.5,
		TargetsPerGame: 3.5,
		PassAttPerGame: 34.2,
		RZOppsPerGame:  4.0,
		EPAPerGame:     6.4,
		Opponent:       "BAL",
		OppDefRank:     4,
	}

	qb := buildUsageTiles("QB", sig, "Opp Pass Def", "#4 vs BAL")
	assert.Equal(t, []UsageTileView{
		{Label: "Pass Att/g (L3)", Value: "34.2"},
		{Label: "EPA/g (L3)", Value: "6.4"},
		{Label: "Rush Att/g (L3)", Value: "16.5"},
		{Label: "Opp Pass Def", Value: "#4 vs BAL"},
	}, qb)

	rb := buildUsageTiles("FB", sig, "Opp Rush Def", "#4 vs BAL")
	assert.Equal(t, []UsageTileView{
		{Label: "Snap % (L3)", Value: "80%"},
		{Label: "Carries/g (L3)", Value: "16.5"},
		{Label: "Targets/g (L3)", Value: "3.5"},
		{Label: "RZ Opps/g", Value: "4.0"},
	}, rb)

	k := buildUsageTiles("K", analyzer.PlayerResearchSignals{
		HasUsage:   true,
		OppDefRank: 12,
	}, "Opp Pass Def", "#12 vs BAL")
	assert.Equal(t, []UsageTileView{
		{Label: "Opp Pass Def", Value: "#12 vs BAL"},
	}, k)
}

func TestBuildBetLineStoryPlayerProp(t *testing.T) {
	t.Parallel()

	temp := 54.0
	wind := 15.0
	game := db.Game{
		ID:       "game-1",
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		TempF:    &temp,
		WindMPH:  &wind,
	}
	line := 64.5
	bet := board.Row{
		GameID:     game.ID,
		Market:     "REC_YDS",
		Team:       "CIN",
		Side:       "OVER",
		PlayerID:   "4362628",
		PlayerName: "Ja'Marr Chase",
		Position:   "WR",
		Line:       &line,
	}
	player := &PlayerResearchView{
		Name:             "Ja'Marr Chase",
		Team:             "CIN",
		Position:         "WR",
		ActiveMarketName: "Rec Yds",
		HasLine:          true,
		LineStr:          "64.5",
		L5Median:         "68.0",
		L5HitRate:        "4/5",
		OppPosBadge:      &DefRankBadge{Rank: 29, Label: "vs WR #29"},
	}
	analyzed := analyzer.Game{
		ID:   game.ID,
		Home: "CIN",
		Away: "BAL",
		AwayEPA: &analyzer.TeamDefenseProfile{
			DefPassEPAAllowedRank: 29,
			DefOverallEPARank:     27,
		},
		Injuries: map[string][]analyzer.Injury{
			"CIN": {
				{AthleteID: "4239993", FullName: "Tee Higgins", Position: "WR", Status: "Out"},
			},
		},
	}
	signals := analyzer.PlayerStats{
		Position: "WR",
		Usage: &analyzer.PlayerUsage{
			Last3SnapAvg:     0.92,
			Last3TargetShare: 0.31,
		},
	}

	story := buildBetLineStory(game, bet, player, nil, analyzed, signals)
	assert.Equal(t,
		"Line sits near a 68.0 L5 median against a #29 pass defense with Tee Higgins out.",
		story.Thesis,
	)
	require.Len(t, story.Drivers, 5)
	assert.Equal(t, "Last-5 median", story.Drivers[0].Label)
	assert.Equal(t, "68.0 vs. 64.5", story.Drivers[0].Value)
	assert.Contains(t, story.Drivers[0].Detail, "4/5 over in L5")
	assert.Equal(t, "Role & usage", story.Drivers[1].Label)
	assert.Contains(t, story.Drivers[1].Value, "92% snaps")
	assert.Contains(t, story.Drivers[1].Value, "31.0% target share")
	assert.Contains(t, story.Drivers[1].Detail, "Tee Higgins (WR) out.")
	assert.Equal(t, "Injury report", story.Drivers[2].Label)
	assert.Equal(t, "No designation", story.Drivers[2].Value)
	assert.Equal(t, "Matchup rank", story.Drivers[3].Label)
	assert.Equal(t, "vs WR #29", story.Drivers[3].Value)
	assert.Equal(t, "Weather", story.Drivers[4].Label)
	assert.Contains(t, story.Drivers[4].Value, "15 mph wind")
}

func TestBuildBetLineStoryGameLine(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "game-2",
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Indoor:   true,
	}
	line := -3.5
	bet := board.Row{
		GameID: game.ID,
		Market: "SPREAD",
		Team:   "BUF",
		Side:   "TEAM",
		Line:   &line,
	}
	team := &TeamBetContextView{
		BetTeam: "BUF",
		Teams: []TeamEPAContextView{
			{Team: "MIA", HasEPA: true, OffPass: "#8", OffRush: "#14", DefOverall: "#29"},
			{Team: "BUF", HasEPA: true, OffPass: "#3", OffRush: "#7", DefOverall: "#6"},
		},
		Injuries: []TeamInjuriesView{
			{
				Abbreviation: "BUF",
				Injuries: []InjuryView{
					{FullName: "Josh Allen", Status: "Questionable"},
				},
			},
		},
	}
	analyzed := analyzer.Game{
		ID:   game.ID,
		Home: "BUF",
		Away: "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{
			DefPassEPAAllowedRank: 26,
			DefRushEPAAllowedRank: 28,
			DefOverallEPARank:     29,
		},
	}

	story := buildBetLineStory(game, bet, nil, team, analyzed, analyzer.PlayerStats{})
	assert.Equal(t,
		"Line pairs BUF (#3 pass / #7 rush off) against MIA #29 defense.",
		story.Thesis,
	)
	require.Len(t, story.Drivers, 4)
	assert.Equal(t, "Team offense", story.Drivers[0].Label)
	assert.Equal(t, "Pass #3 · Rush #7", story.Drivers[0].Value)
	assert.Equal(t, "Injury report", story.Drivers[1].Label)
	assert.Contains(t, story.Drivers[1].Value, "Josh Allen (BUF Questionable)")
	assert.Equal(t, "Matchup rank", story.Drivers[2].Label)
	assert.Equal(t, "MIA defense #29", story.Drivers[2].Value)
	assert.Equal(t, "Weather", story.Drivers[3].Label)
	assert.Equal(t, "Indoor", story.Drivers[3].Value)
}

func TestBuildBetLineStoryPlayerUsageOnlyThesis(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "game-usage-only",
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		Indoor:   true,
	}
	line := 64.5
	bet := board.Row{
		GameID:     game.ID,
		Market:     "REC_YDS",
		Team:       "CIN",
		PlayerID:   "p1",
		PlayerName: "Ja'Marr Chase",
		Side:       "OVER",
		Line:       &line,
	}
	player := &PlayerResearchView{
		Position: "WR",
		Team:     "CIN",
	}
	signals := analyzer.PlayerStats{
		Usage: &analyzer.PlayerUsage{
			Last3SnapAvg:     0.92,
			Last3TargetShare: 0.31,
		},
	}

	story := buildBetLineStory(game, bet, player, nil, analyzer.Game{}, signals)
	assert.Equal(t, "Line reflects 92% snaps.", story.Thesis)
}

func TestLastFiveChartWeatherAndHistoricalLines(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openResearchUnitStore(t)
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

	// 1. Without a home book, multi-book g9 uses the median line (243.5).
	h := &researchHandlers{
		deps: Dependencies{
			Logger: zerolog.Nop(),
			Store:  store,
			Now:    func() time.Time { return now },
		},
	}
	view, err := h.loadPlayerResearch(ctx, "3915511", "", "PASS_YDS", "")
	require.NoError(t, err)
	require.Len(t, view.PlayerChart.Bars, 4)

	// Chronological order: g6-missing, g7, g8, g9.
	assert.Empty(t, view.PlayerChart.Bars[0].Weather)
	assert.Empty(t, view.PlayerChart.Bars[0].LineStr)
	assert.Empty(t, view.PlayerChart.Bars[1].Weather)
	assert.Empty(t, view.PlayerChart.Bars[1].LineStr)
	assert.Equal(t, "48°F · 18 mph", view.PlayerChart.Bars[2].Weather)
	assert.Equal(t, "Line 252.5", view.PlayerChart.Bars[2].LineStr)
	assert.Equal(t, "Indoor", view.PlayerChart.Bars[3].Weather)
	assert.Equal(t, "Line 243.5", view.PlayerChart.Bars[3].LineStr)

	require.NotNil(t, view.OppDefenseChart)
	require.Len(t, view.OppDefenseChart.Bars, 2)
	assert.Equal(t, "52°F · 11 mph", view.OppDefenseChart.Bars[0].Weather)
	assert.Equal(t, "Line 219.5", view.OppDefenseChart.Bars[0].LineStr)
	assert.Empty(t, view.OppDefenseChart.Bars[1].Weather)
	assert.Empty(t, view.OppDefenseChart.Bars[1].LineStr)

	// 2. With HomeBook = draftkings, g9 resolves DraftKings' line (241.5).
	hHome := &researchHandlers{
		deps: Dependencies{
			Logger: zerolog.Nop(),
			Store:  store,
			Now:    func() time.Time { return now },
			UserFrom: func(context.Context) (db.User, bool) {
				return db.User{ID: 1, HomeBook: new("draftkings")}, true
			},
		},
	}
	viewHome, err := hHome.loadPlayerResearch(ctx, "3915511", "", "PASS_YDS", "")
	require.NoError(t, err)
	require.Len(t, viewHome.PlayerChart.Bars, 4)
	assert.Equal(t, "Line 241.5", viewHome.PlayerChart.Bars[3].LineStr)
	// g8 only has FanDuel stored, so it falls back to median (FanDuel 252.5).
	assert.Equal(t, "Line 252.5", viewHome.PlayerChart.Bars[2].LineStr)

	// 3. Rendered HTML includes Weather and LineStr in both chart footers.
	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)
	htmlBytes, err := renderer.RenderPartial("research-player", view)
	require.NoError(t, err)
	html := string(htmlBytes)
	assert.Contains(t, html, "48°F · 18 mph")
	assert.Contains(t, html, "Line 252.5")
	assert.Contains(t, html, "Indoor")
	assert.Contains(t, html, "Line 243.5")
	assert.Contains(t, html, "52°F · 11 mph")
	assert.Contains(t, html, "Line 219.5")

	_ = w10
}

func TestLineContextSignalVsNoise(t *testing.T) {
	t.Parallel()

	const (
		hotYardCopy  = "Running above expected opportunity—recent box scores ran hot."
		coldYardCopy = "Trailing expected opportunity—volume sits ahead of recent box scores."
		evenYardCopy = "Tracking expected opportunity closely."
		hotTDCopy    = "Scoring above expected TD rate—short-term touchdown variance ran hot."
		coldTDCopy   = "Scoring below expected TD rate—red-zone volume sits ahead of box scores."
		evenTDCopy   = "Tracking expected TD opportunity closely."
	)

	cases := []struct {
		name       string
		market     string
		ewma       *analyzer.PlayerEWMAUsage
		wantOK     bool
		wantValue  string
		wantDetail string
	}{
		{
			name:   "nil EWMA fails soft",
			market: "REC_YDS",
			ewma:   nil,
			wantOK: false,
		},
		{
			name:   "fewer than 3 games fails soft",
			market: "REC_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 2,
				RecYds:      90,
				ExpRecYds:   60,
			},
			wantOK: false,
		},
		{
			name:   "zero expected yards fails soft",
			market: "REC_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RecYds:      55,
				ExpRecYds:   0,
			},
			wantOK: false,
		},
		{
			name:   "zero combined expected rush+rec yards fails soft",
			market: "RUSH_REC_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RushYds:     60,
				RecYds:      25,
				ExpRushYds:  0,
				ExpRecYds:   0,
			},
			wantOK: false,
		},
		{
			name:   "zero expected TDs fails soft",
			market: "ANYTIME_TD",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RushTDs:     1.0,
				ExpRushTDs:  0,
				ExpRecTDs:   0,
			},
			wantOK: false,
		},
		{
			name:   "PASS_YDS hot with positive CPOE",
			market: "PASS_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				PassYds:     268,
				ExpPassYds:  220,
				CPOE:        3.4,
			},
			wantOK:     true,
			wantValue:  "268 vs 220 exp yds/g · +3.4% CPOE",
			wantDetail: hotYardCopy,
		},
		{
			name:   "PASS_YDS cold with negative CPOE",
			market: "PASS_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				PassYds:     190,
				ExpPassYds:  240,
				CPOE:        -2.1,
			},
			wantOK:     true,
			wantValue:  "190 vs 240 exp yds/g · -2.1% CPOE",
			wantDetail: coldYardCopy,
		},
		{
			name:   "PASS_YDS in-line without CPOE when zero",
			market: "PASS_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				PassYds:     245,
				ExpPassYds:  240,
				CPOE:        0,
			},
			wantOK:     true,
			wantValue:  "245 vs 240 exp yds/g",
			wantDetail: evenYardCopy,
		},
		{
			name:   "RUSH_YDS hot at exact threshold",
			market: "RUSH_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 3,
				RushYds:     92,
				ExpRushYds:  80,
			},
			wantOK:     true,
			wantValue:  "92 vs 80 exp rush yds/g",
			wantDetail: hotYardCopy,
		},
		{
			name:   "REC_YDS hot",
			market: "REC_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RecYds:      84,
				ExpRecYds:   69,
			},
			wantOK:     true,
			wantValue:  "84 vs 69 exp rec yds/g",
			wantDetail: hotYardCopy,
		},
		{
			name:   "RUSH_REC_YDS cold at exact threshold",
			market: "RUSH_REC_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RushYds:     51,
				RecYds:      34,
				ExpRushYds:  60,
				ExpRecYds:   40,
			},
			wantOK:     true,
			wantValue:  "85 vs 100 exp yds/g",
			wantDetail: coldYardCopy,
		},
		{
			name:   "RECEPTIONS in-line",
			market: "RECEPTIONS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed:   4,
				Receptions:    6.2,
				ExpReceptions: 5.8,
			},
			wantOK:     true,
			wantValue:  "6.2 vs 5.8 exp rec/g",
			wantDetail: evenYardCopy,
		},
		{
			name:   "PASS_TDS hot with CPOE",
			market: "PASS_TDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				PassTDs:     2.2,
				ExpPassTDs:  1.5,
				CPOE:        4.0,
			},
			wantOK:     true,
			wantValue:  "2.2 vs 1.5 exp TD/g · +4.0% CPOE",
			wantDetail: hotTDCopy,
		},
		{
			name:   "PASS_TDS cold without CPOE when zero",
			market: "PASS_TDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				PassTDs:     1.0,
				ExpPassTDs:  1.5,
				CPOE:        0,
			},
			wantOK:     true,
			wantValue:  "1.0 vs 1.5 exp TD/g",
			wantDetail: coldTDCopy,
		},
		{
			name:   "RUSH_TDS in-line",
			market: "RUSH_TDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RushTDs:     0.8,
				ExpRushTDs:  0.6,
			},
			wantOK:     true,
			wantValue:  "0.8 vs 0.6 exp TD/g",
			wantDetail: evenTDCopy,
		},
		{
			name:   "REC_TDS hot at exact threshold",
			market: "REC_TDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RecTDs:      0.85,
				ExpRecTDs:   0.50,
			},
			wantOK:     true,
			wantValue:  "0.8 vs 0.5 exp TD/g",
			wantDetail: hotTDCopy,
		},
		{
			name:   "ANYTIME_TD hot combines rush and rec TDs",
			market: "ANYTIME_TD",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				RushTDs:     0.8,
				RecTDs:      0.4,
				ExpRushTDs:  0.4,
				ExpRecTDs:   0.2,
			},
			wantOK:     true,
			wantValue:  "1.2 vs 0.6 exp TD/g",
			wantDetail: hotTDCopy,
		},
		{
			name:   "ANYTIME_TD cold",
			market: "ANYTIME_TD",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				RushTDs:     0.1,
				RecTDs:      0.1,
				ExpRushTDs:  0.4,
				ExpRecTDs:   0.2,
			},
			wantOK:     true,
			wantValue:  "0.2 vs 0.6 exp TD/g",
			wantDetail: coldTDCopy,
		},
		{
			name:   "unsupported KICKER_PTS omitted",
			market: "KICKER_PTS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				RecYds:      80,
				ExpRecYds:   60,
			},
			wantOK: false,
		},
		{
			name:   "unsupported SACKS omitted",
			market: "SACKS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				PassYds:     250,
				ExpPassYds:  220,
			},
			wantOK: false,
		},
		{
			name:   "unsupported SPREAD omitted",
			market: "SPREAD",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				PassYds:     250,
				ExpPassYds:  220,
			},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := lineContextSignalVsNoise(board.Row{Market: tc.market}, analyzer.PlayerStats{EWMA: tc.ewma})
			assert.Equal(t, tc.wantOK, ok)
			if !tc.wantOK {
				assert.Equal(t, LineContextView{}, got)
				return
			}
			assert.Equal(t, "Signal vs. noise", got.Label)
			assert.Equal(t, tc.wantValue, got.Value)
			assert.Equal(t, tc.wantDetail, got.Detail)
			assert.Empty(t, got.Tone)
		})
	}
}
