package record

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	curveViewBox  = "0 0 320 124"
	curveWidth    = 320.0
	curveHeight   = 124.0
	curvePadLeft  = 36.0
	curvePadRight = 12.0
	curvePadTop   = 14.0
	curvePadBot   = 22.0

	matrixViewBox  = "0 0 320 160"
	matrixWidth    = 320.0
	matrixHeight   = 160.0
	matrixPadLeft  = 18.0
	matrixPadRight = 18.0
	matrixPadTop   = 22.0
	matrixPadBot   = 22.0
	matrixScoreMin = 35.0
	matrixScoreMax = 100.0
	matrixCutScore = 73.0

	scatterViewBox    = "0 0 320 168"
	scatterWidth      = 320.0
	scatterHeight     = 168.0
	scatterPadLeft    = 36.0
	scatterPadRight   = 18.0
	scatterPadTop     = 16.0
	scatterPadBot     = 26.0
	scatterDomainMin  = 15.0
	scatterDomainMax  = 90.0
	scatterMinSpan    = 10.0
	scatterCollidePx  = 24.0
	matrixCollidePx   = 12.0
	matrixQuadrantPad = 8.0
)

// ChartPoint holds template-ready SVG coordinates and popover metadata for one
// interactive point on a Record Book chart.
type ChartPoint struct {
	X        float64
	Y        float64
	Tone     string // semantic class suffix: positive, danger, warning, accent, neutral
	Label    string // short label or initials
	Title    string // popover heading, e.g. "Week 7 · Sunday Main"
	Subtitle string // popover detail, e.g. "+3.4u (cum +6.1u) · Parlay A · Clean Hit"
	Href     string // optional drill-down link, e.g. "/slips/42"
	LabelDX  float64
	LabelDY  float64
}

// CurveChart holds pure SVG path geometry and point metadata for a chronological
// trend line chart (Units P/L rollercoaster or mode/member trend).
type CurveChart struct {
	Show        bool
	ViewBox     string
	PathD       string
	AreaPathD   string
	ZeroY       float64
	HasZeroLine bool
	YMaxLabel   string
	YMinLabel   string
	StartLabel  string
	EndLabel    string
	Points      []ChartPoint
}

// MatrixChart holds pure SVG coordinates and quadrant counts for the Process
// vs. Outcome 2x2 slip scatter.
type MatrixChart struct {
	Show          bool
	ViewBox       string
	DividerX      float64
	DividerY      float64
	CleanHits     int
	ToughBeats    int
	TotalBailouts int
	BookDonations int
	Points        []ChartPoint
}

// ScatterChart holds pure SVG coordinates and break-even diagonal geometry for
// the Skill vs. Chalk member scatter.
type ScatterChart struct {
	Show        bool
	ViewBox     string
	BreakEvenX1 float64
	BreakEvenY1 float64
	BreakEvenX2 float64
	BreakEvenY2 float64
	XMinLabel   string
	XMaxLabel   string
	YMinLabel   string
	YMaxLabel   string
	Points      []ChartPoint
}

type chartCoord struct {
	x float64
	y float64
}

// BuildUnitsCurve builds the Co-Op season cumulative Units P/L curve from
// settled slips (WON, LOST, PUSH). Returns Show: false when fewer than 2
// settled slips exist.
func BuildUnitsCurve(entries []SlipEntry) CurveChart {
	settled := filterAndSortSlipEntries(entries)
	if len(settled) < 2 {
		return CurveChart{}
	}

	cumValues := make([]float64, len(settled))
	var cum float64
	minVal := 0.0
	maxVal := 0.0
	for i, e := range settled {
		cum += e.UnitsPL
		cumValues[i] = cum
		if cum < minVal {
			minVal = cum
		}
		if cum > maxVal {
			maxVal = cum
		}
	}

	if maxVal == minVal {
		minVal = -1
		maxVal = 1
	}
	span := maxVal - minVal
	pad := span * 0.12
	domMin := minVal - pad
	domMax := maxVal + pad

	minX := curvePadLeft
	maxX := curveWidth - curvePadRight
	topY := curvePadTop
	botY := curveHeight - curvePadBot

	mapY := func(v float64) float64 {
		frac := (v - domMin) / (domMax - domMin)
		return clampFloat(botY-frac*(botY-topY), topY, botY)
	}

	zeroY := mapY(0)
	coords := make([]chartCoord, len(settled))
	points := make([]ChartPoint, len(settled))
	for i, e := range settled {
		x := minX + (float64(i)/float64(len(settled)-1))*(maxX-minX)
		y := mapY(cumValues[i])
		coords[i] = chartCoord{x: x, y: y}

		points[i] = ChartPoint{
			X:        roundCoord(x),
			Y:        roundCoord(y),
			Tone:     processOutcomeTone(e.ProcessOutcome.Key),
			Title:    slipChartTitle(e),
			Subtitle: unitsCurveSubtitle(e, cumValues[i]),
			Href:     fmt.Sprintf("/slips/%d", e.Slip.ID),
		}
	}

	return CurveChart{
		Show:        true,
		ViewBox:     curveViewBox,
		PathD:       formatSmoothPath(coords, topY, botY),
		AreaPathD:   formatSmoothArea(coords, zeroY, topY, botY),
		ZeroY:       roundCoord(zeroY),
		HasZeroLine: true,
		YMaxLabel:   formatChartUnits(domMax),
		YMinLabel:   formatChartUnits(domMin),
		StartLabel:  shortWeekLabel(settled[0].Week),
		EndLabel:    shortWeekLabel(settled[len(settled)-1].Week),
		Points:      points,
	}
}

