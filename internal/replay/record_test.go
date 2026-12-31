package replay_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

type replayLeg struct {
	gameID string
	market string
	team   string
	odds   int
}

func seedSlipForGrades(
	t *testing.T,
	store *db.Store,
	group db.Group,
	user db.User,
	week db.Week,
	title string,
	result parlay.Result,
	legs []replayLeg,
) int64 {
	t.Helper()
	ctx := t.Context()

	slip, err := store.CreateSlip(ctx, group.ID, week.ID, nil, title, db.SlateScopeFullWeek, 1, []int64{user.ID})
	require.NoError(t, err)
	for i, leg := range legs {
		var gameID *string
		if leg.gameID != "" {
			gameID = &leg.gameID
		}
		row, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     user.ID,
			GameID:     gameID,
			MarketType: leg.market,
			Team:       &leg.team,
			Side:       new("TEAM"),
			Odds:       leg.odds,
			Selection:  title + " leg " + string(rune('A'+i)),
		})
		require.NoError(t, err)
		legResult := parlay.Won
		if i > 0 {
			legResult = parlay.Lost
		}
		require.NoError(t, store.SetLegResult(ctx, row.ID, legResult, user.Name))
	}
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, result, db.SlipGraded))
	return slip.ID
}

func TestBuildRecordGradesReadsReviewSlip(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "record")
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-record-1",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  time.Date(2025, 10, 5, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
	})
	require.NoError(t, err)

	seedSlipForGrades(t, store, group, user, week, "Clean", parlay.Won, []replayLeg{
		{gameID: "g-record-1", market: "ML", team: "BUF", odds: -110},
	})
	seedSlipForGrades(t, store, group, user, week, "Chalk", parlay.Lost, []replayLeg{
		{gameID: "g-record-1", market: "ML", team: "BUF", odds: -800},
	})
	conflictID := seedSlipForGrades(t, store, group, user, week, "Conflict", parlay.Lost, []replayLeg{
		{gameID: "g-record-1", market: "ML", team: "BUF", odds: -110},
		{gameID: "g-record-1", market: "ML", team: "MIA", odds: -110},
	})
	noGameID := seedSlipForGrades(t, store, group, user, week, "No game", parlay.Lost, []replayLeg{
		{market: "ML", team: "BUF", odds: -110},
	})
	estimatedHoldID := seedSlipForGrades(t, store, group, user, week, "Estimated hold", parlay.Won, []replayLeg{
		{gameID: "g-record-1", market: "PASS_YDS", team: "BUF", odds: -110},
	})

	dataset, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{GroupID: group.ID, Season: 2025})
	require.NoError(t, err)
	grades := replay.BuildRecordGrades(dataset)

	// A fair price and heavy chalk both get replayed checks; the price tags stay separate.
	require.Len(t, dataset.Weeks, 1)
	assert.Equal(t, string(analyzer.PriceTagFair), grades.Legs[dataset.Weeks[0].Slips[0].Legs[0].Leg.ID])
	assert.Equal(t, string(analyzer.PriceTagRipOff), grades.Legs[dataset.Weeks[0].Slips[1].Legs[0].Leg.ID])

	// The conflict slip's legs still get Fair Price, but the Red finding fires a callout.
	conflictSummary, ok := grades.SlipSummaries[conflictID]
	require.True(t, ok)
	assert.True(t, conflictSummary.Checked)
	assert.Equal(t, analyzer.CalloutConflict, conflictSummary.CalloutCode)
	conflictLegs := dataset.Weeks[0].Slips[2].Legs
	require.Len(t, conflictLegs, 2)
	assert.Equal(t, string(analyzer.PriceTagFair), grades.Legs[conflictLegs[0].Leg.ID])
	assert.Equal(t, string(analyzer.PriceTagFair), grades.Legs[conflictLegs[1].Leg.ID])

	// Estimated hold alone never makes a leg Rip Off or Good Price.
	estimatedLegID := dataset.Weeks[0].Slips[4].Legs[0].Leg.ID
	assert.Equal(t, string(analyzer.PriceTagFair), grades.Legs[estimatedLegID])
	assert.Equal(t, string(analyzer.PriceTagFair), grades.LegSummaries[estimatedLegID].PriceTag)
	estimatedSummary, ok := grades.SlipSummaries[estimatedHoldID]
	require.True(t, ok)
	assert.True(t, estimatedSummary.Checked)

	// A leg with no replayed game has no Value grade and an unchecked replay summary.
	noGameSummary, ok := grades.SlipSummaries[noGameID]
	require.True(t, ok)
	assert.False(t, noGameSummary.Checked)
	assert.NotContains(t, grades.Legs, dataset.Weeks[0].Slips[3].Legs[0].Leg.ID)
	noGameLegSummary := grades.LegSummaries[dataset.Weeks[0].Slips[3].Legs[0].Leg.ID]
	assert.Empty(t, noGameLegSummary.PriceTag)
	assert.Greater(t, noGameLegSummary.HitChanceProb, 0.0)
	assert.InDelta(t, parlay.ImpliedProb(-110), noGameLegSummary.HitChanceProb, 1e-6)
	assert.False(t, noGameLegSummary.NoVig)
}

