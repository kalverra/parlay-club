package progress

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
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

			// Area path shares the smooth curve prefix and closes along the bottom baseline.
			assert.True(t, strings.HasPrefix(chart.SlipAreaAuto, chart.SlipPathAuto+" L "))
			assert.True(t, strings.HasSuffix(chart.SlipAreaAuto, "L 8.0,104.0 Z"))
			assertAllPathYsInBounds(t, chart.SlipPathAuto, slipChartTopY, slipChartBottomY)
			assertAllPathYsInBounds(t, chart.SlipPathFull, slipChartTopY, slipChartBottomY)
			assert.InDelta(t, (slipChartTopY+slipChartBottomY)/2.0, chart.MidAutoY, 0.01)
			assert.Equal(t, fmt.Sprintf("Pre %.0f%%", tc.preGame*100), chart.PreGameLabel)
			assert.Equal(t, tc.wantEndLbl != "Final", chart.IsLive)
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
	assert.Equal(t, "1p→4p", chart.WindowBreaks[0].Label)

	// With symmetric active segments (15m each) and 1 compressed gap (~6% of span),
	// the break should sit right at the horizontal midpoint of the chart.
	assert.InDelta(t, (slipChartMinX+slipChartMaxX)/2.0, chart.WindowBreaks[0].X, 0.5)

	// Verify the gap width in pixels is ~6% of total drawable X width.
	anchors := parsePathAnchors(t, chart.SlipPathFull)
	require.Len(t, anchors, 4)
	x1 := anchors[1].x
	x2 := anchors[2].x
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
	slipAnchors := parsePathAnchors(t, chart.SlipPathFull)
	legAnchors := parsePathAnchors(t, ov.PathFull)
	require.Len(t, slipAnchors, 3)
	require.Len(t, legAnchors, 3)
	for i := range slipAnchors {
		assert.InDelta(t, slipAnchors[i].x, legAnchors[i].x, 0.05)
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

	anchors := parsePathAnchors(t, sp.Path)
	require.Len(t, anchors, 3)
	assert.InDelta(t, sparkMinX, anchors[0].x, 0.01)
	assert.InDelta(t, (sparkMinX+sparkMaxX)/2.0, anchors[1].x, 0.01)
	assert.InDelta(t, sparkMaxX, anchors[2].x, 0.01)
	assertAllPathYsInBounds(t, sp.Path, sparkTopY, sparkBottomY)
}

func TestFormatSmoothPathClampingAndEdgeCases(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)

	// 2-point series emits a straight M ... L ... path.
	twoPt := BuildSlipChart(0.25, []ProbPoint{
		{RecordedAt: t0, Prob: 0.25, State: StateScheduled},
		{RecordedAt: t0.Add(15 * time.Minute), Prob: 0.60, State: StateLive},
	}, nil)
	require.True(t, twoPt.Show)
	assert.Contains(t, twoPt.SlipPathAuto, " L ")
	assert.NotContains(t, twoPt.SlipPathAuto, " C ")

	// Sharp step, local extremum (0 -> 1 -> 0), and flatline all stay strictly clamped.
	scenarios := []struct {
		name  string
		probs []float64
	}{
		{name: "sharp step", probs: []float64{0.02, 0.02, 0.98, 0.98}},
		{name: "spike to 100 then bust to 0", probs: []float64{0.10, 1.0, 0.0}},
		{name: "flatline", probs: []float64{0.35, 0.35, 0.35, 0.35}},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			t.Parallel()
			pts := make([]ProbPoint, len(sc.probs))
			for i, p := range sc.probs {
				pts[i] = ProbPoint{
					RecordedAt: t0.Add(time.Duration(i*10) * time.Minute),
					Prob:       p,
					State:      StateLive,
				}
			}
			ch := BuildSlipChart(sc.probs[0], pts, nil)
			require.True(t, ch.Show)
			assert.Contains(t, ch.SlipPathAuto, " C ")
			assertAllPathYsInBounds(t, ch.SlipPathAuto, slipChartTopY, slipChartBottomY)
			assertAllPathYsInBounds(t, ch.SlipPathFull, slipChartTopY, slipChartBottomY)
		})
	}
}