// BuildProcessMatrix builds the 2x2 Process vs. Outcome scatter from
// replay-graded decided (WON or LOST) Co-Op slips. Returns Show: false when
// fewer than 2 qualifying slips exist.
func BuildProcessMatrix(entries []SlipEntry) MatrixChart {
	type matrixItem struct {
		entry   SlipEntry
		score   float64
		won     bool
		outcome analyzer.ProcessOutcome
	}

	sorted := filterAndSortSlipEntries(entries)
	items := make([]matrixItem, 0, len(sorted))
	for _, e := range sorted {
		if e.Slip.Result != parlay.Won && e.Slip.Result != parlay.Lost {
			continue
		}
		score, ok := resolveMatrixScore(e)
		if !ok {
			continue
		}
		outcome := e.ProcessOutcome
		if outcome.Key == "" {
			grade := e.ParlayGrade
			if grade == "" {
				if score >= matrixCutScore {
					grade = "B"
				} else {
					grade = "C"
				}
			}
			outcome = analyzer.ClassifyProcessResult(grade, e.Slip.Result)
		}
		items = append(items, matrixItem{
			entry:   e,
			score:   clampFloat(score, matrixScoreMin, matrixScoreMax),
			won:     e.Slip.Result == parlay.Won,
			outcome: outcome,
		})
	}

	if len(items) < 2 {
		return MatrixChart{}
	}

	minX := matrixPadLeft
	maxX := matrixWidth - matrixPadRight
	topY := matrixPadTop
	botY := matrixHeight - matrixPadBot

	mapX := func(score float64) float64 {
		frac := (score - matrixScoreMin) / (matrixScoreMax - matrixScoreMin)
		return clampFloat(minX+frac*(maxX-minX), minX, maxX)
	}

	dividerX := mapX(matrixCutScore)
	dividerY := (topY + botY) / 2.0
	wonCenterY := (topY + dividerY) / 2.0
	lostCenterY := (dividerY + botY) / 2.0

	chart := MatrixChart{
		Show:     true,
		ViewBox:  matrixViewBox,
		DividerX: roundCoord(dividerX),
		DividerY: roundCoord(dividerY),
		Points:   make([]ChartPoint, 0, len(items)),
	}

	placed := make([]chartCoord, 0, len(items))
	for _, it := range items {
		switch it.outcome.Key {
		case "clean_hit":
			chart.CleanHits++
		case "tough_beat":
			chart.ToughBeats++
		case "total_bailout":
			chart.TotalBailouts++
		case "book_donation":
			chart.BookDonations++
		}

		baseX := mapX(it.score)
		baseY := lostCenterY
		minBoundY := dividerY + matrixQuadrantPad
		maxBoundY := botY - matrixQuadrantPad
		if it.won {
			baseY = wonCenterY
			minBoundY = topY + matrixQuadrantPad
			maxBoundY = dividerY - matrixQuadrantPad
		}

		minBoundX := minX + matrixQuadrantPad
		maxBoundX := dividerX - matrixQuadrantPad
		if it.score >= matrixCutScore {
			minBoundX = dividerX + matrixQuadrantPad
			maxBoundX = maxX - matrixQuadrantPad
		}

		pos := resolveMatrixOffset(
			clampFloat(baseX, minBoundX, maxBoundX),
			clampFloat(baseY, minBoundY, maxBoundY),
			minBoundX, maxBoundX, minBoundY, maxBoundY,
			placed,
		)
		placed = append(placed, pos)

		chart.Points = append(chart.Points, ChartPoint{
			X:        roundCoord(pos.x),
			Y:        roundCoord(pos.y),
			Tone:     processOutcomeTone(it.outcome.Key),
			Title:    slipChartTitle(it.entry),
			Subtitle: matrixSubtitle(it.entry, int(math.Round(it.score)), it.outcome),
			Href:     fmt.Sprintf("/slips/%d", it.entry.Slip.ID),
		})
	}

	return chart
}

