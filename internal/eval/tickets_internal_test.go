package eval

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const ticketFixtureGames = 48

func ticketFixtureSlate(t *testing.T, outcomes func(gameIdx, legIdx int) parlay.Result) MarketSlate {
	t.Helper()
	const legsPerGame = 6
	games := make([]EvaluatedGame, 0, ticketFixtureGames)
	for gi := range ticketFixtureGames {
		gid := fmt.Sprintf("g-%02d", gi)
		legs := make([]EvaluatedLeg, 0, legsPerGame)
		for li := range legsPerGame {
			legs = append(legs, EvaluatedLeg{
				GameID:      gid,
				Season:      2025,
				WeekNum:     1,
				Result:      outcomes(gi, li),
				DecimalOdds: parlay.AmericanToDecimal(-110),
				Family:      FamilyYardageReceptions,
				Leg: analyzer.Leg{
					ID:         int64(gi*10 + li + 1),
					GameID:     gid,
					Market:     "REC_YDS",
					Team:       "BUF",
					PlayerID:   fmt.Sprintf("wr-%d-%d", gi, li),
					PlayerName: fmt.Sprintf("Receiver %d %d", gi, li),
					Position:   "WR",
					Side:       "UNDER",
					Line:       new(55.5),
					Odds:       -110,
				},
				Report: analyzer.LegReport{
					Hit:   analyzer.HitChance{Prob: 0.50, Band: 2},
					Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 90},
				},
			})
		}
		games = append(games, EvaluatedGame{
			Game:    analyzer.Game{ID: gid, Home: "BUF", Away: "MIA"},
			Season:  2025,
			WeekNum: 1,
			Legs:    legs,
		})
	}
	return MarketSlate{Games: games}
}

func independentSkewOutcomes() func(gameIdx, legIdx int) parlay.Result {
	// Each leg wins 3 of 4 games so every marginal stays at 75%, while the
	// columns are shuffled independently so legs inside a game stay independent.
	//nolint:gosec // Fixed-seed PRNG makes the test fixture deterministic.
	rng := rand.New(rand.NewPCG(7, 7))
	next := make(map[[2]int]parlay.Result)
	for li := range 6 {
		wins := make([]bool, ticketFixtureGames)
		for gi := range ticketFixtureGames * 3 / 4 {
			wins[gi] = true
		}
		rng.Shuffle(len(wins), func(i, j int) { wins[i], wins[j] = wins[j], wins[i] })
		for gi := range ticketFixtureGames {
			res := parlay.Lost
			if wins[gi] {
				res = parlay.Won
			}
			next[[2]int{gi, li}] = res
		}
	}
	return func(gameIdx, legIdx int) parlay.Result {
		return next[[2]int{gameIdx, legIdx}]
	}
}

func tiedSkewOutcomes(gameIdx, _ int) parlay.Result {
	if gameIdx%4 != 0 {
		return parlay.Won
	}
	return parlay.Lost
}

func findTicketRow(t *testing.T, calibration TicketCalibration, lean, size string) TicketCalibrationRow {
	t.Helper()
	for _, row := range calibration.Rows {
		if row.Lean == lean && row.Size == size {
			return row
		}
	}
	t.Fatalf("missing ticket calibration row lean=%s size=%s", lean, size)
	return TicketCalibrationRow{}
}

func TestTicketCalibrationSkewedIndependentAndDeterministic(t *testing.T) {
	t.Parallel()

	slate := ticketFixtureSlate(t, independentSkewOutcomes())
	reportA := EvaluateSlate(slate)
	reportB := EvaluateSlate(slate)

	assert.Equal(t, reportA.TicketCalibration, reportB.TicketCalibration)
	dataA, err := json.Marshal(reportA)
	require.NoError(t, err)
	dataB, err := json.Marshal(reportB)
	require.NoError(t, err)
	assert.Equal(t, string(dataA), string(dataB), "two runs must emit identical JSON")

	calibration := reportA.TicketCalibration
	assert.Equal(t, 1, calibration.WeeksEvaluated)
	require.Len(t, calibration.Rows, 6)
	require.Len(t, calibration.Buckets, 30)

	for _, size := range []string{"2-3", "4-6"} {
		row := findTicketRow(t, calibration, ticketLeanUnder, size)
		require.True(t, row.Same.Enough, "under %s same-game gap should have enough data", size)
		require.True(t, row.Cross.Enough, "under %s cross-game gap should have enough data", size)
		require.True(t, row.Enough, "under %s excess should have enough data", size)
		assert.Greater(t, row.Same.GapPct, 10.0)
		assert.Greater(t, row.Cross.GapPct, 10.0)
		assert.InDelta(t, row.Same.GapPct, row.Cross.GapPct, 8.0,
			"independent legs should gap the same way within and across games")
		assert.LessOrEqual(t, row.ExcessLow, 0.0, "excess interval should cover zero")
		assert.GreaterOrEqual(t, row.ExcessHigh, 0.0, "excess interval should cover zero")
	}

	for _, row := range calibration.Rows {
		if row.Lean != ticketLeanUnder {
			assert.Zero(t, row.Same.Tickets, "all-Under fixture should not fill over or mixed rows")
		}
	}

	var foundBucket bool
	for _, bucket := range calibration.Buckets {
		if bucket.Lean == ticketLeanUnder && bucket.Scope == ticketScopeSame && bucket.Label == "10–20%" {
			foundBucket = true
			assert.Positive(t, bucket.Gap.Tickets)
		}
	}
	assert.True(t, foundBucket, "expected under/same 10–20% chance bucket")
}

