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

	qb := buildUsageTiles("QB", sig, "Opp Pass Def", "#4 vs BAL", "", "", nil)
	assert.Equal(t, []UsageTile{
		{Key: UsageTileKeyPassAtt, Label: "Pass Att/g (L3)", Value: "34.2"},
		{Key: UsageTileKeyEPA, Label: "EPA/g (L3)", Value: "6.4"},
		{Key: UsageTileKeyCarries, Label: "Rush Att/g (L3)", Value: "16.5"},
		{Label: "Opp Pass Def", Value: "#4 vs BAL"},
	}, qb)

	rb := buildUsageTiles("FB", sig, "Opp Rush Def", "#4 vs BAL", "", "", nil)
	assert.Equal(t, []UsageTile{
		{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: "80%"},
		{Key: UsageTileKeyCarries, Label: "Carries/g (L3)", Value: "16.5"},
		{Key: UsageTileKeyTargets, Label: "Targets/g (L3)", Value: "3.5"},
		{Key: UsageTileKeyRZOpps, Label: "RZ Opps/g", Value: "4.0"},
	}, rb)

	k := buildUsageTiles("K", analyzer.PlayerResearchSignals{
		HasUsage:   true,
		OppDefRank: 12,
	}, "Opp Pass Def", "#12 vs BAL", "", "", nil)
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