func TestBuildSlipChartAnnotationsMarkersAndScrubPoints(t *testing.T) {
	t.Parallel()

	est := time.FixedZone("EST", -5*3600)
	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, est)

	slipPts := []ProbPoint{
		{RecordedAt: t0, Prob: 0.14, State: StateScheduled, ClockLabel: ""},
		{
			RecordedAt: t0.Add(10 * time.Minute),
			Prob:       0.16,
			State:      StateLive,
			ClockLabel: "Q1 8:10",
			EventNote:  "BUF +12 yds",
		}, // +2% (<5% threshold, no swing marker)
		{
			RecordedAt: t0.Add(20 * time.Minute),
			Prob:       0.25,
			State:      StateLive,
			ClockLabel: "Q1 2:45",
			EventNote:  "BUF TD",
		}, // +9% swing
		{
			RecordedAt: t0.Add(30 * time.Minute),
			Prob:       0.18,
			State:      StateLive,
			ClockLabel: "Q2 11:00",
			EventNote:  "",
		}, // -7% but empty note, no swing marker
		{
			RecordedAt: t0.Add(40 * time.Minute),
			Prob:       0.42,
			State:      StateLive,
			ClockLabel: "Q4 0:00",
			EventNote:  "KC -3.5 cashed",
		},
	}

	legs := []LegChartInput{
		{
			LegID:       1,
			Label:       "KC -3.5",
			PreGameProb: 0.52,
			State:       StateCashed,
			Tone:        toneWon,
			Points: []ProbPoint{
				{RecordedAt: t0, Prob: 0.52, State: StateScheduled},
				{
					RecordedAt: t0.Add(20 * time.Minute),
					Prob:       0.71,
					State:      StateLive,
					ClockLabel: "Q1 2:45",
					EventNote:  "BUF TD",
				},
				{
					RecordedAt: t0.Add(40 * time.Minute),
					Prob:       1.0,
					State:      StateCashed,
					ClockLabel: "Final",
					EventNote:  "Cashed",
				},
			},
		},
	}

	chart := BuildSlipChart(0.14, slipPts, legs)
	require.True(t, chart.Show)
	assert.Equal(t, 50, chart.AutoMaxPct)
	assert.Equal(t, "25%", chart.MidAutoLabel)
	assert.Equal(t, "Pre 14%", chart.PreGameLabel)
	assert.True(t, chart.IsLive)

	// Expect 2 markers: the +9% BUF TD swing and the KC -3.5 cashed settlement.
	require.Len(t, chart.Markers, 2)
	assert.Equal(t, "swing", chart.Markers[0].Kind)
	assert.Equal(t, toneOnTrack, chart.Markers[0].Tone)
	assert.Equal(t, "BUF TD", chart.Markers[0].Label)
	assert.Equal(t, "+9%", chart.Markers[0].DeltaLabel)

	assert.Equal(t, "settled", chart.Markers[1].Kind)
	assert.Equal(t, toneWon, chart.Markers[1].Tone)
	assert.Equal(t, "KC -3.5 cashed", chart.Markers[1].Label)
	assert.Equal(t, "+24%", chart.Markers[1].DeltaLabel)

	// Scrub points preserve clock, probability, delta, and event note.
	require.Len(t, chart.ScrubPoints, len(slipPts))
	assert.Equal(t, 14, chart.ScrubPoints[0].ProbPct)
	assert.Empty(t, chart.ScrubPoints[0].DeltaPct)
	assert.Equal(t, "1:00p", chart.ScrubPoints[0].TimeLabel)

	assert.Equal(t, 25, chart.ScrubPoints[2].ProbPct)
	assert.Equal(t, "+9%", chart.ScrubPoints[2].DeltaPct)
	assert.Equal(t, "Q1 2:45", chart.ScrubPoints[2].ClockLabel)
	assert.Equal(t, "BUF TD", chart.ScrubPoints[2].EventNote)

	require.Len(t, chart.LegOverlays, 1)
	require.Len(t, chart.LegOverlays[0].ScrubPoints, 3)
	assert.Equal(t, "+19%", chart.LegOverlays[0].ScrubPoints[1].DeltaPct)
	assert.Equal(t, "BUF TD", chart.LegOverlays[0].ScrubPoints[1].EventNote)
}

