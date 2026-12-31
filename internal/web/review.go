package web

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// SlipReviewView is the slip panel's grading panel: the per-leg pills, the
// book's cut, the callout, the kickoff pacing, and the construction findings.
type SlipReviewView struct {
	From     string
	Legs     map[int64]LegReviewView
	Cut      BookCutView
	Callout  CalloutView
	Pacing   PacingView
	Lints    []LintView
	Notes    []LintView
	Rows     []LegLinkView
	MoreRows []LegLinkView
}

// HasAnything reports whether the review strip has any tag or line to draw.
func (v SlipReviewView) HasAnything() bool {
	return v.Cut.Has || v.Callout.Has || v.Pacing.Line != "" ||
		len(v.Lints) > 0 || len(v.Notes) > 0 || len(v.Rows) > 0 || len(v.MoreRows) > 0
}

// BookCutView is the book's cut chip and its receipt.
type BookCutView struct {
	Has      bool
	SharePct float64
	Dollars  int
	Headline string
	Short    string
	Compare  string
	Costly   []LegCostView
	Notes    []string
}

// LegCostView is one leg in the cut receipt's costliest list.
type LegCostView struct {
	LegID    int64
	Label    string
	SharePct float64
}

// CalloutView is the one problem worth raising on a slip.
type CalloutView struct {
	Has bool
	LegLinkView
}

// LegReviewView is one leg's pills and the receipts behind them. A fair leg
// shows only its chance pill, with its price verdict and rows inside that receipt.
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

// ValuePillView is a leg's price tag verdict, rendered as a pill and its
// receipt when Badge is set, or folded into the chance receipt when it is not.
type ValuePillView struct {
	Has     bool // the leg was graded with a Price tag
	Badge   bool // the tag renders its own pill; false for Fair Price
	Tag     string
	Slug    string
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
	Positive   bool
	Negative   bool
}

// PacingView is the kickoff-window line and its note.
type PacingView struct {
	Line string
	Note string
}

// LintView is one construction finding rendered as a row or a note chip.
type LintView struct {
	Code          string
	Kind          string
	KindLabel     string
	Symbol        string
	Short         string
	SeverityLabel string
	SeverityKey   string
	Class         string
	Title         string
	Detail        string
	Legs          []AnalyzerLegView
}

// LegLinkView is one finding or callout rendered as a details row with the
// legs it names, their compact pictures, and its kind symbol.
type LegLinkView struct {
	Code          string
	Kind          string
	KindLabel     string
	Symbol        string
	SeverityLabel string
	SeverityKey   string
	Class         string
	Short         string
	Title         string
	Detail        string
	From          string
	Callout       bool
	Legs          []AnalyzerLegView
	Pics          []LegVisual
	MorePics      int
	GuideHref     string
	GuideLabel    string
}

// LintSymbolView is the small kind symbol a named leg row carries.
type LintSymbolView struct {
	Has         bool
	Code        string
	Kind        string
	KindLabel   string
	Symbol      string
	SeverityKey string
	Short       string
}

// newSlipReviewView maps the analyzer's review into template slots. It never
// writes grading copy; every sentence comes from the analyzer's structs.
func newSlipReviewView(
	review analyzer.SlipReview,
	legs []db.Leg,
	names map[int64]string,
	visuals map[int64]LegVisual,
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
	view.Cut = bookCutView(review.Cut)
	view.Callout = calloutView(review.Callout, legs, names, visuals, from)
	view.Lints = lintViews(findingsWithoutCallout(review.Lints, review.Callout), legs, names, visuals)
	return finalizeTicketCheck(view)
}

// bookCutView maps the analyzer's ticket cut into the receipt's slots.
func bookCutView(cut analyzer.BookCut) BookCutView {
	if !cut.Has {
		return BookCutView{}
	}
	view := BookCutView{
		Has:      true,
		SharePct: roundClampedPct(cut.Share * 100),
		Dollars:  cut.Dollars,
		Headline: cut.Headline,
		Short:    cut.Short,
		Compare:  cut.Compare,
		Notes:    append([]string(nil), cut.Notes...),
	}
	for _, cost := range cut.Costly {
		view.Costly = append(view.Costly, LegCostView{
			LegID:    cost.LegID,
			Label:    cost.Label,
			SharePct: roundClampedPct(cost.Share * 100),
		})
	}
	return view
}

