package progress

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	slipChartWidth   = 320.0
	slipChartHeight  = 112.0
	slipChartPadX    = 8.0
	slipChartPadY    = 8.0
	slipChartMinX    = slipChartPadX
	slipChartMaxX    = slipChartWidth - slipChartPadX
	slipChartTopY    = slipChartPadY
	slipChartBottomY = slipChartHeight - slipChartPadY

	sparkWidth   = 56.0
	sparkHeight  = 18.0
	sparkPadX    = 2.0
	sparkPadY    = 2.0
	sparkMinX    = sparkPadX
	sparkMaxX    = sparkWidth - sparkPadX
	sparkTopY    = sparkPadY
	sparkBottomY = sparkHeight - sparkPadY

	windowGapThreshold = 20 * time.Minute
	singleGapFraction  = 0.06
	maxTotalGapFrac    = 0.40
	autoScaleHeadroom  = 1.15
)

// ProbPoint is one time-stamped probability snapshot on a slip or leg curve.
type ProbPoint struct {
	RecordedAt time.Time
	Prob       float64 // 0..1
	State      State
	ClockLabel string
}

// LegChartInput supplies one leg's metadata and recorded probability points
// for overlay rendering on the slip hero chart.
type LegChartInput struct {
	LegID       int64
	Label       string // short chip label, e.g. "KC -3.5" or "Kelce O55.5"
	PreGameProb float64
	State       State
	Tone        string
	Points      []ProbPoint
}

// ChartBreak marks a compressed multi-window or idle time gap (>20m) along the
// slip chart's X-axis.
type ChartBreak struct {
	X          float64
	GapMinutes int
}

// LegOverlay holds the 0..100% SVG polyline coordinates for one counting leg
// aligned to the slip chart's shared X-axis.
type LegOverlay struct {
	LegID        int64
	Label        string
	Tone         string
	State        State
	CurrentProb  float64
	PreGameProb  float64
	PreGameFullY float64
	PathFull     string
	EndFullX     float64
	EndFullY     float64
}

// SlipChart holds pure SVG geometry for the slip hit-chance hero chart and its
// toggleable per-leg overlays in a 320x112 viewBox.
type SlipChart struct {
	Show         bool
	AutoMaxPct   int          // 25, 50, 75, or 100 for slip-only mode
	PreGameAutoY float64      // Y coord of pre-game dashed line (auto scale)
	PreGameFullY float64      // Y coord of pre-game dashed line (0..100 scale)
	SlipPathAuto string       // SVG polyline points in 320x112 viewBox
	SlipAreaAuto string       // SVG closed polygon for subtle fill
	SlipEndAutoX float64      // final point X in auto scale
	SlipEndAutoY float64      // final point Y in auto scale
	SlipPathFull string       // SVG polyline points on 0..100 scale
	SlipEndFullX float64      // final point X on 0..100 scale
	SlipEndFullY float64      // final point Y on 0..100 scale
	WindowBreaks []ChartBreak // vertical dividers where >20m gap compressed
	StartLabel   string       // e.g. "1:00p"
	EndLabel     string       // e.g. "Now" or "Final"
	LegOverlays  []LegOverlay // one per counting leg with >= 2 points
}

// LegSparkline holds pure SVG geometry for a compact 56x18 per-leg sparkline
// on a fixed 0..100% Y-axis.
type LegSparkline struct {
	Show  bool
	Path  string  // SVG polyline points in 56x18 viewBox
	BaseY float64 // Y coord of PreGameProb baseline
	EndX  float64
	EndY  float64
	Tone  string
}

type chartCoord struct {
	x float64
	y float64
}

