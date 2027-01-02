package web

import (
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/signals"
)

// MarketEvalPage is the view model for GET /docs/market-eval.
type MarketEvalPage struct {
	Page
	Nav               []DocsNavView
	HasSnapshot       bool
	HasData           bool
	ComputedAt        string
	Coverage          MarketEvalCoverageView
	Calibration       MarketEvalCalibrationView
	Families          []MarketEvalFamilyView
	PriceTags         []MarketEvalPriceTagView
	PriceTagChart     MarketEvalBarChartView
	Promising         MarketEvalPromisingView
	TicketCalibration MarketEvalTicketCalibrationView
	CutBands          []MarketEvalCutBandView
	CutChart          MarketEvalBarChartView
	CutContext        MarketEvalCutContextView
	PolicyBacktests   []MarketEvalPolicyView
	// SmallPolicyBacktests holds core 2-3 leg builds; LargePolicyBacktests
	// holds the 4-6 leg group constructions. PolicyBacktests stays populated
	// with the full flat list for callers that want everything at once.
	SmallPolicyBacktests []MarketEvalPolicyView
	LargePolicyBacktests []MarketEvalPolicyView
	LinterRows           []MarketEvalLinterView
}

// MarketEvalCoverageView summarizes archived market coverage.
type MarketEvalCoverageView struct {
	FinalGames  int
	SettledLegs int
	Weeks       int
}

// MarketEvalCalibrationView holds precomputed SVG coordinates and table rows
// for hit-chance calibration.
type MarketEvalCalibrationView struct {
	OverallN       int
	ExpectedHitPct string
	ActualHitPct   string
	ErrorPct       string
	BrierScore     string
	AriaLabel      string
	PolylinePoints string
	ShowPolyline   bool
	Points         []MarketEvalCalibPointView
	Bands          []MarketEvalCalibRowView
}

// MarketEvalCalibPointView is one plotted point on the calibration SVG.
type MarketEvalCalibPointView struct {
	CX         string
	CY         string
	LabelX     string
	LabelY     string
	TextAnchor string
	Label      string
}

// MarketEvalCalibRowView is one row in the calibration band table.
type MarketEvalCalibRowView struct {
	Label          string
	N              int
	ExpectedHitPct string
	ActualHitPct   string
	ErrorPct       string
	BrierScore     string
}

// MarketEvalFamilyView summarizes calibration for one market family.
type MarketEvalFamilyView struct {
	Family         string
	N              int
	ExpectedHitPct string
	ActualHitPct   string
	ErrorPct       string
	BrierScore     string
}

// MarketEvalPromisingRowView is one row in the Promising Picks eval section.
type MarketEvalPromisingRowView struct {
	Key            string
	Label          string
	Description    string
	N              int
	Games          int
	LegsPerGame    string
	ExpectedHitPct string
	ActualHitPct   string
	ActualBarPct   string
	ExpectedBarPct string
	HitEdgePct     string
	HitEdgeCI      string
	EdgePositive   bool
	EdgeNegative   bool
	ROIPct         string
	BrierScore     string
	Enough         bool
	SparseLabel    string
	Qualifying     bool
}

// MarketEvalPromisingView holds the Promising Picks tier, story, and cue breakdowns.
type MarketEvalPromisingView struct {
	Show           bool
	MinSamples     int
	MinGames       int
	Tiers          []MarketEvalPromisingRowView
	Stories        []MarketEvalPromisingRowView
	Cues           []MarketEvalPromisingRowView
	QualifyingCues []MarketEvalPromisingRowView
	ContextCues    []MarketEvalPromisingRowView
}

// MarketEvalPriceTagView summarizes payout efficiency for one PriceTag.
type MarketEvalPriceTagView struct {
	Tag                string
	TagClass           string
	DecidedLegs        int
	Record             string
	HitPct             string
	AvgHoldPct         string
	AvgOdds            string
	AvgOddsPriceChance PriceChanceView
	UnitsPL            string
	UnitsPositive      bool
	UnitsNegative      bool
	ROIPct             string
	ROIPositive        bool
	ROINegative        bool
}

// MarketEvalCutContextView explains the synthetic parlay sampling scope.
type MarketEvalCutContextView struct {
	WeeksEvaluated int
	UniqueGames    int
	SampledSlips   int
}

