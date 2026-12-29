package eval

import (
	"cmp"
	"context"
	"math"
	"runtime"
	"slices"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	safeMinHitProb     = 0.55
	balancedMinHitProb = 0.40
	balancedMaxHitProb = 0.65
	longshotMaxHitProb = 0.45
	lowHoldMaxPct      = 0.055
	highHoldMinPct     = 0.07
	chalkBloatMaxDec   = 1.55
	chalkBloatLegCount = 4
	defaultTwoLegCount = 2
	defaultThreeLegCnt = 3
	greenPairLegCount  = 2
	greenHybridLegCnt  = 5
	fourLegCount       = 4
	fiveLegCount       = 5
	sixLegCount        = 6
)

type weekKey struct {
	season  int
	weekNum int
}

type weekSlate struct {
	key      weekKey
	games    []EvaluatedGame
	gamesMap map[string]analyzer.Game
	primary  map[string][]EvaluatedLeg
	pool     []EvaluatedLeg
}

type policyAccum struct {
	policy      string
	label       string
	legCount    int
	slips       int
	won         int
	lost        int
	payoutSum   float64
	holdSum     float64
	holdSamples int
	unitsPL     float64
}

func (a *policyAccum) addSlip(legs []EvaluatedLeg) {
	if len(legs) == 0 {
		return
	}
	won := true
	payout := 1.0
	for _, leg := range legs {
		if leg.Result != parlay.Won {
			won = false
		}
		payout *= leg.DecimalOdds
	}

	res := parlay.Lost
	if won {
		res = parlay.Won
		a.won++
	} else {
		a.lost++
	}

	a.slips++
	a.payoutSum += payout
	a.unitsPL += parlay.Units(res, payout)

	if hold := ticketHoldPctFromLegs(legs); hold > 0 {
		a.holdSum += hold * 100
		a.holdSamples++
	}
}

func (a *policyAccum) finish() PolicyBacktestRow {
	row := PolicyBacktestRow{
		Policy:      a.policy,
		Label:       a.label,
		LegCount:    a.legCount,
		Slips:       a.slips,
		WonSlips:    a.won,
		LostSlips:   a.lost,
		HoldSamples: a.holdSamples,
		UnitsPL:     a.unitsPL,
	}
	if a.slips > 0 {
		n := float64(a.slips)
		row.HitPct = 100 * float64(a.won) / n
		row.AvgPayoutDecimal = a.payoutSum / n
		row.ROIPct = 100 * a.unitsPL / n
	}
	if a.holdSamples > 0 {
		row.AvgTicketHoldPct = a.holdSum / float64(a.holdSamples)
	}
	return row
}

type crossGamePolicySpec struct {
	policy   string
	label    string
	legCount int
	avoidRed bool
	match    func(EvaluatedLeg) bool
	less     func(a, b EvaluatedLeg) int
}