func TestBuildRecordGradesPopulatesSummaries(t *testing.T) {
	t.Parallel()

	gameID := "g-summary-1"
	passLeg := analyzer.Leg{
		ID:         101,
		GameID:     gameID,
		Market:     "PASS_YDS",
		Team:       "BUF",
		PlayerName: "Josh Allen",
		Side:       "OVER",
		Line:       new(255.5),
		Odds:       -110,
	}
	recLeg := analyzer.Leg{
		ID:         102,
		GameID:     gameID,
		Market:     "REC_YDS",
		Team:       "BUF",
		PlayerName: "Khalil Shakir",
		Side:       "OVER",
		Line:       new(55.5),
		Odds:       -115,
	}
	conflictA := analyzer.Leg{
		ID:     201,
		GameID: gameID,
		Market: "ML",
		Team:   "BUF",
		Side:   "TEAM",
		Odds:   -110,
	}
	conflictB := analyzer.Leg{
		ID:     202,
		GameID: gameID,
		Market: "ML",
		Team:   "MIA",
		Side:   "TEAM",
		Odds:   -110,
	}

	passKey := analyzer.SharpLineKey{
		MarketType: "PASS_YDS",
		Team:       "BUF",
		PlayerName: "josh allen",
		Side:       "OVER",
		HasLine:    true,
		LineScaled: 255_500_000,
	}
	recKey := analyzer.SharpLineKey{
		MarketType: "REC_YDS",
		Team:       "BUF",
		PlayerName: "khalil shakir",
		Side:       "OVER",
		HasLine:    true,
		LineScaled: 55_500_000,
	}

	games := map[string]analyzer.Game{
		gameID: {
			ID:   gameID,
			Home: "BUF",
			Away: "MIA",
			SharpByLine: map[analyzer.SharpLineKey]analyzer.SharpQuote{
				passKey: {
					FairProb:  0.52,
					Tier:      1,
					BookCount: 4,
				},
			},
			Quotes: map[analyzer.SharpLineKey]analyzer.MarketQuote{
				passKey: {
					MedianImplied: 0.55,
					HoldPct:       0.05,
					BookCount:     4,
				},
				recKey: {
					MedianImplied: parlay.ImpliedProb(-115),
					HoldPct:       0.06,
					BookCount:     4,
				},
			},
		},
	}

	dataset := replay.ReplayDataset{
		Weeks: []replay.ReplayedWeek{
			{
				Season:  2025,
				WeekNum: 5,
				Games:   games,
				Slips: []replay.ReplayedSlip{
					{
						SlipID: 1,
						Result: parlay.Won,
						Legs: []replay.ReplayedLeg{
							{Leg: passLeg, Result: parlay.Won, DecimalOdds: parlay.AmericanToDecimal(passLeg.Odds)},
							{Leg: recLeg, Result: parlay.Won, DecimalOdds: parlay.AmericanToDecimal(recLeg.Odds)},
						},
					},
					{
						SlipID: 2,
						Result: parlay.Lost,
						Legs: []replay.ReplayedLeg{
							{Leg: conflictA, Result: parlay.Won, DecimalOdds: parlay.AmericanToDecimal(conflictA.Odds)},
							{
								Leg:         conflictB,
								Result:      parlay.Lost,
								DecimalOdds: parlay.AmericanToDecimal(conflictB.Odds),
							},
						},
					},
				},
			},
		},
	}

	grades := replay.BuildRecordGrades(dataset)

	greenReview := analyzer.ReviewSlip([]analyzer.Leg{passLeg, recLeg}, games)
	greenSummary, ok := grades.SlipSummaries[1]
	require.True(t, ok)
	assert.True(t, greenSummary.Checked)
	assert.Empty(t, greenSummary.CalloutCode)
	assert.InDelta(t, greenReview.Cut.Share, greenSummary.CutShare, 1e-9)
	assert.InDelta(
		t,
		analyzer.TicketHoldPct([]analyzer.Leg{passLeg, recLeg}, greenReview.Legs, games),
		greenSummary.CutShare,
		1e-9,
	)
	assert.Greater(t, greenSummary.CutShare, 0.0)
	assert.Empty(t, greenSummary.RedCodes)
	assert.Contains(t, greenSummary.GreenCodes, "pass_catch_stack")

	conflictReview := analyzer.ReviewSlip([]analyzer.Leg{conflictA, conflictB}, games)
	conflictSummary, ok := grades.SlipSummaries[2]
	require.True(t, ok)
	assert.True(t, conflictSummary.Checked)
	assert.Equal(t, analyzer.CalloutConflict, conflictSummary.CalloutCode)
	assert.InDelta(t, conflictReview.Cut.Share, conflictSummary.CutShare, 1e-9)
	assert.NotEmpty(t, conflictSummary.RedCodes)
	assert.Empty(t, conflictSummary.GreenCodes)

	passSummary, ok := grades.LegSummaries[passLeg.ID]
	require.True(t, ok)
	assert.Equal(t, string(greenReview.Legs[0].Value.Tag), passSummary.PriceTag)
	assert.Equal(t, string(analyzer.PriceTagGood), passSummary.PriceTag)
	assert.Equal(t, grades.Legs[passLeg.ID], passSummary.PriceTag)
	assert.InDelta(t, 0.52, passSummary.HitChanceProb, 1e-9)
	assert.Equal(t, greenReview.Legs[0].Hit.Band, passSummary.HitChanceBand)
	assert.True(t, passSummary.NoVig)

	recSummary, ok := grades.LegSummaries[recLeg.ID]
	require.True(t, ok)
	assert.Equal(t, string(greenReview.Legs[1].Value.Tag), recSummary.PriceTag)
	assert.Equal(t, string(analyzer.PriceTagFair), recSummary.PriceTag)
	assert.InDelta(t, greenReview.Legs[1].Hit.Prob, recSummary.HitChanceProb, 1e-9)
	assert.Equal(t, greenReview.Legs[1].Hit.Band, recSummary.HitChanceBand)
	assert.False(t, recSummary.NoVig)
}

