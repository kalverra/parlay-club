package eval_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func newTestStore(t *testing.T) *db.Store {
	t.Helper()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func mustArchiveResponse(
	t *testing.T,
	store *db.Store,
	source, key string,
	fetchedAt time.Time,
	body []byte,
) {
	t.Helper()
	require.NoError(t, store.SaveAPIResponse(t.Context(), archive.Record{
		Source:    source,
		Key:       key,
		Method:    "GET",
		URL:       "https://example.test/" + key,
		Status:    200,
		FetchedAt: fetchedAt,
		Body:      body,
	}))
}

func evalTestLeg(
	id int64,
	gid string,
	week int,
	leg analyzer.Leg,
	prob float64,
	band int,
	tag analyzer.PriceTag,
	score int,
	hold float64,
	res parlay.Result,
) eval.EvaluatedLeg {
	leg.ID = id
	leg.GameID = gid
	return eval.EvaluatedLeg{
		GameID:      gid,
		Season:      2025,
		WeekNum:     week,
		Leg:         leg,
		Result:      res,
		DecimalOdds: parlay.AmericanToDecimal(leg.Odds),
		HoldPct:     hold,
		Family:      eval.MarketFamilyFor(leg.Market),
		Report: analyzer.LegReport{
			Hit:   analyzer.HitChance{Prob: prob, Band: band},
			Value: analyzer.ValueGrade{Tag: tag, Score: score},
		},
	}
}

func evalTestGame(gid, home, away string, week int, legs []eval.EvaluatedLeg) eval.EvaluatedGame {
	return eval.EvaluatedGame{
		Game:    analyzer.Game{ID: gid, Home: home, Away: away},
		Season:  2025,
		WeekNum: week,
		Legs:    legs,
	}
}

func TestLoadMarketSlateLeakFreeAndCoverage(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)

	// g1: Final BUF 27 - MIA 20 (total 47). Has pre-kickoff odds, post-kickoff poison odds, roster, and boxscore.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g1",
		WeekID:      week1.ID,
		OddsEventID: new("evt-buf-mia"),
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		HomeESPNID:  "2",
		AwayESPNID:  "15",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(27),
		AwayScore:   new(20),
	})
	require.NoError(t, err)

	// g2: Final KC 24 - BAL 21, but ONLY post-kickoff odds exist (must be ignored by leak-free guard).
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g2",
		WeekID:      week1.ID,
		OddsEventID: new("evt-kc-bal"),
		HomeTeam:    "KC",
		AwayTeam:    "BAL",
		HomeName:    "Kansas City Chiefs",
		AwayName:    "Baltimore Ravens",
		HomeESPNID:  "12",
		AwayESPNID:  "33",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(24),
		AwayScore:   new(21),
	})
	require.NoError(t, err)

	// g3: Scheduled game (must be excluded from FinalGames).
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g3",
		WeekID:   week1.ID,
		HomeTeam: "PHI",
		AwayTeam: "DAL",
		HomeName: "Philadelphia Eagles",
		AwayName: "Dallas Cowboys",
		Kickoff:  kickoff.Add(3 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	// Pre-kickoff roster for BUF.
	bufRoster := `{"athletes":[{"items":[
		{"id":"espn-allen","fullName":"Josh Allen","position":{"abbreviation":"QB"},"injuries":[]},
		{"id":"espn-shakir","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},
		{"id":"espn-dnp","fullName":"Inactive Player","position":{"abbreviation":"WR"},"injuries":[]}
	]}]}`
	mustArchiveResponse(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), []byte(bufRoster))

	// Pre-kickoff odds:lines with 3 books on g1 spread (-3.5) and total (47.0 -> Push!).
	preLines := `[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -105, "point": -3.5},
							{"name": "Miami Dolphins", "price": -115, "point": 3.5}
						]},
						{"key": "totals", "outcomes": [
							{"name": "Over", "price": -110, "point": 47.0},
							{"name": "Under", "price": -110, "point": 47.0}
						]}
					]
				},
				{
					"key": "draftkings",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -110, "point": -3.5},
							{"name": "Miami Dolphins", "price": -110, "point": 3.5}
						]}
					]
				},
				{
					"key": "fanduel",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -115, "point": -3.5},
							{"name": "Miami Dolphins", "price": -105, "point": 3.5}
						]}
					]
				}
			]
		}
	]`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(-30*time.Minute), []byte(preLines))

	// Post-kickoff poison odds:lines (for both g1 at -10.5 and g2 ML). Must be ignored!
	postLines := `[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [{"key": "pinnacle", "markets": [{"key": "spreads", "outcomes": [
				{"name": "Buffalo Bills", "price": -110, "point": -10.5},
				{"name": "Miami Dolphins", "price": -110, "point": 10.5}
			]}]}]
		},
		{
			"id": "evt-kc-bal",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Kansas City Chiefs",
			"away_team": "Baltimore Ravens",
			"bookmakers": [{"key": "pinnacle", "markets": [{"key": "h2h", "outcomes": [
				{"name": "Kansas City Chiefs", "price": -150},
				{"name": "Baltimore Ravens", "price": 130}
			]}]}]
		}
	]`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff, []byte(postLines))
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(15*time.Minute), []byte(postLines))

	// Pre-kickoff props for g1: Shakir Over/Under 54.5 Rec Yds, Inactive Player Over 24.5 Rec Yds (Void).
	preProps := `{
		"id": "evt-buf-mia",
		"bookmakers": [{
			"key": "pinnacle",
			"markets": [{
				"key": "player_reception_yds",
				"outcomes": [
					{"name": "Over", "description": "Khalil Shakir", "price": -115, "point": 54.5},
					{"name": "Under", "description": "Khalil Shakir", "price": -105, "point": 54.5},
					{"name": "Over", "description": "Inactive Player", "price": -110, "point": 24.5}
				]
			}]
		}]
	}`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(-20*time.Minute), []byte(preProps))

	// Final ESPN boxscore for g1: Shakir has 72 receiving yards (Over wins, Under loses), Inactive Player absent (Void).
	boxJSON := `{
		"header": {"competitions": [{"status": {"type": {"completed": true}}}]},
		"boxscore": {"players": [{
			"team": {"abbreviation": "BUF"},
			"statistics": [{
				"name": "receiving",
				"keys": ["receptions", "receivingYards", "receivingTouchdowns"],
				"athletes": [{
					"athlete": {"id": "espn-shakir", "displayName": "Khalil Shakir"},
					"stats": ["6", "72", "1"]
				}]
			}]
		}]}
	}`
	mustArchiveResponse(t, store, "espn", db.ArchiveSummaryKey("g1"), kickoff.Add(4*time.Hour), []byte(boxJSON))

	slate, err := eval.LoadMarketSlate(ctx, store, eval.Filter{Season: 2025, FromWeek: 1, ToWeek: 1})
	require.NoError(t, err)

	assert.Equal(t, 3, slate.Coverage.TotalGames)
	assert.Equal(t, 2, slate.Coverage.FinalGames)
	assert.Equal(t, 1, slate.Coverage.GamesWithPreKickoffOdds)
	assert.Equal(t, 1, slate.Coverage.GamesWithBoxscore)
	// Canonical legs on g1: BUF -3.5 (Won), MIA +3.5 (Lost), Over 47 (Push), Under 47 (Push),
	// Shakir Over 54.5 (Won), Shakir Under 54.5 (Lost), Inactive Player Over 24.5 (Void) => 7 canonical, 4 settled.
	assert.Equal(t, 7, slate.Coverage.CanonicalLegs)
	assert.Equal(t, 4, slate.Coverage.SettledLegs)
	assert.Equal(t, 2, slate.Coverage.WonLegs)
	assert.Equal(t, 2, slate.Coverage.LostLegs)
	assert.Equal(t, 2, slate.Coverage.PushLegs)
	assert.Equal(t, 1, slate.Coverage.VoidLegs)
	assert.Equal(t, 2, slate.Coverage.SettledByMarket["SPREAD"])
	assert.Equal(t, 2, slate.Coverage.SettledByMarket["REC_YDS"])

	require.Len(t, slate.Games, 1)
	require.Len(t, slate.Games[0].Legs, 4)

	// Verify BUF -3.5 median price across -105, -110, -115 is -110 (and NOT post-kickoff -10.5).
	var foundSpread bool
	for _, leg := range slate.Games[0].Legs {
		if leg.Leg.Market == "SPREAD" && leg.Leg.Team == "BUF" {
			foundSpread = true
			require.NotNil(t, leg.Leg.Line)
			assert.InDelta(t, -3.5, *leg.Leg.Line, 1e-9)
			assert.InDelta(t, -110, leg.Leg.Odds, 1)
			assert.Equal(t, parlay.Won, leg.Result)
		}
	}
	assert.True(t, foundSpread)
}