// MarketEvalCutBandView summarizes synthetic 2-6 leg parlays for one book-cut band.
type MarketEvalCutBandView struct {
	Band          string
	Slips         int
	Record        string
	HitPct        string
	AvgPayout     string
	AvgHoldPct    string
	UnitsPL       string
	UnitsPositive bool
	UnitsNegative bool
	ROIPct        string
	ROIPositive   bool
	ROINegative   bool
}

// MarketEvalPolicyView summarizes one deterministic weekly policy backtest.
type MarketEvalPolicyView struct {
	Label         string
	LegCount      int
	Slips         int
	HitPct        string
	AvgPayout     string
	AvgHoldPct    string
	UnitsPL       string
	UnitsPositive bool
	UnitsNegative bool
	ROIPct        string
	ROIPositive   bool
	ROINegative   bool
}

// MarketEvalLinterView summarizes empirical vs. expected joint hit rates for
// one construction linter rule.
type MarketEvalLinterView struct {
	Code             string
	Label            string
	Severity         string
	SeverityClass    string
	Pairs            int
	JointHits        int
	EmpiricalJoint   string
	ExpectedJointPct string
	LiftPct          string
	LiftPositive     bool
	LiftNegative     bool
}

// MarketEvalTicketCalibrationView holds the same-game excess chart, table
// rows, and predicted-chance buckets for practice ticket calibration.
type MarketEvalTicketCalibrationView struct {
	WeeksEvaluated int
	Chart          MarketEvalBarChartView
	Rows           []MarketEvalTicketRowView
	Buckets        []MarketEvalTicketBucketView
}

// MarketEvalTicketRowView is one lean and ticket-size row in the ticket
// calibration table.
type MarketEvalTicketRowView struct {
	Ticket          string
	WeSaid          string
	WeSaidHint      string
	SameGame        string
	DifferentGames  string
	SameGameExtra   string
	SameGameExtraCI string
}

// MarketEvalTicketBucketView is one predicted-chance bucket in the ticket
// calibration disclosure.
type MarketEvalTicketBucketView struct {
	Ticket  string
	Scope   string
	Bucket  string
	Tickets int
	WeSaid  string
	Actual  string
	Gap     string
}

// MarketEvalBarChartView holds precomputed coordinates for a horizontal
// diverging ROI bar SVG.
type MarketEvalBarChartView struct {
	Height    int
	ZeroX     string
	LineY2    int
	AriaLabel string
	Bars      []MarketEvalBarView
}

// MarketEvalBarView is one row in a horizontal diverging ROI bar SVG.
type MarketEvalBarView struct {
	Label    string
	CenterY  string
	RectX    string
	RectY    string
	Width    string
	BarClass string
	Value    string
}

// marketEval serves GET /docs/market-eval from the cached eval.ReportCache
// without scanning the archive on the request path.
func (h *docsHandlers) marketEval(w http.ResponseWriter, r *http.Request) {
	backURL := safeReturnPath(r.URL.Query().Get("from"))
	shell := h.pageWithTab(r, "Market-Wide Eval", TabDocs)
	shell.Back = backOrDefault(r.URL.Query().Get("from"), "/docs")
	page := MarketEvalPage{
		Page: shell,
		Nav:  docsNav("", backURL),
	}

	if h.deps.EvalCache != nil {
		snap, ok, err := h.deps.EvalCache.Get(r.Context())
		if err != nil {
			h.deps.Logger.Warn().Err(err).Msg("market eval report cache get failed")
		} else if ok && snap != nil {
			page = buildMarketEvalPage(page, snap)
		}
	}

	h.renderPage(w, "market-eval", page)
}

