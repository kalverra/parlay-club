package research

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
)

func TestLoadPlayerDetails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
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

	svc := New(store, func() time.Time { return now }, zerolog.Nop())
	report, err := svc.LoadPlayer(ctx, PlayerRequest{
		AthleteID: "4362628",
		Market:    "REC_YDS",
	})
	require.NoError(t, err)

	// Matchup context & injury status.
	assert.Equal(t, "Questionable", report.InjuryStatus)
	require.NotNil(t, report.Matchup)
	assert.Equal(t, "BAL", report.Matchup.Opponent)
	assert.Equal(t, "vs BAL", report.Matchup.OpponentLabel)
	require.NotNil(t, report.Matchup.Spread)
	assert.InDelta(t, -3.5, *report.Matchup.Spread, 0.001)
	require.NotNil(t, report.Matchup.GameTotal)
	assert.InDelta(t, 48.5, *report.Matchup.GameTotal, 0.001)
	assert.Equal(t, "42°F · 14 mph", report.Matchup.Weather)

	// Hit rates, L5 min/max, proportional BarChart.
	assert.Equal(t, 2, report.L5Hits)
	assert.Equal(t, 5, report.L5Total)
	assert.Equal(t, 3, report.SeasonHits)
	assert.Equal(t, 6, report.SeasonTotal)
	assert.Equal(t, 0, report.OwnLineHits)
	assert.Equal(t, 0, report.OwnLineTotal)
	require.NotNil(t, report.L5Min)
	assert.InDelta(t, 0, *report.L5Min, 0.001)
	require.NotNil(t, report.L5Max)
	assert.InDelta(t, 120, *report.L5Max, 0.001)
	assert.True(t, report.PlayerChart.HasLine)
	require.NotNil(t, report.PlayerChart.Line)
	assert.InDelta(t, 80.5, *report.PlayerChart.Line, 0.001)
	assert.Equal(t, 67, report.PlayerChart.LinePct)
	require.Len(t, report.PlayerChart.Bars, 5)
	assert.Equal(t, "@NYG", report.PlayerChart.Bars[0].OpponentLabel)
	assert.Equal(t, BarOutcomePush, report.PlayerChart.Bars[0].Outcome)
	assert.Nil(t, report.PlayerChart.Bars[0].BeatOwnLine)
	assert.Equal(t, 0, report.PlayerChart.Bars[0].LinePct)
	assert.Equal(t, 100, report.PlayerChart.Bars[1].HeightPct)
	assert.Equal(t, BarOutcomeOver, report.PlayerChart.Bars[1].Outcome)
	assert.Equal(t, 0, report.PlayerChart.Bars[2].HeightPct)
	assert.Equal(t, BarOutcomeUnder, report.PlayerChart.Bars[2].Outcome)
	assert.Equal(t, 42, report.PlayerChart.Bars[3].HeightPct)
	assert.Equal(t, BarOutcomeUnder, report.PlayerChart.Bars[3].Outcome)
	assert.Equal(t, "@PIT", report.PlayerChart.Bars[4].OpponentLabel)
	require.NotNil(t, report.PlayerChart.Bars[4].OverallDef)
	assert.Equal(t, "Def #2", report.PlayerChart.Bars[4].OverallDef.Label)
	assert.Equal(t, RankTierTough, report.PlayerChart.Bars[4].OverallDef.Tier)

	// Opposing defense L5 chart.
	assert.Equal(t, "BAL Defense · Last 5 vs WR1 · Rec Yds", report.OppDefenseTitle)
	assert.Equal(t, 1, report.OppOverallRank)
	require.NotNil(t, report.OppOverallDef)
	assert.Equal(t, "Def #1", report.OppOverallDef.Label)
	assert.Equal(t, RankTierTough, report.OppOverallDef.Tier)
	require.NotNil(t, report.OppDefenseChart)
	assert.True(t, report.OppDefenseChart.HasLine)
	require.Len(t, report.OppDefenseChart.Bars, 2)
	assert.Equal(t, "J. Jeudy", report.OppDefenseChart.Bars[0].Label)
	assert.Equal(t, "CLE · W9", report.OppDefenseChart.Bars[0].SubLabel)
	assert.Equal(t, BarOutcomeOver, report.OppDefenseChart.Bars[0].Outcome)
	assert.Equal(t, "G. Pickens", report.OppDefenseChart.Bars[1].Label)
	assert.Equal(t, BarOutcomeUnder, report.OppDefenseChart.Bars[1].Outcome)

	// WR usage tiles carry the single cached nflverse week as a one-point
	// sparkline series; the opponent tile has no sparkline.
	assert.Equal(t, []UsageTile{
		{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: "90%", Sparkline: []float64{0.90}},
		{Key: UsageTileKeyTargetShare, Label: "Target share", Value: "30.0%", Sparkline: []float64{0.30}},
		{Key: UsageTileKeyAirYardsShare, Label: "Air Yards %", Value: "42.0%", Sparkline: []float64{0.42}},
		{Key: UsageTileKeyWOPR, Label: "WOPR", Value: "0.78", Sparkline: []float64{0.78}},
	}, report.UsageTiles)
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

	options := buildMarketOptions(markets, "RUSH_REC_YDS")
	var combined *MarketOption
	for i := range options {
		if options[i].Market == "RUSH_REC_YDS" {
			combined = &options[i]
		}
	}
	require.NotNil(t, combined, "an RB research page offers the combined market")
	assert.Equal(t, "Rush + Rec Yds", combined.Label)
	assert.True(t, combined.Active)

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
	assert.Equal(t, []UsageTile{
		{Key: UsageTileKeyPassAtt, Label: "Pass Att/g (L3)", Value: "34.2"},
		{Key: UsageTileKeyEPA, Label: "EPA/g (L3)", Value: "6.4"},
		{Key: UsageTileKeyCarries, Label: "Rush Att/g (L3)", Value: "16.5"},
		{Label: "Opp Pass Def", Value: "#4 vs BAL"},
	}, qb)

	rb := buildUsageTiles("FB", sig, "Opp Rush Def", "#4 vs BAL")
	assert.Equal(t, []UsageTile{
		{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: "80%"},
		{Key: UsageTileKeyCarries, Label: "Carries/g (L3)", Value: "16.5"},
		{Key: UsageTileKeyTargets, Label: "Targets/g (L3)", Value: "3.5"},
		{Key: UsageTileKeyRZOpps, Label: "RZ Opps/g", Value: "4.0"},
	}, rb)

	k := buildUsageTiles("K", analyzer.PlayerResearchSignals{
		HasUsage:   true,
		OppDefRank: 12,
	}, "Opp Pass Def", "#12 vs BAL")
	assert.Equal(t, []UsageTile{
		{Label: "Opp Pass Def", Value: "#12 vs BAL"},
	}, k)
}