func TestCacheGradesMatchBuildRecordGrades(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "matches")
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-match-1",
		WeekID:   week.ID,
		HomeTeam: "KC",
		AwayTeam: "BAL",
		Kickoff:  time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
	})
	require.NoError(t, err)
	slipID := seedSlipForGrades(t, store, group, user, week, "Match", parlay.Won, []replayLeg{
		{gameID: "g-match-1", market: "ML", team: "KC", odds: -150},
	})

	dataset, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{GroupID: group.ID, Season: 2025})
	require.NoError(t, err)
	want := replay.BuildRecordGrades(dataset)

	got, err := replay.NewCache().GetOrCompute(ctx, store, group.ID, 2025)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	summary, ok := got.SlipSummaries[slipID]
	require.True(t, ok)
	assert.True(t, summary.Checked)
}

func TestBuildRecordGradesBloatAndHighHold(t *testing.T) {
	t.Parallel()

	const gameID = "g-bloat-hold"
	highHoldKey := analyzer.SharpLineKey{
		MarketType: "PASS_YDS",
		PlayerName: "josh allen",
		Side:       "OVER",
		HasLine:    true,
		LineScaled: 250_500_000,
	}
	lowHoldKey := analyzer.SharpLineKey{
		MarketType: "ML",
		Team:       "BUF",
		Side:       "TEAM",
	}

	games := map[string]analyzer.Game{
		gameID: {
			ID:   gameID,
			Home: "BUF",
			Away: "MIA",
			Quotes: map[analyzer.SharpLineKey]analyzer.MarketQuote{
				highHoldKey: {
					MedianImplied: parlay.ImpliedProb(-120),
					HoldPct:       0.09,
					BookCount:     4,
				},
				lowHoldKey: {
					MedianImplied: parlay.ImpliedProb(-350),
					HoldPct:       0.045,
					BookCount:     4,
				},
			},
		},
	}

	bloatedLegs := make([]replay.ReplayedLeg, 0, 7)
	for i := range 7 {
		leg := analyzer.Leg{
			ID:     int64(100 + i),
			GameID: gameID,
			Market: "ML",
			Team:   "BUF",
			Side:   "TEAM",
			Odds:   -350,
		}
		bloatedLegs = append(bloatedLegs, replay.ReplayedLeg{
			Leg:         leg,
			Result:      parlay.Lost,
			DecimalOdds: parlay.AmericanToDecimal(leg.Odds),
		})
	}
	highHoldLeg := analyzer.Leg{
		ID:         201,
		GameID:     gameID,
		Market:     "PASS_YDS",
		PlayerName: "Josh Allen",
		Side:       "OVER",
		Line:       new(250.5),
		Odds:       -120,
	}

	grades := replay.BuildRecordGrades(replay.ReplayDataset{
		Weeks: []replay.ReplayedWeek{
			{
				Season:  2025,
				WeekNum: 6,
				Games:   games,
				Slips: []replay.ReplayedSlip{
					{
						SlipID: 10,
						Result: parlay.Lost,
						Legs:   bloatedLegs,
					},
					{
						SlipID: 11,
						Result: parlay.Lost,
						Legs: []replay.ReplayedLeg{
							{
								Leg:         highHoldLeg,
								Result:      parlay.Lost,
								DecimalOdds: parlay.AmericanToDecimal(highHoldLeg.Odds),
							},
						},
					},
				},
			},
		},
	})

	bloatSummary, ok := grades.SlipSummaries[10]
	require.True(t, ok)
	assert.True(t, bloatSummary.HasBloat)
	assert.Zero(t, bloatSummary.HighHoldLegs)

	holdSummary, ok := grades.SlipSummaries[11]
	require.True(t, ok)
	assert.False(t, holdSummary.HasBloat)
	assert.Equal(t, 1, holdSummary.HighHoldLegs)
}

func TestRecordGradesLegHitPrefersReplayAndFallsBackToImplied(t *testing.T) {
	t.Parallel()

	grades := replay.RecordGrades{
		LegSummaries: map[int64]replay.LegReviewSummary{
			7: {HitChanceProb: 0.58, NoVig: true},
		},
	}

	replayed := grades.LegHit(db.Leg{ID: 7, Odds: 150})
	assert.Equal(t, "58%", replayed.Percent)
	assert.True(t, replayed.NoVig)

	fallback := grades.LegHit(db.Leg{ID: 8, Odds: -110})
	assert.Equal(t, "52%", fallback.Percent)
	assert.False(t, fallback.NoVig)
}