func TestEvaluateSlateCalibrationAndPriceTags(t *testing.T) {
	t.Parallel()

	slate := eval.MarketSlate{
		Coverage: eval.DataCoverage{
			TotalGames:  1,
			FinalGames:  1,
			SettledLegs: 4,
			WonLegs:     2,
			LostLegs:    2,
		},
		Games: []eval.EvaluatedGame{
			{
				Game:    analyzer.Game{ID: "g1", Home: "BUF", Away: "MIA"},
				Season:  2025,
				WeekNum: 1,
				Legs: []eval.EvaluatedLeg{
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:     1,
							GameID: "g1",
							Market: "SPREAD",
							Team:   "BUF",
							Side:   "TEAM",
							Odds:   -105,
						},
						Result:      parlay.Won,
						DecimalOdds: parlay.AmericanToDecimal(-105),
						HoldPct:     0.04,
						Family:      eval.FamilyGameLines,
						Report: analyzer.LegReport{
							LegID: 1,
							Hit:   analyzer.HitChance{Prob: 0.50, Band: 2},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood},
						},
					},
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:     2,
							GameID: "g1",
							Market: "SPREAD",
							Team:   "MIA",
							Side:   "TEAM",
							Odds:   -115,
						},
						Result:      parlay.Lost,
						DecimalOdds: parlay.AmericanToDecimal(-115),
						HoldPct:     0.05,
						Family:      eval.FamilyGameLines,
						Report: analyzer.LegReport{
							LegID: 2,
							Hit:   analyzer.HitChance{Prob: 0.50, Band: 2},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagFair},
						},
					},
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:         3,
							GameID:     "g1",
							Market:     "REC_YDS",
							PlayerName: "A",
							Side:       "OVER",
							Odds:       120,
						},
						Result:      parlay.Won,
						DecimalOdds: parlay.AmericanToDecimal(120),
						HoldPct:     0.06,
						Family:      eval.FamilyYardageReceptions,
						Report: analyzer.LegReport{
							LegID: 3,
							Hit:   analyzer.HitChance{Prob: 0.40, Band: 3},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood},
						},
					},
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:         4,
							GameID:     "g1",
							Market:     "ANYTIME_TD",
							PlayerName: "B",
							Side:       "YES",
							Odds:       -350,
						},
						Result:      parlay.Lost,
						DecimalOdds: parlay.AmericanToDecimal(-350),
						HoldPct:     0.09,
						Family:      eval.FamilyAnytimeTD,
						Report: analyzer.LegReport{
							LegID: 4,
							Hit:   analyzer.HitChance{Prob: 0.70, Band: 1},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff},
						},
					},
				},
			},
		},
	}

	report := eval.EvaluateSlate(slate)

	// Overall calibration: probs = [0.50, 0.50, 0.40, 0.70] => avg 0.525 (52.5%).
	// Outcomes = [1, 0, 1, 0] => avg 0.50 (50.0%).
	// Error = 50.0 - 52.5 = -2.5%.
	// Brier = ((0.5-1)^2 + (0.5-0)^2 + (0.4-1)^2 + (0.7-0)^2) / 4 = (0.25 + 0.25 + 0.36 + 0.49) / 4 = 0.3375.
	assert.Equal(t, 4, report.OverallCalibration.N)
	assert.InDelta(t, 52.5, report.OverallCalibration.ExpectedHitPct, 1e-6)
	assert.InDelta(t, 50.0, report.OverallCalibration.ActualHitPct, 1e-6)
	assert.InDelta(t, -2.5, report.OverallCalibration.CalibrationErrorPct, 1e-6)
	assert.InDelta(t, 0.3375, report.OverallCalibration.BrierScore, 1e-6)

	require.Len(t, report.FamilyCalibrations, 3)
	assert.Equal(t, eval.FamilyGameLines, report.FamilyCalibrations[0].Family)
	assert.Equal(t, 2, report.FamilyCalibrations[0].Summary.N)

	// Price tags: Good Price has 2 wins (+0.9524 + 1.20 = +2.1524 units), Fair has 1 loss (-1.0), Rip Off has 1 loss (-1.0).
	require.Len(t, report.PriceTagEfficiency, 3)
	good := report.PriceTagEfficiency[0]
	assert.Equal(t, analyzer.PriceTagGood, good.Tag)
	assert.Equal(t, 2, good.DecidedLegs)
	assert.Equal(t, 2, good.WonLegs)
	assert.InDelta(t, 100.0, good.HitPct, 1e-6)
	assert.InDelta(t, 5.0, good.AvgHoldPct, 1e-6)
	assert.Greater(t, good.UnitsPL, 2.1)
	assert.Greater(t, good.ROIPct, 105.0)
	wantGoodAvgOdds := parlay.DecimalToAmerican((parlay.AmericanToDecimal(-105) + parlay.AmericanToDecimal(120)) / 2.0)
	assert.Equal(t, wantGoodAvgOdds, good.AvgOdds)

	fair := report.PriceTagEfficiency[1]
	assert.Equal(t, analyzer.PriceTagFair, fair.Tag)
	assert.Equal(t, -115, fair.AvgOdds)

	ripOff := report.PriceTagEfficiency[2]
	assert.Equal(t, analyzer.PriceTagRipOff, ripOff.Tag)
	assert.Equal(t, 1, ripOff.LostLegs)
	assert.InDelta(t, -1.0, ripOff.UnitsPL, 1e-6)
	assert.InDelta(t, -100.0, ripOff.ROIPct, 1e-6)
	assert.Equal(t, -350, ripOff.AvgOdds)
}

func TestEvaluateSlateLinterCorrelations(t *testing.T) {
	t.Parallel()

	// Construct 2 games:
	// - Red conflict (fav_spread_under): BUF -7.5 + Total Under 45.5. In g1 BUF covers and Over hits (joint miss);
	//   in g2 KC -7.5 loses and Under hits (joint miss) => 0% empirical vs ~25% expected (-25% lift).
	// - Green stack (pass_catch_stack): QB Pass Yds Over + WR Rec Yds Over on same team. Both hit in g1 and g2
	//   => 100% empirical vs ~25% expected (+75% lift).
	//   Also include an alternate line for the WR in g1 to verify primary-line deduplication (only 1 pair per game).
	slate := eval.MarketSlate{
		Games: []eval.EvaluatedGame{
			{
				Game: analyzer.Game{ID: "g1", Home: "BUF", Away: "MIA"},
				Legs: []eval.EvaluatedLeg{
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:     1,
							GameID: "g1",
							Market: "SPREAD",
							Team:   "BUF",
							Side:   "TEAM",
							Line:   new(-7.5),
							Odds:   -110,
						},
						Result: parlay.Won,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:     2,
							GameID: "g1",
							Market: "TOTAL",
							Side:   "UNDER",
							Line:   new(45.5),
							Odds:   -110,
						},
						Result: parlay.Lost,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:         3,
							GameID:     "g1",
							Market:     "PASS_YDS",
							Team:       "BUF",
							PlayerID:   "qb1",
							PlayerName: "Josh Allen",
							Position:   "QB",
							Side:       "OVER",
							Line:       new(255.5),
							Odds:       -110,
						},
						Result: parlay.Won,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
					{
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:         4,
							GameID:     "g1",
							Market:     "REC_YDS",
							Team:       "BUF",
							PlayerID:   "wr1",
							PlayerName: "Khalil Shakir",
							Position:   "WR",
							Side:       "OVER",
							Line:       new(55.5),
							Odds:       -110,
						},
						Result: parlay.Won,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
					{
						// Alternate line further from 0.50; must be deduplicated by primaryLinterLegs.
						GameID: "g1",
						Leg: analyzer.Leg{
							ID:         5,
							GameID:     "g1",
							Market:     "REC_YDS",
							Team:       "BUF",
							PlayerID:   "wr1",
							PlayerName: "Khalil Shakir",
							Position:   "WR",
							Side:       "OVER",
							Line:       new(85.5),
							Odds:       220,
						},
						Result: parlay.Lost,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.30}},
					},
				},
			},
			{
				Game: analyzer.Game{ID: "g2", Home: "KC", Away: "LV"},
				Legs: []eval.EvaluatedLeg{
					{
						GameID: "g2",
						Leg: analyzer.Leg{
							ID:     11,
							GameID: "g2",
							Market: "SPREAD",
							Team:   "KC",
							Side:   "TEAM",
							Line:   new(-7.5),
							Odds:   -110,
						},
						Result: parlay.Lost,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
					{
						GameID: "g2",
						Leg: analyzer.Leg{
							ID:     12,
							GameID: "g2",
							Market: "TOTAL",
							Side:   "UNDER",
							Line:   new(44.5),
							Odds:   -110,
						},
						Result: parlay.Won,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
					{
						GameID: "g2",
						Leg: analyzer.Leg{
							ID:         13,
							GameID:     "g2",
							Market:     "PASS_YDS",
							Team:       "KC",
							PlayerID:   "qb2",
							PlayerName: "Patrick Mahomes",
							Position:   "QB",
							Side:       "OVER",
							Line:       new(265.5),
							Odds:       -110,
						},
						Result: parlay.Won,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
					{
						GameID: "g2",
						Leg: analyzer.Leg{
							ID:         14,
							GameID:     "g2",
							Market:     "REC_YDS",
							Team:       "KC",
							PlayerID:   "te2",
							PlayerName: "Travis Kelce",
							Position:   "TE",
							Side:       "OVER",
							Line:       new(60.5),
							Odds:       -110,
						},
						Result: parlay.Won,
						Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
					},
				},
			},
		},
	}

	report := eval.EvaluateSlate(slate)
	byCode := make(map[string]eval.LinterCorrelationRow, len(report.LinterCorrelations))
	for _, row := range report.LinterCorrelations {
		byCode[row.Code] = row
	}

	favUnder, ok := byCode["fav_spread_under"]
	require.True(t, ok, "expected fav_spread_under in linter correlations")
	assert.Equal(t, "red", favUnder.Severity)
	assert.Equal(t, 2, favUnder.Pairs)
	assert.Equal(t, 0, favUnder.JointHits)
	assert.InDelta(t, 0.0, favUnder.EmpiricalJointPct, 1e-6)
	assert.InDelta(t, 25.0, favUnder.ExpectedJointPct, 1e-6)
	assert.InDelta(t, -25.0, favUnder.LiftPct, 1e-6)

	stack, ok := byCode["pass_catch_stack"]
	require.True(t, ok, "expected pass_catch_stack in linter correlations")
	assert.Equal(t, "green", stack.Severity)
	assert.Equal(t, 2, stack.Pairs)
	assert.Equal(t, 2, stack.JointHits)
	assert.InDelta(t, 100.0, stack.EmpiricalJointPct, 1e-6)
	assert.InDelta(t, 25.0, stack.ExpectedJointPct, 1e-6)
	assert.InDelta(t, 75.0, stack.LiftPct, 1e-6)
}