func TestBuildSlipChartMarkerSpacingAndCap(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)
	// 12 rapid 1-minute swings with 100% note coverage -> capped at 6 and >= 18px apart.
	pts := make([]ProbPoint, 12)
	for i := range pts {
		prob := 0.20
		if i%2 == 1 {
			prob = 0.65
		}
		pts[i] = ProbPoint{
			RecordedAt: t0.Add(time.Duration(i) * time.Minute),
			Prob:       prob,
			State:      StateLive,
			EventNote:  "Big play",
		}
	}

	chart := BuildSlipChart(0.20, pts, nil)
	require.True(t, chart.Show)
	assert.LessOrEqual(t, len(chart.Markers), maxChartMarkers)
	for i := 1; i < len(chart.Markers); i++ {
		assert.GreaterOrEqual(t, chart.Markers[i].X-chart.Markers[i-1].X, markerMinSpacingX-0.01)
	}
}

func TestBuildSlipChartsFromSnapshots(t *testing.T) {
	t.Parallel()

	t.Run("empty snapshots returns zero SlipCharts", func(t *testing.T) {
		t.Parallel()

		legs := []db.Leg{{ID: 1, Selection: "KC -3.5"}}
		eval := SlipEvaluation{
			Legs: map[int64]LegProgress{1: {PreGameProb: 0.5, State: StateLive, Tone: toneOnTrack}},
			Slip: SlipProgress{PreGameProb: 0.5},
		}

		got := BuildSlipChartsFromSnapshots(legs, eval, nil)
		assert.False(t, got.Chart.Show)
		assert.Nil(t, got.Sparklines)
	})

	t.Run("partitions slip and leg snapshots in Eastern time with blank selection fallback", func(t *testing.T) {
		t.Parallel()

		leg1ID := int64(10)
		leg2ID := int64(20)
		legs := []db.Leg{
			{ID: leg1ID, Selection: "KC -3.5"},
			{ID: leg2ID, Selection: "   "},
		}
		eval := SlipEvaluation{
			Legs: map[int64]LegProgress{
				leg1ID: {PreGameProb: 0.5, State: StateLive, Tone: toneOnTrack},
				leg2ID: {PreGameProb: 0.4, State: StateLive, Tone: toneTrailing},
			},
			Slip: SlipProgress{PreGameProb: 0.2},
		}

		// 18:00 UTC in November (EST, UTC-5) -> 1:00p
		t0 := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
		t1 := t0.Add(15 * time.Minute)
		snapshots := []db.LiveProbSnapshot{
			{RecordedAt: t0, LegID: nil, ProbBps: 2000, State: string(StateLive), ClockLabel: "Q1 15:00"},
			{
				RecordedAt: t1,
				LegID:      nil,
				ProbBps:    3000,
				State:      string(StateLive),
				ClockLabel: "Q1 5:00",
				EventNote:  "KC TD",
			},
			{RecordedAt: t0, LegID: &leg1ID, ProbBps: 5000, State: string(StateLive), ClockLabel: "Q1 15:00"},
			{RecordedAt: t1, LegID: &leg1ID, ProbBps: 6500, State: string(StateLive), ClockLabel: "Q1 5:00"},
			{RecordedAt: t0, LegID: &leg2ID, ProbBps: 4000, State: string(StateLive), ClockLabel: "Q1 15:00"},
			{RecordedAt: t1, LegID: &leg2ID, ProbBps: 3500, State: string(StateLive), ClockLabel: "Q1 5:00"},
		}

		got := BuildSlipChartsFromSnapshots(legs, eval, snapshots)
		require.True(t, got.Chart.Show)
		assert.Equal(t, "1:00p", got.Chart.StartLabel)
		assert.Equal(t, "Pre 20%", got.Chart.PreGameLabel)
		require.Len(t, got.Chart.ScrubPoints, 2)
		assert.Equal(t, "1:00p", got.Chart.ScrubPoints[0].TimeLabel)
		assert.Equal(t, "1:15p", got.Chart.ScrubPoints[1].TimeLabel)

		require.Len(t, got.Chart.LegOverlays, 2)
		assert.Equal(t, "KC -3.5", got.Chart.LegOverlays[0].Label)
		assert.Equal(t, "Leg 20", got.Chart.LegOverlays[1].Label)

		assert.True(t, got.Sparklines[leg1ID].Show)
		assert.Equal(t, toneOnTrack, got.Sparklines[leg1ID].Tone)
		assert.True(t, got.Sparklines[leg2ID].Show)
		assert.Equal(t, toneTrailing, got.Sparklines[leg2ID].Tone)
	})
}