// calloutView maps the analyzer's callout into the ticket check's link row.
func calloutView(
	callout analyzer.Callout,
	legs []db.Leg,
	names map[int64]string,
	visuals map[int64]LegVisual,
	from string,
) CalloutView {
	if callout.Code == "" {
		return CalloutView{}
	}
	symbol, kindLabel := lintKindSymbol(callout.Kind)
	severityLabel, severityKey := "Yellow", "yellow"
	if callout.Code == analyzer.CalloutConflict {
		severityLabel, severityKey = "Red", "red"
	}
	link := LegLinkView{
		Code:          callout.Code,
		Kind:          string(callout.Kind),
		KindLabel:     kindLabel,
		Symbol:        symbol,
		SeverityLabel: severityLabel,
		SeverityKey:   severityKey,
		Class:         calloutClass(callout.Code),
		Short:         callout.Short,
		Title:         callout.Title,
		Detail:        callout.Detail,
		From:          from,
		Callout:       true,
		Legs:          analyzerLegViews(callout.LegIDs, legs, names, visuals),
		GuideHref:     "/docs/grading#ticket-cost",
		GuideLabel:    "What the callout means",
	}
	link.Pics, link.MorePics = legLinkPics(link.Legs)
	return CalloutView{Has: true, LegLinkView: link}
}

// finalizeTicketCheck splits findings into note chips and leg-link rows,
// keeps at most three rows on screen (counting the callout), and hides the
// rest behind the more control.
func finalizeTicketCheck(view SlipReviewView) SlipReviewView {
	view.Notes = nil
	view.Rows = nil
	view.MoreRows = nil
	seen := make(map[string]bool)
	var findings []LintView
	for _, lint := range view.Lints {
		key := lintDedupeKey(lint.Code, lint.Legs)
		if seen[key] {
			continue
		}
		seen[key] = true
		if lint.SeverityKey == "note" {
			view.Notes = append(view.Notes, lint)
			continue
		}
		findings = append(findings, lint)
	}
	slices.SortStableFunc(findings, func(left, right LintView) int {
		return lintSeverityOrder(left.SeverityKey) - lintSeverityOrder(right.SeverityKey)
	})
	limit := 3
	if view.Callout.Has {
		limit = 2
	}
	links := make([]LegLinkView, 0, len(findings))
	for _, lint := range findings {
		links = append(links, lintLinkView(lint, view.From))
	}
	if len(links) > limit {
		view.Rows = links[:limit]
		view.MoreRows = links[limit:]
	} else {
		view.Rows = links
	}
	return view
}

func lintDedupeKey(code string, legs []AnalyzerLegView) string {
	ids := make([]int64, 0, len(legs))
	for _, leg := range legs {
		ids = append(ids, leg.LegID)
	}
	slices.Sort(ids)
	return fmt.Sprintf("%s:%v", code, ids)
}

func lintSeverityOrder(key string) int {
	switch key {
	case "red":
		return 0
	case "yellow":
		return 1
	case "green":
		return 2
	default:
		return 3
	}
}

func lintLinkView(lint LintView, from string) LegLinkView {
	short := lint.Short
	if short == "" {
		short = lint.Title
	}
	kind := lint.Kind
	kindLabel := lint.KindLabel
	symbol := lint.Symbol
	if symbol == "" {
		symbol, kindLabel = lintKindSymbol(analyzer.LintKind(kind))
	}
	guide := "/docs/grading#lint-" + lint.Code
	link := LegLinkView{
		Code:          lint.Code,
		Kind:          kind,
		KindLabel:     kindLabel,
		Symbol:        symbol,
		SeverityLabel: lint.SeverityLabel,
		SeverityKey:   lint.SeverityKey,
		Class:         lint.Class,
		Short:         short,
		Title:         lint.Title,
		Detail:        lint.Detail,
		From:          from,
		Legs:          lint.Legs,
		GuideHref:     guide,
		GuideLabel:    "What this finding means",
	}
	link.Pics, link.MorePics = legLinkPics(link.Legs)
	return link
}

func legLinkPics(legs []AnalyzerLegView) ([]LegVisual, int) {
	pics := make([]LegVisual, 0, 3)
	total := 0
	for _, leg := range legs {
		if !leg.Visual.Show {
			continue
		}
		total++
		if len(pics) < 3 {
			pic := leg.Visual
			pic.Compact = true
			pics = append(pics, pic)
		}
	}
	if total > 3 {
		return pics, total - 3
	}
	return pics, 0
}

// legSymbols maps each leg in a finding row (or the callout) to the symbol of
// its loudest finding.
func legSymbols(view SlipReviewView) map[int64]LintSymbolView {
	out := make(map[int64]LintSymbolView)
	assign := func(link LegLinkView) {
		for _, leg := range link.Legs {
			if _, ok := out[leg.LegID]; ok {
				continue
			}
			out[leg.LegID] = LintSymbolView{
				Has:         true,
				Code:        link.Code,
				Kind:        link.Kind,
				KindLabel:   link.KindLabel,
				Symbol:      link.Symbol,
				SeverityKey: link.SeverityKey,
				Short:       link.Short,
			}
		}
	}
	if view.Callout.Has {
		assign(view.Callout.LegLinkView)
	}
	for _, link := range view.Rows {
		assign(link)
	}
	for _, link := range view.MoreRows {
		assign(link)
	}
	return out
}

