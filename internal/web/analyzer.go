package web

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// AnalyzerView is the sharp-friend banner under the slip's legs.
type AnalyzerView struct {
	Clean    bool
	Grade    GradeView
	Warnings []AnalyzerWarningView
}

// GradeView is a clickable Build Grade pill with 3-layer progressive disclosure.
type GradeView struct {
	Letter          string
	DisplayGrade    string // e.g. "A-", "B+", "C-", "D", "F" (falls back to Letter)
	Descriptor      string // 2-word structural reality check
	Score           int
	Class           string
	Summary         string
	GroundRule      string // pinned 1-sentence ground-rule banner for Layer 2
	HitChance       string // e.g. "~61%" or "~0.4%"; empty when CalibratedProb <= 0
	HitReality      string // e.g. "61% est." (Model Context)
	VegasImplied    string // e.g. "13% implied" (Vegas Implied)
	VegasReality    string // e.g. "13% implied"
	FairNoVig       string // e.g. "54% fair" (Fair No-Vig Est.)
	RawModel        string // e.g. "56% model" (Model Context)
	HoldText        string // e.g. "4.5% hold"
	TicketHoldText  string // e.g. "Book's cut on the whole ticket: ~21%" (slip drawer only)
	CorrTaxText     string // e.g. "12.0% SGP tax"
	HasMarketBox    bool
	ThinData        bool
	ThinReason      string
	ReachKey        string // reach band key, e.g. "lottery"
	ReachLabel      string // "Realistic" | "Fun shot" | "Long shot" | "Lottery ticket"
	ReachBarPct     int    // 0..100 position on the drawer's Realistic -> Lottery Ticket bar
	ReachPctText    string // e.g. "0.4%"
	OnPaceKey       string // projected reach band at the full slip size; empty when no projection
	OnPaceChip      string // "On pace: Lottery ticket · 0.5% at 6"
	OnPaceLine      string // "On pace for a Lottery ticket: about 0.5% at 6 legs. Somebody grab a favorite."
	Fit             *FitView
	Breakdown       []GradeComponentView
	BookCutSummary  string
	SynergySummary  string
	ContextSummary  string
	PayoutLabel     string // "Clean price" | "Fair price" | "Slight juice" | "Steep vig"
	PayoutToneClass string // matches Price efficiency pillar tone
	Uncertain       bool
	CorrSummary     string
	Pillars         []PillarView
	Why             []string
	Factors         []GradeFactorView
	SignalPills     []SignalPillView  // max 3 clickable Layer 1/2 pills
	ContextRadar    []ContextNoteView // max 4 "Why the line is here" context notes
	HeadsUp         string            // strongest Against note, shown on glance card even on A grades
	ModelLean       *ModelLeanView    // independent model lean (nil when unavailable/inadequate)
	CleanupNudge    string            // optional 1-line structural improvement
	WhyPopovers     []GradeWhyPopover // Layer 3 live-slip popovers
	ModelCard       []string          // 4-bullet Model Card
}

// FitView carries the ticket context for a leg's one grade. The grade itself
// is the GradeView around it.
type FitView struct {
	Role       string   // friendly role label, e.g. "Stack piece"
	RoleKey    string   // stable role key, e.g. "stack_piece"
	Reasons    []string // 1–3 friendly lines naming the other legs and owners
	TicketLine string   // payout share and without-this-leg chance; empty when the leg adds no lift
}

// GradeComponentView is one tappable row at the top of a grade drawer. Its
// points carry a sign, and its anchor names the detail section it scrolls to.
type GradeComponentView struct {
	Key        string
	Label      string
	Points     int
	PointsText string // "76" for the base row, "+3"/"-7" for signed adjustments
	Line       string
	Anchor     string
	Positive   bool
	Negative   bool
}

// ModelLeanView formats an analyzer.ModelLean for the drawer and glance card.
type ModelLeanView struct {
	Copy         string // e.g. "Our model leans Under: 58% vs. market 52%."
	Source       string // "v2 prop model" | "nfelo"
	CountsToward bool   // true when the real-line gate passed for this market
	GateNote     string // "Explain-only until it beats real lines" or passed sample note
	ShowOnGlance bool   // true when |model - fair| >= 4 percentage points
}

// SignalPillView is a compact clickable diagnostic badge on Layer 1 cards.
type SignalPillView struct {
	Key       string
	Icon      string
	Label     string
	Tone      string
	ToneClass string
	Target    string // "synergy", "book_cut", "hit_rate", "context"
	Detail    string
}

// ContextNoteView is one "Why the line is here" context fact.
type ContextNoteView struct {
	Label    string
	Explains string
	Against  bool
}

// GradeWhyPopover is one Layer 3 inline "Why does this matter?" micro-lesson
// interpolating the live slip or leg numbers.
type GradeWhyPopover struct {
	Key     string
	Title   string
	Summary string
	Body    string
}

// PillarView is one v2 scoring pillar inside a grade breakdown popover.
type PillarView struct {
	Key       string
	Label     string
	Score     int
	Tone      string
	ToneClass string
	BarClass  string
	Summary   string
}

// GradeFactorView is one scoring adjustment in a grade breakdown.
type GradeFactorView struct {
	Rule      string
	Label     string
	DeltaText string
	Positive  bool
	Negative  bool
	Detail    string
}