func TestAttachUsageSparklinesUsesLastFiveChronologicalWeeks(t *testing.T) {
	t.Parallel()

	// Passed most recent first, as the store returns weeks.
	weeks := []db.NFLversePlayerWeek{
		{
			Season:        2026,
			SeasonType:    2,
			WeekNum:       10,
			OffensePct:    0.90,
			Targets:       10,
			TargetShare:   0.30,
			AirYardsShare: 0.40,
			WOPR:          0.60,
			Carries:       4,
			PassAtt:       38,
			TotalEPA:      5.0,
			RZOpps:        2,
		},
		{
			Season:        2026,
			SeasonType:    2,
			WeekNum:       9,
			OffensePct:    0.80,
			Targets:       8,
			TargetShare:   0.25,
			AirYardsShare: 0.35,
			WOPR:          0.50,
			Carries:       3,
			PassAtt:       35,
			TotalEPA:      4.0,
			RZOpps:        1,
		},
		{
			Season:        2026,
			SeasonType:    2,
			WeekNum:       8,
			OffensePct:    0.70,
			Targets:       7,
			TargetShare:   0.22,
			AirYardsShare: 0.30,
			WOPR:          0.45,
			Carries:       2,
			PassAtt:       32,
			TotalEPA:      3.0,
			RZOpps:        0,
		},
		{
			Season:        2026,
			SeasonType:    2,
			WeekNum:       7,
			OffensePct:    0.60,
			Targets:       6,
			TargetShare:   0.20,
			AirYardsShare: 0.25,
			WOPR:          0.40,
			Carries:       1,
			PassAtt:       30,
			TotalEPA:      2.0,
			RZOpps:        3,
		},
		{
			Season:        2026,
			SeasonType:    2,
			WeekNum:       6,
			OffensePct:    0.50,
			Targets:       5,
			TargetShare:   0.18,
			AirYardsShare: 0.20,
			WOPR:          0.35,
			Carries:       0,
			PassAtt:       28,
			TotalEPA:      1.0,
			RZOpps:        0,
		},
		{
			Season:        2026,
			SeasonType:    2,
			WeekNum:       5,
			OffensePct:    0.10,
			Targets:       1,
			TargetShare:   0.05,
			AirYardsShare: 0.05,
			WOPR:          0.10,
			Carries:       9,
			PassAtt:       20,
			TotalEPA:      0.0,
			RZOpps:        4,
		},
	}
	tiles := []UsageTile{
		{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: "70%"},
		{Key: UsageTileKeyTargetShare, Label: "Target share", Value: "25.0%"},
		{Key: UsageTileKeyAirYardsShare, Label: "Air Yards %", Value: "30.0%"},
		{Key: UsageTileKeyWOPR, Label: "WOPR", Value: "0.50"},
		{Key: UsageTileKeyPassAtt, Label: "Pass Att/g (L3)", Value: "32.0"},
		{Key: UsageTileKeyEPA, Label: "EPA/g (L3)", Value: "3.0"},
		{Key: UsageTileKeyCarries, Label: "Carries/g (L3)", Value: "2.0"},
		{Label: "Opp Def", Value: "#4 vs BAL"},
	}
	tiles = attachUsageSparklines(tiles, weeks)

	assert.Equal(t, []float64{0.50, 0.60, 0.70, 0.80, 0.90}, tiles[0].Sparkline)
	assert.Equal(t, []float64{0.18, 0.20, 0.22, 0.25, 0.30}, tiles[1].Sparkline)
	assert.Equal(t, []float64{0.20, 0.25, 0.30, 0.35, 0.40}, tiles[2].Sparkline)
	assert.Equal(t, []float64{0.35, 0.40, 0.45, 0.50, 0.60}, tiles[3].Sparkline)
	assert.Equal(t, []float64{28, 30, 32, 35, 38}, tiles[4].Sparkline)
	assert.Equal(t, []float64{1, 2, 3, 4, 5}, tiles[5].Sparkline)
	assert.Equal(t, []float64{0, 1, 2, 3, 4}, tiles[6].Sparkline)
	assert.Nil(t, tiles[7].Sparkline, "opponent tiles have no nflverse series")
}