// buildPolicyBacktestsCtx deterministically assembles and settles simulated
// weekly parlays under named construction policies over archived closing odds.
func buildPolicyBacktestsCtx(ctx context.Context, slate MarketSlate) ([]PolicyBacktestRow, error) {
	weeks := groupWeeks(slate)

	crossSpecs := []crossGamePolicySpec{
		{
			policy:   "2leg_safe",
			label:    "2-leg Safe (Good Price)",
			legCount: defaultTwoLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagGood && l.Report.Hit.Prob >= safeMinHitProb
			},
			less: compareSafe,
		},
		{
			policy:   "3leg_balanced",
			label:    "3-leg Balanced (Good Price)",
			legCount: defaultThreeLegCnt,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				p := l.Report.Hit.Prob
				return l.Report.Value.Tag == analyzer.PriceTagGood && p >= balancedMinHitProb && p < balancedMaxHitProb
			},
			less: compareBalanced,
		},
		{
			policy:   "3leg_longshot",
			label:    "3-leg Longshot (Good Price)",
			legCount: defaultThreeLegCnt,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagGood && l.Report.Hit.Prob < longshotMaxHitProb
			},
			less: compareLongshot,
		},
		{
			policy:   "cross_game_2leg",
			label:    "Cross-game 2-leg (Good Price)",
			legCount: defaultTwoLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagGood
			},
			less: compareByScoreThenHold,
		},
		{
			policy:   "low_hold_game_lines",
			label:    "Low-hold Game Lines",
			legCount: defaultTwoLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Family == FamilyGameLines && l.HoldPct > 0 && l.HoldPct <= lowHoldMaxPct
			},
			less: compareLowHold,
		},
		{
			policy:   "high_hold_props",
			label:    "High-hold Props",
			legCount: defaultTwoLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				isProp := l.Family == FamilyYardageReceptions || l.Family == FamilyAnytimeTD
				return isProp && effectiveHold(l) >= highHoldMinPct
			},
			less: compareHighHold,
		},
		{
			policy:   "chalk_bloat",
			label:    "Chalk Bloat (Rip Off)",
			legCount: chalkBloatLegCount,
			avoidRed: false,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagRipOff && l.DecimalOdds < chalkBloatMaxDec
			},
			less: compareChalkBloat,
		},
		{
			policy:   "4leg_safe",
			label:    "4-leg Safe (Good Price)",
			legCount: fourLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagGood && l.Report.Hit.Prob >= safeMinHitProb
			},
			less: compareSafe,
		},
		{
			policy:   "5leg_safe",
			label:    "5-leg Safe (Good Price)",
			legCount: fiveLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagGood && l.Report.Hit.Prob >= safeMinHitProb
			},
			less: compareSafe,
		},
		{
			policy:   "6leg_safe",
			label:    "6-leg Safe (Good Price)",
			legCount: sixLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagGood && l.Report.Hit.Prob >= safeMinHitProb
			},
			less: compareSafe,
		},
		{
			policy:   "5leg_balanced",
			label:    "5-leg Balanced (Good Price)",
			legCount: fiveLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				p := l.Report.Hit.Prob
				return l.Report.Value.Tag == analyzer.PriceTagGood && p >= balancedMinHitProb && p < balancedMaxHitProb
			},
			less: compareBalanced,
		},
		{
			policy:   "5leg_longshot",
			label:    "5-leg Longshot (Good Price)",
			legCount: fiveLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Report.Value.Tag == analyzer.PriceTagGood && l.Report.Hit.Prob < longshotMaxHitProb
			},
			less: compareLongshot,
		},
		{
			policy:   "5leg_low_hold_game_lines",
			label:    "5-leg Low-hold Game Lines",
			legCount: fiveLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				return l.Family == FamilyGameLines && l.HoldPct > 0 && l.HoldPct <= lowHoldMaxPct
			},
			less: compareLowHold,
		},
		{
			policy:   "5leg_high_hold_props",
			label:    "5-leg High-hold Props",
			legCount: fiveLegCount,
			avoidRed: true,
			match: func(l EvaluatedLeg) bool {
				isProp := l.Family == FamilyYardageReceptions || l.Family == FamilyAnytimeTD
				return isProp && effectiveHold(l) >= highHoldMinPct
			},
			less: compareHighHold,
		},
	}

	accums := make(map[string]*policyAccum, len(crossSpecs)+3)
	for _, spec := range crossSpecs {
		accums[spec.policy] = &policyAccum{
			policy:   spec.policy,
			label:    spec.label,
			legCount: spec.legCount,
		}
	}
	accums["green_stack"] = &policyAccum{
		policy:   "green_stack",
		label:    "Green-stack 2-leg",
		legCount: defaultTwoLegCount,
	}
	accums["red_conflict"] = &policyAccum{
		policy:   "red_conflict",
		label:    "Red-conflict 2-leg",
		legCount: defaultTwoLegCount,
	}
	accums["5leg_green_hybrid"] = &policyAccum{
		policy:   "5leg_green_hybrid",
		label:    "5-leg Green-stack Hybrid",
		legCount: greenHybridLegCnt,
	}

	for _, week := range weeks {
		if err := accumulateWeekPolicies(ctx, week, crossSpecs, accums); err != nil {
			return nil, err
		}
		runtime.Gosched()
	}

	order := []string{
		"2leg_safe",
		"3leg_balanced",
		"3leg_longshot",
		"cross_game_2leg",
		"green_stack",
		"red_conflict",
		"low_hold_game_lines",
		"high_hold_props",
		"chalk_bloat",
		"4leg_safe",
		"5leg_safe",
		"6leg_safe",
		"5leg_balanced",
		"5leg_longshot",
		"5leg_low_hold_game_lines",
		"5leg_high_hold_props",
		"5leg_green_hybrid",
	}
	out := make([]PolicyBacktestRow, 0, len(order))
	for _, key := range order {
		out = append(out, accums[key].finish())
	}
	return out, nil
}