func TestBuildUsageTilesMarketScopedByPositionGroup(t *testing.T) {
	t.Parallel()

	ptr := func(v float64) *float64 { return &v }
	sig := analyzer.PlayerResearchSignals{
		HasUsage:       true,
		SnapPct:        0.80,
		TargetShare:    0.25,
		AirYardsShare:  0.35,
		WOPR:           0.55,
		CarriesPerGame: 16.5,
		TargetsPerGame: 7.0,
		PassAttPerGame: 34.2,
		RZOppsPerGame:  3.0,
		EPAPerGame:     5.1,
		OppDefRank:     4,
	}
	weeks := []db.NFLversePlayerWeek{
		{
			WeekNum: 8, NGSTimeToThrow: ptr(2.4), NGSAggressiveness: ptr(20),
			NGSIntendedAirYards: ptr(8.1), NGSAvgSeparation: ptr(3.0),
			NGSYACAboveExp: ptr(0.4), NGSStackedBoxPct: ptr(24),
			NGSRYOEPerAtt: ptr(0.2), RecAirYards: 60, RecYAC: 25,
			Rec20: 1, Rush20: 1, DefensePct: 0.80, ExpPassInts: 0.8, PassInts: 1,
		},
		{
			WeekNum: 9, NGSTimeToThrow: ptr(2.6), NGSAggressiveness: ptr(30),
			NGSIntendedAirYards: ptr(10.3), NGSAvgSeparation: ptr(3.4),
			NGSYACAboveExp: ptr(0.8), NGSStackedBoxPct: ptr(32),
			NGSRYOEPerAtt: ptr(-0.1), RecAirYards: 80, RecYAC: 35,
			Rec20: 2, Rush20: 2, DefensePct: 0.90, ExpPassInts: 0.9, PassInts: 0,
		},
		{
			WeekNum: 10, NGSTimeToThrow: ptr(2.5), NGSAggressiveness: ptr(25),
			NGSIntendedAirYards: ptr(9.2), NGSAvgSeparation: ptr(3.2),
			NGSYACAboveExp: ptr(0.6), NGSStackedBoxPct: ptr(28),
			NGSRYOEPerAtt: ptr(0.1), RecAirYards: 70, RecYAC: 30,
			Rec20: 1, Rush20: 1, DefensePct: 1.0, ExpPassInts: 0.7, PassInts: 1,
		},
	}

	qb := buildUsageTiles("QB", sig, "Opp Pass Def", "#4 vs BAL", "PASS_YDS", "l5", weeks)
	require.Len(t, qb, 4)
	assert.Equal(t, []UsageTileKey{
		UsageTileKeyTimeToThrow, UsageTileKeyTightWindow, UsageTileKeyADOT, UsageTileKeyPassAtt,
	}, []UsageTileKey{qb[0].Key, qb[1].Key, qb[2].Key, qb[3].Key})
	assert.Equal(t, "2.50s", qb[0].Value)
	assert.Equal(t, "25%", qb[1].Value)
	assert.Equal(t, "9.2 yd", qb[2].Value)
	assert.Equal(t, "time-to-throw", qb[0].TermSlug)
	assert.Equal(t, "tight-window-pct", qb[1].TermSlug)
	assert.Equal(t, "adot", qb[2].TermSlug)

	qbInt := buildUsageTiles("QB", sig, "Opp Pass Def", "#4 vs BAL", "PASS_INT", "l5", weeks)
	require.Len(t, qbInt, 4)
	assert.Equal(t, UsageTileKeyExpPassInts, qbInt[3].Key)
	assert.Equal(t, "0.80", qbInt[3].Value)
	assert.Equal(t, "expected-interceptions", qbInt[3].TermSlug)

	wr := buildUsageTiles("WR", sig, "Opp Pass Def", "#10 vs BAL", "REC_YDS", "l5", weeks)
	require.Len(t, wr, 4)
	assert.Equal(t, []UsageTileKey{
		UsageTileKeySeparation, UsageTileKeyAirYards, UsageTileKeyYAC, UsageTileKeyYACPlus,
	}, []UsageTileKey{wr[0].Key, wr[1].Key, wr[2].Key, wr[3].Key})
	assert.Equal(t, "3.2 yd", wr[0].Value)
	assert.Equal(t, "70.0", wr[1].Value)
	assert.Equal(t, "30.0", wr[2].Value)
	assert.Equal(t, "+0.6", wr[3].Value)
	assert.Equal(t, "separation", wr[0].TermSlug)
	assert.Equal(t, "air-yards", wr[1].TermSlug)
	assert.Equal(t, "yac", wr[2].TermSlug)
	assert.Equal(t, "yac-over-expected", wr[3].TermSlug)

	wrLong := buildUsageTiles("WR", sig, "Opp Pass Def", "#10 vs BAL", "LONGEST_REC", "l5", weeks)
	require.Len(t, wrLong, 4)
	assert.Equal(t, UsageTileKeyExplosivePlays, wrLong[2].Key)
	assert.Equal(t, "1.3", wrLong[2].Value)
	assert.Equal(t, "explosive-plays", wrLong[2].TermSlug)

	rb := buildUsageTiles("RB", sig, "Opp Rush Def", "#8 vs BAL", "RUSH_YDS", "l5", weeks)
	require.Len(t, rb, 4)
	assert.Equal(t, UsageTileKeyStackedBox, rb[0].Key)
	assert.Equal(t, UsageTileKeyRYOE, rb[1].Key)
	assert.Equal(t, "28%", rb[0].Value)
	assert.Equal(t, "+0.07", rb[1].Value)
	assert.Equal(t, "stacked-box", rb[0].TermSlug)
	assert.Equal(t, "ryoe", rb[1].TermSlug)

	rbLong := buildUsageTiles("RB", sig, "Opp Rush Def", "#8 vs BAL", "LONGEST_RUSH", "l5", weeks)
	require.Len(t, rbLong, 4)
	assert.Equal(t, UsageTileKeyExplosiveRuns, rbLong[2].Key)
	assert.Equal(t, "1.3", rbLong[2].Value)

	defSig := sig
	defSig.SnapPct = 0
	def := buildUsageTiles("LB", defSig, "Opp Pass Def", "#12 vs BAL", "SACKS", "l5", weeks)
	require.Len(t, def, 2)
	assert.Equal(t, UsageTileKeyDefSnapPct, def[0].Key)
	assert.Equal(t, "90%", def[0].Value)
	assert.Equal(t, "def-snap-share", def[0].TermSlug)

	defWithSpark := attachUsageSparklines(def, weeks)
	assert.Equal(t, []float64{0.80, 0.90, 1.0}, defWithSpark[0].Sparkline)
}