// BuildSkillChalkScatter builds the Skill vs. Chalk scatter chart for qualified
// members (HitPct != nil && ImpliedLift != nil). Returns Show: false when fewer
// than 2 qualified members exist.
func BuildSkillChalkScatter(rows []MemberRow, season int) ScatterChart {
	type scatterItem struct {
		row         MemberRow
		meanImplied float64
		actualHit   float64
	}

	items := make([]scatterItem, 0, len(rows))
	minVal := math.Inf(1)
	maxVal := math.Inf(-1)
	for _, r := range rows {
		if r.HitPct == nil || r.ImpliedLift == nil {
			continue
		}
		actual := *r.HitPct
		implied := actual - *r.ImpliedLift
		items = append(items, scatterItem{
			row:         r,
			meanImplied: implied,
			actualHit:   actual,
		})
		minVal = math.Min(minVal, math.Min(implied, actual))
		maxVal = math.Max(maxVal, math.Max(implied, actual))
	}

	if len(items) < 2 {
		return ScatterChart{}
	}

	span := maxVal - minVal
	pad := math.Max(6.0, span*0.18)
	domMin := clampFloat(minVal-pad, scatterDomainMin, scatterDomainMax-scatterMinSpan)
	domMax := clampFloat(maxVal+pad, domMin+scatterMinSpan, scatterDomainMax)
	if domMax-domMin < scatterMinSpan {
		domMin = scatterDomainMin
		domMax = scatterDomainMax
	}

	minX := scatterPadLeft
	maxX := scatterWidth - scatterPadRight
	topY := scatterPadTop
	botY := scatterHeight - scatterPadBot

	mapX := func(v float64) float64 {
		frac := (v - domMin) / (domMax - domMin)
		return clampFloat(minX+frac*(maxX-minX), minX, maxX)
	}
	mapY := func(v float64) float64 {
		frac := (v - domMin) / (domMax - domMin)
		return clampFloat(botY-frac*(botY-topY), topY, botY)
	}

	points := make([]ChartPoint, len(items))
	labelPositions := make([]chartCoord, 0, len(items))
	for i, it := range items {
		x := mapX(it.meanImplied)
		y := mapY(it.actualHit)
		dx, dy := resolveScatterLabelOffset(x, y, minX, maxX, topY, botY, labelPositions)
		labelPositions = append(labelPositions, chartCoord{x: x + dx, y: y + dy})

		tone := "danger"
		if *it.row.ImpliedLift >= 0 {
			tone = "positive"
		}

		href := fmt.Sprintf("/record/members/%d", it.row.UserID)
		if season > 0 {
			href = fmt.Sprintf("%s?season=%d", href, season)
		}

		points[i] = ChartPoint{
			X:     roundCoord(x),
			Y:     roundCoord(y),
			Tone:  tone,
			Label: memberInitials(it.row.Name),
			Title: it.row.Name,
			Subtitle: fmt.Sprintf(
				"%.0f%% hit · %.0f%% implied (%+.1f%% lift) · %d-%d",
				it.actualHit,
				it.meanImplied,
				*it.row.ImpliedLift,
				it.row.WonLegs,
				it.row.LostLegs,
			),
			Href:    href,
			LabelDX: roundCoord(dx),
			LabelDY: roundCoord(dy),
		}
	}

	return ScatterChart{
		Show:        true,
		ViewBox:     scatterViewBox,
		BreakEvenX1: roundCoord(mapX(domMin)),
		BreakEvenY1: roundCoord(mapY(domMin)),
		BreakEvenX2: roundCoord(mapX(domMax)),
		BreakEvenY2: roundCoord(mapY(domMax)),
		XMinLabel:   fmt.Sprintf("%.0f%%", math.Round(domMin)),
		XMaxLabel:   fmt.Sprintf("%.0f%%", math.Round(domMax)),
		YMinLabel:   fmt.Sprintf("%.0f%%", math.Round(domMin)),
		YMaxLabel:   fmt.Sprintf("%.0f%%", math.Round(domMax)),
		Points:      points,
	}
}