func accumulateWeekPolicies(
	ctx context.Context,
	week weekSlate,
	crossSpecs []crossGamePolicySpec,
	accums map[string]*policyAccum,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, spec := range crossSpecs {
		acc := accums[spec.policy]
		for _, slip := range assembleCrossGameSlips(week, spec) {
			acc.addSlip(slip)
		}
	}
	greenSlips, err := assembleSameGameSlipsCtx(ctx, week, true)
	if err != nil {
		return err
	}
	for _, slip := range greenSlips {
		accums["green_stack"].addSlip(slip)
	}
	redSlips, err := assembleSameGameSlipsCtx(ctx, week, false)
	if err != nil {
		return err
	}
	for _, slip := range redSlips {
		accums["red_conflict"].addSlip(slip)
	}
	for _, slip := range assembleGreenHybridSlips(week, greenHybridLegCnt) {
		accums["5leg_green_hybrid"].addSlip(slip)
	}
	return nil
}

func groupWeeks(slate MarketSlate) []weekSlate {
	byWeek := make(map[weekKey][]EvaluatedGame)
	for _, g := range slate.Games {
		k := weekKey{season: g.Season, weekNum: g.WeekNum}
		byWeek[k] = append(byWeek[k], g)
	}

	keys := make([]weekKey, 0, len(byWeek))
	for k := range byWeek {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b weekKey) int {
		if c := cmp.Compare(a.season, b.season); c != 0 {
			return c
		}
		return cmp.Compare(a.weekNum, b.weekNum)
	})

	out := make([]weekSlate, 0, len(keys))
	for _, k := range keys {
		games := slices.Clone(byWeek[k])
		slices.SortFunc(games, func(a, b EvaluatedGame) int {
			return cmp.Compare(a.Game.ID, b.Game.ID)
		})

		gamesMap := make(map[string]analyzer.Game, len(games))
		primary := make(map[string][]EvaluatedLeg, len(games))
		var pool []EvaluatedLeg
		for _, g := range games {
			gamesMap[g.Game.ID] = g.Game
			eligible := filterEligiblePrimaryLegs(g.Legs)
			primary[g.Game.ID] = eligible
			pool = append(pool, eligible...)
		}
		out = append(out, weekSlate{
			key:      k,
			games:    games,
			gamesMap: gamesMap,
			primary:  primary,
			pool:     pool,
		})
	}
	return out
}

func filterEligiblePrimaryLegs(legs []EvaluatedLeg) []EvaluatedLeg {
	primary := primaryMarketLegs(legs, nil)
	out := make([]EvaluatedLeg, 0, len(primary))
	for _, leg := range primary {
		if leg.Result != parlay.Won && leg.Result != parlay.Lost {
			continue
		}
		if leg.DecimalOdds <= 1 {
			continue
		}
		p := leg.Report.Hit.Prob
		if !(p > 0 && p < 1) {
			continue
		}
		out = append(out, leg)
	}
	return out
}

func assembleCrossGameSlips(week weekSlate, spec crossGamePolicySpec) [][]EvaluatedLeg {
	candidates := make([]EvaluatedLeg, 0, len(week.pool))
	for _, leg := range week.pool {
		if spec.match(leg) {
			candidates = append(candidates, leg)
		}
	}
	if len(candidates) < spec.legCount {
		return nil
	}
	slices.SortFunc(candidates, spec.less)

	usedGames := make(map[string]bool, len(week.games))
	var slips [][]EvaluatedLeg
	for {
		slip := make([]EvaluatedLeg, 0, spec.legCount)
		slipGames := make(map[string]bool, spec.legCount)
		for _, cand := range candidates {
			if usedGames[cand.GameID] || slipGames[cand.GameID] {
				continue
			}
			if spec.avoidRed && wouldAddRedLint(slip, cand, week.gamesMap) {
				continue
			}
			slip = append(slip, cand)
			slipGames[cand.GameID] = true
			if len(slip) == spec.legCount {
				break
			}
		}
		if len(slip) < spec.legCount {
			break
		}
		for gid := range slipGames {
			usedGames[gid] = true
		}
		slips = append(slips, slip)
	}
	return slips
}