func buildMarketEvalPage(base MarketEvalPage, snap *eval.Snapshot) MarketEvalPage {
	base.HasSnapshot = true
	if !snap.ComputedAt.IsZero() {
		base.ComputedAt = snap.ComputedAt.In(eastern).Format("Jan 2, 2006 3:04 PM") + " ET"
	}

	report := snap.Report
	base.Coverage = MarketEvalCoverageView{
		FinalGames:  report.Coverage.FinalGames,
		SettledLegs: report.Coverage.SettledLegs,
		Weeks:       report.CutBands.WeeksEvaluated,
	}
	if report.Coverage.SettledLegs == 0 {
		return base
	}

	base.HasData = true
	base.Calibration = buildCalibrationView(report.OverallCalibration)
	base.Families = buildFamilyViews(report.FamilyCalibrations)
	base.PriceTags, base.PriceTagChart = buildPriceTagViews(report.PriceTagEfficiency)
	base.Promising = buildPromisingEvalView(report.Promising)
	base.TicketCalibration = buildTicketCalibrationView(report.TicketCalibration)
	base.CutContext = MarketEvalCutContextView{
		WeeksEvaluated: report.CutBands.WeeksEvaluated,
		UniqueGames:    report.CutBands.UniqueGames,
		SampledSlips:   report.CutBands.SampledSlips,
	}
	base.CutBands, base.CutChart = buildCutBandViews(report.CutBands.Rows)
	base.PolicyBacktests = buildPolicyViews(report.PolicyBacktests)
	base.SmallPolicyBacktests, base.LargePolicyBacktests = partitionPolicyViews(base.PolicyBacktests)
	base.LinterRows = buildLinterViews(report.LinterCorrelations)
	return base
}

func promisingStoryDescription(key string) string {
	switch signals.StoryKind(key) {
	case signals.StoryBounceBack:
		return "Cold over the last 3–5 games (0–1 Overs), but usage or weak defense says they're due to rebound."
	case signals.StoryCoolOff:
		return "Ran hot over the last 3–5 games (4–5 Overs), while usage or a top defense points to regression on the Under."
	case signals.StoryNextManUp:
		return "A same-position teammate is ruled out, paired with a favorable defense or usage edge."
	case signals.StoryDueVolume:
		return "Expected output from recent usage beats actual production by 10%+, plus a favorable defense."
	case signals.StoryToughSpot:
		return "Recent production outpaced expected usage by 10%+, paired with a top-12 defense on the Under."
	case signals.StoryRedZone:
		return "At least 1.5 red-zone opportunities per game on a touchdown prop."
	case signals.StoryEnvFunnel:
		return "Fast pace, pass-heavy offense, or outdoor weather supporting the side."
	default:
		return ""
	}
}

func promisingCueDescription(key string) string {
	switch signals.CueKind(key) {
	case signals.CueUsage:
		return "Expected output from snaps and targets beats actual output by 10%+ (with a minimum yard, TD, or catch gap)."
	case signals.CueDefense:
		return "Opposing defense ranks bottom-12 in EPA allowed for Overs, or top-12 for Unders."
	case signals.CueVacated:
		return "A same-position teammate is ruled out, freeing up targets or carries (Overs only)."
	case signals.CueRedZone:
		return "Averages at least 1.5 red-zone opportunities per game on touchdown props."
	case signals.CueLastFive:
		return "Recent 3–5 game hit trend. Context only — books shade hot streaks (4/5 and 5/5 are vetoed)."
	case signals.CueGameEnv:
		return "Fast pace, pass-heavy offense, or windy/wet outdoor weather. Context only — pace Overs underperform."
	case signals.CueSeparation:
		return "WR/TE averages 3.2+ yards of Next Gen Stats separation over 3+ games (receiving Overs)."
	case signals.CueRevenge:
		return "Facing a former team the player logged 3+ games with over the last 3 seasons (Overs/Yes)."
	default:
		return ""
	}
}