func TestTicketCalibrationTiedLegsRaiseSameGameExcessOnly(t *testing.T) {
	t.Parallel()

	independent := EvaluateSlate(
		ticketFixtureSlate(t, independentSkewOutcomes()),
	).TicketCalibration
	tied := EvaluateSlate(ticketFixtureSlate(t, tiedSkewOutcomes)).TicketCalibration

	for _, size := range []string{"2-3", "4-6"} {
		indepRow := findTicketRow(t, independent, ticketLeanUnder, size)
		tiedRow := findTicketRow(t, tied, ticketLeanUnder, size)
		require.True(t, tiedRow.Enough, "tied under %s row should have enough data", size)
		assert.Greater(t, tiedRow.Same.GapPct, indepRow.Same.GapPct+10.0,
			"tying legs inside a game should raise the same-game gap")
		assert.Greater(t, tiedRow.ExcessPct, 0.0)
		assert.Greater(t, tiedRow.ExcessLow, 0.0, "tied excess interval should clear zero")
		assert.InDelta(t, indepRow.Cross.GapPct, tiedRow.Cross.GapPct, 6.0,
			"tying legs inside a game should not move the cross-game gap")
		assert.Less(t, tiedRow.Cross.GapPct, tiedRow.Same.GapPct)
	}
}

func TestTicketCalibrationLeavesParlayGradesUnchanged(t *testing.T) {
	t.Parallel()

	makeGame := func(gid string, week int, res parlay.Result) EvaluatedGame {
		return EvaluatedGame{
			Game:    analyzer.Game{ID: gid, Home: "BUF", Away: "MIA"},
			Season:  2025,
			WeekNum: week,
			Legs: []EvaluatedLeg{
				{
					GameID:      gid,
					Season:      2025,
					WeekNum:     week,
					Result:      res,
					DecimalOdds: parlay.AmericanToDecimal(-110),
					HoldPct:     0.04,
					Family:      FamilyGameLines,
					Leg: analyzer.Leg{
						ID:     1,
						GameID: gid,
						Market: "SPREAD",
						Team:   "BUF",
						Side:   "TEAM",
						Line:   new(-3.5),
						Odds:   -110,
					},
					Report: analyzer.LegReport{
						LegID: 1,
						Hit:   analyzer.HitChance{Prob: 0.52, Band: 2},
						Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 90},
					},
				},
				{
					GameID:      gid,
					Season:      2025,
					WeekNum:     week,
					Result:      res,
					DecimalOdds: parlay.AmericanToDecimal(-110),
					HoldPct:     0.04,
					Family:      FamilyGameLines,
					Leg: analyzer.Leg{
						ID:     2,
						GameID: gid,
						Market: "TOTAL",
						Side:   "UNDER",
						Line:   new(44.5),
						Odds:   -110,
					},
					Report: analyzer.LegReport{
						LegID: 2,
						Hit:   analyzer.HitChance{Prob: 0.50, Band: 2},
						Value: analyzer.ValueGrade{Tag: analyzer.PriceTagFair, Score: 86},
					},
				},
			},
		}
	}

	slate := MarketSlate{
		Games: []EvaluatedGame{
			makeGame("w1-g1", 1, parlay.Won),
			makeGame("w1-g2", 1, parlay.Won),
			makeGame("w2-g1", 2, parlay.Lost),
			makeGame("w2-g2", 2, parlay.Lost),
		},
	}

	want, err := buildParlayGradeSummaryCtx(t.Context(), slate)
	require.NoError(t, err)
	require.Positive(t, want.SampledSlips)

	report, err := EvaluateSlateWithContext(t.Context(), slate, Options{})
	require.NoError(t, err)
	assert.Equal(t, want, report.ParlayGrades, "ticket sampling must not move the Parlay grade sample")
	assert.Equal(t, 2, report.TicketCalibration.WeeksEvaluated)
}