// BuildSlipChart computes pure SVG polyline/polygon coordinates for a slip's
// hit-chance history and any counting legs with at least 2 points. Returns
// SlipChart{Show: false} when slipPoints has fewer than 2 points.
func BuildSlipChart(preGameProb float64, slipPoints []ProbPoint, legs []LegChartInput) SlipChart {
	if len(slipPoints) < 2 {
		return SlipChart{}
	}

	sortedSlip := sortPointsCopy(slipPoints)
	preProb := clampProb(preGameProb)

	// Collect included legs (counting legs with >= 2 points).
	type preparedLeg struct {
		input  LegChartInput
		points []ProbPoint
	}
	var includedLegs []preparedLeg
	allTimes := make([]time.Time, 0, len(sortedSlip))
	for _, pt := range sortedSlip {
		allTimes = append(allTimes, pt.RecordedAt)
	}
	for _, leg := range legs {
		if len(leg.Points) < 2 || leg.State == StatePush || leg.State == StateVoid {
			continue
		}
		pts := sortPointsCopy(leg.Points)
		includedLegs = append(includedLegs, preparedLeg{input: leg, points: pts})
		for _, pt := range pts {
			allTimes = append(allTimes, pt.RecordedAt)
		}
	}

	xByTime, breaks, firstTime := buildCompressedTimeAxis(allTimes)

	maxSlipProb := preProb
	for _, pt := range sortedSlip {
		p := clampProb(pt.Prob)
		if p > maxSlipProb {
			maxSlipProb = p
		}
	}
	autoMaxPct := pickAutoMaxPct(maxSlipProb, preProb)

	autoCoords := make([]chartCoord, len(sortedSlip))
	fullCoords := make([]chartCoord, len(sortedSlip))
	for i, pt := range sortedSlip {
		x := lookupTimeX(xByTime, pt.RecordedAt, i, len(sortedSlip))
		p := clampProb(pt.Prob)
		autoCoords[i] = chartCoord{x: x, y: chartY(p, float64(autoMaxPct))}
		fullCoords[i] = chartCoord{x: x, y: chartY(p, 100)}
	}

	slipPathAuto := formatPoints(autoCoords)
	slipAreaAuto := formatAreaPolygon(autoCoords, slipChartBottomY)
	slipPathFull := formatPoints(fullCoords)
	lastAuto := autoCoords[len(autoCoords)-1]
	lastFull := fullCoords[len(fullCoords)-1]

	overlays := make([]LegOverlay, 0, len(includedLegs))
	for _, leg := range includedLegs {
		legCoords := make([]chartCoord, len(leg.points))
		for i, pt := range leg.points {
			x := lookupTimeX(xByTime, pt.RecordedAt, i, len(leg.points))
			legCoords[i] = chartCoord{x: x, y: chartY(clampProb(pt.Prob), 100)}
		}
		lastLegPt := leg.points[len(leg.points)-1]
		lastLegCoord := legCoords[len(legCoords)-1]
		legPre := clampProb(leg.input.PreGameProb)
		tone := leg.input.Tone
		if tone == "" {
			tone = toneNeutral
		}
		overlays = append(overlays, LegOverlay{
			LegID:        leg.input.LegID,
			Label:        leg.input.Label,
			Tone:         tone,
			State:        leg.input.State,
			CurrentProb:  clampProb(lastLegPt.Prob),
			PreGameProb:  legPre,
			PreGameFullY: chartY(legPre, 100),
			PathFull:     formatPoints(legCoords),
			EndFullX:     lastLegCoord.x,
			EndFullY:     lastLegCoord.y,
		})
	}

	lastSlipPt := sortedSlip[len(sortedSlip)-1]
	return SlipChart{
		Show:         true,
		AutoMaxPct:   autoMaxPct,
		PreGameAutoY: chartY(preProb, float64(autoMaxPct)),
		PreGameFullY: chartY(preProb, 100),
		SlipPathAuto: slipPathAuto,
		SlipAreaAuto: slipAreaAuto,
		SlipEndAutoX: lastAuto.x,
		SlipEndAutoY: lastAuto.y,
		SlipPathFull: slipPathFull,
		SlipEndFullX: lastFull.x,
		SlipEndFullY: lastFull.y,
		WindowBreaks: breaks,
		StartLabel:   formatChartTime(firstTime),
		EndLabel:     formatEndLabel(lastSlipPt),
		LegOverlays:  overlays,
	}
}

// BuildLegSparkline computes pure SVG polyline geometry for a single leg's
// 56x18 sparkline on a fixed 0..100% Y-axis. Returns Show: false when points
// has fewer than 2 entries.
func BuildLegSparkline(preGameProb float64, tone string, points []ProbPoint) LegSparkline {
	if len(points) < 2 {
		return LegSparkline{}
	}

	sorted := sortPointsCopy(points)
	if tone == "" {
		tone = toneNeutral
	}

	firstT := sorted[0].RecordedAt
	lastT := sorted[len(sorted)-1].RecordedAt
	spanSec := lastT.Sub(firstT).Seconds()

	coords := make([]chartCoord, len(sorted))
	for i, pt := range sorted {
		var x float64
		if spanSec <= 0 {
			x = sparkMinX + (float64(i)/float64(len(sorted)-1))*(sparkMaxX-sparkMinX)
		} else {
			frac := pt.RecordedAt.Sub(firstT).Seconds() / spanSec
			x = sparkMinX + frac*(sparkMaxX-sparkMinX)
		}
		y := sparkY(clampProb(pt.Prob))
		coords[i] = chartCoord{x: x, y: y}
	}

	lastCoord := coords[len(coords)-1]
	return LegSparkline{
		Show:  true,
		Path:  formatPoints(coords),
		BaseY: sparkY(clampProb(preGameProb)),
		EndX:  lastCoord.x,
		EndY:  lastCoord.y,
		Tone:  tone,
	}
}

func sortPointsCopy(points []ProbPoint) []ProbPoint {
	out := make([]ProbPoint, len(points))
	copy(out, points)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].RecordedAt.Before(out[j].RecordedAt)
	})
	return out
}

