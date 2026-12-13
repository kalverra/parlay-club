package progress

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSlipChartMinimumPoints(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)

	empty := BuildSlipChart(0.25, nil, nil)
	assert.False(t, empty.Show)

	one := BuildSlipChart(0.25, []ProbPoint{
		{RecordedAt: base, Prob: 0.25, State: StateScheduled},
	}, nil)
	assert.False(t, one.Show)
}

func TestBuildSlipChartAutoScaleAndGeometry(t *testing.T) {
	t.Parallel()

	est := time.FixedZone("EST", -5*3600)
	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, est)

	tests := []struct {
		name        string
		preGame     float64
		probs       []float64
		lastState   State
		lastClock   string
		wantAutoMax int
		wantEndLbl  string
	}{
		{
			name:        "longshot stays in 25 pct ceiling",
			preGame:     0.08,
			probs:       []float64{0.08, 0.14, 0.20},
			lastState:   StateLive,
			lastClock:   "Q2 4:10",
			wantAutoMax: 25,
			wantEndLbl:  "Now",
		},
		{
			name:        "mid parlay 12 to 34 pct uses 50 pct ceiling",
			preGame:     0.12,
			probs:       []float64{0.12, 0.22, 0.34},
			lastState:   StateLive,
			lastClock:   "Q3 8:00",
			wantAutoMax: 50,
			wantEndLbl:  "Now",
		},
		{
			name:        "strong parlay peaking at 55 pct uses 75 pct ceiling",
			preGame:     0.28,
			probs:       []float64{0.28, 0.55},
			lastState:   StateLive,
			lastClock:   "Q4 5:00",
			wantAutoMax: 75,
			wantEndLbl:  "Now",
		},
		{
			name:        "cashed parlay caps at 100 pct ceiling and Final label",
			preGame:     0.20,
			probs:       []float64{0.20, 0.72, 1.0},
			lastState:   StateCashed,
			lastClock:   "Final",
			wantAutoMax: 100,
			wantEndLbl:  "Final",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pts := make([]ProbPoint, len(tc.probs))
			for i, p := range tc.probs {
				st := StateLive
				clk := "Q1 10:00"
				if i == 0 {
					st = StateScheduled
					clk = ""
				}
				if i == len(tc.probs)-1 {
					st = tc.lastState
					clk = tc.lastClock
				}
				pts[i] = ProbPoint{
					RecordedAt: t0.Add(time.Duration(i*10) * time.Minute),
					Prob:       p,
					State:      st,
					ClockLabel: clk,
				}
			}

			chart := BuildSlipChart(tc.preGame, pts, nil)
			require.True(t, chart.Show)
			assert.Equal(t, tc.wantAutoMax, chart.AutoMaxPct)
			assert.Equal(t, "1:00p", chart.StartLabel)
			assert.Equal(t, tc.wantEndLbl, chart.EndLabel)
			assert.Empty(t, chart.WindowBreaks)

			assert.InDelta(t, slipChartMaxX, chart.SlipEndAutoX, 0.01)
			assert.InDelta(t, slipChartMaxX, chart.SlipEndFullX, 0.01)

			lastProb := tc.probs[len(tc.probs)-1]
			expectedAutoY := slipChartBottomY - clamp(
				lastProb*100/float64(tc.wantAutoMax),
				0,
				1,
			)*(slipChartBottomY-slipChartTopY)
			expectedFullY := slipChartBottomY - lastProb*(slipChartBottomY-slipChartTopY)
			assert.InDelta(t, expectedAutoY, chart.SlipEndAutoY, 0.01)
			assert.InDelta(t, expectedFullY, chart.SlipEndFullY, 0.01)

			// Area polygon closes along the bottom baseline.
			assert.True(t, strings.HasPrefix(chart.SlipAreaAuto, chart.SlipPathAuto+" "))
			assert.True(t, strings.HasSuffix(chart.SlipAreaAuto, "8.0,104.0"))
		})
	}
}

func TestBuildSlipChartCompressedMultiWindowAndBreaks(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)
	// 1:00 -> 1:15 (15m active), 1:15 -> 4:05 (170m gap), 4:05 -> 4:20 (15m active).
	pts := []ProbPoint{
		{RecordedAt: t0, Prob: 0.25, State: StateScheduled},
		{RecordedAt: t0.Add(15 * time.Minute), Prob: 0.35, State: StateLive},
		{RecordedAt: t0.Add(185 * time.Minute), Prob: 0.42, State: StateLive},
		{RecordedAt: t0.Add(200 * time.Minute), Prob: 0.55, State: StateLive},
	}

	chart := BuildSlipChart(0.25, pts, nil)
	require.True(t, chart.Show)
	require.Len(t, chart.WindowBreaks, 1)
	assert.Equal(t, 170, chart.WindowBreaks[0].GapMinutes)

	// With symmetric active segments (15m each) and 1 compressed gap (~6% of span),
	// the break should sit right at the horizontal midpoint of the chart.
	assert.InDelta(t, (slipChartMinX+slipChartMaxX)/2.0, chart.WindowBreaks[0].X, 0.5)

	// Verify the gap width in pixels is ~6% of total drawable X width.
	coords := strings.Fields(chart.SlipPathFull)
	require.Len(t, coords, 4)
	x1 := parseCoordX(t, coords[1])
	x2 := parseCoordX(t, coords[2])
	gapFrac := (x2 - x1) / (slipChartMaxX - slipChartMinX)
	assert.InDelta(t, 0.06, gapFrac, 0.005)
}

