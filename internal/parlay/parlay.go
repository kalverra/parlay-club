// Package parlay holds the pure odds math behind a slip: converting between
// American and decimal odds, combining leg prices, picking a reference price,
// and turning odds into a payout or a unit result.
package parlay

import (
	"fmt"
	"math"
	"slices"
)

// Result is how a leg or a slip finished.
type Result string

// The results a leg or slip can carry.
const (
	Pending      Result = "PENDING"
	NeedsGrading Result = "NEEDS_GRADING"
	Won          Result = "WON"
	Lost         Result = "LOST"
	Push         Result = "PUSH"
	Void         Result = "VOID"
)

// Counts reports whether a leg with this result still counts toward the
// slip's odds. Pushed and voided legs drop out.
func (r Result) Counts() bool {
	return r != Push && r != Void
}

// IsLegResult reports whether r is a result a leg can carry.
func (r Result) IsLegResult() bool {
	switch r {
	case Pending, NeedsGrading, Won, Lost, Push, Void:
		return true
	default:
		return false
	}
}

// IsSlipResult reports whether r is a result a slip can carry. A slip settles
// to won, lost, or push; needs-grading is only for its legs.
func (r Result) IsSlipResult() bool {
	switch r {
	case Pending, Won, Lost, Push:
		return true
	default:
		return false
	}
}

// Leg is one leg's contribution to a slip's combined odds.
type Leg struct {
	Decimal float64
	Result  Result
}

// AmericanToDecimal converts American odds to decimal odds. A positive price
// pays that many units per 100 staked; a negative price is what must be staked
// to win 100. An invalid price of 0 converts to 0.
func AmericanToDecimal(american int) float64 {
	switch {
	case american > 0:
		return 1 + float64(american)/100
	case american < 0:
		return 1 + 100/-float64(american)
	default:
		return 0
	}
}

// DecimalToAmerican converts decimal odds to American odds, rounded to the
// nearest whole price. A decimal of 1 or less has no American price and
// converts to 0.
func DecimalToAmerican(decimal float64) int {
	if decimal <= 1 {
		return 0
	}
	if decimal >= 2 {
		return int(math.Round((decimal - 1) * 100))
	}
	return int(math.Round(-100 / (decimal - 1)))
}

// CombinedOdds returns the product of the decimal odds of the legs that count.
// Pushed and voided legs are dropped. No counting legs is an even-money
// product of 1.
func CombinedOdds(legs []Leg) float64 {
	combined := 1.0
	for _, leg := range legs {
		if !leg.Result.Counts() {
			continue
		}
		combined *= leg.Decimal
	}
	return combined
}

// ReferencePrice returns the median of the candidate decimal prices. With no
// candidates it returns own, the leg's own decimal price. An even count uses
// the mean of the two middle prices. It does not modify candidates.
func ReferencePrice(candidates []float64, own float64) float64 {
	if len(candidates) == 0 {
		return own
	}

	prices := slices.Clone(candidates)
	slices.Sort(prices)

	middle := len(prices) / 2
	if len(prices)%2 == 1 {
		return prices[middle]
	}
	return (prices[middle-1] + prices[middle]) / 2
}

// DefaultPreviewStake is the reference stake used for parlay payout previews
// when a viewer has no prior wager stake on file.
const DefaultPreviewStake = 10.0

// Payout returns the total return for a stake at decimal odds, including the
// stake and any profit boost. boostPct is a percentage, so 25 means +25%.
func Payout(stake, decimal, boostPct float64) float64 {
	return stake + stake*(decimal-1)*(1+boostPct/100)
}

// PayoutPreview returns net profit and total return (stake included) for stake
// at straight decimal odds (> 1). Returns ok=false for non-positive or
// non-finite stake, or non-finite or <= 1 decimal odds.
func PayoutPreview(stake, decimal float64) (profit, totalReturn float64, ok bool) {
	if stake <= 0 || math.IsNaN(stake) || math.IsInf(stake, 0) {
		return 0, 0, false
	}
	if decimal <= 1 || math.IsNaN(decimal) || math.IsInf(decimal, 0) {
		return 0, 0, false
	}
	totalReturn = Payout(stake, decimal, 0)
	profit = totalReturn - stake
	return profit, totalReturn, true
}

// FormatDollars formats a non-negative dollar amount compactly: whole dollars
// when cents are .00 ("$10", "$26"), otherwise two decimals ("$26.40").
// Returns "" for negative or non-finite amounts.
func FormatDollars(amount float64) string {
	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return ""
	}
	cents := math.Round(amount * 100)
	if math.Mod(cents, 100) == 0 {
		return fmt.Sprintf("$%.0f", cents/100)
	}
	return fmt.Sprintf("$%.2f", cents/100)
}

// FormatProfitPreview formats a concise payout preview such as
// "$10 profits $26.40" (or "" when invalid).
func FormatProfitPreview(stake, decimal float64) string {
	profit, _, ok := PayoutPreview(stake, decimal)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%s profits %s", FormatDollars(stake), FormatDollars(profit))
}

// Units returns the profit in units of a graded slip at decimal odds: decimal
// minus 1 for a win, -1 for a loss, and 0 for a push or void. A result that is
// not graded yet has no units and returns 0.
func Units(result Result, decimal float64) float64 {
	switch result {
	case Won:
		return decimal - 1
	case Lost:
		return -1
	case Push, Void, Pending, NeedsGrading:
		return 0
	default:
		return 0
	}
}

const (
	minTwoWayOverround = 0.95
	maxTwoWayOverround = 1.25
)

// DecimalImpliedProb returns the raw implied probability (0..1) for decimal
// odds greater than 1, or 0 for non-betting values (<= 1, NaN, or Inf).
func DecimalImpliedProb(decimal float64) float64 {
	if decimal <= 1 || math.IsNaN(decimal) || math.IsInf(decimal, 0) {
		return 0
	}
	return 1 / decimal
}

// ImpliedProb returns the raw implied probability (0..1) for American odds, or
// 0 for an invalid price of 0.
func ImpliedProb(american int) float64 {
	return DecimalImpliedProb(AmericanToDecimal(american))
}

// DevigTwoWay removes the vig from a two-way market by normalizing both raw
// implied probabilities to sum to 1. It returns ok=false if either price is
// invalid or the combined overround falls outside [0.95, 1.25].
func DevigTwoWay(priceA, priceB int) (probA, probB float64, ok bool) {
	pA := ImpliedProb(priceA)
	pB := ImpliedProb(priceB)
	if pA <= 0 || pB <= 0 {
		return 0, 0, false
	}
	overround := pA + pB
	if overround < minTwoWayOverround || overround > maxTwoWayOverround {
		return 0, 0, false
	}
	return pA / overround, pB / overround, true
}

// FormatChance formats a probability in (0, 1) as a compact percentage for
// tight numeric chips, returning "" for non-positive, >= 1, or non-finite
// values. It keeps one decimal under 10% so small chances stay legible and
// reads "<0.1%" or ">99%" at the extremes.
func FormatChance(prob float64) string {
	if !(prob > 0 && prob < 1) || math.IsNaN(prob) || math.IsInf(prob, 0) {
		return ""
	}
	pct := prob * 100
	switch {
	case pct < 0.1:
		return "<0.1%"
	case math.Round(pct*10) < 100:
		return fmt.Sprintf("%.1f%%", pct)
	case math.Round(pct) >= 100:
		return ">99%"
	default:
		return fmt.Sprintf("%.0f%%", pct)
	}
}