func TestBuildUsageTilesOmitsMissingNGSAndFallsBackToBase(t *testing.T) {
	t.Parallel()

	ptr := func(v float64) *float64 { return &v }
	sig := analyzer.PlayerResearchSignals{
		HasUsage:       true,
		SnapPct:        0.80,
		TargetShare:    0.25,
		AirYardsShare:  0.35,
		WOPR:           0.55,
		TargetsPerGame: 7.0,
	}
	// Only one week has non-NULL NGS; every NGS tile is omitted and the WR
	// shape tiles fill the card instead.
	weeks := []db.NFLversePlayerWeek{
		{WeekNum: 9, NGSAvgSeparation: ptr(3.1)},
		{WeekNum: 10},
	}

	tiles := buildUsageTiles("WR", sig, "Opp Pass Def", "#10 vs BAL", "REC_YDS", "l5", weeks)
	require.Len(t, tiles, 4)
	for _, tile := range tiles {
		assert.NotEqual(t, UsageTileKeySeparation, tile.Key)
		assert.NotEqual(t, UsageTileKeyAirYards, tile.Key)
	}
	assert.Equal(t, UsageTileKeySnapPct, tiles[0].Key)
	assert.Equal(t, "80%", tiles[0].Value)

	// Two present weeks clear the minimum, but missing pointer weeks stay skipped.
	twoWeeks := []db.NFLversePlayerWeek{
		{WeekNum: 9, NGSAvgSeparation: ptr(3.0)},
		{WeekNum: 10, NGSAvgSeparation: ptr(4.0)},
	}
	sep := buildUsageTiles("WR", sig, "Opp Pass Def", "#10 vs BAL", "REC_YDS", "l5", twoWeeks)
	require.NotEmpty(t, sep)
	assert.Equal(t, UsageTileKeySeparation, sep[0].Key)
	assert.Equal(t, "3.5 yd", sep[0].Value)
}

func TestBuildUsageTilesAveragesZeroWeeks(t *testing.T) {
	t.Parallel()

	weeks := []db.NFLversePlayerWeek{
		{WeekNum: 8, RecAirYards: 60, RecYAC: 25},
		{WeekNum: 9, RecAirYards: 0, RecYAC: 0},
		{WeekNum: 10, RecAirYards: 80, RecYAC: 35},
	}
	tiles := buildUsageTiles("WR", analyzer.PlayerResearchSignals{}, "", "", "REC_YDS", "l5", weeks)
	require.Len(t, tiles, 2)
	assert.Equal(t, UsageTileKeyAirYards, tiles[0].Key)
	assert.Equal(t, "46.7", tiles[0].Value, "a zero week stays in the average")
	assert.Equal(t, UsageTileKeyYAC, tiles[1].Key)
	assert.Equal(t, "20.0", tiles[1].Value)
}

func TestBuildUsageTilesRespectsL10AndSeasonWindows(t *testing.T) {
	t.Parallel()

	ptr := func(v float64) *float64 { return &v }
	weeks := make([]db.NFLversePlayerWeek, 0, 12)
	for wk := 1; wk <= 12; wk++ {
		weeks = append(weeks, db.NFLversePlayerWeek{
			WeekNum:          wk,
			NGSAvgSeparation: ptr(float64(wk)),
			RecAirYards:      wk * 10,
		})
	}
	sepFor := func(window string) UsageTile {
		tiles := buildUsageTiles("WR", analyzer.PlayerResearchSignals{}, "", "", "REC_YDS", window, weeks)
		for _, tile := range tiles {
			if tile.Key == UsageTileKeySeparation {
				return tile
			}
		}
		t.Fatalf("no separation tile for %s", window)
		return UsageTile{}
	}
	assert.Equal(t, "10.0 yd", sepFor("l5").Value)
	assert.Equal(t, "7.5 yd", sepFor("l10").Value)
	assert.Equal(t, "6.5 yd", sepFor("season").Value)

	l10 := buildUsageTiles("WR", analyzer.PlayerResearchSignals{}, "", "", "REC_YDS", "l10", weeks)
	var airYards UsageTile
	for _, tile := range l10 {
		if tile.Key == UsageTileKeyAirYards {
			airYards = tile
		}
	}
	assert.Equal(t, "75.0", airYards.Value, "l10 averages weeks 3 through 12")
}