func TestEvaluateSlatePairDiscovery(t *testing.T) {
	t.Parallel()

	const numGames = 32
	games := make([]eval.EvaluatedGame, 0, numGames)

	for i := range numGames {
		gid := fmt.Sprintf("g-%02d", i)
		favResult := parlay.Lost
		dogResult := parlay.Won
		if i%2 == 0 {
			favResult = parlay.Won
			dogResult = parlay.Lost
		}

		// Covered Red: (fav_spread, total_under) hits 0/32 vs 25% expected.
		underResult := parlay.Won
		if favResult == parlay.Won {
			underResult = parlay.Lost
		}

		// Covered Green: (pass_yds_over, same_team_rec_yds_over) hits 24/32 (75%) vs 25% expected.
		passResult := parlay.Lost
		recResult := parlay.Lost
		if i < 24 {
			passResult = parlay.Won
			recResult = parlay.Won
		}

		// Uncovered Red: (fav_spread, opp_anytime_td_yes) hits 1/32 with balanced 50%/50% marginals (vs 25% indep).
		oppTDResult := parlay.Lost
		if i == 0 || (i%2 == 1 && i != 1) {
			oppTDResult = parlay.Won
		}

		// Uncovered Green: (dog_spread, opp_rush_yds_over) hits 24/32 vs 25% expected.
		// Wait: dog_spread only wins on odd i (16/32). Let's use (pass_yds_over, opp_rush_yds_over)
		// or (pass_yds_over, total_over) which hits 24/32!
		// Using opp_rush_yds_over winning whenever i < 24 pairs with pass_yds_over (24/32 joint hits, uncovered).
		oppRushResult := parlay.Lost
		if i < 24 {
			oppRushResult = parlay.Won
		}

		// Independent noisy pair: (fav_spread, opp_rush_att_over) each hit 16/32 (50%),
		// with 8/32 (25%) joint hits matching HitA * HitB = 25% -> filtered out.
		oppRushAttResult := parlay.Lost
		if i%4 < 2 {
			oppRushAttResult = parlay.Won
		}

		games = append(games, eval.EvaluatedGame{
			Game: analyzer.Game{
				ID:   gid,
				Home: "BUF",
				Away: "MIA",
			},
			Season:  2025,
			WeekNum: 1 + (i % 16),
			Legs: []eval.EvaluatedLeg{
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:     int64(i*10 + 1),
						GameID: gid,
						Market: "SPREAD",
						Team:   "BUF",
						Side:   "TEAM",
						Line:   new(-7.5),
						Odds:   -110,
					},
					Result: favResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:     int64(i*10 + 2),
						GameID: gid,
						Market: "SPREAD",
						Team:   "MIA",
						Side:   "TEAM",
						Line:   new(7.5),
						Odds:   -110,
					},
					Result: dogResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:     int64(i*10 + 3),
						GameID: gid,
						Market: "TOTAL",
						Side:   "UNDER",
						Line:   new(44.5),
						Odds:   -110,
					},
					Result: underResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:         int64(i*10 + 4),
						GameID:     gid,
						Market:     "PASS_YDS",
						Team:       "BUF",
						PlayerID:   "qb1",
						PlayerName: "Josh Allen",
						Position:   "QB",
						Side:       "OVER",
						Line:       new(250.5),
						Odds:       -110,
					},
					Result: passResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:         int64(i*10 + 5),
						GameID:     gid,
						Market:     "REC_YDS",
						Team:       "BUF",
						PlayerID:   "wr1",
						PlayerName: "Khalil Shakir",
						Position:   "WR",
						Side:       "OVER",
						Line:       new(55.5),
						Odds:       -110,
					},
					Result: recResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:         int64(i*10 + 6),
						GameID:     gid,
						Market:     "ANYTIME_TD",
						Team:       "MIA",
						PlayerID:   "wr2",
						PlayerName: "Tyreek Hill",
						Position:   "WR",
						Side:       "YES",
						Odds:       110,
					},
					Result: oppTDResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:         int64(i*10 + 7),
						GameID:     gid,
						Market:     "RUSH_YDS",
						Team:       "MIA",
						PlayerID:   "rb2",
						PlayerName: "De'Von Achane",
						Position:   "RB",
						Side:       "OVER",
						Line:       new(65.5),
						Odds:       -110,
					},
					Result: oppRushResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID:         int64(i*10 + 8),
						GameID:     gid,
						Market:     "RUSH_ATT",
						Team:       "MIA",
						PlayerID:   "rb2",
						PlayerName: "De'Von Achane",
						Position:   "RB",
						Side:       "OVER",
						Line:       new(14.5),
						Odds:       -110,
					},
					Result: oppRushAttResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
			},
		})
	}

	slate := eval.MarketSlate{Games: games}
	report := eval.EvaluateSlate(slate)
	assert.Equal(t, eval.DefaultMinPairSamples, report.PairDiscovery.MinSamples)
	assert.Positive(t, report.PairDiscovery.EvaluatedArchetypes)

	redByArch := make(map[string]eval.PairEstimate)
	for _, r := range report.PairDiscovery.RedCandidates() {
		assert.Less(t, r.LiftCIHighPct, 0.0)
		redByArch[r.Archetype] = r
	}
	greenByArch := make(map[string]eval.PairEstimate)
	for _, r := range report.PairDiscovery.GreenCandidates() {
		assert.Greater(t, r.LiftCILowPct, 0.0)
		greenByArch[r.Archetype] = r
	}

	// Covered Red: (fav_spread, total_under)
	favUnder, ok := redByArch["(fav_spread, total_under)"]
	require.True(t, ok, "expected (fav_spread, total_under) in red candidates")
	assert.Equal(t, "game", favUnder.Relationship)
	assert.Equal(t, 32, favUnder.Pairs)
	assert.Equal(t, 0, favUnder.JointHits)
	assert.NotEmpty(t, favUnder.CoveredCodes)
	assert.Contains(t, favUnder.CoveredCodes, "fav_spread_under")

	// Uncovered Red: (fav_spread, opp_anytime_td_yes)
	oppTD, ok := redByArch["(fav_spread, opp_anytime_td_yes)"]
	require.True(t, ok, "expected (fav_spread, opp_anytime_td_yes) in red candidates")
	assert.Equal(t, "opp", oppTD.Relationship)
	assert.Empty(t, oppTD.CoveredCodes)
	assert.Empty(t, oppTD.CoveredCodes)

	// Covered Green: (pass_yds_over, same_team_rec_yds_over)
	stack, ok := greenByArch["(pass_yds_over, same_team_rec_yds_over)"]
	require.True(t, ok, "expected (pass_yds_over, same_team_rec_yds_over) in green candidates")
	assert.Equal(t, "same_team", stack.Relationship)
	assert.Equal(t, 32, stack.Pairs)
	assert.Equal(t, 24, stack.JointHits)
	assert.NotEmpty(t, stack.CoveredCodes)
	assert.Contains(t, stack.CoveredCodes, "pass_catch_stack")

	// Uncovered Green: (pass_yds_over, opp_rush_yds_over)
	oppRush, ok := greenByArch["(pass_yds_over, opp_rush_yds_over)"]
	require.True(t, ok, "expected (pass_yds_over, opp_rush_yds_over) in green candidates")
	assert.Equal(t, "opp", oppRush.Relationship)
	assert.Empty(t, oppRush.CoveredCodes)

	// Noisy pair (25% vs 25%) must be filtered out by 95% CI.
	_, noisyRed := redByArch["(fav_spread, opp_rush_att_over)"]
	_, noisyGreen := greenByArch["(fav_spread, opp_rush_att_over)"]
	assert.False(t, noisyRed)
	assert.False(t, noisyGreen)

	// Higher min-samples threshold filters everything out.
	strict := eval.EvaluateSlateWithOptions(slate, eval.Options{MinPairSamples: 35})
	assert.Equal(t, 35, strict.PairDiscovery.MinSamples)
	assert.Equal(t, report.PairDiscovery.SeenArchetypes, strict.PairDiscovery.SeenArchetypes)
	assert.Zero(t, strict.PairDiscovery.EvaluatedArchetypes)
	assert.Empty(t, strict.PairDiscovery.Estimates)
	assert.Empty(t, strict.PairDiscovery.RedCandidates())
	assert.Empty(t, strict.PairDiscovery.GreenCandidates())
}

func TestPairDiscoveryExcludesBookRefusesAndSeparatesSamePlayer(t *testing.T) {
	t.Parallel()

	var games []eval.EvaluatedGame
	for i := 1; i <= 30; i++ {
		gid := fmt.Sprintf("g-%d", i)
		// Teammates QB1 PASS_YDS OVER (20/30) + WR1 REC_YDS UNDER (6/30) never hit
		// together: 0% joint hit vs 13.3% expected => Red candidate under same_team,
		// NOT covered by book_refuses.
		// Same-player opposite-side WR1 REC_YDS OVER + WR1 REC_YDS UNDER triggers
		// book_refuses and must be excluded.
		// Same-player distinct props RB1 RUSH_YDS OVER + RB1 REC_YDS OVER win
		// together 24/30: 80% joint hit vs 64% expected => Green candidate under
		// same_player.
		passResult, rushResult, recOverResult := parlay.Lost, parlay.Lost, parlay.Lost
		if i <= 20 {
			passResult = parlay.Won
		}
		if i <= 24 {
			rushResult = parlay.Won
			recOverResult = parlay.Won
		}
		recUnderResult := parlay.Lost
		if i > 24 {
			recUnderResult = parlay.Won
		}
		games = append(games, eval.EvaluatedGame{
			Game:    analyzer.Game{ID: gid, Home: "BUF", Away: "MIA"},
			Season:  2025,
			WeekNum: 1,
			Legs: []eval.EvaluatedLeg{
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 1), GameID: gid, Market: "PASS_YDS", Team: "BUF",
						PlayerID: "qb1", PlayerName: "Josh Allen", Position: "QB",
						Side: "OVER", Line: new(255.5), Odds: -110,
					},
					Result: passResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 2), GameID: gid, Market: "REC_YDS", Team: "BUF",
						PlayerID: "wr1", PlayerName: "Khalil Shakir", Position: "WR",
						Side: "OVER", Line: new(55.5), Odds: -110,
					},
					Result: recOverResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 3), GameID: gid, Market: "REC_YDS", Team: "BUF",
						PlayerID: "wr1", PlayerName: "Khalil Shakir", Position: "WR",
						Side: "UNDER", Line: new(55.5), Odds: -110,
					},
					Result: recUnderResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 4), GameID: gid, Market: "RUSH_YDS", Team: "BUF",
						PlayerID: "rb1", PlayerName: "James Cook", Position: "RB",
						Side: "OVER", Line: new(65.5), Odds: -110,
					},
					Result: rushResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 5), GameID: gid, Market: "REC_YDS", Team: "BUF",
						PlayerID: "rb1", PlayerName: "James Cook", Position: "RB",
						Side: "OVER", Line: new(20.5), Odds: -110,
					},
					Result: recOverResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
			},
		})
	}

	report := eval.EvaluateSlate(eval.MarketSlate{Games: games})
	redByArch := make(map[string]eval.PairEstimate)
	for _, r := range report.PairDiscovery.RedCandidates() {
		assert.NotContains(t, r.CoveredCodes, "book_refuses")
		redByArch[r.Archetype] = r
	}
	greenByArch := make(map[string]eval.PairEstimate)
	for _, r := range report.PairDiscovery.GreenCandidates() {
		greenByArch[r.Archetype] = r
	}

	// Same-player opposite-side (book_refuses) must be excluded.
	_, hasOppositeSide := redByArch["(rec_yds_over, same_player_rec_yds_under)"]
	assert.False(t, hasOppositeSide)

	// Distinct teammates stay under same_team and are not polluted by book_refuses.
	teammateRed, ok := redByArch["(pass_yds_over, same_team_rec_yds_under)"]
	require.True(t, ok, "expected (pass_yds_over, same_team_rec_yds_under) in red candidates")
	assert.Equal(t, "same_team", teammateRed.Relationship)
	assert.Equal(t, 30, teammateRed.Pairs)
	assert.Equal(t, 0, teammateRed.JointHits)
	assert.Empty(t, teammateRed.CoveredCodes)

	// Same-player distinct props are grouped under same_player.
	samePlayerGreen, ok := greenByArch["(rec_yds_over, same_player_rush_yds_over)"]
	require.True(t, ok, "expected (rec_yds_over, same_player_rush_yds_over) in green candidates")
	assert.Equal(t, "same_player", samePlayerGreen.Relationship)
	assert.Equal(t, 30, samePlayerGreen.Pairs)
	assert.Equal(t, 24, samePlayerGreen.JointHits)
}

