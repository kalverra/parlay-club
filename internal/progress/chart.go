package progress

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/tz"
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

	markerMinSpacingX  = 18.0
	markerSwingMinProb = 0.05
	maxChartMarkers    = 6

	// Break labels render at text-xs inside the 320-unit viewBox, so a glyph
	// averages about 6.5 units wide. Labels are dropped when they would run
	// into a neighbor or past the plot edge.
	breakLabelCharWidth = 6.5
	breakLabelGap       = 6.0
)

// ProbPoint is one time-stamped probability snapshot on a slip or leg curve.
type ProbPoint struct {
	RecordedAt time.Time
	Prob       float64 // 0..1
	State      State
	ClockLabel string
	EventNote  string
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
	Label      string
}

// ChartMarker highlights a leg settlement or major probability swing on the
// slip hero curve.
type ChartMarker struct {
	X          float64
	AutoY      float64
	FullY      float64
	Tone       string
	Kind       string // "settled" or "swing"
	Label      string
	DeltaLabel string
}

// ChartScrubPoint holds compact point metadata for pointer/touch scrubbing on
// the slip hero chart and leg overlays.
type ChartScrubPoint struct {
	X          float64 `json:"x"`
	AutoY      float64 `json:"autoY,omitempty"`
	FullY      float64 `json:"fullY"`
	ProbPct    int     `json:"probPct"`
	DeltaPct   string  `json:"deltaPct,omitempty"`
	ClockLabel string  `json:"clockLabel,omitempty"`
	TimeLabel  string  `json:"timeLabel,omitempty"`
	EventNote  string  `json:"eventNote,omitempty"`
}

// LegOverlay holds the 0..100% SVG path coordinates for one counting leg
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
	ScrubPoints  []ChartScrubPoint
}

// SlipChart holds pure SVG geometry for the slip hit-chance hero chart and its
// toggleable per-leg overlays in a 320x112 viewBox.
type SlipChart struct {
	Show         bool
	AutoMaxPct   int               // 25, 50, 75, or 100 for slip-only mode
	MidAutoY     float64           // Y coord of midpoint gridline (auto scale)
	MidAutoLabel string            // e.g. "25%" when AutoMaxPct == 50
	PreGameAutoY float64           // Y coord of pre-game dashed line (auto scale)
	PreGameFullY float64           // Y coord of pre-game dashed line (0..100 scale)
	PreGameLabel string            // e.g. "Pre 14%"
	IsLive       bool              // true when slip is not yet final
	SlipPathAuto string            // SVG path d in 320x112 viewBox
	SlipAreaAuto string            // SVG closed area path d for gradient fill
	SlipEndAutoX float64           // final point X in auto scale
	SlipEndAutoY float64           // final point Y in auto scale
	SlipPathFull string            // SVG path d on 0..100 scale
	SlipEndFullX float64           // final point X on 0..100 scale
	SlipEndFullY float64           // final point Y on 0..100 scale
	WindowBreaks []ChartBreak      // vertical dividers where >20m gap compressed
	StartLabel   string            // e.g. "1:00p"
	EndLabel     string            // e.g. "Now" or "Final"
	Markers      []ChartMarker     // settlement and major swing markers
	ScrubPoints  []ChartScrubPoint // metadata for pointer/touch scrubbing
	LegOverlays  []LegOverlay      // one per counting leg with >= 2 points
}

// LegSparkline holds pure SVG geometry for a compact 56x18 per-leg sparkline
// on a fixed 0..100% Y-axis.
type LegSparkline struct {
	Show  bool
	Path  string  // SVG path d string in 56x18 viewBox
	BaseY float64 // Y coord of PreGameProb baseline
	EndX  float64
	EndY  float64
	Tone  string
}

type chartCoord struct {
	x float64
	y float64
}

// SlipCharts holds the assembled slip hero chart and per-leg sparklines.
type SlipCharts struct {
	Chart      SlipChart
	Sparklines map[int64]LegSparkline
}