func buildPromisingEvalView(summary eval.PromisingSummary) MarketEvalPromisingView {
	if len(summary.Tiers) == 0 && len(summary.Stories) == 0 && len(summary.Cues) == 0 {
		return MarketEvalPromisingView{}
	}
	mapRow := func(r eval.PromisingBucketRow, desc string, qualifying bool) MarketEvalPromisingRowView {
		view := MarketEvalPromisingRowView{
			Key:            r.Key,
			Label:          r.Label,
			Description:    desc,
			N:              r.N,
			Games:          r.Games,
			ExpectedHitPct: fmt.Sprintf("%.1f%%", r.ExpectedHitPct),
			ActualHitPct:   fmt.Sprintf("%.1f%%", r.ActualHitPct),
			ActualBarPct:   fmt.Sprintf("%.1f", math.Max(0, math.Min(100, r.ActualHitPct))),
			ExpectedBarPct: fmt.Sprintf("%.1f", math.Max(0, math.Min(100, r.ExpectedHitPct))),
			HitEdgePct:     fmt.Sprintf("%+.1f%%", r.HitEdgePct),
			EdgePositive:   r.Enough && r.HitEdgePct > 0.05,
			EdgeNegative:   r.Enough && r.HitEdgePct < -0.05,
			ROIPct:         fmt.Sprintf("%+.1f%%", r.ROIPct),
			BrierScore:     fmt.Sprintf("%.4f", r.BrierScore),
			Enough:         r.Enough,
			Qualifying:     qualifying,
		}
		if r.LegsPerGame > 0 {
			view.LegsPerGame = fmt.Sprintf("%.1f/game", r.LegsPerGame)
		}
		if r.Enough {
			if r.HitEdgeLowPct != 0 || r.HitEdgeHighPct != 0 {
				view.HitEdgeCI = fmt.Sprintf("[%+.1f%%, %+.1f%%]", r.HitEdgeLowPct, r.HitEdgeHighPct)
			}
		} else {
			view.SparseLabel = fmt.Sprintf("Too few legs yet (n=%d)", r.N)
		}
		return view
	}
	view := MarketEvalPromisingView{
		Show:       true,
		MinSamples: summary.MinSamples,
		MinGames:   summary.MinGames,
		Tiers:      make([]MarketEvalPromisingRowView, 0, len(summary.Tiers)),
		Stories:    make([]MarketEvalPromisingRowView, 0, len(summary.Stories)),
		Cues:       make([]MarketEvalPromisingRowView, 0, len(summary.Cues)),
	}
	for _, r := range summary.Tiers {
		view.Tiers = append(view.Tiers, mapRow(r, "", false))
	}
	for _, r := range summary.Stories {
		if signals.StoryKind(r.Key) == signals.StoryEnvFunnel && r.N == 0 {
			continue
		}
		view.Stories = append(view.Stories, mapRow(r, promisingStoryDescription(r.Key), true))
	}
	for _, r := range summary.Cues {
		qualifying := signals.IsQualifyingCue(signals.CueKind(r.Key))
		mapped := mapRow(r, promisingCueDescription(r.Key), qualifying)
		view.Cues = append(view.Cues, mapped)
		if qualifying {
			view.QualifyingCues = append(view.QualifyingCues, mapped)
		} else {
			view.ContextCues = append(view.ContextCues, mapped)
		}
	}
	return view
}

func buildCalibrationView(cal eval.CalibrationSummary) MarketEvalCalibrationView {
	const (
		plotLeft   = 40.0
		plotWidth  = 264.0
		plotTop    = 16.0
		plotBottom = 172.0
		plotHeight = 156.0
	)

	var (
		polyCoords []string
		points     []MarketEvalCalibPointView
		bands      []MarketEvalCalibRowView
	)

	for _, b := range cal.Bands {
		if b.N == 0 {
			continue
		}
		expClamped := clampPct(b.ExpectedHitPct)
		actClamped := clampPct(b.ActualHitPct)
		cx := plotLeft + (expClamped/100.0)*plotWidth
		cy := plotBottom - (actClamped/100.0)*plotHeight

		polyCoords = append(polyCoords, fmt.Sprintf("%.1f,%.1f", cx, cy))

		labelY := cy - 7
		if cy < plotTop+18 {
			labelY = cy + 13
		}
		anchor := "middle"
		labelX := cx
		if cx < plotLeft+24 {
			anchor = "start"
		} else if cx > plotLeft+plotWidth-24 {
			anchor = "end"
		}

		points = append(points, MarketEvalCalibPointView{
			CX:         fmt.Sprintf("%.1f", cx),
			CY:         fmt.Sprintf("%.1f", cy),
			LabelX:     fmt.Sprintf("%.1f", labelX),
			LabelY:     fmt.Sprintf("%.1f", labelY),
			TextAnchor: anchor,
			Label:      fmt.Sprintf("n=%d", b.N),
		})

		bands = append(bands, MarketEvalCalibRowView{
			Label:          b.Label,
			N:              b.N,
			ExpectedHitPct: fmt.Sprintf("%.1f%%", b.ExpectedHitPct),
			ActualHitPct:   fmt.Sprintf("%.1f%%", b.ActualHitPct),
			ErrorPct:       fmt.Sprintf("%+.1f%%", b.CalibrationErrorPct),
			BrierScore:     fmt.Sprintf("%.4f", b.BrierScore),
		})
	}

	return MarketEvalCalibrationView{
		OverallN:       cal.N,
		ExpectedHitPct: fmt.Sprintf("%.1f%%", cal.ExpectedHitPct),
		ActualHitPct:   fmt.Sprintf("%.1f%%", cal.ActualHitPct),
		ErrorPct:       fmt.Sprintf("%+.1f%%", cal.CalibrationErrorPct),
		BrierScore:     fmt.Sprintf("%.4f", cal.BrierScore),
		AriaLabel: fmt.Sprintf(
			"Hit-chance calibration curve across %d settled legs: expected %.1f%%, actual %.1f%%.",
			cal.N, cal.ExpectedHitPct, cal.ActualHitPct,
		),
		PolylinePoints: strings.Join(polyCoords, " "),
		ShowPolyline:   len(polyCoords) >= 2,
		Points:         points,
		Bands:          bands,
	}
}