func filterAndSortSlipEntries(entries []SlipEntry) []SlipEntry {
	out := make([]SlipEntry, 0, len(entries))
	for _, e := range entries {
		if e.Slip.Result != parlay.Won && e.Slip.Result != parlay.Lost && e.Slip.Result != parlay.Push {
			continue
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b SlipEntry) int {
		if c := cmp.Compare(a.Week.Season, b.Week.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Week.SeasonType, b.Week.SeasonType); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Week.WeekNum, b.Week.WeekNum); c != 0 {
			return c
		}
		if c := a.Slip.CreatedAt.Compare(b.Slip.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.Slip.ID, b.Slip.ID)
	})
	return out
}

func resolveMatrixScore(e SlipEntry) (float64, bool) {
	if e.ParlayScore > 0 {
		return float64(e.ParlayScore), true
	}
	norm := strings.ToUpper(strings.TrimSpace(e.ParlayGrade))
	norm = strings.TrimRight(norm, "+-")
	switch norm {
	case "A":
		return 92, true
	case "B":
		return 79, true
	case "C":
		return 66, true
	case "D":
		return 54, true
	case "F":
		return 40, true
	default:
		return 0, false
	}
}

func resolveMatrixOffset(
	baseX, baseY float64,
	minX, maxX, minY, maxY float64,
	placed []chartCoord,
) chartCoord {
	if !collidesWithin(baseX, baseY, placed, matrixCollidePx) {
		return chartCoord{x: baseX, y: baseY}
	}

	// Deterministic spiral rings keep overlapping slips tappable inside their quadrant.
	const maxSteps = 24
	for step := 1; step <= maxSteps; step++ {
		ring := float64(1 + (step-1)/8)
		angle := float64((step-1)%8) * (math.Pi / 4.0)
		radius := ring * matrixCollidePx
		candX := clampFloat(baseX+math.Cos(angle)*radius, minX, maxX)
		candY := clampFloat(baseY+math.Sin(angle)*radius, minY, maxY)
		if !collidesWithin(candX, candY, placed, matrixCollidePx*0.9) {
			return chartCoord{x: candX, y: candY}
		}
	}

	best := chartCoord{x: baseX, y: baseY}
	bestDist := nearestDist(baseX, baseY, placed)
	for step := range 16 {
		angle := float64(step) * (math.Pi / 8.0)
		candX := clampFloat(baseX+math.Cos(angle)*matrixCollidePx*1.8, minX, maxX)
		candY := clampFloat(baseY+math.Sin(angle)*matrixCollidePx*1.8, minY, maxY)
		if d := nearestDist(candX, candY, placed); d > bestDist {
			bestDist = d
			best = chartCoord{x: candX, y: candY}
		}
	}
	return best
}

func resolveScatterLabelOffset(
	x, y float64,
	minX, maxX, topY, botY float64,
	placedLabels []chartCoord,
) (float64, float64) {
	candidates := []chartCoord{
		{x: 0, y: -11},
		{x: 0, y: 15},
		{x: 15, y: 4},
		{x: -15, y: 4},
		{x: 14, y: -10},
		{x: -14, y: -10},
		{x: 14, y: 13},
		{x: -14, y: 13},
	}

	best := candidates[0]
	bestDist := -1.0
	for _, cand := range candidates {
		lx := x + cand.x
		ly := y + cand.y
		if lx < minX+6 || lx > maxX-6 || ly < topY+8 || ly > botY-4 {
			continue
		}
		if len(placedLabels) == 0 || !collidesWithin(lx, ly, placedLabels, scatterCollidePx) {
			return cand.x, cand.y
		}
		if d := nearestDist(lx, ly, placedLabels); d > bestDist {
			bestDist = d
			best = cand
		}
	}

	// Fallback if all candidates hit edges.
	if bestDist < 0 {
		dy := -11.0
		if y-11 < topY+8 {
			dy = 15.0
		}
		return 0, dy
	}
	return best.x, best.y
}

func collidesWithin(x, y float64, pts []chartCoord, radius float64) bool {
	r2 := radius * radius
	for _, p := range pts {
		dx := x - p.x
		dy := y - p.y
		if dx*dx+dy*dy < r2 {
			return true
		}
	}
	return false
}

func nearestDist(x, y float64, pts []chartCoord) float64 {
	if len(pts) == 0 {
		return math.Inf(1)
	}
	best := math.Inf(1)
	for _, p := range pts {
		d := math.Hypot(x-p.x, y-p.y)
		if d < best {
			best = d
		}
	}
	return best
}