func wouldAddRedLint(current []EvaluatedLeg, cand EvaluatedLeg, gamesMap map[string]analyzer.Game) bool {
	if len(current) == 0 {
		return false
	}
	legs := make([]analyzer.Leg, 0, len(current)+1)
	for _, l := range current {
		legs = append(legs, l.Leg)
	}
	legs = append(legs, cand.Leg)
	for _, f := range analyzer.Lint(legs, gamesMap) {
		if f.Severity == analyzer.LintRed {
			return true
		}
	}
	return false
}

// assembleSameGameSlips picks at most one best 2-leg pair per game matching
// either Green-stack (wantGreen=true, zero Red) or Red-conflict (wantGreen=false).
func assembleSameGameSlips(week weekSlate, wantGreen bool) [][]EvaluatedLeg {
	slips, _ := assembleSameGameSlipsCtx(context.Background(), week, wantGreen)
	return slips
}

func assembleSameGameSlipsCtx(ctx context.Context, week weekSlate, wantGreen bool) ([][]EvaluatedLeg, error) {
	var slips [][]EvaluatedLeg
	for _, g := range week.games {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		legs := week.primary[g.Game.ID]
		if len(legs) < 2 {
			continue
		}
		var bestPair []EvaluatedLeg
		bestScore := math.MinInt
		bestHold := math.Inf(1)

		for i := range legs {
			for j := i + 1; j < len(legs); j++ {
				legI := legs[i]
				legJ := legs[j]
				findings := analyzer.Lint([]analyzer.Leg{legI.Leg, legJ.Leg}, week.gamesMap)
				hasRed, hasGreen, hasBookRefuses := classifyLintFindings(findings)
				if hasBookRefuses {
					continue
				}
				if wantGreen && (!hasGreen || hasRed) {
					continue
				}
				if !wantGreen && !hasRed {
					continue
				}
				score := legI.Report.Value.Score + legJ.Report.Value.Score
				hold := legI.HoldPct + legJ.HoldPct
				if bestPair == nil || score > bestScore || (score == bestScore && hold < bestHold) {
					bestPair = []EvaluatedLeg{legI, legJ}
					bestScore = score
					bestHold = hold
				}
			}
		}
		if bestPair != nil {
			slips = append(slips, bestPair)
		}
		runtime.Gosched()
	}
	return slips, nil
}

// assembleGreenHybridSlips pairs one best Green same-game 2-leg stack with
// disjoint-game Good Price legs until the slip reaches totalLegs. It drops
// incomplete fills and spends each used game once per week, so hybrid slips
// stay disjoint outside the Green pair.
func assembleGreenHybridSlips(week weekSlate, totalLegs int) [][]EvaluatedLeg {
	if totalLegs <= greenPairLegCount {
		return nil
	}
	pairs := assembleSameGameSlips(week, true)
	if len(pairs) == 0 {
		return nil
	}

	candidates := make([]EvaluatedLeg, 0, len(week.pool))
	for _, leg := range week.pool {
		if leg.Report.Value.Tag == analyzer.PriceTagGood {
			candidates = append(candidates, leg)
		}
	}
	slices.SortFunc(candidates, compareByScoreThenHold)

	usedGames := make(map[string]bool, len(week.games))
	var slips [][]EvaluatedLeg
	for _, pair := range pairs {
		slipGames := make(map[string]bool, totalLegs)
		spent := false
		for _, leg := range pair {
			if usedGames[leg.GameID] {
				spent = true
				break
			}
			slipGames[leg.GameID] = true
		}
		if spent {
			continue
		}

		slip := slices.Clone(pair)
		for _, cand := range candidates {
			if usedGames[cand.GameID] || slipGames[cand.GameID] {
				continue
			}
			if wouldAddRedLint(slip, cand, week.gamesMap) {
				continue
			}
			slip = append(slip, cand)
			slipGames[cand.GameID] = true
			if len(slip) == totalLegs {
				break
			}
		}
		if len(slip) < totalLegs {
			continue
		}
		for gid := range slipGames {
			usedGames[gid] = true
		}
		slips = append(slips, slip)
	}
	return slips
}

func classifyLintFindings(findings []analyzer.LintFinding) (hasRed, hasGreen, hasBookRefuses bool) {
	for _, f := range findings {
		if f.Code == "book_refuses" {
			hasBookRefuses = true
		}
		switch f.Severity {
		case analyzer.LintRed:
			hasRed = true
		case analyzer.LintGreen:
			hasGreen = true
		}
	}
	return hasRed, hasGreen, hasBookRefuses
}