func buildFamilyViews(families []eval.FamilyCalibration) []MarketEvalFamilyView {
	out := make([]MarketEvalFamilyView, 0, len(families))
	for _, fam := range families {
		if fam.Summary.N == 0 {
			continue
		}
		out = append(out, MarketEvalFamilyView{
			Family:         string(fam.Family),
			N:              fam.Summary.N,
			ExpectedHitPct: fmt.Sprintf("%.1f%%", fam.Summary.ExpectedHitPct),
			ActualHitPct:   fmt.Sprintf("%.1f%%", fam.Summary.ActualHitPct),
			ErrorPct:       fmt.Sprintf("%+.1f%%", fam.Summary.CalibrationErrorPct),
			BrierScore:     fmt.Sprintf("%.4f", fam.Summary.BrierScore),
		})
	}
	return out
}

type divergingBarInput struct {
	Label   string
	ROIPct  float64
	HasData bool
	Neutral bool
}

func buildDivergingBarChart(items []divergingBarInput, ariaLabel string) MarketEvalBarChartView {
	const (
		rowH      = 28
		padTop    = 8
		padBot    = 8
		barHeight = 16
		zeroX     = 174.0
		halfWidth = 82.0
		minScale  = 10.0
	)

	maxAbs := minScale
	for _, item := range items {
		if item.HasData && math.Abs(item.ROIPct) > maxAbs {
			maxAbs = math.Abs(item.ROIPct)
		}
	}

	bars := make([]MarketEvalBarView, 0, len(items))
	for i, item := range items {
		cy := float64(padTop+i*rowH) + float64(rowH)/2.0
		rectY := cy - float64(barHeight)/2.0

		var (
			rectX    = zeroX
			width    = 0.0
			barClass = "fill-line-strong"
			valStr   = "–"
		)
		if item.HasData {
			valStr = fmt.Sprintf("%+.1f%%", item.ROIPct)
			w := (math.Abs(item.ROIPct) / maxAbs) * halfWidth
			if item.ROIPct != 0 && w < 2.0 {
				w = 2.0
			}
			width = w
			if item.ROIPct >= 0 {
				rectX = zeroX
			} else {
				rectX = zeroX - w
			}
			switch {
			case item.Neutral:
				barClass = "fill-line-strong"
			case item.ROIPct >= 0:
				barClass = "fill-positive"
			default:
				barClass = "fill-danger"
			}
		}

		bars = append(bars, MarketEvalBarView{
			Label:    item.Label,
			CenterY:  fmt.Sprintf("%.1f", cy),
			RectX:    fmt.Sprintf("%.1f", rectX),
			RectY:    fmt.Sprintf("%.1f", rectY),
			Width:    fmt.Sprintf("%.1f", width),
			BarClass: barClass,
			Value:    valStr,
		})
	}

	totalH := padTop + len(items)*rowH + padBot
	return MarketEvalBarChartView{
		Height:    totalH,
		ZeroX:     fmt.Sprintf("%.1f", zeroX),
		LineY2:    totalH - 4,
		AriaLabel: ariaLabel,
		Bars:      bars,
	}
}