func processOutcomeTone(key string) string {
	switch key {
	case "clean_hit":
		return "positive"
	case "tough_beat":
		return "accent"
	case "total_bailout":
		return "warning"
	case "book_donation":
		return "danger"
	default:
		return "neutral"
	}
}

func slipChartTitle(e SlipEntry) string {
	wk := weekLabel(e.Week)
	name := strings.TrimSpace(e.Slip.Name)
	if wk != "" && name != "" {
		return wk + " · " + name
	}
	if name != "" {
		return name
	}
	if wk != "" {
		return wk
	}
	return fmt.Sprintf("Slip #%d", e.Slip.ID)
}

func unitsCurveSubtitle(e SlipEntry, cum float64) string {
	parts := []string{
		fmt.Sprintf("%s (cum %s)", formatChartUnits(e.UnitsPL), formatChartUnits(cum)),
	}
	if g := strings.TrimSpace(e.ParlayGrade); g != "" {
		parts = append(parts, "Parlay "+g)
	}
	if lbl := strings.TrimSpace(e.ProcessOutcome.Label); lbl != "" {
		parts = append(parts, lbl)
	} else if e.Slip.Result == parlay.Push {
		parts = append(parts, "Push")
	}
	return strings.Join(parts, " · ")
}

func matrixSubtitle(e SlipEntry, score int, outcome analyzer.ProcessOutcome) string {
	var parts []string
	if g := strings.TrimSpace(e.ParlayGrade); g != "" {
		parts = append(parts, fmt.Sprintf("Parlay %s (%d)", g, score))
	} else {
		parts = append(parts, fmt.Sprintf("Score %d", score))
	}
	switch e.Slip.Result {
	case parlay.Won:
		parts = append(parts, "Won")
	case parlay.Lost:
		parts = append(parts, "Lost")
	}
	if outcome.Label != "" {
		parts = append(parts, outcome.Label)
	}
	return strings.Join(parts, " · ")
}

func weekLabel(w db.Week) string {
	if w.WeekNum > 0 {
		return fmt.Sprintf("Week %d", w.WeekNum)
	}
	return ""
}

func shortWeekLabel(w db.Week) string {
	if w.WeekNum > 0 {
		return fmt.Sprintf("Wk %d", w.WeekNum)
	}
	return ""
}

func formatChartUnits(v float64) string {
	if math.Abs(v) < 0.05 {
		return "0.0u"
	}
	return fmt.Sprintf("%+.1fu", v)
}

func memberInitials(name string) string {
	fields := strings.Fields(strings.TrimSpace(name))
	if len(fields) == 0 {
		return "?"
	}
	if len(fields) >= 2 {
		r1 := firstLetter(fields[0])
		r2 := firstLetter(fields[len(fields)-1])
		return strings.ToUpper(string([]rune{r1, r2}))
	}
	runes := []rune(fields[0])
	if len(runes) >= 2 {
		return strings.ToUpper(string(runes[:2]))
	}
	return strings.ToUpper(string(runes))
}

func firstLetter(s string) rune {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
	}
	return '?'
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func roundCoord(v float64) float64 {
	return math.Round(v*10.0) / 10.0
}

// formatSmoothPath computes a Fritsch-Carlson monotone cubic Bezier SVG path
// clamped inside [minY, maxY] so curves never overshoot local extrema.
func formatSmoothPath(coords []chartCoord, minY, maxY float64) string {
	n := len(coords)
	if n == 0 {
		return ""
	}
	if n == 1 {
		return fmt.Sprintf("M %.1f,%.1f", coords[0].x, clampFloat(coords[0].y, minY, maxY))
	}
	if n == 2 {
		return fmt.Sprintf(
			"M %.1f,%.1f L %.1f,%.1f",
			coords[0].x, clampFloat(coords[0].y, minY, maxY),
			coords[1].x, clampFloat(coords[1].y, minY, maxY),
		)
	}

	ys := make([]float64, n)
	for i, c := range coords {
		ys[i] = clampFloat(c.y, minY, maxY)
	}

	dx := make([]float64, n-1)
	slopes := make([]float64, n-1)
	for i := range n - 1 {
		dx[i] = coords[i+1].x - coords[i].x
		if dx[i] > 1e-9 {
			slopes[i] = (ys[i+1] - ys[i]) / dx[i]
		}
	}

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
		cy1 := clampFloat(ys[i]+m[i]*third, minY, maxY)
		cx2 := coords[i+1].x - third
		cy2 := clampFloat(ys[i+1]-m[i+1]*third, minY, maxY)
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