// BuildSlipChartsFromSnapshots partitions recorded snapshots into slip and
// per-leg Eastern-time series, builds each leg's sparkline, and assembles the
// slip hero chart. Returns zero SlipCharts when snapshots is empty.
func BuildSlipChartsFromSnapshots(
	legs []db.Leg,
	eval SlipEvaluation,
	snapshots []db.LiveProbSnapshot,
) SlipCharts {
	if len(snapshots) == 0 {
		return SlipCharts{}
	}

	var slipPoints []ProbPoint
	legPoints := make(map[int64][]ProbPoint, len(legs))
	for _, snap := range snapshots {
		pt := ProbPoint{
			RecordedAt: snap.RecordedAt.In(tz.Eastern),
			Prob:       snap.Prob(),
			State:      State(snap.State),
			ClockLabel: snap.ClockLabel,
			EventNote:  snap.EventNote,
		}
		if snap.LegID == nil {
			slipPoints = append(slipPoints, pt)
			continue
		}
		legPoints[*snap.LegID] = append(legPoints[*snap.LegID], pt)
	}

	legInputs := make([]LegChartInput, 0, len(legs))
	sparklines := make(map[int64]LegSparkline, len(legs))
	for _, leg := range legs {
		lp := eval.Legs[leg.ID]
		pts := legPoints[leg.ID]
		sparklines[leg.ID] = BuildLegSparkline(lp.PreGameProb, lp.Tone, pts)
		label := strings.TrimSpace(leg.Selection)
		if label == "" {
			label = fmt.Sprintf("Leg %d", leg.ID)
		}
		legInputs = append(legInputs, LegChartInput{
			LegID:       leg.ID,
			Label:       label,
			PreGameProb: lp.PreGameProb,
			State:       lp.State,
			Tone:        lp.Tone,
			Points:      pts,
		})
	}

	return SlipCharts{
		Chart:      BuildSlipChart(eval.Slip.PreGameProb, slipPoints, legInputs),
		Sparklines: sparklines,
	}
}

// BuildSlipChart computes pure SVG path d geometry, annotations, markers, and
// scrub metadata for a slip's hit-chance history and any counting legs with at
// least 2 points. Returns SlipChart{Show: false} when slipPoints has fewer
// than 2 points.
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

	slipPathAuto := formatSmoothPath(autoCoords, slipChartTopY, slipChartBottomY)
	slipAreaAuto := formatSmoothArea(autoCoords, slipChartBottomY, slipChartTopY, slipChartBottomY)
	slipPathFull := formatSmoothPath(fullCoords, slipChartTopY, slipChartBottomY)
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
			PathFull:     formatSmoothPath(legCoords, slipChartTopY, slipChartBottomY),
			EndFullX:     lastLegCoord.x,
			EndFullY:     lastLegCoord.y,
			ScrubPoints:  buildScrubPoints(leg.points, nil, legCoords),
		})
	}

	lastSlipPt := sortedSlip[len(sortedSlip)-1]
	endLabel := formatEndLabel(lastSlipPt)
	midPct := float64(autoMaxPct) / 2.0
	legInputs := make([]LegChartInput, len(includedLegs))
	for i, l := range includedLegs {
		legInputs[i] = LegChartInput{
			LegID:       l.input.LegID,
			Label:       l.input.Label,
			PreGameProb: l.input.PreGameProb,
			State:       l.input.State,
			Tone:        l.input.Tone,
			Points:      l.points,
		}
	}

	return SlipChart{
		Show:         true,
		AutoMaxPct:   autoMaxPct,
		MidAutoY:     chartY(midPct/100.0, float64(autoMaxPct)),
		MidAutoLabel: fmt.Sprintf("%.0f%%", math.Round(midPct)),
		PreGameAutoY: chartY(preProb, float64(autoMaxPct)),
		PreGameFullY: chartY(preProb, 100),
		PreGameLabel: fmt.Sprintf("Pre %.0f%%", preProb*100.0),
		IsLive:       endLabel != "Final",
		SlipPathAuto: slipPathAuto,
		SlipAreaAuto: slipAreaAuto,
		SlipEndAutoX: lastAuto.x,
		SlipEndAutoY: lastAuto.y,
		SlipPathFull: slipPathFull,
		SlipEndFullX: lastFull.x,
		SlipEndFullY: lastFull.y,
		WindowBreaks: thinBreakLabels(breaks),
		StartLabel:   formatChartTime(firstTime),
		EndLabel:     endLabel,
		Markers:      buildChartMarkers(sortedSlip, autoCoords, fullCoords, legInputs),
		ScrubPoints:  buildScrubPoints(sortedSlip, autoCoords, fullCoords),
		LegOverlays:  overlays,
	}
}

