package analyzer_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// componentPoints returns one row's points, or fails when the row is missing.
func componentPoints(t *testing.T, components []analyzer.GradeComponent, key string) int {
	t.Helper()
	for _, c := range components {
		if c.Key == key {
			return c.Points
		}
	}
	require.FailNowf(t, "missing component", "no %q row in %v", key, components)
	return 0
}

// TestReachOrderAtTheSameHitChance keeps the ordering the build needs: two
// lottery tickets with the same chance to hit score differently when one is
// built better, and a better build never scores lower.
func TestReachOrderAtTheSameHitChance(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	badLegs, badGames := mathTableSlip(6, -110, 0.5)
	goodLegs, goodGames := mathTableSlip(6, 150, 0.5)
	bad := v2.EvaluateSlip(badLegs, badGames, nil).Grade
	good := v2.EvaluateSlip(goodLegs, goodGames, nil).Grade

	require.InDelta(t, bad.CalibratedProb, good.CalibratedProb, 1e-12, "both tickets take the same shot")
	assert.Equal(t, analyzer.ReachLottery, bad.Reach.Key)
	assert.Greater(t, good.Score, bad.Score, "the better build must score higher at the same hit chance")
	assert.Equal(t, "C", bad.Letter)

	// Sweeping the price at a fixed chance never inverts the order: Reach is a
	// function of the chance, so only the build moves the score.
	prev := -1
	for _, odds := range []int{-150, -110, 100, 150, 200} {
		legs, games := mathTableSlip(6, odds, 0.5)
		score := v2.EvaluateSlip(legs, games, nil).Grade.Score
		assert.GreaterOrEqual(t, score, prev, "a shorter price must never score higher at %d", odds)
		prev = score
	}
}

// TestReachHasNoCliffs sweeps the price and the hit chance across the old reach
// band edges. Reach is a continuous curve now, so no one step may drop more
// than a point.
func TestReachHasNoCliffs(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	t.Run("odds from -220 to -240", func(t *testing.T) {
		t.Parallel()

		prev := 0
		for i, odds := 0, -220; odds >= -240; i, odds = i+1, odds-1 {
			legs, games := mathTableSlip(1, odds, 0.60)
			score := v2.EvaluateSlip(legs, games, nil).Grade.Score
			if i > 0 {
				assert.LessOrEqual(t, absInt(score-prev), 1, "odds %d moved the score by more than a point", odds)
			}
			prev = score
		}
	})

	for _, sweep := range []struct {
		name string
		from float64
		to   float64
		step float64
	}{
		{name: "10.5% down to 9.5%", from: 0.105, to: 0.095, step: -0.0005},
		{name: "2.1% down to 1.9%", from: 0.021, to: 0.019, step: -0.0001},
	} {
		t.Run(sweep.name, func(t *testing.T) {
			t.Parallel()

			prev := 0
			for i := 0; ; i++ {
				joint := sweep.from + float64(i)*sweep.step
				if sweep.step < 0 && joint < sweep.to {
					break
				}
				legs, games := mathTableSlip(2, -110, math.Sqrt(joint))
				score := v2.EvaluateSlip(legs, games, nil).Grade.Score
				if i > 0 {
					assert.LessOrEqual(
						t,
						absInt(score-prev),
						1,
						"joint %.4f moved the score by more than a point",
						joint,
					)
				}
				prev = score
			}
		})
	}
}

// TestSingleGradeOnSlip checks the one-grade model: a graded leg on a 2+ leg
// slip reports the in-context grade, while ScoreLeg keeps the standalone grade.
func TestSingleGradeOnSlip(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	t.Run("realistic cross-game legs match their standalone grade", func(t *testing.T) {
		t.Parallel()

		legs, games := mathTableSlip(2, -110, 0.5)
		eval := v2.EvaluateSlip(legs, games, nil).Grade
		require.InDelta(t, 0.25, eval.CalibratedProb, 1e-12, "a two-leg coin flip is exactly free reach")

		for i := range legs {
			standalone := v2.ScoreLeg(legs[i], games, nil)
			require.NotNil(t, eval.LegGrades[i].Fit)
			assert.Equal(t, standalone.Letter, eval.LegGrades[i].Letter)
			assert.Equal(t, standalone.Score, eval.LegGrades[i].Score)
			assert.Equal(t, eval.LegGrades[i].Score, sumPoints(eval.LegGrades[i].Breakdown))
		}
	})

	t.Run("a longer ticket grades the leg in context", func(t *testing.T) {
		t.Parallel()

		legs, games := mathTableSlip(4, -110, 0.5)
		eval := v2.EvaluateSlip(legs, games, nil).Grade
		standalone := v2.ScoreLeg(legs[0], games, nil)

		grade := eval.LegGrades[0]
		require.NotNil(t, grade.Fit)
		assert.Less(t, grade.Score, standalone.Score, "the slot costs reach on a 6% ticket")
		assert.Equal(t, grade.Score, sumPoints(grade.Breakdown))
		assert.Negative(t, componentPoints(t, grade.Breakdown, analyzer.ComponentKeyReach))
		assert.Equal(t, standalone.Score, sumPoints(standalone.Breakdown), "ScoreLeg stays standalone")
	})
}

// TestWeek12ReachKeepsTheTicketOutOfA reproduces the Week 12 shape: a six-leg
// ticket whose price alone builds an A. The reach charge must land it a B.
func TestWeek12ReachKeepsTheTicketOutOfA(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games := mathTableSlip(6, 150, 0.58)

	grade := v2.EvaluateSlip(legs, games, nil).Grade

	assert.InDelta(t, 0.0381, grade.CalibratedProb, 0.0005, "the six-leg ticket sits near 4%")
	assert.Equal(t, analyzer.ReachLongShot, grade.Reach.Key)
	assert.Equal(t, 92, componentPoints(t, grade.Breakdown, analyzer.ComponentKeyPriceEfficiency))
	assert.LessOrEqual(t, componentPoints(t, grade.Breakdown, analyzer.ComponentKeyReach), -8)
	assert.Equal(t, 84, grade.Score)
	assert.Equal(t, "B", grade.Letter, "the reach charge keeps the ticket out of the A band")
	assert.Equal(t, grade.Score, sumPoints(grade.Breakdown))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