// AnalyzerWarningView is one banner card.
type AnalyzerWarningView struct {
	Rule     string
	Severity string
	Class    string
	Message  string
	Legs     []AnalyzerLegView
}

// AnalyzerLegView is one leg a warning names, with the person who owns it.
type AnalyzerLegView struct {
	LegID     int64
	OwnerID   int64
	Owner     string
	Selection string
}

// AnalyzerGuidePage is the in-app grading rubric and analyzer rule reference.
type AnalyzerGuidePage struct {
	Page
	BackURL      string
	Nav          []DocsNavView
	EngineName   string
	V2Active     bool
	ModelCard    []string
	Pillars      []GuidePillarView
	LegWeights   string
	LegScriptWts string
	SlipWeights  string
	Rubric       analyzer.RubricDoc
	Bands        []GuideBandView
	Categories   []GuideRuleCategoryView
}

// GuidePillarView documents one v2 grading pillar on the guide page.
type GuidePillarView struct {
	Key        string
	Label      string
	LegWeight  string
	SlipWeight string
	Summary    string
	Points     []string
}

// GuideBandView is one letter-grade score band on the guide page.
type GuideBandView struct {
	Letter      string
	Range       string
	Description string
	Class       string
}

// GuideRuleCategoryView groups analyzer rules under a category heading.
type GuideRuleCategoryView struct {
	Name  string
	Rules []GuideRuleView
}

// GuideRuleView is one analyzer rule card on the guide page.
type GuideRuleView struct {
	ID            string
	Title         string
	SeverityLabel string
	SeverityClass string
	Threshold     string
	Rationale     string
	Example       string
}

// analyzerGuide serves GET /analyzer/guide and GET /docs/grading, rendering the
// live analyzer rules and A-F grading rubric.
func (h *slipHandlers) analyzerGuide(w http.ResponseWriter, r *http.Request) {
	backURL := safeReturnPath(r.URL.Query().Get("from"))
	rubric := analyzer.GradeRubric()

	bands := make([]GuideBandView, 0, len(rubric.Bands))
	for _, band := range rubric.Bands {
		bands = append(bands, GuideBandView{
			Letter:      band.Letter,
			Range:       band.Range,
			Description: band.Description,
			Class:       gradeClass(band.Letter),
		})
	}

	docs := analyzer.RuleDocs()
	var categories []GuideRuleCategoryView
	catIndex := make(map[string]int)
	for _, doc := range docs {
		sevLabel, sevClass := analyzerSeverity(doc.Severity)
		ruleView := GuideRuleView{
			ID:            doc.ID,
			Title:         doc.Title,
			SeverityLabel: sevLabel,
			SeverityClass: sevClass,
			Threshold:     doc.Threshold,
			Rationale:     doc.Rationale,
			Example:       doc.Example,
		}
		idx, ok := catIndex[doc.Category]
		if !ok {
			idx = len(categories)
			catIndex[doc.Category] = idx
			categories = append(categories, GuideRuleCategoryView{Name: doc.Category})
		}
		categories[idx].Rules = append(categories[idx].Rules, ruleView)
	}

	engine := h.deps.GradingEngine
	if engine == nil {
		engine = analyzer.ActiveEngine
	}
	engineName := "v1"
	if engine != nil && engine.Name() != "" {
		engineName = engine.Name()
	}

	page := h.pageWithTab(r, "Grading & Analyzer Guide", TabDocs)
	h.renderPage(w, "analyzer-guide", AnalyzerGuidePage{
		Page:         page,
		BackURL:      backURL,
		Nav:          docsNav("grading", backURL),
		EngineName:   engineName,
		V2Active:     engineName == "v2",
		ModelCard:    buildModelCard(),
		Pillars:      guidePillars(analyzer.DefaultV2Config),
		LegWeights:   formatLegWeights(analyzer.DefaultV2Config),
		LegScriptWts: formatLegScriptWeights(analyzer.DefaultV2Config),
		SlipWeights:  formatSlipWeights(analyzer.DefaultV2Config),
		Rubric:       rubric,
		Bands:        bands,
		Categories:   categories,
	})
}