func TestPolicyBacktestsKeepEmptyGoodPriceRows(t *testing.T) {
	t.Parallel()

	games := []eval.EvaluatedGame{
		evalTestGame("w1-g1", "H1", "A1", 1, []eval.EvaluatedLeg{
			evalTestLeg(1, "w1-g1", 1, analyzer.Leg{
				Market: "SPREAD", Team: "H1", Side: "H1", Line: new(-3.5), Odds: -110,
			}, 0.60, 1, analyzer.PriceTagFair, 86, 0.04, parlay.Won),
		}),
		evalTestGame("w1-g2", "H2", "A2", 1, []eval.EvaluatedLeg{
			evalTestLeg(2, "w1-g2", 1, analyzer.Leg{
				Market: "SPREAD", Team: "H2", Side: "H2", Line: new(-3.5), Odds: -110,
			}, 0.60, 1, analyzer.PriceTagFair, 86, 0.04, parlay.Won),
		}),
	}

	report := eval.EvaluateSlate(eval.MarketSlate{Games: games})
	byPolicy := make(map[string]eval.PolicyBacktestRow, len(report.PolicyBacktests))
	for _, row := range report.PolicyBacktests {
		byPolicy[row.Policy] = row
	}
	for _, key := range []string{
		"2leg_safe",
		"3leg_balanced",
		"3leg_longshot",
		"cross_game_2leg",
		"4leg_safe",
		"5leg_safe",
		"6leg_safe",
		"5leg_balanced",
		"5leg_longshot",
		"5leg_green_hybrid",
	} {
		row, ok := byPolicy[key]
		require.Truef(t, ok, "Good Price policy row %s must stay in the report", key)
		assert.Zerof(t, row.Slips, "Good Price policy %s should have no slips without Good Price legs", key)
	}
}

func TestPolicyBacktesting(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping policy backtesting in -short mode")
	}
	t.Parallel()

	empty := eval.EvaluateSlate(eval.MarketSlate{})
	require.Len(t, empty.PolicyBacktests, 17)
	for _, row := range empty.PolicyBacktests {
		assert.Equal(t, 0, row.Slips, "policy %s should have 0 slips on empty slate", row.Policy)
	}

	var games []eval.EvaluatedGame
	nextID := int64(1)
	newLeg := func(
		gid string,
		season, week int,
		leg analyzer.Leg,
		prob float64,
		band int,
		tag analyzer.PriceTag,
		score int,
		hold float64,
		res parlay.Result,
	) eval.EvaluatedLeg {
		leg.ID = nextID
		nextID++
		leg.GameID = gid
		return eval.EvaluatedLeg{
			GameID:      gid,
			Season:      season,
			WeekNum:     week,
			Leg:         leg,
			Result:      res,
			DecimalOdds: parlay.AmericanToDecimal(leg.Odds),
			HoldPct:     hold,
			Family:      eval.MarketFamilyFor(leg.Market),
			Report: analyzer.LegReport{
				Hit:   analyzer.HitChance{Prob: prob, Band: band},
				Value: analyzer.ValueGrade{Tag: tag, Score: score},
			},
		}
	}

	// Build 2 weeks x 4 games = 8 games so every 2-4 leg policy assembles
	// deterministic slips across weeks. Higher-leg policies are covered by
	// TestHigherLegPolicyBacktesting with wider weekly slates.
	for week := 1; week <= 2; week++ {
		for gIdx := 1; gIdx <= 4; gIdx++ {
			gid := fmt.Sprintf("w%d-g%d", week, gIdx)
			home := fmt.Sprintf("H%d", gIdx)
			away := fmt.Sprintf("A%d", gIdx)

			// Alternate outcomes so some slips win and some lose.
			safeRes := parlay.Won
			if week == 2 && gIdx >= 3 {
				safeRes = parlay.Lost
			}
			balRes := parlay.Lost
			if week == 1 && gIdx <= 3 {
				balRes = parlay.Won
			}
			longRes := parlay.Lost
			if week == 2 && gIdx <= 3 {
				longRes = parlay.Won
			}
			chalkRes := parlay.Won
			if week == 2 && gIdx == 4 {
				chalkRes = parlay.Lost
			}
			greenRes := parlay.Won
			if gIdx%2 == 0 {
				greenRes = parlay.Lost
			}

			legs := []eval.EvaluatedLeg{
				// Safe Good Price (also triggers fav_spread_under Red conflict with total UNDER below)
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "SPREAD", Team: home, Side: home, Line: new(-7.5), Odds: -180,
				}, 0.65, 1, analyzer.PriceTagGood, 92, 0.04, safeRes),
				// Opposite-side SPREAD (triggers book_refuses with SPREAD home at higher score 92+95=187; must be skipped by red_conflict)
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "SPREAD", Team: away, Side: away, Line: new(7.5), Odds: -110,
				}, 0.50, 2, analyzer.PriceTagFair, 95, 0.04, parlay.Lost),
				// Total UNDER (triggers fav_spread_under Red conflict with SPREAD -7.5)
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "TOTAL", Side: "UNDER", Line: new(44.5), Odds: -105,
				}, 0.50, 2, analyzer.PriceTagGood, 91, 0.045, balRes),
				// Longshot Good Price (Anytime TD, high hold)
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "ANYTIME_TD", Team: home, PlayerID: "wr-" + gid,
					PlayerName: "WR One", Position: "WR", Side: "YES", Odds: 240,
				}, 0.30, 3, analyzer.PriceTagGood, 90, 0.10, longRes),
				// High-hold yardage prop (Fair Price)
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "RUSH_YDS", Team: away, PlayerID: "rb-" + gid,
					PlayerName: "RB Away", Position: "RB", Side: "OVER", Line: new(55.5), Odds: -125,
				}, 0.50, 2, analyzer.PriceTagFair, 85, 0.09, parlay.Lost),
				// Chalk Bloat Rip Off
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "ML", Team: home, Odds: -350,
				}, 0.72, 1, analyzer.PriceTagRipOff, 70, 0.05, chalkRes),
				// Green-stack pair: PASS_YDS OVER + same-team REC_YDS OVER (Fair Price so it doesn't alter Good Price pools)
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "PASS_YDS", Team: home, PlayerID: "qb-" + gid,
					PlayerName: "QB Home", Position: "QB", Side: "OVER", Line: new(255.5), Odds: -115,
				}, 0.50, 2, analyzer.PriceTagFair, 86, 0.08, greenRes),
				newLeg(gid, 2025, week, analyzer.Leg{
					Market: "REC_YDS", Team: home, PlayerID: "wr2-" + gid,
					PlayerName: "WR Two", Position: "WR", Side: "OVER", Line: new(65.5), Odds: -115,
				}, 0.50, 2, analyzer.PriceTagFair, 86, 0.08, greenRes),
			}

			games = append(games, eval.EvaluatedGame{
				Game: analyzer.Game{
					ID:   gid,
					Home: home,
					Away: away,
				},
				Season:  2025,
				WeekNum: week,
				Legs:    legs,
			})
		}
	}

	slate := eval.MarketSlate{Games: games}
	reportA := eval.EvaluateSlate(slate)
	reportB := eval.EvaluateSlate(slate)
	assert.Equal(t, reportA.PolicyBacktests, reportB.PolicyBacktests, "policy backtesting must be deterministic")

	byPolicy := make(map[string]eval.PolicyBacktestRow, len(reportA.PolicyBacktests))
	for _, row := range reportA.PolicyBacktests {
		byPolicy[row.Policy] = row
	}

	// 2-leg Safe: 2 slips per week x 2 weeks = 4 slips; week 1 both win, week 2 g1+g2 win and g3+g4 lose => 3 won, 1 lost.
	safe := byPolicy["2leg_safe"]
	assert.Equal(t, 2, safe.LegCount)
	assert.Equal(t, 4, safe.Slips)
	assert.Equal(t, 3, safe.WonSlips)
	assert.Equal(t, 1, safe.LostSlips)
	assert.InDelta(t, 75.0, safe.HitPct, 1e-6)
	assert.Greater(t, safe.AvgPayoutDecimal, 2.0)
	assert.Positive(t, safe.HoldSamples)
	assert.Positive(t, safe.AvgTicketHoldPct)
	assert.Greater(t, safe.UnitsPL, 0.0)
	assert.Greater(t, safe.ROIPct, 0.0)

	// 3-leg Balanced: 1 slip per week x 2 weeks = 2 slips; week 1 g1+g2+g3 win, week 2 all lose => 1 won, 1 lost.
	bal := byPolicy["3leg_balanced"]
	assert.Equal(t, 3, bal.LegCount)
	assert.Equal(t, 2, bal.Slips)
	assert.Equal(t, 1, bal.WonSlips)
	assert.Equal(t, 1, bal.LostSlips)
	assert.InDelta(t, 50.0, bal.HitPct, 1e-6)

	// 3-leg Longshot: 1 slip per week x 2 weeks = 2 slips; week 1 loses, week 2 g1+g2+g3 win => 1 won, 1 lost.
	long := byPolicy["3leg_longshot"]
	assert.Equal(t, 3, long.LegCount)
	assert.Equal(t, 2, long.Slips)
	assert.Equal(t, 1, long.WonSlips)
	assert.Equal(t, 1, long.LostSlips)
	assert.Greater(t, long.AvgPayoutDecimal, 30.0)
	assert.Greater(t, long.UnitsPL, 30.0)

	// Cross-game 2-leg: 4 slips total.
	cross := byPolicy["cross_game_2leg"]
	assert.Equal(t, 2, cross.LegCount)
	assert.Equal(t, 4, cross.Slips)

	// Green-stack 2-leg: 1 per game x 8 games = 8 slips; odd games win (4), even games lose (4).
	green := byPolicy["green_stack"]
	assert.Equal(t, 2, green.LegCount)
	assert.Equal(t, 8, green.Slips)
	assert.Equal(t, 4, green.WonSlips)
	assert.Equal(t, 4, green.LostSlips)

	// Red-conflict 2-leg: 1 per game x 8 games = 8 slips (fav_spread_under, skipping book_refuses opposite spread).
	red := byPolicy["red_conflict"]
	assert.Equal(t, 2, red.LegCount)
	assert.Equal(t, 8, red.Slips)
	assert.Equal(t, 3, red.WonSlips)
	assert.Equal(t, 5, red.LostSlips)

	// Low-hold Game Lines vs High-hold Props: 4 slips each, low-hold has lower ticket hold than high-hold.
	lowHold := byPolicy["low_hold_game_lines"]
	highHold := byPolicy["high_hold_props"]
	assert.Equal(t, 4, lowHold.Slips)
	assert.Equal(t, 4, highHold.Slips)
	assert.Less(t, lowHold.AvgTicketHoldPct, highHold.AvgTicketHoldPct)

	// Chalk Bloat: 1 4-leg slip per week x 2 weeks = 2 slips; week 1 wins, week 2 loses.
	chalk := byPolicy["chalk_bloat"]
	assert.Equal(t, 4, chalk.LegCount)
	assert.Equal(t, 2, chalk.Slips)
	assert.Equal(t, 1, chalk.WonSlips)
	assert.Equal(t, 1, chalk.LostSlips)
	assert.Less(t, chalk.AvgPayoutDecimal, 3.0)

	// 4-leg Safe: 4 good-price safe legs per week => 1 slip per week, 2 slips;
	// week 1 wins, week 2 loses. Weeks with only 4 games cannot fill 5 or 6 legs.
	safe4 := byPolicy["4leg_safe"]
	assert.Equal(t, 4, safe4.LegCount)
	assert.Equal(t, 2, safe4.Slips)
	assert.Equal(t, 1, safe4.WonSlips)
	assert.Equal(t, 1, safe4.LostSlips)

	// 5-leg Green-stack Hybrid: one Green pair plus 3 other games' Good Price
	// legs per week => 1 slip per week, 2 slips; week 1 wins, week 2 loses.
	hybrid := byPolicy["5leg_green_hybrid"]
	assert.Equal(t, 5, hybrid.LegCount)
	assert.Equal(t, 2, hybrid.Slips)
	assert.Equal(t, 1, hybrid.WonSlips)
	assert.Equal(t, 1, hybrid.LostSlips)

	// Every other higher-leg policy needs more disjoint games than this fixture
	// has (4 per week), so they drop cleanly with zero slips.
	for _, key := range []string{
		"5leg_safe",
		"6leg_safe",
		"5leg_balanced",
		"5leg_longshot",
		"5leg_low_hold_game_lines",
		"5leg_high_hold_props",
	} {
		assert.Zero(t, byPolicy[key].Slips, "policy %s should drop sparse weeks", key)
	}
	assert.Equal(t, 5, byPolicy["5leg_safe"].LegCount)
	assert.Equal(t, 6, byPolicy["6leg_safe"].LegCount)
	assert.Equal(t, 5, byPolicy["5leg_balanced"].LegCount)
	assert.Equal(t, 5, byPolicy["5leg_longshot"].LegCount)
	assert.Equal(t, 5, byPolicy["5leg_low_hold_game_lines"].LegCount)
	assert.Equal(t, 5, byPolicy["5leg_high_hold_props"].LegCount)
}

