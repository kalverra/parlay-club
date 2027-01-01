package eval

import (
	"cmp"
	"context"
	"math"
	"runtime"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// EvaluateSlate computes Hit-chance calibration (overall and by market family),
// Price tag payout efficiency, Red/Yellow/Green linter correlation metrics, and
// structural pair-correlation discovery using default options.
func EvaluateSlate(slate MarketSlate) Report {
	return EvaluateSlateWithOptions(slate, Options{
		MinPairSamples: DefaultMinPairSamples,
		MinPairGames:   DefaultMinPairGames,
	})
}

// EvaluateSlateWithOptions computes the full evaluation report for slate with
// caller-specified discovery thresholds.
func EvaluateSlateWithOptions(slate MarketSlate, opts Options) Report {
	report, _ := EvaluateSlateWithContext(context.Background(), slate, opts)
	return report
}

// EvaluateSlateWithContext computes the full evaluation report for slate while
// checking ctx and yielding cooperatively between games and weeks so HTTP
// requests on single-vCPU deployments are not starved.
func EvaluateSlateWithContext(ctx context.Context, slate MarketSlate, opts Options) (Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if opts.MinPairSamples <= 0 {
		opts.MinPairSamples = DefaultMinPairSamples
	}
	if opts.MinPairGames <= 0 {
		opts.MinPairGames = DefaultMinPairGames
	}
	allLegs := flattenLegs(slate)

	overall := buildCalibrationSummary(allLegs)
	families := buildFamilyCalibrations(allLegs)
	priceTags := buildPriceTagEfficiency(allLegs)
	promising := buildPromisingSummary(allLegs)

	linterRows, err := buildLinterCorrelationsCtx(ctx, slate)
	if err != nil {
		return Report{}, err
	}
	pairSummary, err := buildPairDiscoveryCtx(ctx, slate, opts)
	if err != nil {
		return Report{}, err
	}
	policyRows, err := buildPolicyBacktestsCtx(ctx, slate)
	if err != nil {
		return Report{}, err
	}
	cutBands, err := buildCutBandSummaryCtx(ctx, slate)
	if err != nil {
		return Report{}, err
	}
	ticketCalibration, err := buildTicketCalibrationCtx(ctx, slate)
	if err != nil {
		return Report{}, err
	}

	return Report{
		Coverage:           slate.Coverage,
		OverallCalibration: overall,
		FamilyCalibrations: families,
		PriceTagEfficiency: priceTags,
		Promising:          promising,
		LinterCorrelations: linterRows,
		PairDiscovery:      pairSummary,
		PolicyBacktests:    policyRows,
		CutBands:           cutBands,
		TicketCalibration:  ticketCalibration,
	}, nil
}

func flattenLegs(slate MarketSlate) []EvaluatedLeg {
	total := 0
	for _, g := range slate.Games {
		total += len(g.Legs)
	}
	out := make([]EvaluatedLeg, 0, total)
	for _, g := range slate.Games {
		out = append(out, g.Legs...)
	}
	return out
}

type calAccum struct {
	n           int
	expectedSum float64
	actualSum   float64
	brierSum    float64
}

func (a *calAccum) add(prob float64, won bool) {
	a.n++
	a.expectedSum += prob
	y := 0.0
	if won {
		y = 1.0
	}
	a.actualSum += y
	diff := prob - y
	a.brierSum += diff * diff
}

func (a *calAccum) finish(label string, minProb, maxProb float64) CalibrationBucket {
	b := CalibrationBucket{
		Label:   label,
		MinProb: minProb,
		MaxProb: maxProb,
		N:       a.n,
	}
	if a.n > 0 {
		n := float64(a.n)
		b.ExpectedHitPct = 100 * (a.expectedSum / n)
		b.ActualHitPct = 100 * (a.actualSum / n)
		b.CalibrationErrorPct = b.ActualHitPct - b.ExpectedHitPct
		b.BrierScore = a.brierSum / n
	}
	return b
}

func buildCalibrationSummary(legs []EvaluatedLeg) CalibrationSummary {
	var overall calAccum
	bandAccums := [4]calAccum{}
	decileAccums := [10]calAccum{}

	for _, leg := range legs {
		prob := leg.Report.Hit.Prob
		if !(prob > 0 && prob < 1) {
			continue
		}
		won := leg.Result == parlay.Won
		overall.add(prob, won)

		bandIdx := bandIndex(leg.Report.Hit.Band, prob)
		bandAccums[bandIdx].add(prob, won)

		decileIdx := min(max(int(prob*10), 0), 9)
		decileAccums[decileIdx].add(prob, won)
	}

	bandDefs := []struct {
		label string
		minP  float64
		maxP  float64
	}{
		{label: "65%+", minP: 0.65, maxP: 1.0},
		{label: "45–65%", minP: 0.45, maxP: 0.65},
		{label: "25–45%", minP: 0.25, maxP: 0.45},
		{label: "<25%", minP: 0.0, maxP: 0.25},
	}
	bands := make([]CalibrationBucket, len(bandDefs))
	for i, def := range bandDefs {
		bands[i] = bandAccums[i].finish(def.label, def.minP, def.maxP)
	}

	decileLabels := [10]string{
		"0–10%", "10–20%", "20–30%", "30–40%", "40–50%",
		"50–60%", "60–70%", "70–80%", "80–90%", "90–100%",
	}
	deciles := make([]CalibrationBucket, 10)
	for i := range deciles {
		deciles[i] = decileAccums[i].finish(decileLabels[i], float64(i)*0.1, float64(i+1)*0.1)
	}

	ov := overall.finish("Overall", 0, 1)
	return CalibrationSummary{
		N:                   ov.N,
		ExpectedHitPct:      ov.ExpectedHitPct,
		ActualHitPct:        ov.ActualHitPct,
		CalibrationErrorPct: ov.CalibrationErrorPct,
		BrierScore:          ov.BrierScore,
		Bands:               bands,
		Deciles:             deciles,
	}
}

func bandIndex(band int, prob float64) int {
	if band >= 1 && band <= 4 {
		return band - 1
	}
	switch {
	case prob >= 0.65:
		return 0
	case prob >= 0.45:
		return 1
	case prob >= 0.25:
		return 2
	default:
		return 3
	}
}

func buildFamilyCalibrations(legs []EvaluatedLeg) []FamilyCalibration {
	byFamily := make(map[MarketFamily][]EvaluatedLeg)
	for _, leg := range legs {
		byFamily[leg.Family] = append(byFamily[leg.Family], leg)
	}

	order := []MarketFamily{
		FamilyGameLines,
		FamilyYardageReceptions,
		FamilyAnytimeTD,
		FamilyOther,
	}
	out := make([]FamilyCalibration, 0, len(order))
	for _, fam := range order {
		famLegs := byFamily[fam]
		if len(famLegs) == 0 && fam == FamilyOther {
			continue
		}
		out = append(out, FamilyCalibration{
			Family:  fam,
			Summary: buildCalibrationSummary(famLegs),
		})
	}
	return out
}

func buildPriceTagEfficiency(legs []EvaluatedLeg) []PriceTagEfficiencyRow {
	type tagAccum struct {
		decided        int
		won            int
		lost           int
		unitsPL        float64
		holdSum        float64
		holdSamples    int
		oddsDecimalSum float64
		oddsSamples    int
	}

	accums := make(map[analyzer.PriceTag]*tagAccum, 3)
	for _, tag := range analyzer.PriceTags() {
		accums[tag] = &tagAccum{}
	}

	for _, leg := range legs {
		tag := leg.Report.Value.Tag
		acc, ok := accums[tag]
		if !ok {
			continue
		}
		acc.decided++
		if leg.Result == parlay.Won {
			acc.won++
		} else {
			acc.lost++
		}
		acc.unitsPL += parlay.Units(leg.Result, leg.DecimalOdds)
		if leg.HoldPct > 0 {
			acc.holdSum += leg.HoldPct * 100
			acc.holdSamples++
		}
		if leg.DecimalOdds > 1 {
			acc.oddsDecimalSum += leg.DecimalOdds
			acc.oddsSamples++
		}
	}

	rows := make([]PriceTagEfficiencyRow, 0, len(analyzer.PriceTags()))
	for _, tag := range analyzer.PriceTags() {
		acc := accums[tag]
		row := PriceTagEfficiencyRow{
			Tag:         tag,
			DecidedLegs: acc.decided,
			WonLegs:     acc.won,
			LostLegs:    acc.lost,
			UnitsPL:     acc.unitsPL,
			HoldSamples: acc.holdSamples,
		}
		if acc.decided > 0 {
			row.HitPct = 100 * float64(acc.won) / float64(acc.decided)
			row.ROIPct = 100 * acc.unitsPL / float64(acc.decided)
		}
		if acc.holdSamples > 0 {
			row.AvgHoldPct = acc.holdSum / float64(acc.holdSamples)
		}
		if acc.oddsSamples > 0 {
			row.AvgOdds = parlay.DecimalToAmerican(acc.oddsDecimalSum / float64(acc.oddsSamples))
		}
		rows = append(rows, row)
	}
	return rows
}

func buildLinterCorrelationsCtx(ctx context.Context, slate MarketSlate) ([]LinterCorrelationRow, error) {
	type lintKey struct {
		code     string
		severity analyzer.LintSeverity
	}
	type lintAccum struct {
		pairs       int
		wonA        int
		wonB        int
		jointHits   int
		expectedSum float64
	}

	accums := make(map[lintKey]*lintAccum)

	for _, g := range slate.Games {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		primary := primaryLinterLegs(g.Legs)
		if len(primary) < 2 {
			continue
		}
		favTeam, dogTeam := gameFavDogTeams(pairLegsFrom(g.Legs), g.Game.Home, g.Game.Away)
		gameMap := map[string]analyzer.Game{g.Game.ID: g.Game}

		for i := range primary {
			for j := i + 1; j < len(primary); j++ {
				legI := primary[i]
				legJ := primary[j]
				pI := legI.Report.Hit.Prob
				pJ := legJ.Report.Hit.Prob
				if !(pI > 0 && pI < 1 && pJ > 0 && pJ < 1) {
					continue
				}

				findings := analyzer.Lint([]analyzer.Leg{legI.Leg, legJ.Leg}, gameMap)
				if len(findings) == 0 {
					continue
				}
				wonI := legI.Result == parlay.Won
				wonJ := legJ.Result == parlay.Won
				_, _, swapped := pairArchetype(legI.Leg, legJ.Leg, favTeam, dogTeam)
				wonA, wonB := wonI, wonJ
				if swapped {
					wonA, wonB = wonJ, wonI
				}
				bothWon := wonI && wonJ
				seenCode := make(map[lintKey]bool, len(findings))
				for _, f := range findings {
					if len(f.LegIDs) < 2 {
						continue
					}
					if f.Severity != analyzer.LintRed && f.Severity != analyzer.LintYellow &&
						f.Severity != analyzer.LintGreen && f.Severity != analyzer.LintNote {
						continue
					}
					k := lintKey{code: f.Code, severity: f.Severity}
					if seenCode[k] {
						continue
					}
					seenCode[k] = true

					acc := accums[k]
					if acc == nil {
						acc = &lintAccum{}
						accums[k] = acc
					}
					acc.pairs++
					if wonA {
						acc.wonA++
					}
					if wonB {
						acc.wonB++
					}
					if bothWon {
						acc.jointHits++
					}
					acc.expectedSum += pI * pJ
				}
			}
		}
		runtime.Gosched()
	}

	rows := make([]LinterCorrelationRow, 0, len(accums))
	for k, acc := range accums {
		if acc.pairs == 0 {
			continue
		}
		n := float64(acc.pairs)
		pHat := float64(acc.jointHits) / n
		indep := (float64(acc.wonA) / n) * (float64(acc.wonB) / n)
		eBar := indep
		if !(eBar > 0 && eBar < 1) {
			eBar = acc.expectedSum / n
		}
		empPct := 100 * pHat
		expPct := 100 * eBar
		rows = append(rows, LinterCorrelationRow{
			Code:              k.code,
			Severity:          lintSeverityLabel(k.severity),
			Pairs:             acc.pairs,
			JointHits:         acc.jointHits,
			EmpiricalJointPct: empPct,
			ExpectedJointPct:  expPct,
			LiftPct:           empPct - expPct,
		})
	}

	slices.SortFunc(rows, func(a, b LinterCorrelationRow) int {
		if c := cmp.Compare(severityRank(a.Severity), severityRank(b.Severity)); c != 0 {
			return c
		}
		return cmp.Compare(a.Code, b.Code)
	})
	return rows, nil
}

func lintSeverityLabel(s analyzer.LintSeverity) string {
	switch s {
	case analyzer.LintRed:
		return "red"
	case analyzer.LintGreen:
		return "green"
	case analyzer.LintYellow:
		return "yellow"
	case analyzer.LintNote:
		return "note"
	default:
		return "unknown"
	}
}

func severityRank(sev string) int {
	switch sev {
	case "red":
		return 0
	case "green":
		return 1
	case "yellow":
		return 2
	case "note":
		return 3
	default:
		return 4
	}
}

// primaryLinterLegs filters a game's settled legs to one main line per
// (player/team, market, side) in markets that participate in analyzer.Lint
// rules, preventing O(M^2) alternate-line explosion.
func primaryLinterLegs(legs []EvaluatedLeg) []EvaluatedLeg {
	return primaryMarketLegs(legs, isLinterMarket)
}

// primaryMarketLegs filters a game's settled legs to one main line (closest to
// 50% hit probability) per (player/team, market, side).
func primaryMarketLegs(legs []EvaluatedLeg, includeMarket func(string) bool) []EvaluatedLeg {
	type selKey struct {
		market string
		team   string
		player string
		side   string
	}
	best := make(map[selKey]EvaluatedLeg, len(legs))
	for _, leg := range legs {
		if includeMarket != nil && !includeMarket(leg.Leg.Market) {
			continue
		}
		player := leg.Leg.PlayerID
		if player == "" {
			player = db.NormalizePlayerName(leg.Leg.PlayerName)
		}
		k := selKey{
			market: strings.ToUpper(strings.TrimSpace(leg.Leg.Market)),
			team:   strings.ToUpper(strings.TrimSpace(leg.Leg.Team)),
			player: player,
			side:   strings.ToUpper(strings.TrimSpace(leg.Leg.Side)),
		}
		cur, exists := best[k]
		if !exists {
			best[k] = leg
			continue
		}
		curDist := math.Abs(cur.Report.Hit.Prob - 0.5)
		newDist := math.Abs(leg.Report.Hit.Prob - 0.5)
		if newDist < curDist-1e-9 {
			best[k] = leg
		}
	}

	out := make([]EvaluatedLeg, 0, len(best))
	for _, leg := range best {
		out = append(out, leg)
	}
	slices.SortFunc(out, func(a, b EvaluatedLeg) int {
		return cmp.Compare(a.Leg.ID, b.Leg.ID)
	})
	return out
}

func isLinterMarket(market string) bool {
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "SPREAD", "ML", "TOTAL", "TEAM_TOTAL",
		"PASS_YDS", "PASS_TDS", "RUSH_YDS", "RUSH_ATT",
		"RUSH_REC_YDS", "REC_YDS", "RECEPTIONS", "ANYTIME_TD":
		return true
	default:
		return false
	}
}