func buildTicketCalibrationView(cal eval.TicketCalibration) MarketEvalTicketCalibrationView {
	view := MarketEvalTicketCalibrationView{
		WeeksEvaluated: cal.WeeksEvaluated,
		Rows:           make([]MarketEvalTicketRowView, 0, len(cal.Rows)),
		Buckets:        make([]MarketEvalTicketBucketView, 0, len(cal.Buckets)),
	}
	bars := make([]divergingBarInput, 0, len(cal.Rows))

	for _, r := range cal.Rows {
		label := ticketLeanTitle(r.Lean) + " " + ticketSizeTitle(r.Size)
		weSaid, weSaidHint := ticketExpected(r)
		row := MarketEvalTicketRowView{
			Ticket:         label,
			WeSaid:         weSaid,
			WeSaidHint:     weSaidHint,
			SameGame:       ticketGapActual(r.Same),
			DifferentGames: ticketGapActual(r.Cross),
			SameGameExtra:  tooFewToSay,
		}
		if r.Enough {
			row.SameGameExtra = fmt.Sprintf("%+.1f%%", r.ExcessPct)
			row.SameGameExtraCI = fmt.Sprintf("%+.1f%% to %+.1f%%", r.ExcessLow, r.ExcessHigh)
		}
		view.Rows = append(view.Rows, row)
		bars = append(bars, divergingBarInput{
			Label:   ticketLeanTitle(r.Lean) + " " + ticketSizeNumber(r.Size),
			ROIPct:  r.ExcessPct,
			HasData: r.Enough,
			Neutral: true,
		})
	}

	view.Chart = buildDivergingBarChart(
		bars,
		"Practice ticket same-game excess gap percentage horizontal bar chart by lean and ticket size.",
	)

	for _, b := range cal.Buckets {
		if b.Gap.Tickets == 0 {
			continue
		}
		bucket := MarketEvalTicketBucketView{
			Ticket:  ticketLeanTitle(b.Lean),
			Scope:   ticketScopeTitle(b.Scope),
			Bucket:  b.Label,
			Tickets: b.Gap.Tickets,
			WeSaid:  fmt.Sprintf("%.1f%%", b.Gap.ExpectedPct),
			Actual:  ticketGapActual(b.Gap),
			Gap:     tooFewToSay,
		}
		if b.Gap.Enough {
			bucket.Gap = fmt.Sprintf("%+.1f%%", b.Gap.GapPct)
		}
		view.Buckets = append(view.Buckets, bucket)
	}
	return view
}

func ticketLeanTitle(lean string) string {
	switch lean {
	case "over":
		return "Over"
	case "under":
		return "Under"
	case "mixed":
		return "Mixed"
	case "":
		return "–"
	default:
		return strings.ToUpper(lean[:1]) + lean[1:]
	}
}

func ticketSizeTitle(size string) string {
	switch size {
	case "2-3":
		return "2–3 legs"
	case "4-6":
		return "4–6 legs"
	case "":
		return ""
	default:
		return size + " legs"
	}
}

func ticketSizeNumber(size string) string {
	switch size {
	case "2-3":
		return "2–3"
	case "4-6":
		return "4–6"
	default:
		return size
	}
}

func ticketScopeTitle(scope string) string {
	switch scope {
	case "same":
		return "Same game"
	case "cross":
		return "Different games"
	case "":
		return "–"
	default:
		return scope
	}
}

const (
	tooFewToSay                 = "Too few to say"
	ticketExpectedSameThreshold = 0.05
)

func ticketExpected(r eval.TicketCalibrationRow) (text, hint string) {
	switch {
	case r.Same.Tickets == 0 && r.Cross.Tickets == 0:
		return "–", ""
	case r.Same.Tickets == 0:
		return fmt.Sprintf("%.1f%%", r.Cross.ExpectedPct), "different games"
	case r.Cross.Tickets == 0:
		return fmt.Sprintf("%.1f%%", r.Same.ExpectedPct), ""
	case math.Abs(r.Same.ExpectedPct-r.Cross.ExpectedPct) < ticketExpectedSameThreshold:
		return fmt.Sprintf("%.1f%%", r.Same.ExpectedPct), ""
	default:
		return fmt.Sprintf("%.1f%% / %.1f%%", r.Same.ExpectedPct, r.Cross.ExpectedPct), "same / different games"
	}
}