func TestHigherLegPolicyBacktesting(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping higher-leg policy backtesting in -short mode")
	}
	t.Parallel()

	// Two full weeks of 6 games each plus a sparse 3-game week. Every higher-leg
	// policy should assemble exactly one slip per full week and drop the sparse
	// week, proving disjoint-game fills and incomplete-slip drops.
	var games []eval.EvaluatedGame
	nextID := int64(1)
	for week := 1; week <= 3; week++ {
		gameCount := 6
		if week == 3 {
			gameCount = 3
		}
		res := parlay.Won
		if week == 2 {
			res = parlay.Lost
		}
		for gIdx := 1; gIdx <= gameCount; gIdx++ {
			gid := fmt.Sprintf("w%d-g%d", week, gIdx)
			home := fmt.Sprintf("H%d", gIdx)
			away := fmt.Sprintf("A%d", gIdx)
			legs := []eval.EvaluatedLeg{
				// Safe Good Price game line.
				evalTestLeg(nextID, gid, week, analyzer.Leg{
					Market: "SPREAD", Team: home, Side: home, Line: new(-7.5), Odds: -120,
				}, 0.62, 1, analyzer.PriceTagGood, 90, 0.04, res),
				// Balanced Good Price total.
				evalTestLeg(nextID+1, gid, week, analyzer.Leg{
					Market: "TOTAL", Side: "UNDER", Line: new(44.5), Odds: -110,
				}, 0.50, 2, analyzer.PriceTagGood, 88, 0.05, res),
				// Longshot Good Price touchdown prop.
				evalTestLeg(nextID+2, gid, week, analyzer.Leg{
					Market: "ANYTIME_TD", Team: home, PlayerID: "wr-" + gid,
					PlayerName: "WR One", Position: "WR", Side: "YES", Odds: 240,
				}, 0.30, 3, analyzer.PriceTagGood, 85, 0.10, res),
				// High-hold Fair yardage prop.
				evalTestLeg(nextID+3, gid, week, analyzer.Leg{
					Market: "RUSH_YDS", Team: away, PlayerID: "rb-" + gid,
					PlayerName: "RB Away", Position: "RB", Side: "OVER", Line: new(55.5), Odds: -125,
				}, 0.50, 2, analyzer.PriceTagFair, 80, 0.09, res),
				// Green-stack pair (Fair Price so the Good Price pool stays clean).
				evalTestLeg(nextID+4, gid, week, analyzer.Leg{
					Market: "PASS_YDS", Team: home, PlayerID: "qb-" + gid,
					PlayerName: "QB Home", Position: "QB", Side: "OVER", Line: new(255.5), Odds: -115,
				}, 0.50, 2, analyzer.PriceTagFair, 84, 0.08, res),
				evalTestLeg(nextID+5, gid, week, analyzer.Leg{
					Market: "REC_YDS", Team: home, PlayerID: "wr2-" + gid,
					PlayerName: "WR Two", Position: "WR", Side: "OVER", Line: new(65.5), Odds: -115,
				}, 0.50, 2, analyzer.PriceTagFair, 84, 0.08, res),
			}
			nextID += 6
			games = append(games, evalTestGame(gid, home, away, week, legs))
		}
	}

	slate := eval.MarketSlate{Games: games}
	reportA := eval.EvaluateSlate(slate)
	reportB := eval.EvaluateSlate(slate)
	assert.Equal(t, reportA.PolicyBacktests, reportB.PolicyBacktests, "higher-leg backtesting must be deterministic")

	byPolicy := make(map[string]eval.PolicyBacktestRow, len(reportA.PolicyBacktests))
	for _, row := range reportA.PolicyBacktests {
		byPolicy[row.Policy] = row
	}

	for _, tc := range []struct {
		key      string
		legCount int
	}{
		{"4leg_safe", 4},
		{"5leg_safe", 5},
		{"6leg_safe", 6},
		{"5leg_balanced", 5},
		{"5leg_longshot", 5},
		{"5leg_low_hold_game_lines", 5},
		{"5leg_high_hold_props", 5},
		{"5leg_green_hybrid", 5},
	} {
		row := byPolicy[tc.key]
		assert.Equal(t, tc.legCount, row.LegCount, tc.key)
		assert.Equal(t, 2, row.Slips, "%s should build one slip per full week and drop the sparse week", tc.key)
		assert.Equal(t, 1, row.WonSlips, tc.key)
		assert.Equal(t, 1, row.LostSlips, tc.key)
		assert.Positive(t, row.HoldSamples, tc.key)
	}
}

func TestHigherLegPoliciesRequireDisjointGames(t *testing.T) {
	t.Parallel()

	// Two games carry six qualifying Good Price legs between them: enough
	// candidates to fill a 4-, 5-, or 6-leg slip only if duplicate games were
	// allowed. The 2-leg policy still builds one slip from the two games.
	var games []eval.EvaluatedGame
	nextID := int64(1)
	for gIdx := 1; gIdx <= 2; gIdx++ {
		gid := fmt.Sprintf("g%d", gIdx)
		home := fmt.Sprintf("H%d", gIdx)
		away := fmt.Sprintf("A%d", gIdx)
		legs := []eval.EvaluatedLeg{
			evalTestLeg(nextID, gid, 1, analyzer.Leg{
				Market: "SPREAD", Team: home, Side: home, Line: new(-3.5), Odds: -110,
			}, 0.60, 1, analyzer.PriceTagGood, 90, 0.04, parlay.Won),
			evalTestLeg(nextID+1, gid, 1, analyzer.Leg{
				Market: "TOTAL", Side: "OVER", Line: new(44.5), Odds: -110,
			}, 0.60, 1, analyzer.PriceTagGood, 89, 0.05, parlay.Won),
			evalTestLeg(nextID+2, gid, 1, analyzer.Leg{
				Market: "ANYTIME_TD", Team: home, PlayerID: "wr-" + gid,
				PlayerName: "WR One", Position: "WR", Side: "YES", Odds: 130,
			}, 0.60, 1, analyzer.PriceTagGood, 88, 0.10, parlay.Won),
			evalTestLeg(nextID+3, gid, 1, analyzer.Leg{
				Market: "RUSH_YDS", Team: away, PlayerID: "rb-" + gid,
				PlayerName: "RB Away", Position: "RB", Side: "OVER", Line: new(55.5), Odds: -125,
			}, 0.50, 2, analyzer.PriceTagFair, 80, 0.09, parlay.Won),
		}
		nextID += 4
		games = append(games, evalTestGame(gid, home, away, 1, legs))
	}

	report := eval.EvaluateSlate(eval.MarketSlate{Games: games})
	byPolicy := make(map[string]eval.PolicyBacktestRow, len(report.PolicyBacktests))
	for _, row := range report.PolicyBacktests {
		byPolicy[row.Policy] = row
	}

	assert.Equal(t, 1, byPolicy["2leg_safe"].Slips, "two disjoint games allow one 2-leg safe slip")
	for _, key := range []string{
		"4leg_safe",
		"5leg_safe",
		"6leg_safe",
		"5leg_balanced",
		"5leg_longshot",
		"5leg_low_hold_game_lines",
		"5leg_high_hold_props",
		"5leg_green_hybrid",
	} {
		assert.Zero(t, byPolicy[key].Slips, "%s must not reuse a game within one slip", key)
	}
}