func parsePathAnchors(t *testing.T, d string) []chartCoord {
	t.Helper()
	tokens := strings.Fields(d)
	var anchors []chartCoord
	for i := 0; i < len(tokens); i++ {
		switch tokens[i] {
		case "M", "L":
			require.Less(t, i+1, len(tokens))
			anchors = append(anchors, parseCoordPair(t, tokens[i+1]))
			i++
		case "C":
			require.Less(t, i+3, len(tokens))
			anchors = append(anchors, parseCoordPair(t, tokens[i+3]))
			i += 3
		}
	}
	return anchors
}

func assertAllPathYsInBounds(t *testing.T, d string, minY, maxY float64) {
	t.Helper()
	for tok := range strings.FieldsSeq(d) {
		if !strings.Contains(tok, ",") {
			continue
		}
		c := parseCoordPair(t, tok)
		assert.GreaterOrEqual(t, c.y, minY-0.05, "y below minY in %s", d)
		assert.LessOrEqual(t, c.y, maxY+0.05, "y above maxY in %s", d)
	}
}

func parseCoordPair(t *testing.T, pair string) chartCoord {
	t.Helper()
	parts := strings.Split(pair, ",")
	require.Len(t, parts, 2)
	x, err := strconv.ParseFloat(parts[0], 64)
	require.NoError(t, err)
	y, err := strconv.ParseFloat(parts[1], 64)
	require.NoError(t, err)
	return chartCoord{x: x, y: y}
}

func TestThinBreakLabelsDropsCollidingText(t *testing.T) {
	t.Parallel()

	t.Run("keeps a centered label", func(t *testing.T) {
		t.Parallel()
		got := thinBreakLabels([]ChartBreak{{X: 160, GapMinutes: 170, Label: "1p→4p"}})
		require.Len(t, got, 1)
		assert.Equal(t, "1p→4p", got[0].Label, "a lone label with room stays")
	})

	t.Run("drops labels that would overlap", func(t *testing.T) {
		t.Parallel()
		got := thinBreakLabels([]ChartBreak{
			{X: 60, Label: "9:30a→9:30p"},
			{X: 110, Label: "1p→4p"},
			{X: 250, Label: "4p→6p"},
		})
		require.Len(t, got, 3, "every divider line is kept")
		assert.Equal(t, "9:30a→9:30p", got[0].Label)
		assert.Empty(t, got[1].Label, "the middle label would run into its neighbor")
		assert.Equal(t, "4p→6p", got[2].Label)
	})

	t.Run("drops a label that would leave the plot", func(t *testing.T) {
		t.Parallel()
		got := thinBreakLabels([]ChartBreak{{X: 14, Label: "9:30a→9:30p"}})
		require.Len(t, got, 1)
		assert.Empty(t, got[0].Label)
	})
}