func TestAttachUsageSparklinesShortAndMissingWeeks(t *testing.T) {
	t.Parallel()

	short := []UsageTile{{Key: UsageTileKeyTargets, Label: "Targets/g (L3)", Value: "7.0"}}
	short = attachUsageSparklines(short, []db.NFLversePlayerWeek{
		{Season: 2026, SeasonType: 2, WeekNum: 2, Targets: 8},
		{Season: 2026, SeasonType: 2, WeekNum: 1, Targets: 6},
	})
	assert.Equal(t, []float64{6, 8}, short[0].Sparkline)

	missing := []UsageTile{
		{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: "80%"},
		{Label: "Opp Pass Def", Value: "#4 vs BAL"},
	}
	missing = attachUsageSparklines(missing, nil)
	assert.Nil(t, missing[0].Sparkline)
	assert.Nil(t, missing[1].Sparkline)

	unknown := []UsageTile{{Label: "Flat tile", Value: "1"}}
	unknown = attachUsageSparklines(unknown, []db.NFLversePlayerWeek{{Season: 2026, SeasonType: 2, WeekNum: 1}})
	assert.Nil(t, unknown[0].Sparkline)

	renamed := []UsageTile{{Key: UsageTileKeyTargetShare, Label: "Receiving share", Value: "25.0%"}}
	renamed = attachUsageSparklines(renamed, []db.NFLversePlayerWeek{
		{Season: 2026, SeasonType: 2, WeekNum: 2, TargetShare: 0.30},
		{Season: 2026, SeasonType: 2, WeekNum: 1, TargetShare: 0.20},
	})
	assert.Equal(t, []float64{0.20, 0.30}, renamed[0].Sparkline,
		"renaming a tile label does not drop its sparkline series")
}

func TestExpandedMarketsResearchNFLverseAndOptions(t *testing.T) {
	t.Parallel()

	rows := []db.NFLversePlayerWeek{
		{
			WeekNum:    9,
			Opponent:   "MIA",
			Position:   "QB",
			PassYds:    250,
			PassAtt:    34,
			RushYds:    42,
			RushTDs:    1,
			Targets:    0,
			RecTDs:     0,
			KickerPts:  0,
			Receptions: 0,
		},
	}

	markets, _ := buildNFLverseResearchGameLog(rows, "QB")
	assert.Equal(t, []float64{34}, markets["PASS_ATT"])
	assert.Equal(t, []float64{292}, markets["PASS_RUSH_YDS"])
	assert.Equal(t, []float64{1}, markets["RUSH_TDS"])

	wrRows := []db.NFLversePlayerWeek{
		{WeekNum: 9, Opponent: "MIA", Position: "WR", Targets: 9, RecTDs: 2, RecYds: 112},
	}
	wrMarkets, _ := buildNFLverseResearchGameLog(wrRows, "WR")
	assert.Equal(t, []float64{9}, wrMarkets["TARGETS"])
	assert.Equal(t, []float64{2}, wrMarkets["REC_TDS"])

	defMarkets := positionPrimaryMarkets("LB")
	assert.Equal(t, []string{"SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS"}, defMarkets)

	sample := map[string][]float64{
		"SACKS":           {0.5, 1.0},
		"SOLO_TACKLES":    {5, 6},
		"TACKLES_ASSISTS": {8, 9},
	}
	assert.Equal(t, "SACKS", defaultResearchMarket("DE", sample))

	opts := buildMarketOptions(sample, "SACKS")
	require.Len(t, opts, 3)
	assert.Equal(t, "SACKS", opts[0].Market)
	assert.True(t, opts[0].Active)
	assert.Equal(t, "SOLO_TACKLES", opts[1].Market)
	assert.Equal(t, "TACKLES_ASSISTS", opts[2].Market)
}
