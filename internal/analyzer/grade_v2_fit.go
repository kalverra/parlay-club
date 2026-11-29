package analyzer

import (
	"fmt"
	"math"
	"slices"

	"github.com/kalverra/parlay-club/internal/modelv2"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// Thresholds for leg fit. A leg's fit restates its marginal price on the
// ticket, so the pair cutoffs match the copula story the Script Fit meter
// tells.
const (
	v2FitPairCorrelation     = 0.15
	v2FitPassengerCondMin    = 0.95
	v2FitPassengerLiftMax    = 1.10
	v2FitAnchorCondMin       = 0.65
	v2FitPayoutKickerLiftMin = 2.50
	v2FitMaxReasons          = 3
)

// legFitSignals collects everything about one leg that can move its fit: the
// strongest pair in each direction and the warnings that name the leg.
type legFitSignals struct {
	conflicted    bool // a conflict cap applied, which makes the leg the odd one out
	dangerCap     bool
	warnCap       bool
	positiveOther int // graded-slice position of the best positive pair, -1 when none
	negativeOther int // graded-slice position of the worst negative pair, -1 when none
	details       []string
	conflictNote  bool // a conflict warning supplied its own copy
}

// attachLegFits fills LegGrade.Fit for each graded leg when the ticket has at
// least two graded legs. thinIdxs lists the legs left out of the fit ticket
// because they have no fair reference.
func (e *V2Engine) attachLegFits(
	legs []Leg,
	evals []v2LegEval,
	gradedIdxs []int,
	legGrades []LegGrade,
	warnings []Warning,
	est slipJointEstimate,
	games map[string]Game,
	bundle *modelv2.ArtifactBundle,
	thinIdxs []int,
) {
	if len(gradedIdxs) < 2 || len(est.groups) == 0 {
		return
	}

	groupOf := make(map[int]int, len(gradedIdxs))
	for gi, group := range est.groups {
		for _, idx := range group.legIdxs {
			groupOf[idx] = gi
		}
	}

	for _, idx := range gradedIdxs {
		gi, ok := groupOf[idx]
		if !ok {
			continue
		}
		group := est.groups[gi]

		fairJoint, groupDec, hasOdds := estimateLeaveOneOutGroup(
			legs, evals, group.legIdxs, idx, games, bundle, e.cfg.SGPHoldPerLeg,
		)
		condProb := 1.0
		if fairJoint > 0 {
			condProb = clampProb(group.fairJoint/fairJoint, 0, 1)
		}
		payoutLift := 0.0
		hasLift := false
		if group.hasOdds && hasOdds && group.groupDec > 1 && groupDec >= 1 {
			payoutLift = group.groupDec / groupDec
			hasLift = true
		}

		price := evalLegPrice(legs[idx], evals[idx].grade.CalibratedProb, e.cfg)
		if hasLift && condProb > 0 {
			price = evalLegOnSlipPrice(condProb, payoutLift, e.cfg)
		}

		signals := collectLegFitSignals(legs[idx], idx, est, gradedIdxs, warnings, evals[idx].findings)
		scriptPoints := 0
		if signals.positiveOther >= 0 && !signals.conflicted {
			scriptPoints = v2CoherentStackCredit
		}
		reach := reachMarginalPointsFor(est.joint.JointProb, condProb, e.cfg)
		subtotal := price.Points + scriptPoints + reach
		score := subtotal
		capNote := ""
		switch {
		case signals.dangerCap:
			score = min(score, v2CapDangerMax)
			capNote = "a conflict on this ticket caps the slot."
		case signals.warnCap:
			score = min(score, v2CapWarnMax)
			capNote = "a heads-up on this ticket caps the slot."
		case evals[idx].grade.FairRef.Source == FairSourceOneWayEst:
			score = min(score, v2CapWarnMax)
			capNote = "the slot leans on a typical book cut."
		}
		score = clampInt(score, 0, 100)
		breakdown := buildLegBreakdown(
			price,
			scriptPoints,
			fitScriptLine(signals),
			reach,
			marginalReachLine(reach, est.joint.JointProb),
			score,
			subtotal,
			capNote,
			e.cfg,
		)

		role := fitRole(signals.conflicted, signals.positiveOther >= 0, condProb, hasLift, payoutLift)
		grade := &legGrades[idx]

		// The price meter has to match the in-context breakdown row. Clone the
		// pillars so the standalone leg grade keeps its own copy, then refresh
		// the price entry from the leg-on-slip price.
		pillars := slices.Clone(grade.Pillars)
		pricePillar := evals[idx].pricePillar
		for i := range pillars {
			if pillars[i].Key != PillarPriceVig {
				continue
			}
			pillars[i].Score = price.Points
			pillars[i].Tone = toneForScore(price.Points)
			pricePillar = pillars[i]
			break
		}
		grade.Pillars = pillars

		grade.Letter = letterForScore(score, e.cfg)
		grade.Score = score
		grade.Breakdown = breakdown
		grade.Diagnostics.DisplayGrade = displayGradeForScore(score, e.cfg)
		grade.Diagnostics.Descriptor = buildDescriptor(
			grade.Letter,
			score,
			pricePillar,
			evals[idx].scriptPillar,
			breakdown,
			ReachFor(est.joint.JointProb),
			signals.dangerCap,
			false,
			evals[idx].grade.FairRef.Source == FairSourceOneWayEst,
			true,
			evals[idx].grade.CalibratedProb,
			evals[idx].grade.VegasImpliedProb,
		)
		grade.Fit = &LegFit{
			Role:       role,
			CondProb:   condProb,
			PayoutLift: payoutLift,
			Reasons: buildLegFitReasons(
				signals,
				legs,
				gradedIdxs,
				thinIdxs,
				role,
				condProb,
				hasLift,
				payoutLift,
			),
		}
	}
}

// fitScriptLine explains the in-context script credit a leg earns.
func fitScriptLine(signals legFitSignals) string {
	if signals.positiveOther >= 0 && !signals.conflicted {
		return "Moves with another leg, so the same script cashes both."
	}
	return ""
}

// attachFitTicketContext fills each leg fit with the ticket-level numbers that
// only exist once the slip grade is built: the share of the payout the leg
// carries and the ticket's chance without it. SlipGrade.CalibratedProb is the
// calibrated joint behind the Reach chip, so the "not X%" copy always matches.
func attachFitTicketContext(g SlipGrade) {
	for i := range g.LegGrades {
		fit := g.LegGrades[i].Fit
		if fit == nil {
			continue
		}
		if fit.PayoutLift > 1 {
			fit.PayoutShare = 1 - 1/fit.PayoutLift
		}
		if g.CalibratedProb > 0 && fit.CondProb > 0 {
			fit.WithoutProb = clampProb(g.CalibratedProb/fit.CondProb, 0, 1)
		}
		fit.TicketLine = buildTicketLine(fit, g)
	}
}

// buildTicketLine writes the one-line ticket context for a leg. The ticket
// payout is the slip's estimated decimal, called "about" when a same-game group
// makes that number an estimate rather than a listed price.
func buildTicketLine(fit *LegFit, g SlipGrade) string {
	if fit.PayoutLift <= 1 || g.EstTicketDec <= 1 {
		return ""
	}
	ticket := fmt.Sprintf("a %.1f× ticket", g.EstTicketDec)
	if g.CorrTaxPct > 0 {
		ticket = fmt.Sprintf("a ticket of about %.1f×", g.EstTicketDec)
	}
	line := fmt.Sprintf(
		"Adds %.2f× to %s, %d%% of the payout.",
		fit.PayoutLift,
		ticket,
		int(math.Round(fit.PayoutShare*100)),
	)
	if fit.WithoutProb > 0 && g.CalibratedProb > 0 {
		line += fmt.Sprintf(
			" Without it: %s to hit, not %s.",
			parlay.FormatChance(fit.WithoutProb),
			parlay.FormatChance(g.CalibratedProb),
		)
	}
	return line
}

// estimateLeaveOneOutGroup prices one game group without leaveIdx so the fit
// can compare the ticket with and without that leg. An empty group is the
// neutral ticket: joint 1 and payout 1.
func estimateLeaveOneOutGroup(
	legs []Leg,
	evals []v2LegEval,
	groupIdxs []int,
	leaveIdx int,
	games map[string]Game,
	bundle *modelv2.ArtifactBundle,
	holdPerLeg float64,
) (fairJoint, groupDec float64, hasOdds bool) {
	idxs := make([]int, 0, len(groupIdxs))
	for _, idx := range groupIdxs {
		if idx != leaveIdx {
			idxs = append(idxs, idx)
		}
	}
	if len(idxs) == 0 {
		return 1, 1, true
	}

	product := 1.0
	indep := 1.0
	hasOdds = true
	for _, idx := range idxs {
		p := clampProb(evals[idx].grade.CalibratedProb, v2MinClampedProb, v2MaxClampedProb)
		indep *= p
		dec := parlay.AmericanToDecimal(legs[idx].Odds)
		if dec <= 1 {
			hasOdds = false
		} else {
			product *= dec
		}
	}
	fairJoint = indep
	if len(idxs) > 1 {
		if est, ok := estimateGameGroupJoint(legs, evals, idxs, games, bundle); ok {
			fairJoint = est.JointProb
		}
	}
	return fairJoint, estGroupDec(product, fairJoint, len(idxs), holdPerLeg), hasOdds
}

// collectLegFitSignals finds the pair and warning signals that name one leg.
// Only legs the warnings list are capped, so the pick that causes a problem
// carries it.
func collectLegFitSignals(
	leg Leg,
	idx int,
	est slipJointEstimate,
	gradedIdxs []int,
	warnings []Warning,
	findings []OverlayFinding,
) legFitSignals {
	sig := legFitSignals{positiveOther: -1, negativeOther: -1}

	selfPos := -1
	for i, graded := range gradedIdxs {
		if graded == idx {
			selfPos = i
			break
		}
	}
	if selfPos >= 0 {
		for _, pair := range est.joint.PairCorrelations {
			if pair.LegAIndex != selfPos && pair.LegBIndex != selfPos {
				continue
			}
			other := pair.LegAIndex
			if other == selfPos {
				other = pair.LegBIndex
			}
			if pair.Correlation >= v2FitPairCorrelation && sig.positiveOther < 0 {
				sig.positiveOther = other
			}
			if pair.Correlation <= -v2FitPairCorrelation && sig.negativeOther < 0 {
				sig.negativeOther = other
			}
		}
	}
	if sig.negativeOther >= 0 {
		sig.conflicted = true
		sig.dangerCap = true
	}

	for _, w := range warnings {
		if leg.ID == 0 || !slices.Contains(w.LegIDs, leg.ID) {
			continue
		}
		switch w.Rule {
		case ruleTrailingRB, ruleTotalContradiction, ruleBookComboIneligible:
			sig.conflicted = true
			sig.dangerCap = true
			sig.conflictNote = true
			sig.details = append(sig.details, w.Message)
		case ruleBlowoutPassing, ruleBookComboRestricted:
			sig.conflicted = true
			sig.warnCap = true
			sig.conflictNote = true
			sig.details = append(sig.details, w.Message)
		case ruleChalk:
			multiplier, bust := chalkPayoutAndBust(leg.Odds)
			sig.details = append(sig.details, fmt.Sprintf(
				"Adds %.2f× for an %d%% chance to sink the ticket.",
				multiplier,
				int(math.Round(bust*100)),
			))
		}
	}

	for _, f := range findings {
		if f.Kind != FindingKindUnpriced {
			continue
		}
		text := f.Detail
		if text == "" {
			text = f.Label
		}
		switch {
		case f.Severity >= Danger:
			sig.dangerCap = true
		case f.Severity == Warn:
			sig.warnCap = true
		default:
			continue
		}
		if text != "" {
			sig.details = append(sig.details, text)
		}
	}
	return sig
}

// fitRole assigns the first matching role. Fit order is fixed so the same
// ticket always reads the same way.
func fitRole(
	conflicted, hasPositivePair bool,
	condProb float64,
	hasLift bool,
	payoutLift float64,
) LegRole {
	switch {
	case conflicted:
		return LegRoleOddOneOut
	case condProb >= v2FitPassengerCondMin:
		return LegRolePassenger
	case hasLift && payoutLift < v2FitPassengerLiftMax:
		return LegRolePassenger
	case hasPositivePair:
		return LegRoleStackPiece
	case condProb >= v2FitAnchorCondMin:
		return LegRoleAnchor
	case hasLift && payoutLift >= v2FitPayoutKickerLiftMin:
		return LegRolePayoutKicker
	default:
		return LegRoleLoneWolf
	}
}

// buildLegFitReasons writes one to three friendly lines that name the legs and
// owners involved, capped before they turn into a lecture.
func buildLegFitReasons(
	sig legFitSignals,
	legs []Leg,
	gradedIdxs []int,
	thinIdxs []int,
	role LegRole,
	condProb float64,
	hasLift bool,
	payoutLift float64,
) []string {
	reasons := make([]string, 0, v2FitMaxReasons)
	reasons = append(reasons, sig.details...)

	if sig.positiveOther >= 0 && !sig.conflicted {
		if other, ok := resolveGradedLeg(legs, gradedIdxs, sig.positiveOther); ok {
			reasons = append(reasons, fmt.Sprintf(
				"Pairs with %s: the same game script cashes both.",
				ownedSelection(other),
			))
		}
	}
	if sig.negativeOther >= 0 && !sig.conflictNote {
		if other, ok := resolveGradedLeg(legs, gradedIdxs, sig.negativeOther); ok {
			reasons = append(reasons, fmt.Sprintf(
				"Pulls against %s, so the two rarely cash together.",
				ownedSelection(other),
			))
		}
	}
	if len(thinIdxs) == 1 {
		reasons = append(reasons, fmt.Sprintf(
			"Leaves out %s, which had too little market data to price.",
			ownedSelection(legs[thinIdxs[0]]),
		))
	} else if len(thinIdxs) > 1 {
		reasons = append(reasons, fmt.Sprintf(
			"Leaves out %d legs that had too little market data to price.",
			len(thinIdxs),
		))
	}

	if len(reasons) == 0 {
		reasons = append(reasons, fitRoleReason(role, condProb, hasLift, payoutLift))
	}
	if len(reasons) > v2FitMaxReasons {
		reasons = reasons[:v2FitMaxReasons]
	}
	return reasons
}

// fitRoleReason gives a role a roast line when no pair or warning supplied one.
func fitRoleReason(role LegRole, condProb float64, hasLift bool, payoutLift float64) string {
	pct := clampInt(int(math.Round(condProb*100)), 0, 100)
	switch role {
	case LegRolePassenger:
		if hasLift && payoutLift < v2FitPassengerLiftMax {
			return fmt.Sprintf("Adds only %.2f× to the payout. Along for the ride.", payoutLift)
		}
		return fmt.Sprintf("Lands about %d%% of the time, so the payout barely notices.", pct)
	case LegRoleAnchor:
		return fmt.Sprintf("Lands about %d%% of the time and holds the ticket together.", pct)
	case LegRolePayoutKicker:
		if hasLift {
			return fmt.Sprintf("Adds %.2f× to the payout. Somebody's feeling brave.", payoutLift)
		}
		return "Adds a long price to the ticket. Somebody's feeling brave."
	case LegRoleStackPiece:
		return "Moves with another leg, so the same script cashes both."
	case LegRoleOddOneOut:
		return "Fights another leg on this ticket. One of you is wrong."
	default:
		return "Adds its price and minds its own business."
	}
}