func TestGreenHybridPolicyRequiresGreenPair(t *testing.T) {
	t.Parallel()

	build := func(withPair bool) eval.MarketSlate {
		var games []eval.EvaluatedGame
		nextID := int64(1)
		for gIdx := 1; gIdx <= 6; gIdx++ {
			gid := fmt.Sprintf("g%d", gIdx)
			home := fmt.Sprintf("H%d", gIdx)
			away := fmt.Sprintf("A%d", gIdx)
			legs := []eval.EvaluatedLeg{
				evalTestLeg(nextID, gid, 1, analyzer.Leg{
					Market: "SPREAD", Team: home, Side: home, Line: new(-7.5), Odds: -120,
				}, 0.62, 1, analyzer.PriceTagGood, 90, 0.04, parlay.Won),
			}
			nextID++
			if withPair && gIdx == 1 {
				legs = append(legs,
					evalTestLeg(nextID, gid, 1, analyzer.Leg{
						Market: "PASS_YDS", Team: home, PlayerID: "qb-" + gid,
						PlayerName: "QB Home", Position: "QB", Side: "OVER", Line: new(255.5), Odds: -115,
					}, 0.50, 2, analyzer.PriceTagFair, 84, 0.08, parlay.Won),
					evalTestLeg(nextID+1, gid, 1, analyzer.Leg{
						Market: "REC_YDS", Team: home, PlayerID: "wr-" + gid,
						PlayerName: "WR One", Position: "WR", Side: "OVER", Line: new(65.5), Odds: -115,
					}, 0.50, 2, analyzer.PriceTagFair, 84, 0.08, parlay.Won),
				)
				nextID += 2
			}
			games = append(games, evalTestGame(gid, home, away, 1, legs))
		}
		return eval.MarketSlate{Games: games}
	}

	withoutPair := eval.EvaluateSlate(build(false))
	byPolicy := make(map[string]eval.PolicyBacktestRow, len(withoutPair.PolicyBacktests))
	for _, row := range withoutPair.PolicyBacktests {
		byPolicy[row.Policy] = row
	}
	assert.Equal(t, 1, byPolicy["5leg_safe"].Slips)
	assert.Zero(t, byPolicy["5leg_green_hybrid"].Slips, "no Green pair means no hybrid slip")

	withPair := eval.EvaluateSlate(build(true))
	byPolicy = make(map[string]eval.PolicyBacktestRow, len(withPair.PolicyBacktests))
	for _, row := range withPair.PolicyBacktests {
		byPolicy[row.Policy] = row
	}
	assert.Equal(t, 1, byPolicy["5leg_safe"].Slips, "Fair-price pair legs must not change the Good Price pool")
	hybrid := byPolicy["5leg_green_hybrid"]
	assert.Equal(t, 5, hybrid.LegCount)
	assert.Equal(t, 1, hybrid.Slips, "a Green pair plus three other games fills one 5-leg hybrid")
	assert.Equal(t, 1, hybrid.WonSlips)
}

func TestHighHoldPropsIncludesAnytimeTDWithZeroQuoteHold(t *testing.T) {
	t.Parallel()

	var games []eval.EvaluatedGame
	for gIdx := 1; gIdx <= 2; gIdx++ {
		gid := fmt.Sprintf("g-%d", gIdx)
		games = append(games, eval.EvaluatedGame{
			Game:    analyzer.Game{ID: gid, Home: fmt.Sprintf("H%d", gIdx), Away: fmt.Sprintf("A%d", gIdx)},
			Season:  2025,
			WeekNum: 1,
			Legs: []eval.EvaluatedLeg{
				{
					GameID:      gid,
					Season:      2025,
					WeekNum:     1,
					Result:      parlay.Won,
					DecimalOdds: parlay.AmericanToDecimal(220),
					HoldPct:     0, // One-way ANYTIME_TD has no two-way MarketQuote; baseline hold is 12%.
					Family:      eval.FamilyAnytimeTD,
					Leg: analyzer.Leg{
						ID:         int64(gIdx),
						GameID:     gid,
						Market:     "ANYTIME_TD",
						Team:       fmt.Sprintf("H%d", gIdx),
						PlayerID:   fmt.Sprintf("wr-%d", gIdx),
						PlayerName: "WR One",
						Position:   "WR",
						Side:       "YES",
						Odds:       220,
					},
					Report: analyzer.LegReport{
						Hit:   analyzer.HitChance{Prob: 0.30, Band: 3},
						Value: analyzer.ValueGrade{Tag: analyzer.PriceTagFair, Score: 75},
					},
				},
			},
		})
	}

	report := eval.EvaluateSlate(eval.MarketSlate{Games: games})
	var highHold eval.PolicyBacktestRow
	for _, row := range report.PolicyBacktests {
		if row.Policy == "high_hold_props" {
			highHold = row
			break
		}
	}
	assert.Equal(t, 1, highHold.Slips)
	assert.Equal(t, 1, highHold.WonSlips)
	assert.InDelta(t, 20.28, highHold.AvgTicketHoldPct, 0.1)
}

func TestParlayGradeSummaryDeterminismAndOpposingExclusion(t *testing.T) {
	t.Parallel()

	empty := eval.EvaluateSlate(eval.MarketSlate{})
	assert.Equal(t, 0, empty.ParlayGrades.WeeksEvaluated)
	assert.Equal(t, 0, empty.ParlayGrades.UniqueGames)
	assert.Equal(t, 0, empty.ParlayGrades.SampledSlips)
	require.Len(t, empty.ParlayGrades.Rows, 5)
	for i, wantGrade := range []string{"A", "B", "C", "D", "F"} {
		assert.Equal(t, wantGrade, empty.ParlayGrades.Rows[i].Grade)
		assert.Equal(t, 0, empty.ParlayGrades.Rows[i].Slips)
	}

	// Single game with only opposing sides (BUF -3.5 vs MIA +3.5, and Over 45.5 vs Under 45.5)
	// plus two opposing player props: 3-leg same-game parlays are impossible because at most 1
	// side per market can be picked from SPREAD and TOTAL, wait: 1 spread + 1 total + 1 prop = 3!
	// First test ONLY opposing sides of SPREAD and Over/Under of same prop => max 2 valid? No, 1+1=2.
	// Test ONLY opposing sides of SPREAD (2 legs total): 0 valid 2-leg parlays.
	opposingOnly := eval.MarketSlate{
		Games: []eval.EvaluatedGame{
			{
				Game: analyzer.Game{
					ID:   "g-opp",
					Home: "BUF",
					Away: "MIA",
					Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
						{MarketType: "SPREAD", Team: "BUF", Side: "TEAM"}: {FairProb: 0.52, VigPct: 0.04},
						{MarketType: "SPREAD", Team: "MIA", Side: "TEAM"}: {FairProb: 0.48, VigPct: 0.04},
					},
				},
				Season:  2025,
				WeekNum: 1,
				Legs: []eval.EvaluatedLeg{
					{
						GameID:      "g-opp",
						Season:      2025,
						WeekNum:     1,
						Result:      parlay.Won,
						DecimalOdds: parlay.AmericanToDecimal(-110),
						Leg: analyzer.Leg{
							ID: 1, GameID: "g-opp", Market: "SPREAD", Team: "BUF", Side: "TEAM",
							Line: new(-3.5), Odds: -110,
						},
						Report: analyzer.LegReport{
							Hit:   analyzer.HitChance{Prob: 0.52, Band: 2},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 88},
						},
					},
					{
						GameID:      "g-opp",
						Season:      2025,
						WeekNum:     1,
						Result:      parlay.Lost,
						DecimalOdds: parlay.AmericanToDecimal(-110),
						Leg: analyzer.Leg{
							ID: 2, GameID: "g-opp", Market: "SPREAD", Team: "MIA", Side: "TEAM",
							Line: new(3.5), Odds: -110,
						},
						Report: analyzer.LegReport{
							Hit:   analyzer.HitChance{Prob: 0.48, Band: 2},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagFair, Score: 75},
						},
					},
				},
			},
		},
	}
	oppReport := eval.EvaluateSlate(opposingOnly)
	assert.Equal(t, 0, oppReport.ParlayGrades.SampledSlips, "opposing spread sides must be excluded")
	assert.Equal(t, 0, oppReport.ParlayGrades.WeeksEvaluated)
	assert.Equal(t, 0, oppReport.ParlayGrades.UniqueGames)

	// Also verify opposing Over/Under on the same player prop cannot be paired.
	opposingProp := eval.MarketSlate{
		Games: []eval.EvaluatedGame{
			{
				Game:    analyzer.Game{ID: "g-prop", Home: "BUF", Away: "MIA"},
				Season:  2025,
				WeekNum: 1,
				Legs: []eval.EvaluatedLeg{
					{
						GameID:      "g-prop",
						Season:      2025,
						WeekNum:     1,
						Result:      parlay.Won,
						DecimalOdds: parlay.AmericanToDecimal(-110),
						Leg: analyzer.Leg{
							ID: 1, GameID: "g-prop", Market: "PASS_YDS", Team: "BUF",
							PlayerID: "qb1", PlayerName: "Josh Allen", Side: "OVER",
							Line: new(265.5), Odds: -110,
						},
						Report: analyzer.LegReport{
							Hit:   analyzer.HitChance{Prob: 0.52, Band: 2},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 86},
						},
					},
					{
						GameID:      "g-prop",
						Season:      2025,
						WeekNum:     1,
						Result:      parlay.Lost,
						DecimalOdds: parlay.AmericanToDecimal(-110),
						Leg: analyzer.Leg{
							ID: 2, GameID: "g-prop", Market: "PASS_YDS", Team: "BUF",
							PlayerID: "qb1", PlayerName: "Josh Allen", Side: "UNDER",
							Line: new(265.5), Odds: -110,
						},
						Report: analyzer.LegReport{
							Hit:   analyzer.HitChance{Prob: 0.48, Band: 2},
							Value: analyzer.ValueGrade{Tag: analyzer.PriceTagFair, Score: 75},
						},
					},
				},
			},
		},
	}
	oppPropReport := eval.EvaluateSlate(opposingProp)
	assert.Equal(t, 0, oppPropReport.ParlayGrades.SampledSlips, "opposing player prop sides must be excluded")
}

