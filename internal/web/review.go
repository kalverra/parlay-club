package web

import (
	"fmt"
	"math"
	"strconv"
	"strings"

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
	waterfallWidth   = 320.0
	waterfallPadX    = 8.0
	waterfallMinX    = waterfallPadX
	waterfallMaxX    = waterfallWidth - waterfallPadX
	waterfallTopY    = 8.0
	waterfallBottomY = 80.0
	waterfallMaxText = 12
)

// ChanceWaterfallNode is one leg point along the pre-game hit-chance waterfall.
type ChanceWaterfallNode struct {
	LegID      int64
	Index      int
	ShortLabel string
	Percent    string
	X          float64
	Y          float64
	Band       int
	IsSteepest bool
}

// ChanceWaterfallView holds pure-Go inline-SVG geometry (320x96 viewBox) and
// driver summary fields for the pre-game hit-chance waterfall in pick-tray.
type ChanceWaterfallView struct {
	Show                bool
	Band                int
	CombinedPercent     string
	ImpliedPercent      string
	LinePoints          string
	AreaPoints          string
	BaselineY           float64
	Nodes               []ChanceWaterfallNode
	HasVigDrag          bool
	VigNote             string
	SteepestNote        string
	RedCount            int
	GreenCount          int
	FairPct             float64
	FairCombinedProb    float64
	ImpliedCombinedProb float64
}

// newChanceWaterfallView maps an analyzer.ChanceBreakdown into 320x96 inline-SVG
// waterfall coordinates and driver labels. Returns Show=false when no priced
// legs are present.
func newChanceWaterfallView(breakdown analyzer.ChanceBreakdown) ChanceWaterfallView {
	n := len(breakdown.Steps)
	if n == 0 {
		return ChanceWaterfallView{}
	}

	nodes := make([]ChanceWaterfallNode, n)
	linePts := make([]string, 0, n+1)
	areaPts := make([]string, 0, n+3)

	linePts = append(linePts, fmt.Sprintf("%.1f,%.1f", waterfallMinX, waterfallTopY))
	areaPts = append(areaPts, fmt.Sprintf("%.1f,%.1f", waterfallMinX, waterfallBottomY))
	areaPts = append(areaPts, fmt.Sprintf("%.1f,%.1f", waterfallMinX, waterfallTopY))

	spanX := waterfallMaxX - waterfallMinX
	spanY := waterfallBottomY - waterfallTopY

	for i, step := range breakdown.Steps {
		x := waterfallMinX + float64(i+1)*spanX/float64(n)
		y := waterfallTopY + (1.0-clampUnitProb(step.CumulativeProb))*spanY

		label := fmt.Sprintf("L%d", i+1)
		if n <= 4 {
			label = compactWaterfallLabel(step.Label, i+1)
		}

		nodes[i] = ChanceWaterfallNode{
			LegID:      step.LegID,
			Index:      i + 1,
			ShortLabel: label,
			Percent:    parlay.FormatChance(step.CumulativeProb),
			X:          x,
			Y:          y,
			Band:       step.Band,
			IsSteepest: step.IsSteepest,
		}
		pt := fmt.Sprintf("%.1f,%.1f", x, y)
		linePts = append(linePts, pt)
		areaPts = append(areaPts, pt)
	}

	lastX := nodes[n-1].X
	areaPts = append(areaPts, fmt.Sprintf("%.1f,%.1f", lastX, waterfallBottomY))

	return ChanceWaterfallView{
		Show:                true,
		Band:                breakdown.CombinedBand,
		CombinedPercent:     parlay.FormatChance(breakdown.FairCombinedProb),
		ImpliedPercent:      parlay.FormatChance(breakdown.ImpliedCombinedProb),
		LinePoints:          strings.Join(linePts, " "),
		AreaPoints:          strings.Join(areaPts, " "),
		BaselineY:           waterfallBottomY,
		Nodes:               nodes,
		HasVigDrag:          breakdown.HasVigDrag,
		VigNote:             breakdown.VigNote,
		SteepestNote:        breakdown.SteepestNote,
		RedCount:            breakdown.RedCount,
		GreenCount:          breakdown.GreenCount,
		FairPct:             roundClampedPct(breakdown.FairCombinedProb * 100),
		FairCombinedProb:    breakdown.FairCombinedProb,
		ImpliedCombinedProb: breakdown.ImpliedCombinedProb,
	}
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

func compactWaterfallLabel(label string, index int) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		return fmt.Sprintf("L%d", index)
	}
	runes := []rune(trimmed)
	if len(runes) <= waterfallMaxText {
		return trimmed
	}
	return string(runes[:waterfallMaxText-1]) + "…"
}
