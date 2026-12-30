package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/research"
)

func TestSparklinePoints(t *testing.T) {
	t.Parallel()

	assert.Empty(t, sparklinePoints(nil), "missing series draws nothing")
	assert.Empty(t, sparklinePoints([]float64{4}), "single point draws nothing")
	assert.Empty(t, sparklinePoints([]float64{4, 4, 4}), "flat series draws nothing")
	assert.Equal(t,
		"0,16 24,8 48,0",
		sparklinePoints([]float64{0, 5, 10}),
	)
	assert.Equal(t,
		"0,0 48,16",
		sparklinePoints([]float64{10, 0}),
	)
}

func TestMapCorrelatedOverlayView(t *testing.T) {
	t.Parallel()

	value := func(v float64) *float64 { return &v }
	stat := research.CorrelatedStat{
		Key: "snap_pct",
		Values: []research.CorrelatedValue{
			{Value: value(0.40), Display: "40%"},
			{Value: value(0.60), Display: "60%"},
			{Value: value(0.80), Display: "80%"},
			{Value: value(1.00), Display: "100%"},
			{Value: value(0.90), Display: "90%"},
		},
	}
	overlay := mapCorrelatedOverlayView(stat)
	require.NotNil(t, overlay)
	assert.Equal(t, "snap_pct", overlay.Key)
	assert.Equal(t, "10,100 30,67 50,33 70,0 90,17", overlay.Points)
	require.Len(t, overlay.Dots, 5)
	assert.Equal(t, CorrelatedOverlayDotView{X: 10, Y: 100, Display: "40%"}, overlay.Dots[0])
	assert.Equal(t, CorrelatedOverlayDotView{X: 70, Y: 0, Display: "100%"}, overlay.Dots[3])
}

func TestMapCorrelatedOverlayViewSkipsMissingAndFlatSeries(t *testing.T) {
	t.Parallel()

	value := func(v float64) *float64 { return &v }
	withGap := research.CorrelatedStat{
		Key: "targets",
		Values: []research.CorrelatedValue{
			{Value: value(2), Display: "2"},
			{},
			{Value: value(6), Display: "6"},
			{Value: value(10), Display: "10"},
			{Value: value(10), Display: "10"},
		},
	}
	overlay := mapCorrelatedOverlayView(withGap)
	require.NotNil(t, overlay)
	assert.Equal(t, "10,100 50,50 70,0 90,0", overlay.Points)
	require.Len(t, overlay.Dots, 4)
	assert.Equal(t, "2", overlay.Dots[0].Display)
	assert.Equal(t, "6", overlay.Dots[1].Display)

	assert.Nil(t, mapCorrelatedOverlayView(research.CorrelatedStat{
		Key: "short",
		Values: []research.CorrelatedValue{
			{},
			{Value: value(4), Display: "4"},
		},
	}), "fewer than two present values draws nothing")
	assert.Nil(t, mapCorrelatedOverlayView(research.CorrelatedStat{
		Key: "flat",
		Values: []research.CorrelatedValue{
			{Value: value(4), Display: "4"},
			{Value: value(4), Display: "4"},
			{Value: value(4), Display: "4"},
		},
	}), "flat series draws nothing")
	assert.Nil(t, mapCorrelatedOverlayView(research.CorrelatedStat{Key: "empty"}))
}

func TestMapPlayerResearchViewSparklinesAndOverlays(t *testing.T) {
	t.Parallel()

	low, high := 0.70, 0.80
	view := mapPlayerResearchView(&research.PlayerReport{
		AthleteID: "p1",
		Name:      "Player One",
		UsageTiles: []research.UsageTile{
			{Label: "Snap % (L3)", Value: "80%", TermSlug: "snap-share", Sparkline: []float64{0.70, 0.80}},
			{Label: "Opp Def", Value: "#4 vs BAL"},
		},
		CorrelatedStats: []research.CorrelatedStat{
			{
				Key:   "snap_pct",
				Label: "Snap %",
				Values: []research.CorrelatedValue{
					{Value: &low, Display: "70%"},
					{Value: &high, Display: "80%"},
				},
			},
		},
	}, false)
	require.Len(t, view.UsageTiles, 2)
	assert.Equal(t, "0,16 48,0", view.UsageTiles[0].SparklinePoints)
	assert.Equal(t, "snap-share", view.UsageTiles[0].TermSlug)
	assert.Empty(t, view.UsageTiles[1].SparklinePoints, "tiles without a series have no points")
	assert.Empty(t, view.UsageTiles[1].TermSlug)
	require.Len(t, view.CorrelatedStats, 1)
	require.NotNil(t, view.CorrelatedStats[0].Overlay)
	assert.Equal(t, "25,100 75,0", view.CorrelatedStats[0].Overlay.Points)
}
