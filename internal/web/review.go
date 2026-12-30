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
	From   string
	Legs   map[int64]LegReviewView
	Parlay ParlayGradeView
	Pacing PacingView
	Lints  []LintView
}

// LegReviewView is the two pills on one leg and the receipts behind them.
type LegReviewView struct {
	From  string
	Hit   HitChanceView
	Value ValuePillView
}

// HitChanceView is the tinted chance pill and its receipt.
type HitChanceView struct {
	Has             bool
	Percent         string
	Implied         bool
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
	From    string
	Has     bool
	Letter  string
	Class   string
	Score   int
	Verdict string
	Rows    []ExplanationView
}

// ExplanationView is one scoring row a receipt renders as-is.
type ExplanationView struct {
	From       string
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
	from string,
) SlipReviewView {
	view := SlipReviewView{
		From:   from,
		Legs:   make(map[int64]LegReviewView, len(review.Legs)),
		Pacing: PacingView{Line: review.Pacing.Line, Note: review.Pacing.Note},
	}
	for _, report := range review.Legs {
		view.Legs[report.LegID] = legReviewView(report, from)
	}
	view.Parlay = parlayGradeView(review.Parlay, from)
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

func legReviewView(report analyzer.LegReport, from string) LegReviewView {
	view := LegReviewView{
		From:  from,
		Hit:   hitChanceView(report.Hit),
		Value: valuePillView(report.Value, from),
	}
	return view
}

func hitChanceView(hit analyzer.HitChance) HitChanceView {
	return HitChanceView{
		Percent:         hit.Percent,
		Implied:         hit.Percent != "" && !hit.NoVig,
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

func valuePillView(value analyzer.ValueGrade, from string) ValuePillView {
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
		view.Rows = append(view.Rows, explanationView(row, from))
	}
	return view
}

func parlayGradeView(grade analyzer.ParlayGrade, from string) ParlayGradeView {
	if grade.Letter == "" {
		return ParlayGradeView{}
	}
	view := ParlayGradeView{
		From:    from,
		Has:     true,
		Letter:  grade.Letter,
		Class:   gradeClass(grade.Letter),
		Score:   grade.Score,
		Verdict: grade.Verdict,
	}
	for _, row := range grade.Rows {
		view.Rows = append(view.Rows, explanationView(row, from))
	}
	return view
}

func explanationView(row analyzer.Explanation, from string) ExplanationView {
	view := ExplanationView{
		From:     from,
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

const minCompoundingBarWidthPct = 4.0

// CompoundingBarView is one leg-count bar in the horizontal hit-chance
// staircase.
type CompoundingBarView struct {
	Count    int
	Label    string  // "1 leg", "2 legs", ...
	Percent  string  // whole percent from analyzer.CompoundingStep.Percent
	WidthPct float64 // clamped [4, 100] so tiny tail odds remain visible
	Band     int     // chance-1..4 color token
	Current  bool
}

// SlipCompoundingView holds horizontal hit-chance staircase bars, vig note,
// takeaway copy, and dock summary fields for pre-game slip visuals.
type SlipCompoundingView struct {
	Show                bool
	Band                int
	CombinedPercent     string
	ImpliedPercent      string
	HasVigDrag          bool
	VigNote             string
	RedCount            int
	GreenCount          int
	FairPct             float64
	FairCombinedProb    float64
	ImpliedCombinedProb float64
	Bars                []CompoundingBarView
	Takeaway            string
	PlayerCompare       bool
	PlayerCombinedProb  float64
	PlayerCompareLine   string
}

// newSlipCompoundingView maps an analyzer.ChanceBreakdown into horizontal
// staircase bars, vig note, takeaway copy, and dock summary fields. Returns
// Show=false when no priced legs are present.
func newSlipCompoundingView(breakdown analyzer.ChanceBreakdown) SlipCompoundingView {
	if len(breakdown.Steps) == 0 {
		return SlipCompoundingView{}
	}

	var bars []CompoundingBarView
	if len(breakdown.Compounding) > 0 {
		bars = make([]CompoundingBarView, len(breakdown.Compounding))
		for i, step := range breakdown.Compounding {
			label := fmt.Sprintf("%d legs", step.Count)
			if step.Count == 1 {
				label = "1 leg"
			}
			bars[i] = CompoundingBarView{
				Count:    step.Count,
				Label:    label,
				Percent:  step.Percent,
				WidthPct: clampFloat(roundClampedPct(step.Prob*100), minCompoundingBarWidthPct, 100),
				Band:     step.Band,
				Current:  step.Current,
			}
		}
	}

	return SlipCompoundingView{
		Show:                true,
		Band:                breakdown.CombinedBand,
		CombinedPercent:     parlay.FormatChance(breakdown.FairCombinedProb),
		ImpliedPercent:      parlay.FormatChance(breakdown.ImpliedCombinedProb),
		HasVigDrag:          breakdown.HasVigDrag,
		VigNote:             breakdown.VigNote,
		RedCount:            breakdown.RedCount,
		GreenCount:          breakdown.GreenCount,
		FairPct:             roundClampedPct(breakdown.FairCombinedProb * 100),
		FairCombinedProb:    breakdown.FairCombinedProb,
		ImpliedCombinedProb: breakdown.ImpliedCombinedProb,
		Bars:                bars,
		Takeaway:            breakdown.Takeaway,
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