func TestBuildSlipChartAllGapTimestamps(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)
	pts := []ProbPoint{
		{RecordedAt: t0, Prob: 0.20, State: StateScheduled},
		{RecordedAt: t0.Add(3 * time.Hour), Prob: 0.50, State: StateLive},
		{RecordedAt: t0.Add(6 * time.Hour), Prob: 0.0, State: StateBusted},
	}

	chart := BuildSlipChart(0.20, pts, nil)
	require.True(t, chart.Show)
	require.Len(t, chart.WindowBreaks, 2)
	assert.Equal(t, "Final", chart.EndLabel)
	assert.InDelta(t, slipChartMinX+0.25*(slipChartMaxX-slipChartMinX), chart.WindowBreaks[0].X, 0.1)
	assert.InDelta(t, slipChartMinX+0.75*(slipChartMaxX-slipChartMinX), chart.WindowBreaks[1].X, 0.1)
}

func TestBuildSlipChartLegOverlaysAlignedAndFiltered(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)
	t1 := t0.Add(15 * time.Minute)
	t2 := t0.Add(30 * time.Minute)

	slipPts := []ProbPoint{
		{RecordedAt: t0, Prob: 0.25, State: StateScheduled},
		{RecordedAt: t1, Prob: 0.40, State: StateLive},
		{RecordedAt: t2, Prob: 0.60, State: StateLive},
	}

	legs := []LegChartInput{
		{
			LegID:       101,
			Label:       "KC -3.5",
			PreGameProb: 0.52,
			State:       StateLive,
			Tone:        toneOnTrack,
			Points: []ProbPoint{
				// Unsorted order to verify BuildSlipChart sorts a copy without mutating.
				{RecordedAt: t2, Prob: 0.78, State: StateLive},
				{RecordedAt: t0, Prob: 0.52, State: StateScheduled},
				{RecordedAt: t1, Prob: 0.65, State: StateLive},
			},
		},
		{
			LegID:       102,
			Label:       "BUF ML",
			PreGameProb: 0.48,
			State:       StateScheduled,
			Points: []ProbPoint{
				{RecordedAt: t0, Prob: 0.48, State: StateScheduled},
			},
		},
		{
			LegID:       103,
			Label:       "VOID LEG",
			PreGameProb: 0.50,
			State:       StateVoid,
			Points: []ProbPoint{
				{RecordedAt: t0, Prob: 0.50, State: StateScheduled},
				{RecordedAt: t1, Prob: 0.50, State: StateVoid},
			},
		},
	}

	chart := BuildSlipChart(0.25, slipPts, legs)
	require.True(t, chart.Show)
	// Only leg 101 qualifies (102 has <2 points, 103 is VOID).
	require.Len(t, chart.LegOverlays, 1)

	ov := chart.LegOverlays[0]
	assert.Equal(t, int64(101), ov.LegID)
	assert.Equal(t, "KC -3.5", ov.Label)
	assert.Equal(t, toneOnTrack, ov.Tone)
	assert.InDelta(t, 0.78, ov.CurrentProb, 0.0001)

	// Input slice order must remain untouched.
	assert.True(t, legs[0].Points[0].RecordedAt.Equal(t2))

	// SlipPathFull and LegOverlay.PathFull share identical X coordinates at t0, t1, t2.
	slipFields := strings.Fields(chart.SlipPathFull)
	legFields := strings.Fields(ov.PathFull)
	require.Len(t, slipFields, 3)
	require.Len(t, legFields, 3)
	for i := range slipFields {
		assert.InDelta(t, parseCoordX(t, slipFields[i]), parseCoordX(t, legFields[i]), 0.05)
	}
}

func TestBuildLegSparkline(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)

	assert.False(t, BuildLegSparkline(0.5, toneNeutral, nil).Show)
	assert.False(t, BuildLegSparkline(0.5, toneNeutral, []ProbPoint{
		{RecordedAt: t0, Prob: 0.5},
	}).Show)

	sp := BuildLegSparkline(0.5, "", []ProbPoint{
		{RecordedAt: t0.Add(20 * time.Minute), Prob: 0.90},
		{RecordedAt: t0, Prob: 0.50},
		{RecordedAt: t0.Add(10 * time.Minute), Prob: math.NaN()},
	})
	require.True(t, sp.Show)
	assert.Equal(t, toneNeutral, sp.Tone)
	assert.InDelta(t, 9.0, sp.BaseY, 0.01) // 50% of [2, 16] = 9.0
	assert.InDelta(t, sparkMaxX, sp.EndX, 0.01)
	assert.InDelta(t, sparkBottomY-0.90*(sparkBottomY-sparkTopY), sp.EndY, 0.01)

	fields := strings.Fields(sp.Path)
	require.Len(t, fields, 3)
	assert.InDelta(t, sparkMinX, parseCoordX(t, fields[0]), 0.01)
	assert.InDelta(t, (sparkMinX+sparkMaxX)/2.0, parseCoordX(t, fields[1]), 0.01)
	assert.InDelta(t, sparkMaxX, parseCoordX(t, fields[2]), 0.01)
}

func parseCoordX(t *testing.T, pair string) float64 {
	t.Helper()
	parts := strings.Split(pair, ",")
	require.Len(t, parts, 2)
	x, err := strconv.ParseFloat(parts[0], 64)
	require.NoError(t, err)
	return x
}