func lintKindSymbol(kind analyzer.LintKind) (symbol, label string) {
	switch kind {
	case analyzer.LintTogether:
		return "≈", "Together"
	case analyzer.LintApart:
		return "≠", "Apart"
	case analyzer.LintCrowded:
		return "≡", "Crowded"
	case analyzer.LintBook:
		return "$", "Book"
	case analyzer.LintReport:
		return "!", "Report"
	default:
		return "•", "Finding"
	}
}

func calloutClass(code string) string {
	if code == analyzer.CalloutConflict {
		return "border-danger bg-danger-soft text-danger-ink"
	}
	return "border-warning bg-warning-soft text-warning-ink"
}

// findingsWithoutCallout drops the first Red finding when it is the conflict
// callout, so the same finding does not show twice on one screen.
func findingsWithoutCallout(findings []analyzer.LintFinding, callout analyzer.Callout) []analyzer.LintFinding {
	if callout.Code != analyzer.CalloutConflict {
		return findings
	}
	out := make([]analyzer.LintFinding, 0, len(findings))
	dropped := false
	for _, finding := range findings {
		if !dropped && finding.Severity == analyzer.LintRed {
			dropped = true
			continue
		}
		out = append(out, finding)
	}
	return out
}

// slipReviewViewFor builds a slip review view. A Versus slip scopes its book
// cut, callout, and findings to the viewer's own ticket through ForTicket
// (which builds on ForViewer), before and after reveal; a Co-Op slip keeps the
// whole shared ticket.
func slipReviewViewFor(
	reviewed analyzer.ReviewedSlip,
	visibleLegs []db.Leg,
	viewerLegs []db.Leg,
	names map[int64]string,
	visuals map[int64]LegVisual,
	from string,
	isVersus bool,
) SlipReviewView {
	view := newSlipReviewView(reviewed.Review, visibleLegs, names, visuals, from)
	if !isVersus {
		return view
	}
	scoped := newSlipReviewView(reviewed.ForTicket(viewerLegs).Review, visibleLegs, names, visuals, from)
	view.Cut = scoped.Cut
	view.Callout = scoped.Callout
	view.Lints = scoped.Lints
	view.Notes = scoped.Notes
	view.Rows = scoped.Rows
	view.MoreRows = scoped.MoreRows
	return view
}

// reviewForOwner keeps the construction banners that name one of the owner's
// legs, so the pick tray shows the viewer's own heads-ups even when the review
// covers the whole shared slip. The book's cut, callout, and pacing still
// describe the shared ticket.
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
	return finalizeTicketCheck(filtered)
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
		Badge:   priceTagBadge(value.Tag),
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

// priceTagBadge reports whether a Price tag wears a pill badge on a leg
// surface. Fair Price keeps its tag for ranking, filters, and reports but has
// no badge; its facts sit in the leg's Hit chance receipt instead.
func priceTagBadge(tag analyzer.PriceTag) bool {
	return tag == analyzer.PriceTagGood || tag == analyzer.PriceTagRipOff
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
	return view
}

func lintViews(
	findings []analyzer.LintFinding,
	legs []db.Leg,
	names map[int64]string,
	visuals map[int64]LegVisual,
) []LintView {
	if len(findings) == 0 {
		return nil
	}
	views := make([]LintView, 0, len(findings))
	for _, finding := range findings {
		label, key, class := lintSeverity(finding.Severity)
		symbol, kindLabel := lintKindSymbol(finding.Kind)
		short := finding.Short
		if short == "" {
			short = finding.Title
		}
		views = append(views, LintView{
			Code:          finding.Code,
			Kind:          string(finding.Kind),
			KindLabel:     kindLabel,
			Symbol:        symbol,
			Short:         short,
			SeverityLabel: label,
			SeverityKey:   key,
			Class:         class,
			Title:         finding.Title,
			Detail:        finding.Detail,
			Legs:          analyzerLegViews(finding.LegIDs, legs, names, visuals),
		})
	}
	return views
}

func analyzerLegViews(
	ids []int64,
	legs []db.Leg,
	names map[int64]string,
	visuals map[int64]LegVisual,
) []AnalyzerLegView {
	if len(ids) == 0 {
		return nil
	}
	byID := make(map[int64]db.Leg, len(legs))
	for _, leg := range legs {
		byID[leg.ID] = leg
	}
	out := make([]AnalyzerLegView, 0, len(ids))
	for _, id := range ids {
		leg, ok := byID[id]
		if !ok {
			continue
		}
		out = append(out, AnalyzerLegView{
			LegID:     leg.ID,
			OwnerID:   leg.UserID,
			Owner:     names[leg.UserID],
			Selection: leg.Selection,
			Visual:    visuals[leg.ID],
		})
	}
	return out
}

func lintSeverity(severity analyzer.LintSeverity) (label, key, class string) {
	switch severity {
	case analyzer.LintRed:
		label, key = "Red", "red"
	case analyzer.LintYellow:
		label, key = "Yellow", "yellow"
	case analyzer.LintNote:
		label, key = "Note", "note"
	default:
		label, key = "Green", "green"
	}
	return label, key, analyzerSeverityClass(key)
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