func TestPairDiscoveryMarginalBaselineFiltersSkewAndKeepsTrueCorrelation(t *testing.T) {
	t.Parallel()

	const numGames = 40
	games := make([]eval.EvaluatedGame, 0, numGames)

	for i := range numGames {
		gid := fmt.Sprintf("g-%02d", i)

		// Skewed independent pair: both legs have implied prob 0.50, but each wins 28/40 (70%).
		// Joint hits = 20/40 (50%), matching empirical independence 0.70*0.70 = 49% (vs 25% naive).
		underRes := parlay.Lost
		if i < 28 {
			underRes = parlay.Won
		}
		rushRes := parlay.Lost
		if i < 20 || (i >= 28 && i < 36) {
			rushRes = parlay.Won
		}

		// True positive correlation: QB PASS_YDS OVER + WR REC_YDS OVER each win 28/40 (70%),
		// hitting together 28/40 (70%) vs empirical independence 49%.
		passRes := parlay.Lost
		recRes := parlay.Lost
		if i < 28 {
			passRes = parlay.Won
			recRes = parlay.Won
		}

		// True negative correlation: FAV SPREAD (even i, 50%) vs OPP REC_YDS OVER (odd i, 50%),
		// hitting together 0/40 (0%) vs empirical independence 25%.
		favRes := parlay.Lost
		oppRecRes := parlay.Won
		if i%2 == 0 {
			favRes = parlay.Won
			oppRecRes = parlay.Lost
		}

		games = append(games, eval.EvaluatedGame{
			Game:    analyzer.Game{ID: gid, Home: "BUF", Away: "MIA"},
			Season:  2025,
			WeekNum: 1 + (i % 16),
			Legs: []eval.EvaluatedLeg{
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 1), GameID: gid, Market: "TOTAL",
						Side: "UNDER", Line: new(44.5), Odds: -110,
					},
					Result: underRes,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 2), GameID: gid, Market: "RUSH_YDS", Team: "BUF",
						PlayerID: "rb1", PlayerName: "James Cook", Position: "RB",
						Side: "OVER", Line: new(65.5), Odds: -110,
					},
					Result: rushRes,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 3), GameID: gid, Market: "PASS_YDS", Team: "BUF",
						PlayerID: "qb1", PlayerName: "Josh Allen", Position: "QB",
						Side: "OVER", Line: new(255.5), Odds: -110,
					},
					Result: passRes,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 4), GameID: gid, Market: "REC_YDS", Team: "BUF",
						PlayerID: "wr1", PlayerName: "Khalil Shakir", Position: "WR",
						Side: "OVER", Line: new(55.5), Odds: -110,
					},
					Result: recRes,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 5), GameID: gid, Market: "SPREAD", Team: "BUF",
						Side: "TEAM", Line: new(-3.5), Odds: -110,
					},
					Result: favRes,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 6), GameID: gid, Market: "REC_YDS", Team: "MIA",
						PlayerID: "wr2", PlayerName: "Jaylen Waddle", Position: "WR",
						Side: "OVER", Line: new(60.5), Odds: -110,
					},
					Result: oppRecRes,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
			},
		})
	}

	report := eval.EvaluateSlate(eval.MarketSlate{Games: games})

	redByArch := make(map[string]eval.PairEstimate, len(report.PairDiscovery.RedCandidates()))
	for _, r := range report.PairDiscovery.RedCandidates() {
		redByArch[r.Archetype] = r
	}
	greenByArch := make(map[string]eval.PairEstimate, len(report.PairDiscovery.GreenCandidates()))
	for _, r := range report.PairDiscovery.GreenCandidates() {
		greenByArch[r.Archetype] = r
	}

	// Independent skewed pair (50% joint vs 49% marginal baseline) must NOT be flagged.
	_, skewedRed := redByArch["(rush_yds_over, total_under)"]
	_, skewedGreen := greenByArch["(rush_yds_over, total_under)"]
	assert.False(t, skewedRed, "skewed independent pair must not surface as red")
	assert.False(t, skewedGreen, "skewed independent pair must not surface as green")

	// True positive correlation surfaces with marginal baseline 49% (0.7 * 0.7).
	stack, ok := greenByArch["(pass_yds_over, same_team_rec_yds_over)"]
	require.True(t, ok, "expected true positive stack in green candidates")
	assert.InDelta(t, 70.0, stack.EmpiricalJointPct, 1e-6)
	assert.InDelta(t, 49.0, stack.ExpectedJointPct, 1e-6)
	assert.InDelta(t, 21.0, stack.LiftPct, 1e-6)
	assert.Greater(t, stack.ShrunkLiftPct, 0.0)
	assert.Less(t, stack.ShrunkLiftPct, stack.LiftPct)
	assert.Equal(t, 40, stack.Games)
	assert.InDelta(t, 50.0, stack.ChanceA.LowPct, 1e-6)
	assert.InDelta(t, 50.0, stack.ChanceA.HighPct, 1e-6)
	assert.InDelta(t, 50.0, stack.ChanceB.LowPct, 1e-6)
	assert.InDelta(t, 50.0, stack.ChanceB.HighPct, 1e-6)

	// True negative correlation surfaces with marginal baseline 25% (0.5 * 0.5).
	neg, ok := redByArch["(fav_spread, opp_rec_yds_over)"]
	require.True(t, ok, "expected true negative pair in red candidates")
	assert.InDelta(t, 0.0, neg.EmpiricalJointPct, 1e-6)
	assert.InDelta(t, 25.0, neg.ExpectedJointPct, 1e-6)
	assert.InDelta(t, -25.0, neg.LiftPct, 1e-6)
}

func TestPairEstimateRequiresMinGamesAndSkipsUnknownTeamProps(t *testing.T) {
	t.Parallel()

	// Five games with four same-team receivers each yield 30 pairs of one
	// same_team archetype but only 5 distinct games.
	const numGames = 5
	games := make([]eval.EvaluatedGame, 0, numGames)
	for gi := range numGames {
		gid := fmt.Sprintf("g-%d", gi)
		legs := make([]eval.EvaluatedLeg, 0, 5)
		for wi := range 4 {
			res := parlay.Lost
			if (gi+wi)%2 == 0 {
				res = parlay.Won
			}
			legs = append(legs, eval.EvaluatedLeg{
				GameID: gid,
				Leg: analyzer.Leg{
					ID:         int64(gi*10 + wi + 1),
					GameID:     gid,
					Market:     "REC_YDS",
					Team:       "BUF",
					PlayerID:   fmt.Sprintf("wr%d", wi),
					PlayerName: fmt.Sprintf("Receiver %d", wi),
					Position:   "WR",
					Side:       "OVER",
					Line:       new(55.5),
					Odds:       -110,
				},
				Result: res,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			})
		}
		// A prop whose team is still unknown must not join any pair.
		legs = append(legs, eval.EvaluatedLeg{
			GameID: gid,
			Leg: analyzer.Leg{
				ID:         int64(gi*10 + 9),
				GameID:     gid,
				Market:     "KICKER_PTS",
				PlayerID:   "k1",
				PlayerName: "Kicker One",
				Side:       "OVER",
				Line:       new(7.5),
				Odds:       -110,
			},
			Result: parlay.Won,
			Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
		})
		games = append(games, eval.EvaluatedGame{
			Game:    analyzer.Game{ID: gid, Home: "BUF", Away: "MIA"},
			Season:  2025,
			WeekNum: 1,
			Legs:    legs,
		})
	}
	slate := eval.MarketSlate{Games: games}

	defaults := eval.EvaluateSlate(slate)
	assert.Equal(t, eval.DefaultMinPairGames, defaults.PairDiscovery.MinGames)
	assert.Equal(t, 1, defaults.PairDiscovery.SeenArchetypes)
	assert.Zero(t, defaults.PairDiscovery.EvaluatedArchetypes)
	assert.Empty(t, defaults.PairDiscovery.Estimates)
	assert.Empty(t, defaults.PairDiscovery.GreenCandidates())

	lowered := eval.EvaluateSlateWithOptions(slate, eval.Options{
		MinPairSamples: 30,
		MinPairGames:   5,
	})
	assert.Equal(t, 5, lowered.PairDiscovery.MinGames)
	assert.Equal(t, 1, lowered.PairDiscovery.SeenArchetypes)
	require.Len(t, lowered.PairDiscovery.Estimates, 1)
	estimate := lowered.PairDiscovery.Estimates[0]
	assert.Equal(t, "(rec_yds_over, same_team_rec_yds_over)", estimate.Archetype)
	assert.Equal(t, 30, estimate.Pairs)
	assert.Equal(t, 5, estimate.Games)
	assert.NotContains(t, estimate.Archetype, "kicker")
}

func TestEvaluateSlateLinterCorrelationsYellowAndMarginalBaseline(t *testing.T) {
	t.Parallel()

	// Build 4 games with Yellow pass_vs_rush (same-team QB PASS_YDS OVER + RB RUSH_YDS OVER).
	// Implied probs are 0.50 each (naive 25%), but empirically:
	//   QB wins 3/4 (75%), RB wins 2/4 (50%), both win 2/4 (50%).
	// Empirical baseline = 0.75 * 0.50 = 37.5%, lift = +12.5%.
	outcomes := [4][2]parlay.Result{
		{parlay.Won, parlay.Won},
		{parlay.Won, parlay.Won},
		{parlay.Won, parlay.Lost},
		{parlay.Lost, parlay.Lost},
	}
	games := make([]eval.EvaluatedGame, 0, len(outcomes))
	for i, res := range outcomes {
		gid := fmt.Sprintf("g-%d", i+1)
		games = append(games, eval.EvaluatedGame{
			Game: analyzer.Game{ID: gid, Home: "BUF", Away: "MIA"},
			Legs: []eval.EvaluatedLeg{
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 1), GameID: gid, Market: "PASS_YDS", Team: "BUF",
						PlayerID: "qb1", PlayerName: "Josh Allen", Position: "QB",
						Side: "OVER", Line: new(255.5), Odds: -110,
					},
					Result: res[0],
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 2), GameID: gid, Market: "RUSH_YDS", Team: "BUF",
						PlayerID: "rb1", PlayerName: "James Cook", Position: "RB",
						Side: "OVER", Line: new(65.5), Odds: -110,
					},
					Result: res[1],
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
			},
		})
	}

	report := eval.EvaluateSlate(eval.MarketSlate{Games: games})
	var found eval.LinterCorrelationRow
	var ok bool
	for _, row := range report.LinterCorrelations {
		if row.Code == "pass_vs_rush" {
			found = row
			ok = true
			break
		}
	}
	require.True(t, ok, "expected yellow pass_vs_rush in linter correlations")
	assert.Equal(t, "yellow", found.Severity)
	assert.Equal(t, 4, found.Pairs)
	assert.Equal(t, 2, found.JointHits)
	assert.InDelta(t, 50.0, found.EmpiricalJointPct, 1e-6)
	assert.InDelta(t, 37.5, found.ExpectedJointPct, 1e-6)
	assert.InDelta(t, 12.5, found.LiftPct, 1e-6)
}