func ticketGapActual(g eval.TicketGap) string {
	if !g.Enough {
		return tooFewToSay
	}
	return fmt.Sprintf("%.1f%%", g.ActualPct)
}

func buildPriceTagViews(rows []eval.PriceTagEfficiencyRow) ([]MarketEvalPriceTagView, MarketEvalBarChartView) {
	views := make([]MarketEvalPriceTagView, 0, len(rows))
	bars := make([]divergingBarInput, 0, len(rows))

	for _, r := range rows {
		hasData := r.DecidedLegs > 0
		uPos, uNeg := unitsSignFlags(r.UnitsPL)
		rPos, rNeg := roiSignFlags(r.ROIPct, hasData)

		hitStr, holdStr, oddsStr, unitsStr, roiStr := "–", "–", "–", "–", "–"
		avgOddsPrice := priceChanceFromPrice(0)
		if hasData {
			hitStr = fmt.Sprintf("%.1f%%", r.HitPct)
			unitsStr = formatUnits(r.UnitsPL)
			roiStr = fmt.Sprintf("%+.1f%%", r.ROIPct)
			if r.HoldSamples > 0 {
				holdStr = fmt.Sprintf("%.2f%%", r.AvgHoldPct)
			}
			if r.AvgOdds != 0 {
				oddsStr = formatOdds(r.AvgOdds)
				avgOddsPrice = priceChanceFromPrice(r.AvgOdds)
			}
		}

		views = append(views, MarketEvalPriceTagView{
			Tag:                string(r.Tag),
			TagClass:           priceTagClass(r.Tag),
			DecidedLegs:        r.DecidedLegs,
			Record:             formatRecordWLP(r.WonLegs, r.LostLegs, 0),
			HitPct:             hitStr,
			AvgHoldPct:         holdStr,
			AvgOdds:            oddsStr,
			AvgOddsPriceChance: avgOddsPrice,
			UnitsPL:            unitsStr,
			UnitsPositive:      uPos && hasData,
			UnitsNegative:      uNeg && hasData,
			ROIPct:             roiStr,
			ROIPositive:        rPos,
			ROINegative:        rNeg,
		})
		bars = append(bars, divergingBarInput{
			Label:   string(r.Tag),
			ROIPct:  r.ROIPct,
			HasData: hasData,
		})
	}

	chart := buildDivergingBarChart(
		bars,
		"Price tag ROI percentage horizontal bar chart comparing Good Price, Fair Price, and Rip Off.",
	)
	return views, chart
}

func buildCutBandViews(rows []eval.CutBandRow) ([]MarketEvalCutBandView, MarketEvalBarChartView) {
	views := make([]MarketEvalCutBandView, 0, len(rows))
	bars := make([]divergingBarInput, 0, len(rows))

	for _, r := range rows {
		hasData := r.Slips > 0
		uPos, uNeg := unitsSignFlags(r.UnitsPL)
		rPos, rNeg := roiSignFlags(r.ROIPct, hasData)

		hitStr, payoutStr, holdStr, unitsStr, roiStr := "–", "–", "–", "–", "–"
		if hasData {
			hitStr = fmt.Sprintf("%.1f%%", r.HitPct)
			payoutStr = fmt.Sprintf("%.2fx", r.AvgPayoutDecimal)
			unitsStr = formatUnits(r.UnitsPL)
			roiStr = fmt.Sprintf("%+.1f%%", r.ROIPct)
			if r.HoldSamples > 0 {
				holdStr = fmt.Sprintf("%.2f%%", r.AvgCutPct)
			}
		}

		views = append(views, MarketEvalCutBandView{
			Band:          r.Band,
			Slips:         r.Slips,
			Record:        formatRecordWLP(r.WonSlips, r.LostSlips, 0),
			HitPct:        hitStr,
			AvgPayout:     payoutStr,
			AvgHoldPct:    holdStr,
			UnitsPL:       unitsStr,
			UnitsPositive: uPos && hasData,
			UnitsNegative: uNeg && hasData,
			ROIPct:        roiStr,
			ROIPositive:   rPos,
			ROINegative:   rNeg,
		})
		bars = append(bars, divergingBarInput{
			Label:   r.Band,
			ROIPct:  r.ROIPct,
			HasData: hasData,
		})
	}

	chart := buildDivergingBarChart(
		bars,
		"Synthetic 2-6 leg book-cut band ROI percentage horizontal bar chart from under $10 to $30 and up.",
	)
	return views, chart
}