func effectiveHold(l EvaluatedLeg) float64 {
	if l.HoldPct > 0 {
		return l.HoldPct
	}
	return analyzer.LegHold(l.Leg, nil)
}

// ticketHoldPctFromLegs computes the implied ticket hold using each leg's
// precomputed HoldPct (or market baseline) so slate aggregation does not need
// analyzer.Game.Quotes retained in memory.
func ticketHoldPctFromLegs(legs []EvaluatedLeg) float64 {
	product := 1.0
	counted := 0
	for _, leg := range legs {
		decimal := leg.DecimalOdds
		if decimal <= 1 {
			decimal = parlay.AmericanToDecimal(leg.Leg.Odds)
		}
		if decimal <= 1 {
			continue
		}
		h := effectiveHold(leg)
		fair := fairEstimateFromLeg(leg, h)
		if fair <= 0 || fair >= 1 {
			continue
		}
		product *= fair * decimal
		counted++
	}
	if counted == 0 {
		return 0
	}
	return 1 - product
}

func fairEstimateFromLeg(leg EvaluatedLeg, hold float64) float64 {
	if leg.Report.Hit.NoVig && leg.Report.Hit.Prob > 0 && leg.Report.Hit.Prob < 1 {
		return leg.Report.Hit.Prob
	}
	implied := parlay.ImpliedProb(leg.Leg.Odds)
	if implied <= 0 || implied >= 1 {
		return 0
	}
	if hold > 0 {
		return implied / (1 + hold)
	}
	return implied
}

func compareSafe(a, b EvaluatedLeg) int {
	if c := cmp.Compare(b.Report.Value.Score, a.Report.Value.Score); c != 0 {
		return c
	}
	if c := cmp.Compare(b.Report.Hit.Prob, a.Report.Hit.Prob); c != 0 {
		return c
	}
	if c := cmp.Compare(a.HoldPct, b.HoldPct); c != 0 {
		return c
	}
	return cmp.Compare(a.Leg.ID, b.Leg.ID)
}

func compareBalanced(a, b EvaluatedLeg) int {
	if c := cmp.Compare(b.Report.Value.Score, a.Report.Value.Score); c != 0 {
		return c
	}
	distA := math.Abs(a.Report.Hit.Prob - 0.5)
	distB := math.Abs(b.Report.Hit.Prob - 0.5)
	if c := cmp.Compare(distA, distB); c != 0 {
		return c
	}
	if c := cmp.Compare(a.HoldPct, b.HoldPct); c != 0 {
		return c
	}
	return cmp.Compare(a.Leg.ID, b.Leg.ID)
}

func compareLongshot(a, b EvaluatedLeg) int {
	if c := cmp.Compare(b.Report.Value.Score, a.Report.Value.Score); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Report.Hit.Prob, b.Report.Hit.Prob); c != 0 {
		return c
	}
	if c := cmp.Compare(a.HoldPct, b.HoldPct); c != 0 {
		return c
	}
	return cmp.Compare(a.Leg.ID, b.Leg.ID)
}

func compareByScoreThenHold(a, b EvaluatedLeg) int {
	if c := cmp.Compare(b.Report.Value.Score, a.Report.Value.Score); c != 0 {
		return c
	}
	if c := cmp.Compare(a.HoldPct, b.HoldPct); c != 0 {
		return c
	}
	return cmp.Compare(a.Leg.ID, b.Leg.ID)
}

func compareLowHold(a, b EvaluatedLeg) int {
	if c := cmp.Compare(a.HoldPct, b.HoldPct); c != 0 {
		return c
	}
	if c := cmp.Compare(b.Report.Value.Score, a.Report.Value.Score); c != 0 {
		return c
	}
	return cmp.Compare(a.Leg.ID, b.Leg.ID)
}

func compareHighHold(a, b EvaluatedLeg) int {
	if c := cmp.Compare(effectiveHold(b), effectiveHold(a)); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Report.Value.Score, b.Report.Value.Score); c != 0 {
		return c
	}
	return cmp.Compare(a.Leg.ID, b.Leg.ID)
}

func compareChalkBloat(a, b EvaluatedLeg) int {
	if c := cmp.Compare(a.Report.Value.Score, b.Report.Value.Score); c != 0 {
		return c
	}
	if c := cmp.Compare(a.DecimalOdds, b.DecimalOdds); c != 0 {
		return c
	}
	return cmp.Compare(a.Leg.ID, b.Leg.ID)
}
