package web

import (
	"math"
	"strings"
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

func TestNewChanceWaterfallViewZeroToSixLegs(t *testing.T) {
	t.Parallel()

	empty := newChanceWaterfallView(analyzer.ChanceBreakdown{})
	assert.False(t, empty.Show)
	assert.Empty(t, empty.Nodes)

	one := newChanceWaterfallView(analyzer.ChanceBreakdown{
		Steps: []analyzer.ChanceStep{
			{LegID: 1, Label: "KC -3.5", LegProb: 0.55, CumulativeProb: 0.55, DropRatio: 0.45, Band: 2},
		},
		FairCombinedProb:    0.55,
		ImpliedCombinedProb: 0.5238,
		CombinedBand:        2,
	})
	assert.True(t, one.Show)
	require.Len(t, one.Nodes, 1)
	assert.InDelta(t, 312.0, one.Nodes[0].X, 1e-9)
	assert.InDelta(t, 8.0+(1.0-0.55)*72.0, one.Nodes[0].Y, 1e-9)
	assert.Equal(t, "KC -3.5", one.Nodes[0].ShortLabel)
	assert.True(t, strings.HasPrefix(one.LinePoints, "8.0,8.0 "))
	assert.True(t, strings.HasPrefix(one.AreaPoints, "8.0,80.0 8.0,8.0 "))
	assert.True(t, strings.HasSuffix(one.AreaPoints, "312.0,80.0"))

	four := newChanceWaterfallView(analyzer.ChanceBreakdown{
		Steps: []analyzer.ChanceStep{
			{LegID: 1, Label: "Very Long Player Name Over 55.5", LegProb: 0.6, CumulativeProb: 0.6, Band: 2},
			{LegID: 2, Label: "BUF ML", LegProb: 0.7, CumulativeProb: 0.42, Band: 3},
			{LegID: 3, Label: "Kelce TD", LegProb: 0.3, CumulativeProb: 0.126, Band: 4, IsSteepest: true},
			{LegID: 4, Label: "", LegProb: 0.5, CumulativeProb: 0.063, Band: 4},
		},
		FairCombinedProb:    0.063,
		ImpliedCombinedProb: 0.081,
		CombinedBand:        4,
		HasVigDrag:          true,
		VigNote:             "Fair 6% · Book implied 8%",
		SteepestNote:        "Kelce TD (+230) drops the ticket from 42% to 13%.",
		RedCount:            1,
		GreenCount:          2,
	})
	require.Len(t, four.Nodes, 4)
	assert.Equal(t, "Very Long P…", four.Nodes[0].ShortLabel)
	assert.Equal(t, "L4", four.Nodes[3].ShortLabel)
	assert.True(t, four.Nodes[2].IsSteepest)
	assert.Equal(t, "6.3%", four.CombinedPercent)
	assert.Equal(t, "8.1%", four.ImpliedPercent)
	assert.True(t, four.HasVigDrag)
	assert.Equal(t, 1, four.RedCount)
	assert.Equal(t, 2, four.GreenCount)

	six := newChanceWaterfallView(analyzer.ChanceBreakdown{
		Steps: []analyzer.ChanceStep{
			{LegID: 1, Label: "Leg A", CumulativeProb: 0.65, Band: 1},
			{LegID: 2, Label: "Leg B", CumulativeProb: 0.42, Band: 3},
			{LegID: 3, Label: "Leg C", CumulativeProb: 0.25, Band: 3},
			{LegID: 4, Label: "Leg D", CumulativeProb: 0.14, Band: 4},
			{LegID: 5, Label: "Leg E", CumulativeProb: 0.08, Band: 4},
			{LegID: 6, Label: "Leg F", CumulativeProb: 0.04, Band: 4, IsSteepest: true},
		},
		FairCombinedProb: 0.04,
		CombinedBand:     4,
	})
	require.Len(t, six.Nodes, 6)
	for i, node := range six.Nodes {
		assert.Equal(t, i+1, node.Index)
		assert.Equal(t, "L"+string(rune('1'+i)), node.ShortLabel)
	}
	assert.InDelta(t, 312.0, six.Nodes[5].X, 1e-9)
}