func buildPolicyViews(rows []eval.PolicyBacktestRow) []MarketEvalPolicyView {
	out := make([]MarketEvalPolicyView, 0, len(rows))
	for _, r := range rows {
		hasData := r.Slips > 0
		uPos, uNeg := unitsSignFlags(r.UnitsPL)
		rPos, rNeg := roiSignFlags(r.ROIPct, hasData)

		hitStr, payoutStr, holdStr, unitsStr, roiStr := "–", "–", "–", "–", "–"
		if hasData {
			hitStr = fmt.Sprintf("%.1f%%", r.HitPct)
			payoutStr = fmt.Sprintf("%.2fx", r.AvgPayoutDecimal)
			unitsStr = formatUnits(r.UnitsPL)
			roiStr = fmt.Sprintf("%+.1f%%", r.ROIPct)
			if r.HoldSamples > 0 {
				holdStr = fmt.Sprintf("%.2f%%", r.AvgTicketHoldPct)
			}
		}

		out = append(out, MarketEvalPolicyView{
			Label:         r.Label,
			LegCount:      r.LegCount,
			Slips:         r.Slips,
			HitPct:        hitStr,
			AvgPayout:     payoutStr,
			AvgHoldPct:    holdStr,
			UnitsPL:       unitsStr,
			UnitsPositive: uPos && hasData,
			UnitsNegative: uNeg && hasData,
			ROIPct:        roiStr,
			ROIPositive:   rPos,
			ROINegative:   rNeg,
		})
	}
	return out
}

// corePolicyMaxLegs is the largest leg count in the core group; policies with
// more legs are higher-leg group builds.
const corePolicyMaxLegs = 3

// partitionPolicyViews splits policy rows into core 2-3 leg builds and the
// higher-leg 4-6 leg group so the page can present them separately.
func partitionPolicyViews(rows []MarketEvalPolicyView) (small, large []MarketEvalPolicyView) {
	for _, r := range rows {
		if r.LegCount <= corePolicyMaxLegs {
			small = append(small, r)
			continue
		}
		large = append(large, r)
	}
	return small, large
}

func buildLinterViews(rows []eval.LinterCorrelationRow) []MarketEvalLinterView {
	labels := make(map[string]string)
	for _, entry := range analyzer.Catalog() {
		if entry.Kind == analyzer.CatalogLint && entry.Code != "" {
			labels[entry.Code] = entry.Label
		}
	}

	out := make([]MarketEvalLinterView, 0, len(rows))
	for _, r := range rows {
		label := labels[r.Code]
		if label == "" {
			label = r.Code
		}
		lPos, lNeg := roiSignFlags(r.LiftPct, r.Pairs > 0)
		out = append(out, MarketEvalLinterView{
			Code:             r.Code,
			Label:            label,
			Severity:         strings.ToUpper(strings.TrimSpace(r.Severity)),
			SeverityClass:    analyzerSeverityClass(r.Severity),
			Pairs:            r.Pairs,
			JointHits:        r.JointHits,
			EmpiricalJoint:   fmt.Sprintf("%.1f%%", r.EmpiricalJointPct),
			ExpectedJointPct: fmt.Sprintf("%.1f%%", r.ExpectedJointPct),
			LiftPct:          fmt.Sprintf("%+.1f%%", r.LiftPct),
			LiftPositive:     lPos,
			LiftNegative:     lNeg,
		})
	}
	return out
}

func roiSignFlags(pct float64, hasData bool) (pos, neg bool) {
	if !hasData {
		return false, false
	}
	return pct > 0.05, pct < -0.05
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
