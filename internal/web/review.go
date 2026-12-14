package web

import (
	"fmt"
	"math"
	"strconv"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// SlipReviewView is the slip panel's grading panel: the per-leg pills, the
// whole-ticket grade, the kickoff pacing, and the construction banners.
type SlipReviewView struct {
	Legs   map[int64]LegReviewView
	Parlay ParlayGradeView
	Pacing PacingView
	Lints  []LintView
}

// LegReviewView is the two pills on one leg and the receipts behind them.
type LegReviewView struct {
	Hit   HitChanceView
	Value ValuePillView
}

// HitChanceView is the tinted chance pill and its receipt.
type HitChanceView struct {
	Has             bool
	Percent         string
	Band            int
	Summary         string
	SourceLabel     string
	PayoutShareText string
	PayoutMultText  string
	ProbPct         float64
	PayoutSharePct  float64
}

// ValuePillView is the price tag pill and its receipt.
type ValuePillView struct {
	Has     bool
	Tag     string
	Slug    string
	Class   string
	Score   int
	Verdict string
	Rows    []ExplanationView
}

// ParlayGradeView is the whole-ticket grade card.
type ParlayGradeView struct {
	Has     bool
	Letter  string
	Class   string
	Score   int
	Verdict string
	Rows    []ExplanationView
}

// ExplanationView is one scoring row a receipt renders as-is.
type ExplanationView struct {
	Code       string
	Label      string
	Impact     int
	ImpactText string
	Detail     string
	AnchorHref string
	Positive   bool
	Negative   bool
}

// PacingView is the kickoff-window line and its note.
type PacingView struct {
	Line string
	Note string
}

// LintView is one construction finding rendered as a banner.
type LintView struct {
	Code          string
	SeverityLabel string
	SeverityKey   string
	Class         string
	Title         string
	Detail        string
	Legs          []AnalyzerLegView
}

// newSlipReviewView maps the analyzer's review into template slots. It never
// writes grading copy; every sentence comes from the analyzer's structs.
func newSlipReviewView(
	review analyzer.SlipReview,
	legs []db.Leg,
	names map[int64]string,
) SlipReviewView {
	view := SlipReviewView{
		Legs:   make(map[int64]LegReviewView, len(review.Legs)),
		Pacing: PacingView{Line: review.Pacing.Line, Note: review.Pacing.Note},
	}
	for _, report := range review.Legs {
		view.Legs[report.LegID] = legReviewView(report)
	}
	view.Parlay = parlayGradeView(review.Parlay)
	view.Lints = lintViews(review.Lints, legs, names)
	return view
}

// reviewForOwner keeps the construction banners that name one of the owner's
// legs, so the pick tray shows the viewer's own heads-ups even when the review
// covers the whole shared slip. The parlay grade and pacing still describe the
// whole ticket.
func reviewForOwner(review SlipReviewView, ownerID int64) SlipReviewView {
	filtered := review
	filtered.Lints = nil
	for _, lint := range review.Lints {
		for _, leg := range lint.Legs {
			if leg.OwnerID == ownerID {
				filtered.Lints = append(filtered.Lints, lint)
				break
			}
		}
	}
	return filtered
}

func legReviewView(report analyzer.LegReport) LegReviewView {
	view := LegReviewView{
		Hit:   hitChanceView(report.Hit),
		Value: valuePillView(report.Value),
	}
	return view
}

func hitChanceView(hit analyzer.HitChance) HitChanceView {
	return HitChanceView{
		Percent:         hit.Percent,
		Band:            hit.Band,
		Summary:         hit.Summary,
		Has:             hit.Percent != "",
		SourceLabel:     hit.SourceLabel(),
		PayoutShareText: hit.PayoutShareLine(),
		PayoutMultText:  hit.PayoutMultLine(),
		ProbPct:         roundClampedPct(hit.Prob * 100),
		PayoutSharePct:  roundClampedPct(hit.PayoutShare * 100),
	}
}

func valuePillView(value analyzer.ValueGrade) ValuePillView {
	if value.Tag == "" {
		return ValuePillView{}
	}
	view := ValuePillView{
		Has:     true,
		Tag:     string(value.Tag),
		Slug:    value.Tag.Slug(),
		Class:   priceTagClass(value.Tag),
		Score:   value.Score,
		Verdict: value.Verdict,
	}
	for _, row := range value.Facts() {
		view.Rows = append(view.Rows, explanationView(row))
	}
	return view
}

func parlayGradeView(grade analyzer.ParlayGrade) ParlayGradeView {
	if grade.Letter == "" {
		return ParlayGradeView{}
	}
	view := ParlayGradeView{
		Has:     true,
		Letter:  grade.Letter,
		Class:   gradeClass(grade.Letter),
		Score:   grade.Score,
		Verdict: grade.Verdict,
	}
	for _, row := range grade.Rows {
		view.Rows = append(view.Rows, explanationView(row))
	}
	return view
}

func explanationView(row analyzer.Explanation) ExplanationView {
	view := ExplanationView{
		Code:     row.Code,
		Label:    row.Label,
		Impact:   row.Impact,
		Detail:   row.Detail,
		Positive: row.Impact > 0,
		Negative: row.Impact < 0,
	}
	switch {
	case row.Impact > 0:
		view.ImpactText = fmt.Sprintf("+%d", row.Impact)
	case row.Impact < 0:
		view.ImpactText = strconv.Itoa(row.Impact)
	default:
		view.ImpactText = "0"
	}
	if row.Anchor != "" {
		view.AnchorHref = "#" + row.Anchor
	}
	return view
}

func lintViews(findings []analyzer.LintFinding, legs []db.Leg, names map[int64]string) []LintView {
	if len(findings) == 0 {
		return nil
	}
	byID := make(map[int64]db.Leg, len(legs))
	for _, leg := range legs {
		byID[leg.ID] = leg
	}
	views := make([]LintView, 0, len(findings))
	for _, finding := range findings {
		label, key, class := lintSeverity(finding.Severity)
		view := LintView{
			Code:          finding.Code,
			SeverityLabel: label,
			SeverityKey:   key,
			Class:         class,
			Title:         finding.Title,
			Detail:        finding.Detail,
		}
		for _, id := range finding.LegIDs {
			leg, ok := byID[id]
			if !ok {
				continue
			}
			view.Legs = append(view.Legs, AnalyzerLegView{
				LegID:     leg.ID,
				OwnerID:   leg.UserID,
				Owner:     names[leg.UserID],
				Selection: leg.Selection,
			})
		}
		views = append(views, view)
	}
	return views
}

func lintSeverity(severity analyzer.LintSeverity) (label, key, class string) {
	switch severity {
	case analyzer.LintRed:
		return "Red", "red", "lint-red"
	case analyzer.LintYellow:
		return "Yellow", "yellow", "lint-yellow"
	default:
		return "Green", "green", "lint-green"
	}
}

const (
	quadrantLeft       = 34.0
	quadrantRight      = 308.0
	quadrantTop        = 14.0
	quadrantBottom     = 124.0
	quadrantProbMin    = 0.05
	quadrantProbMax    = 0.95
	quadrantProbMid    = 0.50
	quadrantScoreMin   = 76.0
	quadrantScoreMax   = 94.0
	quadrantScoreMid   = 86.0
	quadrantSingleR    = 9.0
	quadrantMinR       = 6.5
	quadrantMaxR       = 13.0
	quadrantPayoutGain = 7.5
	quadrantRingOffset = 2.5
	quadrantNudgePad   = 2.0
	quadrantNudgeSteps = 12
)

// SlipQuadrantDot is one priced leg plotted on the Hit chance x Price tag
// quadrant.
type SlipQuadrantDot struct {
	LegID      int64
	Index      int
	Label      string
	X          float64
	Y          float64
	R          float64
	RingR      float64
	Band       int
	HasRedLint bool
}

// SlipQuadrantView holds pure-Go inline-SVG geometry (320x148 viewBox),
// leg-count compounding pills, takeaway copy, and dock summary fields for
// pre-game slip visuals.
type SlipQuadrantView struct {
	Show                bool
	Band                int
	CombinedPercent     string
	ImpliedPercent      string
	Dots                []SlipQuadrantDot
	MidlineX            float64
	MidlineY            float64
	HasVigDrag          bool
	VigNote             string
	RedCount            int
	GreenCount          int
	FairPct             float64
	FairCombinedProb    float64
	ImpliedCombinedProb float64
	Compounding         []analyzer.CompoundingStep
	Takeaway            string
}

// newSlipQuadrantView maps an analyzer.ChanceBreakdown into 320x148 inline-SVG
// quadrant coordinates, compounding pills, and takeaway copy. Returns Show=false
// when no priced legs are present.
func newSlipQuadrantView(breakdown analyzer.ChanceBreakdown) SlipQuadrantView {
	n := len(breakdown.Steps)
	if n == 0 {
		return SlipQuadrantView{}
	}

	dots := make([]SlipQuadrantDot, n)
	for i, step := range breakdown.Steps {
		r := quadrantSingleR
		if n > 1 {
			r = clampFloat(quadrantMinR+clampUnitProb(step.PayoutShare)*quadrantPayoutGain, quadrantMinR, quadrantMaxR)
		}
		score := float64(step.PriceScore)
		if step.PriceScore == 0 {
			score = quadrantScoreMid
		}
		dots[i] = SlipQuadrantDot{
			LegID:      step.LegID,
			Index:      i + 1,
			Label:      step.Label,
			X:          quadrantX(step.LegProb),
			Y:          quadrantY(score),
			R:          r,
			RingR:      r + quadrantRingOffset,
			Band:       step.Band,
			HasRedLint: step.HasRedLint,
		}
	}
	nudgeQuadrantDots(dots)

	return SlipQuadrantView{
		Show:                true,
		Band:                breakdown.CombinedBand,
		CombinedPercent:     parlay.FormatChance(breakdown.FairCombinedProb),
		ImpliedPercent:      parlay.FormatChance(breakdown.ImpliedCombinedProb),
		Dots:                dots,
		MidlineX:            quadrantX(quadrantProbMid),
		MidlineY:            quadrantY(quadrantScoreMid),
		HasVigDrag:          breakdown.HasVigDrag,
		VigNote:             breakdown.VigNote,
		RedCount:            breakdown.RedCount,
		GreenCount:          breakdown.GreenCount,
		FairPct:             roundClampedPct(breakdown.FairCombinedProb * 100),
		FairCombinedProb:    breakdown.FairCombinedProb,
		ImpliedCombinedProb: breakdown.ImpliedCombinedProb,
		Compounding:         breakdown.Compounding,
		Takeaway:            breakdown.Takeaway,
	}
}

func quadrantX(prob float64) float64 {
	t := clampUnitProb((prob - quadrantProbMin) / (quadrantProbMax - quadrantProbMin))
	return quadrantLeft + t*(quadrantRight-quadrantLeft)
}

func quadrantY(score float64) float64 {
	t := clampUnitProb((score - quadrantScoreMin) / (quadrantScoreMax - quadrantScoreMin))
	return quadrantBottom - t*(quadrantBottom-quadrantTop)
}

func nudgeQuadrantDots(dots []SlipQuadrantDot) {
	if len(dots) < 2 {
		return
	}
	for range quadrantNudgeSteps {
		moved := false
		for i := range dots {
			for j := i + 1; j < len(dots); j++ {
				dx := dots[j].X - dots[i].X
				dy := dots[j].Y - dots[i].Y
				dist := math.Hypot(dx, dy)
				minDist := dots[i].R + dots[j].R + quadrantNudgePad
				if dist >= minDist {
					continue
				}
				if dist < 1e-6 {
					dx, dy, dist = 1.0, 0.0, 1.0
				}
				overlap := (minDist - dist) * 0.5
				ux, uy := dx/dist, dy/dist
				dots[i].X -= ux * overlap
				dots[i].Y -= uy * overlap
				dots[j].X += ux * overlap
				dots[j].Y += uy * overlap
				moved = true
			}
		}
		for i := range dots {
			r := dots[i].R
			dots[i].X = clampFloat(dots[i].X, quadrantLeft+r, quadrantRight-r)
			dots[i].Y = clampFloat(dots[i].Y, quadrantTop+r, quadrantBottom-r)
		}
		if !moved {
			break
		}
	}
}

func clampFloat(v, minVal, maxVal float64) float64 {
	if math.IsNaN(v) || v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func roundClampedPct(pct float64) float64 {
	if math.IsNaN(pct) || math.IsInf(pct, 0) || pct <= 0 {
		return 0
	}
	if pct >= 100 {
		return 100
	}
	return math.Round(pct*10) / 10
}

func clampUnitProb(p float64) float64 {
	if math.IsNaN(p) || math.IsInf(p, 0) || p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	return p
}