func TestEvaluateSlateLinterCorrelationsSkipsSingleLegYellow(t *testing.T) {
	t.Parallel()

	// Severe outdoor wind triggers single-leg Yellow weather_over on TOTAL OVER,
	// but not on RUSH_YDS OVER. It must not be attributed to the pair in LinterCorrelations.
	wind := 25.0
	game := eval.EvaluatedGame{
		Game: analyzer.Game{
			ID:      "g-wind",
			Home:    "BUF",
			Away:    "MIA",
			Started: false,
			Weather: &analyzer.Weather{WindMPH: wind},
		},
		Legs: []eval.EvaluatedLeg{
			{
				GameID: "g-wind",
				Leg: analyzer.Leg{
					ID: 1, GameID: "g-wind", Market: "TOTAL", Side: "OVER",
					Line: new(44.5), Odds: -110,
				},
				Result: parlay.Won,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			},
			{
				GameID: "g-wind",
				Leg: analyzer.Leg{
					ID: 2, GameID: "g-wind", Market: "RUSH_YDS", Team: "BUF",
					PlayerID: "rb1", PlayerName: "James Cook", Position: "RB",
					Side: "OVER", Line: new(65.5), Odds: -110,
				},
				Result: parlay.Won,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			},
		},
	}

	// Precondition: Lint actually fires single-leg yellow weather_over on this pair.
	var sawSingleLegWeather bool
	for _, f := range analyzer.Lint(
		[]analyzer.Leg{game.Legs[0].Leg, game.Legs[1].Leg},
		map[string]analyzer.Game{game.Game.ID: game.Game},
	) {
		if f.Code == "weather_over" && f.Severity == analyzer.LintYellow && len(f.LegIDs) == 1 {
			sawSingleLegWeather = true
		}
	}
	require.True(t, sawSingleLegWeather, "expected single-leg yellow weather_over precondition")

	report := eval.EvaluateSlate(eval.MarketSlate{Games: []eval.EvaluatedGame{game}})
	for _, row := range report.LinterCorrelations {
		assert.NotEqual(t, "weather_over", row.Code, "single-leg yellow weather_over must be skipped")
	}
}

func TestParlayGradeSummaryMathAndDeterminism(t *testing.T) {
	t.Parallel()

	// Build 2 weeks x 2 games = 4 games, where:
	// - Week 1: g1 and g2 each have a Good Price (+100, Won) SPREAD leg with 4% hold.
	//   Only 2-leg cross-game parlays are possible (1 unique 2-leg slip in Week 1),
	//   scoring A (both legs Good Price +100, 52% fair prob), winning 4.00x (+3.00 units).
	// - Week 2: g3 and g4 each have a Rip Off (-250, Lost) SPREAD leg with 10% hold.
	//   Only 1 unique 2-leg slip in Week 2, scoring F/D, losing (-1.00 units).
	makeGame := func(gid, home, away string, season, week, odds int, fairProb, hold float64, res parlay.Result) eval.EvaluatedGame {
		return eval.EvaluatedGame{
			Game: analyzer.Game{
				ID:   gid,
				Home: home,
				Away: away,
				Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
					{MarketType: "SPREAD", Team: home, Side: "TEAM"}: {FairProb: fairProb, VigPct: hold},
				},
				Quotes: map[analyzer.SharpLineKey]analyzer.MarketQuote{
					{
						MarketType: "SPREAD", Team: home, Side: "TEAM",
						HasLine:    true,
						LineScaled: -3500000,
					}: {MedianImplied: 0.52, HoldPct: hold, BookCount: 3},
				},
			},
			Season:  season,
			WeekNum: week,
			Legs: []eval.EvaluatedLeg{
				{
					GameID:      gid,
					Season:      season,
					WeekNum:     week,
					Result:      res,
					DecimalOdds: parlay.AmericanToDecimal(odds),
					HoldPct:     hold,
					Family:      eval.FamilyGameLines,
					Leg: analyzer.Leg{
						ID:     1,
						GameID: gid,
						Market: "SPREAD",
						Team:   home,
						Side:   "TEAM",
						Line:   new(-3.5),
						Odds:   odds,
					},
					Report: analyzer.LegReport{
						Hit: analyzer.HitChance{Prob: fairProb, Band: 2},
					},
				},
			},
		}
	}

	slate := eval.MarketSlate{
		Games: []eval.EvaluatedGame{
			makeGame("w1-g1", "BUF", "MIA", 2025, 1, 105, 0.52, 0.04, parlay.Won),
			makeGame("w1-g2", "KC", "BAL", 2025, 1, 105, 0.52, 0.04, parlay.Won),
			makeGame("w2-g1", "SF", "SEA", 2025, 2, -450, 0.35, 0.12, parlay.Lost),
			makeGame("w2-g2", "DET", "GB", 2025, 2, -450, 0.35, 0.12, parlay.Lost),
		},
	}

	reportA := eval.EvaluateSlate(slate)
	reportB := eval.EvaluateSlate(slate)
	assert.Equal(t, reportA.ParlayGrades, reportB.ParlayGrades, "parlay grade sampling must be deterministic")

	summary := reportA.ParlayGrades
	assert.Equal(t, 2, summary.WeeksEvaluated)
	assert.Equal(t, 4, summary.UniqueGames)
	assert.Equal(t, 2, summary.SampledSlips)
	require.Len(t, summary.Rows, 5)

	byGrade := make(map[string]eval.ParlayGradeRow, 5)
	for _, r := range summary.Rows {
		byGrade[r.Grade] = r
	}

	// Week 1 slip: +105 x +105 (2.05 * 2.05 = 4.2025x), Grade A, Won (+3.2025 units).
	gradeA := byGrade["A"]
	assert.Equal(t, 1, gradeA.Slips)
	assert.Equal(t, 1, gradeA.WonSlips)
	assert.Equal(t, 0, gradeA.LostSlips)
	assert.InDelta(t, 100.0, gradeA.HitPct, 1e-6)
	assert.InDelta(t, 4.2025, gradeA.AvgPayoutDecimal, 1e-4)
	assert.InDelta(t, 3.2025, gradeA.UnitsPL, 1e-4)
	assert.InDelta(t, 320.25, gradeA.ROIPct, 1e-2)
	assert.Equal(t, 1, gradeA.HoldSamples)
	assert.Greater(t, gradeA.AvgTicketHoldPct, 0.0)

	// Week 2 slip: -450 x -450 (1.2222 * 1.2222 = 1.4938x), heavy chalk + high hold => Grade F, Lost (-1.00 units).
	gradeF := byGrade["F"]
	assert.Equal(t, 1, gradeF.Slips)
	assert.Equal(t, 0, gradeF.WonSlips)
	assert.Equal(t, 1, gradeF.LostSlips)
	assert.InDelta(t, 0.0, gradeF.HitPct, 1e-6)
	assert.InDelta(t, 1.4938, gradeF.AvgPayoutDecimal, 1e-3)
	assert.InDelta(t, -1.0, gradeF.UnitsPL, 1e-6)
	assert.InDelta(t, -100.0, gradeF.ROIPct, 1e-6)
	assert.Equal(t, 1, gradeF.HoldSamples)
	assert.Greater(t, gradeF.AvgTicketHoldPct, gradeA.AvgTicketHoldPct)
}

func TestLoadMarketSlatePacingAndCancellation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	for _, g := range []db.Game{
		{
			ID:        "pace-g1",
			WeekID:    week1.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "MIA",
			Kickoff:   kickoff,
			Status:    db.GameFinal,
			HomeScore: new(27),
			AwayScore: new(20),
		},
		{
			ID:        "pace-g2",
			WeekID:    week1.ID,
			HomeTeam:  "KC",
			AwayTeam:  "BAL",
			Kickoff:   kickoff,
			Status:    db.GameFinal,
			HomeScore: new(24),
			AwayScore: new(21),
		},
		{
			ID:       "pace-g3",
			WeekID:   week1.ID,
			HomeTeam: "PHI",
			AwayTeam: "DAL",
			Kickoff:  kickoff.Add(3 * time.Hour),
			Status:   db.GameScheduled,
		},
	} {
		_, err = store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}

	// Pacing sleeps once per final game (2 final games * 15ms >= 25ms).
	start := time.Now()
	slate, err := eval.LoadMarketSlate(ctx, store, eval.Filter{
		Season:   2025,
		FromWeek: 1,
		ToWeek:   1,
		GamePace: 15 * time.Millisecond,
	})
	require.NoError(t, err)
	assert.Equal(t, 2, slate.Coverage.FinalGames)
	assert.GreaterOrEqual(t, time.Since(start), 25*time.Millisecond)

	// Canceling context midway through GamePace aborts promptly with context.Canceled.
	cancelCtx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	cancelStart := time.Now()
	_, err = eval.LoadMarketSlate(cancelCtx, store, eval.Filter{
		Season:   2025,
		FromWeek: 1,
		ToWeek:   1,
		GamePace: 100 * time.Millisecond,
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(cancelStart), 120*time.Millisecond)

	// Pre-canceled context exits immediately at week/game boundary.
	preCanceled, preCancel := context.WithCancel(ctx)
	preCancel()
	_, err = eval.LoadMarketSlate(preCanceled, store, eval.Filter{})
	require.ErrorIs(t, err, context.Canceled)
}