func buildCompressedTimeAxis(times []time.Time) (map[int64]float64, []ChartBreak, time.Time) {
	sorted := make([]time.Time, len(times))
	copy(sorted, times)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Before(sorted[j])
	})

	unique := make([]time.Time, 0, len(sorted))
	for _, t := range sorted {
		if len(unique) == 0 || !t.Equal(unique[len(unique)-1]) {
			unique = append(unique, t)
		}
	}

	xByKey := make(map[int64]float64, len(unique))
	if len(unique) == 0 {
		return xByKey, nil, time.Time{}
	}
	if len(unique) == 1 {
		xByKey[timeKey(unique[0])] = slipChartMinX
		return xByKey, nil, unique[0]
	}

	type interval struct {
		isGap  bool
		dur    time.Duration
		gapMin int
	}
	intervals := make([]interval, len(unique)-1)
	var activeTotalSec float64
	var gapCount int
	for i := 1; i < len(unique); i++ {
		dt := unique[i].Sub(unique[i-1])
		if dt > windowGapThreshold {
			gapCount++
			intervals[i-1] = interval{
				isGap:  true,
				dur:    dt,
				gapMin: int(math.Round(dt.Minutes())),
			}
		} else {
			activeTotalSec += dt.Seconds()
			intervals[i-1] = interval{dur: dt}
		}
	}

	var gapSpan float64
	if gapCount > 0 {
		if activeTotalSec <= 0 {
			gapSpan = 1.0
		} else {
			totalGapFrac := math.Min(float64(gapCount)*singleGapFraction, maxTotalGapFrac)
			gapSpan = (totalGapFrac / float64(gapCount)) * activeTotalSec / (1.0 - totalGapFrac)
		}
	}

	virt := make([]float64, len(unique))
	for i, iv := range intervals {
		step := iv.dur.Seconds()
		if iv.isGap {
			step = gapSpan
		}
		virt[i+1] = virt[i] + step
	}

	totalVirt := virt[len(virt)-1]
	xSpan := slipChartMaxX - slipChartMinX
	for i, t := range unique {
		var x float64
		if totalVirt <= 0 {
			x = slipChartMinX + (float64(i)/float64(len(unique)-1))*xSpan
		} else {
			x = slipChartMinX + (virt[i]/totalVirt)*xSpan
		}
		xByKey[timeKey(t)] = x
	}

	var breaks []ChartBreak
	if gapCount > 0 && totalVirt > 0 {
		for i, iv := range intervals {
			if !iv.isGap {
				continue
			}
			midVirt := (virt[i] + virt[i+1]) / 2.0
			breaks = append(breaks, ChartBreak{
				X:          slipChartMinX + (midVirt/totalVirt)*xSpan,
				GapMinutes: iv.gapMin,
			})
		}
	}

	return xByKey, breaks, unique[0]
}

func lookupTimeX(xByTime map[int64]float64, t time.Time, idx, total int) float64 {
	if x, ok := xByTime[timeKey(t)]; ok {
		return x
	}
	if total <= 1 {
		return slipChartMinX
	}
	return slipChartMinX + (float64(idx)/float64(total-1))*(slipChartMaxX-slipChartMinX)
}

func timeKey(t time.Time) int64 {
	return t.UTC().UnixNano()
}

func pickAutoMaxPct(maxSlipProb, preGameProb float64) int {
	peakPct := math.Max(maxSlipProb, preGameProb) * 100.0 * autoScaleHeadroom
	for _, ceil := range []int{25, 50, 75, 100} {
		if float64(ceil) >= peakPct {
			return ceil
		}
	}
	return 100
}

func chartY(prob, maxPct float64) float64 {
	if maxPct <= 0 {
		maxPct = 100
	}
	frac := clamp(prob*100.0/maxPct, 0, 1)
	return slipChartBottomY - frac*(slipChartBottomY-slipChartTopY)
}

func sparkY(prob float64) float64 {
	return sparkBottomY - clampProb(prob)*(sparkBottomY-sparkTopY)
}

func clampProb(prob float64) float64 {
	return clamp(prob, 0, 1)
}

func formatPoints(coords []chartCoord) string {
	parts := make([]string, len(coords))
	for i, c := range coords {
		parts[i] = fmt.Sprintf("%.1f,%.1f", c.x, c.y)
	}
	return strings.Join(parts, " ")
}

func formatAreaPolygon(coords []chartCoord, bottomY float64) string {
	if len(coords) == 0 {
		return ""
	}
	first := coords[0]
	last := coords[len(coords)-1]
	return fmt.Sprintf("%s %.1f,%.1f %.1f,%.1f", formatPoints(coords), last.x, bottomY, first.x, bottomY)
}

func formatChartTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return strings.TrimSuffix(t.Format("3:04pm"), "m")
}

func formatEndLabel(last ProbPoint) string {
	switch last.State {
	case StateCashed, StateBusted, StatePush, StateVoid:
		return "Final"
	}
	if strings.EqualFold(strings.TrimSpace(last.ClockLabel), "Final") {
		return "Final"
	}
	return "Now"
}
