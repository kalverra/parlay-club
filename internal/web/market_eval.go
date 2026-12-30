package web

import (
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/eval"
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
	TicketCalibration MarketEvalTicketCalibrationView
	ParlayGrades      []MarketEvalParlayGradeView
	ParlayChart       MarketEvalBarChartView
	ParlayContext     MarketEvalParlayContextView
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

// MarketEvalParlayContextView explains the synthetic parlay sampling scope.
type MarketEvalParlayContextView struct {
	WeeksEvaluated int
	UniqueGames    int
	SampledSlips   int
}

// MarketEvalParlayGradeView summarizes synthetic 2-6 leg parlays for one A-F grade.
type MarketEvalParlayGradeView struct {
	Grade         string
	GradeClass    string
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
	Games   int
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
func (h *slipHandlers) marketEval(w http.ResponseWriter, r *http.Request) {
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
		Weeks:       report.ParlayGrades.WeeksEvaluated,
	}
	if report.Coverage.SettledLegs == 0 {
		return base
	}

	base.HasData = true
	base.Calibration = buildCalibrationView(report.OverallCalibration)
	base.Families = buildFamilyViews(report.FamilyCalibrations)
	base.PriceTags, base.PriceTagChart = buildPriceTagViews(report.PriceTagEfficiency)
	base.TicketCalibration = buildTicketCalibrationView(report.TicketCalibration)
	base.ParlayContext = MarketEvalParlayContextView{
		WeeksEvaluated: report.ParlayGrades.WeeksEvaluated,
		UniqueGames:    report.ParlayGrades.UniqueGames,
		SampledSlips:   report.ParlayGrades.SampledSlips,
	}
	base.ParlayGrades, base.ParlayChart = buildParlayGradeViews(report.ParlayGrades.Rows)
	base.PolicyBacktests = buildPolicyViews(report.PolicyBacktests)
	base.SmallPolicyBacktests, base.LargePolicyBacktests = partitionPolicyViews(base.PolicyBacktests)
	base.LinterRows = buildLinterViews(report.LinterCorrelations)
	return base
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
		row := MarketEvalTicketRowView{
			Ticket:         label,
			WeSaid:         ticketExpectedText(r),
			WeSaidHint:     ticketExpectedHint(r),
			SameGame:       ticketGapActual(r.Same),
			DifferentGames: ticketGapActual(r.Cross),
			SameGameExtra:  "Too few to say",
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
			Games:   b.Gap.Games,
			WeSaid:  fmt.Sprintf("%.1f%%", b.Gap.ExpectedPct),
			Actual:  ticketGapActual(b.Gap),
			Gap:     "Too few to say",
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

func ticketExpectedText(r eval.TicketCalibrationRow) string {
	switch {
	case r.Same.Tickets == 0 && r.Cross.Tickets == 0:
		return "–"
	case r.Same.Tickets == 0:
		return fmt.Sprintf("%.1f%%", r.Cross.ExpectedPct)
	case r.Cross.Tickets == 0:
		return fmt.Sprintf("%.1f%%", r.Same.ExpectedPct)
	case math.Abs(r.Same.ExpectedPct-r.Cross.ExpectedPct) < 0.05:
		return fmt.Sprintf("%.1f%%", r.Same.ExpectedPct)
	default:
		return fmt.Sprintf("%.1f%% / %.1f%%", r.Same.ExpectedPct, r.Cross.ExpectedPct)
	}
}

func ticketExpectedHint(r eval.TicketCalibrationRow) string {
	switch {
	case r.Same.Tickets == 0 && r.Cross.Tickets == 0:
		return ""
	case r.Same.Tickets == 0:
		return "different games"
	case r.Cross.Tickets == 0:
		return ""
	case math.Abs(r.Same.ExpectedPct-r.Cross.ExpectedPct) < 0.05:
		return ""
	default:
		return "same / different games"
	}
}

func ticketGapActual(g eval.TicketGap) string {
	if !g.Enough {
		return "Too few to say"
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

func buildParlayGradeViews(rows []eval.ParlayGradeRow) ([]MarketEvalParlayGradeView, MarketEvalBarChartView) {
	views := make([]MarketEvalParlayGradeView, 0, len(rows))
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
				holdStr = fmt.Sprintf("%.2f%%", r.AvgTicketHoldPct)
			}
		}

		views = append(views, MarketEvalParlayGradeView{
			Grade:         r.Grade,
			GradeClass:    gradeClass(r.Grade),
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
			Label:   "Grade " + r.Grade,
			ROIPct:  r.ROIPct,
			HasData: hasData,
		})
	}

	chart := buildDivergingBarChart(
		bars,
		"Synthetic 2-6 leg Parlay grade ROI percentage horizontal bar chart from Grade A to Grade F.",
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
