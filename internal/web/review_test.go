package web

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func TestHitChanceViewPercentages(t *testing.T) {
	t.Parallel()

	view := hitChanceView(analyzer.HitChance{
		Prob:        0.5238,
		Percent:     "52%",
		Band:        2,
		PayoutShare: 0.347,
	})
	assert.True(t, view.Has)
	assert.InDelta(t, 52.4, view.ProbPct, 1e-9)
	assert.InDelta(t, 34.7, view.PayoutSharePct, 1e-9)

	unpriced := hitChanceView(analyzer.HitChance{})
	assert.False(t, unpriced.Has)
	assert.Zero(t, unpriced.ProbPct)
	assert.Zero(t, unpriced.PayoutSharePct)

	clamped := hitChanceView(analyzer.HitChance{
		Prob:        math.NaN(),
		PayoutShare: 1.5,
	})
	assert.Zero(t, clamped.ProbPct)
	assert.InDelta(t, 100.0, clamped.PayoutSharePct, 1e-9)
}

func TestNewSlipQuadrantViewZeroAndOneLeg(t *testing.T) {
	t.Parallel()

	empty := newSlipQuadrantView(analyzer.ChanceBreakdown{})
	assert.False(t, empty.Show)
	assert.Empty(t, empty.Dots)

	one := newSlipQuadrantView(analyzer.ChanceBreakdown{
		Steps: []analyzer.ChanceStep{
			{LegID: 1, Label: "KC -3.5", LegProb: 0.55, Band: 2, PriceScore: 0, PayoutShare: 1.0},
		},
		FairCombinedProb:    0.55,
		ImpliedCombinedProb: 0.5238,
		CombinedBand:        2,
		Compounding: []analyzer.CompoundingStep{
			{Count: 1, Prob: 0.55, Percent: "55%", Band: 2, Current: true},
		},
	})
	assert.True(t, one.Show)
	require.Len(t, one.Dots, 1)
	assert.Equal(t, 1, one.Dots[0].Index)
	assert.InDelta(t, quadrantSingleR, one.Dots[0].R, 1e-9)
	assert.InDelta(t, one.MidlineY, one.Dots[0].Y, 1e-9, "ungraded leg should plot on 86 midline")
	assert.Greater(t, one.Dots[0].X, one.MidlineX, "55% leg should plot right of 50% midline")
	require.Len(t, one.Compounding, 1)
	assert.Equal(t, "55%", one.CombinedPercent)
	assert.Equal(t, "52%", one.ImpliedPercent)
}

func TestNewSlipQuadrantViewFourQuadrantsAndScaling(t *testing.T) {
	t.Parallel()

	view := newSlipQuadrantView(analyzer.ChanceBreakdown{
		Steps: []analyzer.ChanceStep{
			{LegID: 1, Label: "Long shot", LegProb: 0.25, Band: 4, PriceScore: 91, PayoutShare: 0.60, HasRedLint: true},
			{LegID: 2, Label: "Anchor", LegProb: 0.72, Band: 1, PriceScore: 90, PayoutShare: 0.15},
			{LegID: 3, Label: "Trap", LegProb: 0.28, Band: 4, PriceScore: 80, PayoutShare: 0.20},
			{LegID: 4, Label: "Chalk", LegProb: 0.80, Band: 1, PriceScore: 81, PayoutShare: 0.05},
		},
		FairCombinedProb:    0.04,
		ImpliedCombinedProb: 0.06,
		CombinedBand:        4,
		HasVigDrag:          true,
		VigNote:             "Fair 4% · Book implied 6%",
		Takeaway:            "Chalk adds 5% of the payout while still carrying 20% bust risk.",
		RedCount:            1,
		GreenCount:          2,
	})
	require.Len(t, view.Dots, 4)

	// Top-left: Live long shot.
	assert.Less(t, view.Dots[0].X, view.MidlineX)
	assert.Less(t, view.Dots[0].Y, view.MidlineY)
	assert.True(t, view.Dots[0].HasRedLint)
	assert.InDelta(t, view.Dots[0].R+quadrantRingOffset, view.Dots[0].RingR, 1e-9)

	// Top-right: Solid anchor.
	assert.Greater(t, view.Dots[1].X, view.MidlineX)
	assert.Less(t, view.Dots[1].Y, view.MidlineY)

	// Bottom-left: Trap leg.
	assert.Less(t, view.Dots[2].X, view.MidlineX)
	assert.Greater(t, view.Dots[2].Y, view.MidlineY)

	// Bottom-right: Chalk tax.
	assert.Greater(t, view.Dots[3].X, view.MidlineX)
	assert.Greater(t, view.Dots[3].Y, view.MidlineY)

	// Radius scales monotonically with PayoutShare.
	assert.Greater(t, view.Dots[0].R, view.Dots[2].R)
	assert.Greater(t, view.Dots[2].R, view.Dots[3].R)

	assert.True(t, view.HasVigDrag)
	assert.Equal(t, 1, view.RedCount)
	assert.Equal(t, 2, view.GreenCount)
	assert.Contains(t, view.Takeaway, "Chalk adds 5%")
}

func TestNewSlipQuadrantViewIdenticalCoordinatesSeparate(t *testing.T) {
	t.Parallel()

	for _, count := range []int{3, 6} {
		steps := make([]analyzer.ChanceStep, count)
		for i := range steps {
			steps[i] = analyzer.ChanceStep{
				LegID:       int64(i + 1),
				Label:       "Leg",
				LegProb:     0.5238,
				Band:        2,
				PriceScore:  86,
				PayoutShare: 1.0 / float64(count),
			}
		}
		view := newSlipQuadrantView(analyzer.ChanceBreakdown{
			Steps:            steps,
			FairCombinedProb: 0.12,
			CombinedBand:     3,
		})
		require.Len(t, view.Dots, count)
		for i, dot := range view.Dots {
			assert.Equal(t, i+1, dot.Index)
			assert.GreaterOrEqual(t, dot.X, quadrantLeft+dot.R-1e-9)
			assert.LessOrEqual(t, dot.X, quadrantRight-dot.R+1e-9)
			assert.GreaterOrEqual(t, dot.Y, quadrantTop+dot.R-1e-9)
			assert.LessOrEqual(t, dot.Y, quadrantBottom-dot.R+1e-9)
			for j := i + 1; j < len(view.Dots); j++ {
				other := view.Dots[j]
				dist := math.Hypot(other.X-dot.X, other.Y-dot.Y)
				assert.GreaterOrEqual(t, dist, dot.R+other.R-1e-6, "dots %d and %d overlapped (count=%d)", i, j, count)
			}
		}
	}
}
