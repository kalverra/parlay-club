package parlay

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// DefaultProtectionFeePct is the standard sportsbook injury-protection
// surcharge percentage.
const DefaultProtectionFeePct = 3.0

// ProtectionFee returns the non-refundable injury-protection surcharge for a
// base stake and fee percentage. Non-positive or non-finite inputs return 0.
func ProtectionFee(stake, feePct float64) float64 {
	if !(stake > 0 && feePct > 0) || math.IsInf(stake, 0) || math.IsInf(feePct, 0) {
		return 0
	}
	return stake * feePct / 100
}

// TotalOutlay returns the total dollars risked on a wager: base stake plus any
// non-refundable protection fee.
func TotalOutlay(stake, feePct float64) float64 {
	return stake + ProtectionFee(stake, feePct)
}

// NetProfit returns the net profit on a winning wager after subtracting both
// the base stake and any non-refundable protection fee. Gross Payout stays
// anchored to the base stake because books do not pay out on the surcharge.
func NetProfit(stake, decimal, boostPct, feePct float64) float64 {
	return Payout(stake, decimal, boostPct) - TotalOutlay(stake, feePct)
}

// EffectiveOdds returns the true return multiple per dollar risked after
// accounting for any profit boost and non-refundable protection fee. Non-betting
// or non-finite decimal odds (<= 1) return 0.
func EffectiveOdds(decimal, boostPct, feePct float64) float64 {
	if !(decimal > 1) || math.IsInf(decimal, 0) {
		return 0
	}
	return Payout(1, decimal, boostPct) / TotalOutlay(1, feePct)
}

// WagerPL returns the settled dollar profit or loss for a personal wager,
// deducting any non-refundable protection fee on wins, losses, pushes, and
// voids. A win whose price is unknown (decimal <= 1 or non-finite) returns 0
// instead of scoring as a loss. Ungraded wagers return 0.
func WagerPL(result Result, stake, decimal, boostPct, feePct float64) float64 {
	switch result {
	case Won:
		if !(decimal > 1) || math.IsInf(decimal, 0) {
			return 0
		}
		return NetProfit(stake, decimal, boostPct, feePct)
	case Lost:
		if outlay := TotalOutlay(stake, feePct); outlay != 0 {
			return -outlay
		}
		return 0
	case Push, Void:
		if fee := ProtectionFee(stake, feePct); fee > 0 {
			return -fee
		}
		return 0
	case Pending, NeedsGrading:
		return 0
	default:
		return 0
	}
}

// ProtectionVerdict summarizes whether injury protection is worth paying for
// on a slip.
type ProtectionVerdict string

// Verdicts returned by EvaluateProtection.
const (
	ProtectionNone       ProtectionVerdict = "none"
	ProtectionSkip       ProtectionVerdict = "skip"
	ProtectionBorderline ProtectionVerdict = "borderline"
	ProtectionTake       ProtectionVerdict = "take"
)

// ProtectionLeg describes one leg's injury-protection eligibility, optional
// player position, and settlement status.
type ProtectionLeg struct {
	Eligible bool
	Position string // optional: "RB", "TE", "WR", "QB", "K"
	Result   Result
}

// ProtectionAdvice holds the deterministic injury-protection recommendation
// for a slip at a given surcharge percentage.
type ProtectionAdvice struct {
	Verdict       ProtectionVerdict
	EligibleCount int
	TotalCount    int
	FeePct        float64
	EstGainPct    float64
	Headline      string
	Summary       string
}

const (
	vigPerLeg         = 0.95
	minBaselineReturn = 0.40
	maxBaselineReturn = 0.98
	verdictMarginPct  = 0.5
	fallbackExitRate  = 0.014
)

func positionExitRate(position string) float64 {
	switch strings.ToUpper(strings.TrimSpace(position)) {
	case "RB":
		return 0.018
	case "TE":
		return 0.016
	case "WR":
		return 0.015
	case "QB":
		return 0.008
	case "K":
		return 0.004
	default:
		return fallbackExitRate
	}
}

func formatFeePct(feePct float64) string {
	return strconv.FormatFloat(feePct, 'f', -1, 64)
}

// EvaluateProtection estimates whether paying a flat protection surcharge
// makes sense for the given legs and returns a plain-English recommendation.
// Pushed and voided legs are excluded from both eligible and total counts.
func EvaluateProtection(legs []ProtectionLeg, feePct float64) ProtectionAdvice {
	if !(feePct >= 0) || math.IsInf(feePct, 0) {
		feePct = 0
	}

	var totalCount, eligibleCount int
	var sumExitRatio float64
	for _, leg := range legs {
		if !leg.Result.Counts() {
			continue
		}
		totalCount++
		if leg.Eligible {
			eligibleCount++
			sumExitRatio += positionExitRate(leg.Position) / vigPerLeg
		}
	}

	advice := ProtectionAdvice{
		Verdict:       ProtectionNone,
		EligibleCount: eligibleCount,
		TotalCount:    totalCount,
		FeePct:        feePct,
	}
	if eligibleCount == 0 {
		return advice
	}

	baseline := math.Pow(vigPerLeg, float64(totalCount))
	baseline = min(max(baseline, minBaselineReturn), maxBaselineReturn)
	advice.EstGainPct = 100 * baseline * sumExitRatio

	feeStr := formatFeePct(feePct)
	switch {
	case advice.EstGainPct >= feePct+verdictMarginPct:
		advice.Verdict = ProtectionTake
		advice.Headline = fmt.Sprintf("Consider %s%% protection", feeStr)
		advice.Summary = fmt.Sprintf("%d eligible props share one flat %s%% fee on this ticket.", eligibleCount, feeStr)
	case advice.EstGainPct >= feePct-verdictMarginPct:
		advice.Verdict = ProtectionBorderline
		advice.Headline = fmt.Sprintf("Close call on %s%% protection", feeStr)
		advice.Summary = "Near break-even here—it stretches further on FanDuel (Q2–Q4) than DraftKings (2nd half only)."
	default:
		advice.Verdict = ProtectionSkip
		advice.Headline = fmt.Sprintf("Skip %s%% protection", feeStr)
		advice.Summary = fmt.Sprintf(
			"Too few eligible props are covered to justify a flat %s%% surcharge on the full ticket.",
			feeStr,
		)
	}

	return advice
}