func safeReturnPath(raw string) string {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return ""
	}
	if strings.ContainsRune(raw, '\\') {
		return ""
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	if colon := strings.IndexByte(raw, ':'); colon != -1 {
		if slash := strings.IndexByte(raw[1:], '/'); slash == -1 || colon < slash+1 {
			return ""
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" {
		return ""
	}
	return raw
}

// analyzerView shapes the analyzer's warnings and deterministic A-F grades for
// the slip banner and each leg row using engine (defaulting to ActiveEngine).
// target is the slip's full leg count for the on-pace line; 0 disables it.
func analyzerView(
	legs []db.Leg,
	gamesByID map[string]analyzer.Game,
	stats map[string]analyzer.PlayerStats,
	names map[int64]string,
	engine analyzer.GradingEngine,
	target int,
) (AnalyzerView, map[int64]GradeView) {
	input := make([]analyzer.Leg, 0, len(legs))
	legsByID := make(map[int64]db.Leg, len(legs))
	for _, leg := range legs {
		legsByID[leg.ID] = leg
		input = append(input, analyzer.LegFromDB(leg, names[leg.UserID]))
	}
	analyzer.FillPositions(input, stats)

	var eval analyzer.SlipEvaluation
	if engine != nil {
		eval = engine.EvaluateSlip(input, gamesByID, stats)
	} else {
		eval = analyzer.EvaluateSlip(input, gamesByID, stats)
	}
	warnings := eval.Warnings
	slipGrade := eval.Grade

	legGrades := make(map[int64]GradeView, len(slipGrade.LegGrades))
	for _, lg := range slipGrade.LegGrades {
		if lg.Letter == "" {
			continue
		}
		legGrades[lg.LegID] = LegGradeView(lg)
	}

	view := AnalyzerView{
		Clean: len(warnings) == 0,
		Grade: SlipGradeView(slipGrade),
	}
	if onPace, ok := analyzer.OnPaceFor(slipGrade, len(legs), target); ok {
		view.Grade.OnPaceKey = onPace.Reach.Key
		view.Grade.OnPaceChip = onPaceChip(onPace)
		view.Grade.OnPaceLine = onPace.Line
	}
	for _, warning := range warnings {
		label, class := analyzerSeverity(warning.Severity)
		card := AnalyzerWarningView{
			Rule:     warning.Rule,
			Severity: label,
			Class:    class,
			Message:  warning.Message,
		}
		for _, id := range warning.LegIDs {
			leg, ok := legsByID[id]
			if !ok {
				continue
			}
			card.Legs = append(card.Legs, AnalyzerLegView{
				LegID:     leg.ID,
				OwnerID:   leg.UserID,
				Owner:     names[leg.UserID],
				Selection: leg.Selection,
			})
		}
		view.Warnings = append(view.Warnings, card)
	}
	return view, legGrades
}

const groundRuleText = "Build grades check ticket structure and book vig—not whether a bet will win."

// onPaceChip is the short glance-card label for a projected slip. It names the
// band and the chance at the full size; the drawer carries the full line.
func onPaceChip(onPace analyzer.OnPace) string {
	return fmt.Sprintf("On pace: %s · %s at %d",
		onPace.Reach.Label, parlay.FormatChance(onPace.Reach.Pct), onPace.Target)
}

type gradeBuildInput struct {
	letter         string
	score          int
	summary        string
	calibratedProb float64
	rawModelProb   float64
	vegasProb      float64
	fairNoVigProb  float64
	uncertain      bool
	corrMult       float64
	ticketHoldPct  float64
	multiLeg       bool
	thinData       bool
	thinReason     string
	lean           *analyzer.ModelLean
	reach          analyzer.Reach
	fit            *analyzer.LegFit
	breakdown      []analyzer.GradeComponent
	pillars        []analyzer.PillarScore
	factors        []analyzer.GradeFactor
	diagnostics    analyzer.BuildDiagnostics
}

// LegGradeView shapes an analyzer.LegGrade into a template-ready GradeView.
func LegGradeView(lg analyzer.LegGrade) GradeView {
	return buildGradeView(gradeBuildInput{
		letter:         lg.Letter,
		score:          lg.Score,
		calibratedProb: lg.CalibratedProb,
		rawModelProb:   lg.RawModelProb,
		vegasProb:      lg.VegasImpliedProb,
		fairNoVigProb:  lg.FairNoVigProb,
		uncertain:      lg.Uncertain,
		thinData:       lg.ThinData,
		thinReason:     lg.ThinReason,
		lean:           lg.Lean,
		fit:            lg.Fit,
		breakdown:      lg.Breakdown,
		pillars:        lg.Pillars,
		factors:        lg.Factors,
		diagnostics:    lg.Diagnostics,
	})
}

// SlipGradeView shapes an analyzer.SlipGrade into a template-ready GradeView.
func SlipGradeView(sg analyzer.SlipGrade) GradeView {
	return buildGradeView(gradeBuildInput{
		letter:         sg.Letter,
		score:          sg.Score,
		summary:        sg.Summary,
		calibratedProb: sg.CalibratedProb,
		rawModelProb:   sg.RawModelProb,
		vegasProb:      sg.VegasImpliedProb,
		fairNoVigProb:  sg.FairNoVigProb,
		uncertain:      sg.Uncertain,
		corrMult:       sg.CorrMultiplier,
		ticketHoldPct:  sg.TicketHoldPct,
		reach:          sg.Reach,
		multiLeg:       len(sg.LegGrades) > 1,
		thinData:       sg.ThinData,
		thinReason:     sg.ThinReason,
		breakdown:      sg.Breakdown,
		pillars:        sg.Pillars,
		factors:        sg.Factors,
		diagnostics:    sg.Diagnostics,
	})
}

func buildGradeView(in gradeBuildInput) GradeView {
	if in.letter == "" && !in.thinData {
		return GradeView{}
	}
	if in.thinData {
		vegasProb := firstPositiveProb(in.diagnostics.VegasImpliedProb, in.vegasProb)
		return GradeView{
			Class:        "border-line bg-surface-2 text-ink-muted",
			Summary:      in.summary,
			ThinData:     true,
			ThinReason:   strings.TrimSpace(in.thinReason),
			VegasImplied: formatImpliedHuman(vegasProb),
			VegasReality: parlay.FormatImpliedReality(vegasProb),
			SignalPills:  buildSignalPillViews(in.diagnostics.SignalPills),
		}
	}
	factorViews := make([]GradeFactorView, 0, len(in.factors))
	for _, f := range in.factors {
		factorViews = append(factorViews, GradeFactorView{
			Rule:      f.Rule,
			Label:     f.Label,
			DeltaText: fmt.Sprintf("%+d", f.Delta),
			Positive:  f.Delta > 0,
			Negative:  f.Delta < 0,
			Detail:    f.Detail,
		})
	}
	pillarViews := make([]PillarView, 0, len(in.pillars))
	var bookCutSummary, synergySummary, contextSummary string
	for _, p := range in.pillars {
		toneClass, barClass := pillarToneClasses(p.Tone)
		pillarViews = append(pillarViews, PillarView{
			Key:       p.Key,
			Label:     p.Label,
			Score:     clampScore(p.Score),
			Tone:      p.Tone,
			ToneClass: toneClass,
			BarClass:  barClass,
			Summary:   p.Summary,
		})
		switch p.Key {
		case analyzer.PillarPriceVig:
			bookCutSummary = p.Summary
		case analyzer.PillarScriptFit:
			synergySummary = p.Summary
		}
	}

	var why []string
	var corrSummary string
	if len(in.pillars) > 0 {
		why = collectWhyBullets(in.pillars)
		if in.multiLeg {
			corrSummary = formatCorrSummary(in.corrMult)
		}
	}
	payoutLabel, payoutToneClass := payoutValueFromPillars(in.pillars)

	diag := in.diagnostics
	displayGrade := strings.TrimSpace(diag.DisplayGrade)
	if displayGrade == "" {
		displayGrade = in.letter
	}
	descriptor := strings.TrimSpace(diag.Descriptor)
	if descriptor == "" && len(in.pillars) > 0 {
		descriptor = fallbackBandDescriptor(in.letter)
	}

	vegasProb := firstPositiveProb(diag.VegasImpliedProb, in.vegasProb)
	fairProb := firstPositiveProb(diag.FairNoVigProb, in.fairNoVigProb)
	rawModelProb := firstPositiveProb(diag.RawModelProb, in.rawModelProb)

	vegasImplied := formatImpliedHuman(vegasProb)
	vegasReality := parlay.FormatImpliedReality(vegasProb)
	fairNoVig := formatFairHuman(fairProb)
	rawModel := formatModelHuman(rawModelProb)
	hitReality := formatModelHuman(in.calibratedProb)
	holdText := formatHoldText(diag.HoldPct)
	ticketHoldText := formatTicketHoldText(in.ticketHoldPct)
	corrTaxText := formatCorrTaxText(diag.CorrTaxPct)

	hasMarketBox := len(in.pillars) > 0 &&
		(vegasImplied != "" || fairNoVig != "" || holdText != "" || ticketHoldText != "")

	reach := in.reach
	reachBar := 0
	if reach.Label != "" {
		reachBar = reachBarPct(reach.Pct)
	}
	fitView := buildFitView(in.fit)

	signalPills := buildSignalPillViews(diag.SignalPills)
	contextRadar := buildContextNoteViews(diag.ContextRadar)
	headsUp := buildHeadsUp(contextRadar)

	var whyPopovers []GradeWhyPopover
	if len(in.pillars) > 0 {
		whyPopovers = buildWhyPopovers(
			vegasProb,
			in.calibratedProb,
			diag.HoldPct,
			diag.CorrTaxPct,
			in.corrMult,
			in.multiLeg,
		)
	}

	return GradeView{
		Letter:          in.letter,
		DisplayGrade:    displayGrade,
		Descriptor:      descriptor,
		Score:           in.score,
		Class:           gradeClass(in.letter),
		Summary:         in.summary,
		GroundRule:      groundRuleText,
		HitChance:       formatHitChance(in.calibratedProb),
		HitReality:      hitReality,
		VegasImplied:    vegasImplied,
		VegasReality:    vegasReality,
		FairNoVig:       fairNoVig,
		RawModel:        rawModel,
		HoldText:        holdText,
		TicketHoldText:  ticketHoldText,
		CorrTaxText:     corrTaxText,
		HasMarketBox:    hasMarketBox,
		ReachKey:        reach.Key,
		ReachLabel:      reach.Label,
		ReachBarPct:     reachBar,
		ReachPctText:    parlay.FormatChance(reach.Pct),
		Fit:             fitView,
		Breakdown:       buildBreakdownViews(in.breakdown),
		BookCutSummary:  bookCutSummary,
		SynergySummary:  synergySummary,
		ContextSummary:  contextSummary,
		PayoutLabel:     payoutLabel,
		PayoutToneClass: payoutToneClass,
		Uncertain:       in.uncertain,
		CorrSummary:     corrSummary,
		Pillars:         pillarViews,
		Why:             why,
		Factors:         factorViews,
		SignalPills:     signalPills,
		ContextRadar:    contextRadar,
		HeadsUp:         headsUp,
		ModelLean:       buildModelLeanView(in.lean),
		CleanupNudge:    strings.TrimSpace(diag.CleanupNudge),
		WhyPopovers:     whyPopovers,
		ModelCard:       buildModelCard(),
	}
}

// buildFitView shapes a leg's ticket context for the pill and drawer. The
// grade itself comes from the one GradeView that already accounts for the slip.
func buildFitView(fit *analyzer.LegFit) *FitView {
	if fit == nil {
		return nil
	}
	return &FitView{
		Role:       fit.Role.Label(),
		RoleKey:    string(fit.Role),
		Reasons:    fit.Reasons,
		TicketLine: fit.TicketLine,
	}
}

// buildBreakdownViews turns the analyzer rows into drawer rows with signed
// points. The base price row keeps a plain number; adjustments carry a sign.
func buildBreakdownViews(components []analyzer.GradeComponent) []GradeComponentView {
	if len(components) == 0 {
		return nil
	}
	views := make([]GradeComponentView, 0, len(components))
	for _, c := range components {
		pointsText := "0"
		switch {
		case c.Key == analyzer.ComponentKeyPriceEfficiency:
			pointsText = strconv.Itoa(c.Points)
		case c.Points > 0:
			pointsText = fmt.Sprintf("+%d", c.Points)
		case c.Points < 0:
			pointsText = strconv.Itoa(c.Points)
		}
		views = append(views, GradeComponentView{
			Key:        c.Key,
			Label:      c.Label,
			Points:     c.Points,
			PointsText: pointsText,
			Line:       c.Line,
			Anchor:     c.Anchor,
			Positive:   c.Points > 0,
			Negative:   c.Points < 0,
		})
	}
	return views
}

func firstPositiveProb(primary, fallback float64) float64 {
	if primary > 0 && primary < 1 && !math.IsNaN(primary) {
		return primary
	}
	if fallback > 0 && fallback < 1 && !math.IsNaN(fallback) {
		return fallback
	}
	return 0
}

func formatImpliedHuman(prob float64) string {
	return formatProbWithVerb(prob, "implied")
}

func formatFairHuman(prob float64) string {
	return formatProbWithVerb(prob, "fair")
}

func formatModelHuman(prob float64) string {
	return formatProbWithVerb(prob, "est.")
}

func formatProbWithVerb(prob float64, verb string) string {
	pct := parlay.FormatChance(prob)
	if pct == "" {
		return ""
	}
	return pct + " " + verb
}

func formatHoldText(holdPct float64) string {
	if holdPct <= 0 || math.IsNaN(holdPct) {
		return ""
	}
	return fmt.Sprintf("%.1f%% hold", holdPct)
}

func formatTicketHoldText(ticketHoldPct float64) string {
	if ticketHoldPct <= 0 || math.IsNaN(ticketHoldPct) {
		return ""
	}
	return fmt.Sprintf("Book's cut on the whole ticket: ~%d%%", int(math.Round(ticketHoldPct)))
}

func formatCorrTaxText(corrTaxPct float64) string {
	if corrTaxPct <= 0 || math.IsNaN(corrTaxPct) {
		return ""
	}
	return fmt.Sprintf("%.1f%% SGP tax", corrTaxPct)
}

func fallbackBandDescriptor(letter string) string {
	switch letter {
	case "A":
		return "Clean Build"
	case "B":
		return "Solid Build"
	case "C":
		return "Mixed Build"
	case "D":
		return "Fragile Build"
	default:
		return "Broken Build"
	}
}

// reachBarPct maps a fair hit chance onto the drawer's 0-100 reach bar, which
// fills toward the Lottery Ticket end as the chance shrinks.
func reachBarPct(prob float64) int {
	dist := max(0.0, (0.55-prob)/0.55)
	return min(max(int(math.Round(dist*100)), 5), 98)
}

func buildSignalPillViews(pills []analyzer.SignalPill) []SignalPillView {
	if len(pills) == 0 {
		return nil
	}
	limit := min(len(pills), 3)
	out := make([]SignalPillView, 0, limit)
	for _, p := range pills[:limit] {
		out = append(out, SignalPillView{
			Key:       p.Key,
			Icon:      p.Icon,
			Label:     p.Label,
			Tone:      p.Tone,
			ToneClass: signalPillToneClass(p.Tone, p.Key),
			Target:    p.Target,
			Detail:    p.Detail,
		})
	}
	return out
}

func signalPillToneClass(tone, key string) string {
	switch tone {
	case analyzer.ToneBad:
		return "border-danger bg-danger-soft text-danger-ink"
	case analyzer.ToneWarn:
		return "border-warning bg-warning-soft text-warning-ink"
	case analyzer.ToneNeutral:
		return "border-line bg-surface-2 text-ink-muted"
	default:
		if key == analyzer.PillCorrelatedStack || key == analyzer.PillSharpPrice {
			return "border-grade-clean bg-grade-clean-soft text-grade-clean-ink"
		}
		return "border-grade-solid bg-grade-solid-soft text-grade-solid-ink"
	}
}

func buildContextNoteViews(notes []analyzer.ContextNote) []ContextNoteView {
	if len(notes) == 0 {
		return nil
	}
	limit := min(len(notes), 4)
	out := make([]ContextNoteView, 0, limit)
	for _, n := range notes[:limit] {
		out = append(out, ContextNoteView{
			Label:    n.Label,
			Explains: n.Explains,
			Against:  n.Against,
		})
	}
	return out
}

func buildHeadsUp(notes []ContextNoteView) string {
	for _, n := range notes {
		if !n.Against {
			continue
		}
		if strings.TrimSpace(n.Explains) != "" {
			return strings.TrimSpace(n.Explains)
		}
		if strings.TrimSpace(n.Label) != "" {
			return strings.TrimSpace(n.Label)
		}
	}
	return ""
}

const (
	defaultModelLeanGateNote = "Explain-only until it beats real lines"
	glanceModelLeanMinDiff   = 0.04 - 1e-9
)

func buildModelLeanView(lean *analyzer.ModelLean) *ModelLeanView {
	if lean == nil {
		return nil
	}
	if lean.ModelProb <= 0 || lean.ModelProb >= 1 || lean.FairProb <= 0 || lean.FairProb >= 1 ||
		math.IsNaN(lean.ModelProb) || math.IsNaN(lean.FairProb) {
		return nil
	}
	side := strings.TrimSpace(lean.Side)
	opp := strings.TrimSpace(lean.OppositeSide)
	modelProb := lean.ModelProb
	fairProb := lean.FairProb
	if modelProb < fairProb {
		modelProb = 1.0 - modelProb
		fairProb = 1.0 - fairProb
		switch {
		case opp != "":
			side = opp
		case side != "":
			side = "against " + side
		default:
			side = "the other side"
		}
	} else if side == "" {
		side = "this pick"
	}

	gateNote := strings.TrimSpace(lean.GateNote)
	if gateNote == "" {
		gateNote = defaultModelLeanGateNote
	}

	return &ModelLeanView{
		Copy: fmt.Sprintf(
			"Our model leans %s: %d%% vs. market %d%%.",
			side,
			int(math.Round(modelProb*100)),
			int(math.Round(fairProb*100)),
		),
		Source:       strings.TrimSpace(lean.Source),
		CountsToward: lean.CountsToward,
		GateNote:     gateNote,
		ShowOnGlance: math.Abs(lean.ModelProb-lean.FairProb) >= glanceModelLeanMinDiff,
	}
}

func buildWhyPopovers(
	vegasProb, calibratedProb, holdPct, corrTaxPct, corrMult float64,
	multiLeg bool,
) []GradeWhyPopover {
	var impliedBody string
	switch {
	case vegasProb > 0:
		impliedBody = fmt.Sprintf(
			"At this ticket's price, the book implies %s. Odds aren't just a payout—they set the hit-rate hurdle you have to clear just to break even.",
			parlay.FormatImpliedReality(vegasProb),
		)
	case calibratedProb > 0:
		impliedBody = fmt.Sprintf(
			"Even without retail odds listed, this profile estimates %s. Turning prices into hit frequency keeps longshots in perspective.",
			parlay.FormatImpliedReality(calibratedProb),
		)
	default:
		impliedBody = "Odds aren't just a payout—they translate straight into the hit rate needed to break even. Bigger payouts mean a steeper climb to cash consistently."
	}

	var vigBody string
	if holdPct > 0 {
		vigBody = fmt.Sprintf(
			"The book is building roughly %.1f%% vig into this price compared to a fair no-vig benchmark. That house cut compounds across every leg you add to a parlay.",
			holdPct,
		)
	} else {
		vigBody = "Sportsbooks bake a 4–5% house cut into standard lines, and that cut compounds across parlay legs. Avoiding heavy juice keeps more of the return when the ticket hits."
	}

	var corrBody string
	switch {
	case corrTaxPct > 0:
		corrBody = fmt.Sprintf(
			"These legs rise together (%.2fx script synergy), yet the book is shaving about %.1f%% off the payout via SGP pricing. You carry the script risk without getting full parlay pay.",
			corrMult,
			corrTaxPct,
		)
	case multiLeg && corrMult >= 1.03:
		corrBody = fmt.Sprintf(
			"Your legs share %.2fx positive script synergy without a heavy SGP payout shave. Same-game stacks help only when the book doesn't tax away the correlation.",
			corrMult,
		)
	case multiLeg && corrMult > 0 && corrMult <= 0.97:
		corrBody = fmt.Sprintf(
			"These legs pull against each other (%.2fx script multiplier). When one leg cashing makes another harder, standard parlay math underpays the real risk.",
			corrMult,
		)
	default:
		corrBody = "Same-game parlays often carry a hidden correlation tax where the book shades combined odds below independent math. Checking both script fit and the book's cut shows whether a stack helps."
	}

	return []GradeWhyPopover{
		{
			Key:     "implied_prob",
			Title:   "Implied Probability",
			Summary: "Why does this matter?",
			Body:    impliedBody,
		},
		{
			Key:     "vig_hold",
			Title:   "Vig / Hold",
			Summary: "Why does this matter?",
			Body:    vigBody,
		},
		{
			Key:     "corr_tax",
			Title:   "Correlation Tax",
			Summary: "Why does this matter?",
			Body:    corrBody,
		},
	}
}

func buildModelCard() []string {
	return []string{
		"Market-grounded grades: scores retail prices against sharp books, consensus, or same-book two-way fair lines (legs with no reference show thin data).",
		"Price efficiency stays leg-count neutral: adding fair-priced legs never lowers that component, but each added leg lowers the ticket's hit chance, and Reach charges below 25%. The drawer's breakdown shows every component.",
		"Why the line is here: weather, matchups, and public trends explain the posted number without moving the grade; only unpriced injury or breaking risk caps it.",
		"100% deterministic: plain Go rules over cached odds, nflverse usage, nfelo, weather, and injury reports.",
	}
}

func formatHitChance(prob float64) string {
	if prob <= 0 || prob >= 1 || math.IsNaN(prob) {
		return ""
	}
	pct := prob * 100
	switch {
	case pct < 0.05:
		return "<0.1%"
	case pct < 1:
		return fmt.Sprintf("~%.1f%%", pct)
	case pct > 99:
		return ">99%"
	default:
		return fmt.Sprintf("~%d%%", int(math.Round(pct)))
	}
}

func payoutValueFromPillars(pillars []analyzer.PillarScore) (label, toneClass string) {
	for _, p := range pillars {
		if p.Key != analyzer.PillarPriceVig {
			continue
		}
		score := clampScore(p.Score)
		switch {
		case score >= 85:
			label = "Clean price"
		case score >= 73:
			label = "Fair price"
		case score >= 58:
			label = "Slight juice"
		default:
			label = "Steep vig"
		}
		toneClass, _ = pillarToneClasses(p.Tone)
		return label, toneClass
	}
	return "", ""
}

func clampScore(score int) int {
	return min(max(score, 0), 100)
}

func pillarToneClasses(tone string) (badgeClass, barClass string) {
	switch tone {
	case analyzer.ToneGood:
		return "border-grade-clean bg-grade-clean-soft text-grade-clean-ink", "bg-grade-clean"
	case analyzer.ToneWarn:
		return "border-warning bg-warning-soft text-warning-ink", "bg-warning"
	case analyzer.ToneBad:
		return "border-danger bg-danger-soft text-danger-ink", "bg-danger"
	default:
		return "border-line-strong bg-surface-2 text-ink-muted", "bg-ink-subtle"
	}
}

func collectWhyBullets(pillars []analyzer.PillarScore) []string {
	const maxWhyBullets = 3

	ordered := slices.Clone(pillars)
	slices.SortStableFunc(ordered, func(a, b analyzer.PillarScore) int {
		aActive := hasSpecificReason(a)
		bActive := hasSpecificReason(b)
		if aActive != bActive {
			if aActive {
				return -1
			}
			return 1
		}
		return cmp.Compare(pillarImpact(b), pillarImpact(a))
	})

	specific := make([]string, 0, maxWhyBullets)
	fallback := make([]string, 0, maxWhyBullets)
	seen := make(map[string]struct{}, len(pillars)*3)
	for _, p := range pillars {
		if s := strings.TrimSpace(p.Summary); s != "" {
			seen[s] = struct{}{}
		}
	}

	for _, p := range ordered {
		for _, r := range p.Reasons {
			text := strings.TrimSpace(r)
			if text == "" {
				continue
			}
			if _, dup := seen[text]; dup {
				continue
			}
			seen[text] = struct{}{}
			if isNeutralBoilerplate(text) {
				if len(fallback) < maxWhyBullets {
					fallback = append(fallback, text)
				}
				continue
			}
			specific = append(specific, text)
			if len(specific) == maxWhyBullets {
				return specific
			}
		}
	}

	if len(specific) > 0 {
		return specific
	}
	return fallback
}

func pillarImpact(p analyzer.PillarScore) int {
	diff := p.Score - 75
	if diff < 0 {
		return -diff
	}
	return diff
}

func hasSpecificReason(p analyzer.PillarScore) bool {
	for _, r := range p.Reasons {
		text := strings.TrimSpace(r)
		if text != "" && !isNeutralBoilerplate(text) {
			return true
		}
	}
	return false
}

func isNeutralBoilerplate(reason string) bool {
	switch reason {
	case "Neutral single-leg game script.",
		"No injury, weather, or trap flags active.",
		"Clean context with no injury, weather, or trap flags.",
		"Clean context across all legs.",
		"Legs span separate games, so they settle independently.",
		"Normal week-to-week variance for this market.",
		"Balanced leg stability across the ticket.":
		return true
	default:
		return false
	}
}

func formatCorrSummary(corrMult float64) string {
	switch {
	case corrMult <= 0:
		return ""
	case corrMult >= 1.05:
		return fmt.Sprintf("Script multiplier: %.2fx (legs rise together)", corrMult)
	case corrMult >= 1.02:
		return fmt.Sprintf("Script multiplier: %.2fx (mild positive fit)", corrMult)
	case corrMult <= 0.90:
		return fmt.Sprintf("Script multiplier: %.2fx (legs pull apart)", corrMult)
	case corrMult <= 0.97:
		return fmt.Sprintf("Script multiplier: %.2fx (mild script drag)", corrMult)
	default:
		return ""
	}
}

func guidePillars(_ analyzer.V2Config) []GuidePillarView {
	return []GuidePillarView{
		{
			Key:        analyzer.ComponentKeyPriceEfficiency,
			Label:      analyzer.ComponentLabelPriceEfficiency,
			LegWeight:  "Base score",
			SlipWeight: "Base score",
			Summary:    "Prices every payout against a Power de-vigging fair reference, scaled to one doubling.",
			Points: []string{
				"An even-money leg scores exactly what it scored before, so the curve stays honest on the price it knows best.",
				"A short favorite pays little per doubling and scores lower; a long shot gets no extra credit past +300.",
				"A slip prices its joint chance against the combined payout, and a same-game stack that pays less scores on less.",
			},
		},
		{
			Key:        analyzer.ComponentKeyScript,
			Label:      analyzer.ComponentLabelScript,
			LegWeight:  "0 or +3",
			SlipWeight: "+3",
			Summary:    "Pays a small bonus when the legs lean the same way, using a deterministic Gaussian copula.",
			Points: []string{
				"A coherent stack with no conflict earns +3 on a slip; a standalone leg never earns script points.",
				"A leg on a slip earns +3 only when it pairs positively with another leg.",
				"The SGP correlation tax still shows in Market Reality when the book undercuts the correlated joint.",
			},
		},
		{
			Key:        analyzer.ComponentKeyReach,
			Label:      analyzer.ComponentLabelReach,
			LegWeight:  "0 to -15",
			SlipWeight: "0 to -15",
			Summary:    "Charges points as the fair chance to hit falls below 25%, so a scratch-off cannot fake its way up.",
			Points: []string{
				"Free at or above a 25% chance; three points per halving below it, floored at -15.",
				"A slip is charged on its joint chance; a leg on a slip is charged only for the reach it adds to the ticket.",
				"When Reach is the biggest ding, the build gets called a Wishful Build or a Scratch-Off.",
			},
		},
		{
			Key:        analyzer.ComponentKeyCap,
			Label:      analyzer.ComponentLabelCap,
			LegWeight:  "0 or less",
			SlipWeight: "0 or less",
			Summary:    "Records every cap and clamp, so the rows always add up to the one score.",
			Points: []string{
				"Danger script conflicts, heavy negative correlation, unpriced risk, and extreme vig can hold the subtotal down.",
				"The old chalk fit cap is gone; a short price now shows up in Price efficiency instead.",
				"A capped score still shows its reasons, and every leg stays allowed.",
			},
		},
	}
}

func formatLegWeights(_ analyzer.V2Config) string {
	return "Price efficiency base score plus unpriced risk caps"
}

func formatLegScriptWeights(_ analyzer.V2Config) string {
	return "Price efficiency base score plus explained script notes and unpriced risk caps"
}

func formatSlipWeights(_ analyzer.V2Config) string {
	return "Price efficiency per-ticket payout base score plus copula script adjustments and unpriced risk caps"
}

func gradeClass(letter string) string {
	switch letter {
	case "A":
		return "grade-a"
	case "B":
		return "grade-b"
	case "C":
		return "grade-c"
	case "D":
		return "grade-d"
	case "F":
		return "grade-f"
	default:
		return "grade-neutral"
	}
}

// ProcessOutcomeView is the post-game Process vs. Outcome badge for a settled slip.
type ProcessOutcomeView struct {
	Has     bool
	Key     string
	Label   string
	Summary string
	Class   string
}

func newProcessOutcomeView(po analyzer.ProcessOutcome) ProcessOutcomeView {
	if po.Key == "" {
		return ProcessOutcomeView{}
	}
	return ProcessOutcomeView{
		Has:     true,
		Key:     po.Key,
		Label:   po.Label,
		Summary: po.Summary,
		Class:   processOutcomeClass(po.Tone),
	}
}

func processOutcomeClass(tone string) string {
	switch tone {
	case "positive":
		return "bg-positive-soft text-positive-ink"
	case "warn":
		return "bg-warning-soft text-warning-ink"
	case "bad":
		return "bg-danger-soft text-danger-ink"
	default:
		return "bg-surface-2 text-ink-muted"
	}
}

// legModel is the nfelo chip beside a leg's odds. A spread shows the model's
// number from the leg team's side; a moneyline shows the model's win
// probability. Anything else, or a game without model data, has no chip.
func legModel(leg db.Leg, games map[string]analyzer.Game) string {
	if leg.Team == nil || leg.GameID == nil {
		return ""
	}
	game, ok := games[*leg.GameID]
	if !ok || game.Nfelo == nil {
		return ""
	}
	switch leg.MarketType {
	case "SPREAD":
		spread, ok := game.ModelSpread(*leg.Team)
		if !ok {
			return ""
		}
		return "nfelo " + formatModelSpread(spread)
	case "ML":
		probability, ok := game.ModelWinProb(*leg.Team)
		if !ok {
			return ""
		}
		return fmt.Sprintf("nfelo %d%%", int(math.Round(probability*100)))
	default:
		return ""
	}
}

// formatModelSpread prints a model spread with one decimal and a plus on a
// positive number.
func formatModelSpread(spread float64) string {
	text := strconv.FormatFloat(spread, 'f', 1, 64)
	if spread > 0 {
		return "+" + text
	}
	return text
}

// analyzerSeverity names the card's heading and the classes that color it.
func analyzerSeverity(severity analyzer.Severity) (string, string) {
	switch severity {
	case analyzer.Danger:
		return "Danger", "sev-danger"
	case analyzer.Warn:
		return "Warn", "sev-warn"
	default:
		return "Info", "sev-info"
	}
}