// BuildLegSparkline computes pure SVG path d geometry for a single leg's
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
		Path:  formatSmoothPath(coords, sparkTopY, sparkBottomY),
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
				Label:      formatBreakSpan(unique[i], unique[i+1]),
			})
		}
	}

	return xByKey, breaks, unique[0]
}

// thinBreakLabels clears the labels of window breaks whose text would overlap
// the previous kept label or run past the plot edge. Every divider line is
// kept; only the text is dropped, so a crowded axis stays readable.
func thinBreakLabels(breaks []ChartBreak) []ChartBreak {
	if len(breaks) == 0 {
		return breaks
	}
	thinned := make([]ChartBreak, len(breaks))
	copy(thinned, breaks)
	sort.SliceStable(thinned, func(i, j int) bool { return thinned[i].X < thinned[j].X })

	lastRight := math.Inf(-1)
	for i := range thinned {
		label := thinned[i].Label
		if label == "" {
			continue
		}
		half := float64(len([]rune(label))) * breakLabelCharWidth / 2.0
		left := thinned[i].X - half
		right := thinned[i].X + half
		if left < slipChartMinX || right > slipChartMaxX || left < lastRight+breakLabelGap {
			thinned[i].Label = ""
			continue
		}
		lastRight = right
	}
	return thinned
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

func formatSmoothPath(coords []chartCoord, minY, maxY float64) string {
	n := len(coords)
	if n == 0 {
		return ""
	}
	if n == 1 {
		return fmt.Sprintf("M %.1f,%.1f", coords[0].x, clamp(coords[0].y, minY, maxY))
	}
	if n == 2 {
		return fmt.Sprintf(
			"M %.1f,%.1f L %.1f,%.1f",
			coords[0].x, clamp(coords[0].y, minY, maxY),
			coords[1].x, clamp(coords[1].y, minY, maxY),
		)
	}

	ys := make([]float64, n)
	for i, c := range coords {
		ys[i] = clamp(c.y, minY, maxY)
	}

	dx := make([]float64, n-1)
	slopes := make([]float64, n-1)
	for i := range n - 1 {
		dx[i] = coords[i+1].x - coords[i].x
		if dx[i] > 1e-9 {
			slopes[i] = (ys[i+1] - ys[i]) / dx[i]
		}
	}

	// Fritsch-Carlson monotone cubic tangents prevent overshoot at local extrema.
	m := make([]float64, n)
	m[0] = slopes[0]
	m[n-1] = slopes[n-2]
	for i := 1; i < n-1; i++ {
		if slopes[i-1]*slopes[i] <= 0 || dx[i-1] <= 1e-9 || dx[i] <= 1e-9 {
			m[i] = 0
		} else {
			m[i] = (slopes[i-1] + slopes[i]) / 2.0
		}
	}

	for i := range n - 1 {
		if dx[i] <= 1e-9 || math.Abs(slopes[i]) < 1e-12 {
			m[i] = 0
			m[i+1] = 0
			continue
		}
		alpha := m[i] / slopes[i]
		beta := m[i+1] / slopes[i]
		r2 := alpha*alpha + beta*beta
		if r2 > 9.0 {
			tau := 3.0 / math.Sqrt(r2)
			m[i] = tau * alpha * slopes[i]
			m[i+1] = tau * beta * slopes[i]
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "M %.1f,%.1f", coords[0].x, ys[0])
	for i := range n - 1 {
		if dx[i] <= 1e-9 {
			fmt.Fprintf(&b, " L %.1f,%.1f", coords[i+1].x, ys[i+1])
			continue
		}
		third := dx[i] / 3.0
		cx1 := coords[i].x + third
		cy1 := clamp(ys[i]+m[i]*third, minY, maxY)
		cx2 := coords[i+1].x - third
		cy2 := clamp(ys[i+1]-m[i+1]*third, minY, maxY)
		fmt.Fprintf(&b, " C %.1f,%.1f %.1f,%.1f %.1f,%.1f", cx1, cy1, cx2, cy2, coords[i+1].x, ys[i+1])
	}
	return b.String()
}

func formatSmoothArea(coords []chartCoord, bottomY, minY, maxY float64) string {
	if len(coords) < 2 {
		return ""
	}
	path := formatSmoothPath(coords, minY, maxY)
	first := coords[0]
	last := coords[len(coords)-1]
	return fmt.Sprintf("%s L %.1f,%.1f L %.1f,%.1f Z", path, last.x, bottomY, first.x, bottomY)
}

func buildChartMarkers(
	sortedSlip []ProbPoint,
	autoCoords []chartCoord,
	fullCoords []chartCoord,
	legs []LegChartInput,
) []ChartMarker {
	if len(sortedSlip) < 2 {
		return nil
	}

	var markers []ChartMarker
	settledAtIdx := make(map[int]int) // slipIdx -> index in markers

	for _, leg := range legs {
		var settledPt *ProbPoint
		for i := range leg.Points {
			if leg.Points[i].State == StateCashed || leg.Points[i].State == StateBusted {
				settledPt = &leg.Points[i]
				break
			}
		}
		if settledPt == nil {
			continue
		}

		slipIdx := nearestSlipPointIndex(sortedSlip, settledPt.RecordedAt)
		verb := "cashed"
		tone := toneWon
		if settledPt.State == StateBusted {
			verb = "busted"
			tone = toneLost
		}
		label := strings.TrimSpace(leg.Label)
		if label != "" {
			label = label + " " + verb
		} else {
			label = strings.ToUpper(verb[:1]) + verb[1:]
		}

		if existingPos, ok := settledAtIdx[slipIdx]; ok {
			markers[existingPos].Label += " · " + label
			if settledPt.State == StateBusted {
				markers[existingPos].Tone = toneLost
			}
			continue
		}

		deltaLabel := ""
		if slipIdx > 0 {
			curPct := int(math.Round(clampProb(sortedSlip[slipIdx].Prob) * 100.0))
			prevPct := int(math.Round(clampProb(sortedSlip[slipIdx-1].Prob) * 100.0))
			deltaLabel = formatSignedPct(curPct - prevPct)
		}

		settledAtIdx[slipIdx] = len(markers)
		markers = append(markers, ChartMarker{
			X:          autoCoords[slipIdx].x,
			AutoY:      autoCoords[slipIdx].y,
			FullY:      fullCoords[slipIdx].y,
			Tone:       tone,
			Kind:       "settled",
			Label:      label,
			DeltaLabel: deltaLabel,
		})
	}

	type swingCandidate struct {
		absDelta float64
		idx      int
		marker   ChartMarker
	}
	var swings []swingCandidate
	for i := 1; i < len(sortedSlip); i++ {
		if _, isSettled := settledAtIdx[i]; isSettled {
			continue
		}
		note := strings.TrimSpace(sortedSlip[i].EventNote)
		if note == "" {
			continue
		}
		dp := clampProb(sortedSlip[i].Prob) - clampProb(sortedSlip[i-1].Prob)
		if math.Abs(dp) < markerSwingMinProb {
			continue
		}
		curPct := int(math.Round(clampProb(sortedSlip[i].Prob) * 100.0))
		prevPct := int(math.Round(clampProb(sortedSlip[i-1].Prob) * 100.0))
		tone := toneOnTrack
		if dp < 0 {
			tone = toneTrailing
		}
		swings = append(swings, swingCandidate{
			absDelta: math.Abs(dp),
			idx:      i,
			marker: ChartMarker{
				X:          autoCoords[i].x,
				AutoY:      autoCoords[i].y,
				FullY:      fullCoords[i].y,
				Tone:       tone,
				Kind:       "swing",
				Label:      note,
				DeltaLabel: formatSignedPct(curPct - prevPct),
			},
		})
	}

	sort.Slice(swings, func(i, j int) bool {
		if swings[i].absDelta != swings[j].absDelta {
			return swings[i].absDelta > swings[j].absDelta
		}
		return swings[i].idx < swings[j].idx
	})

	for _, cand := range swings {
		if len(markers) >= maxChartMarkers {
			break
		}
		tooClose := false
		for _, m := range markers {
			if math.Abs(cand.marker.X-m.X) < markerMinSpacingX {
				tooClose = true
				break
			}
		}
		if tooClose {
			continue
		}
		markers = append(markers, cand.marker)
	}

	sort.Slice(markers, func(i, j int) bool {
		return markers[i].X < markers[j].X
	})
	return markers
}

func nearestSlipPointIndex(pts []ProbPoint, target time.Time) int {
	bestIdx := 0
	bestDiff := pts[0].RecordedAt.Sub(target)
	if bestDiff < 0 {
		bestDiff = -bestDiff
	}
	for i := 1; i < len(pts); i++ {
		diff := pts[i].RecordedAt.Sub(target)
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff = diff
			bestIdx = i
		}
	}
	return bestIdx
}

func buildScrubPoints(pts []ProbPoint, autoCoords, fullCoords []chartCoord) []ChartScrubPoint {
	out := make([]ChartScrubPoint, len(pts))
	for i, pt := range pts {
		probPct := int(math.Round(clampProb(pt.Prob) * 100.0))
		deltaPct := ""
		if i > 0 {
			prevPct := int(math.Round(clampProb(pts[i-1].Prob) * 100.0))
			deltaPct = formatSignedPct(probPct - prevPct)
		}
		autoY := 0.0
		if i < len(autoCoords) {
			autoY = roundCoord(autoCoords[i].y)
		}
		out[i] = ChartScrubPoint{
			X:          roundCoord(fullCoords[i].x),
			AutoY:      autoY,
			FullY:      roundCoord(fullCoords[i].y),
			ProbPct:    probPct,
			DeltaPct:   deltaPct,
			ClockLabel: strings.TrimSpace(pt.ClockLabel),
			TimeLabel:  formatChartTime(pt.RecordedAt),
			EventNote:  strings.TrimSpace(pt.EventNote),
		}
	}
	return out
}

func formatSignedPct(delta int) string {
	if delta > 0 {
		return fmt.Sprintf("+%d%%", delta)
	}
	if delta < 0 {
		return fmt.Sprintf("%d%%", delta)
	}
	return ""
}

func roundCoord(v float64) float64 {
	return math.Round(v*10.0) / 10.0
}

func formatBreakSpan(t1, t2 time.Time) string {
	h1 := formatCompactHour(t1)
	h2 := formatCompactHour(t2)
	if h1 != "" && h2 != "" && h1 != h2 {
		return h1 + "→" + h2
	}
	c1 := formatChartTime(t1)
	c2 := formatChartTime(t2)
	if c1 == "" || c2 == "" {
		return ""
	}
	return c1 + "→" + c2
}

func formatCompactHour(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return strings.TrimSuffix(t.Format("3pm"), "m")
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
