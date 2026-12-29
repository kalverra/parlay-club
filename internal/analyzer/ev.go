package analyzer

import "github.com/kalverra/parlay-club/internal/parlay"

const (
	// minPositiveEVPct requires at least +0.5% expected value before flagging
	// Positive so rounding noise never flashes a bogus +EV badge.
	minPositiveEVPct = 0.5
	evBoundarySlack  = 1e-9
)

// ExpectedValue is the expected value of a leg's offered price against a
// market-derived FairRef (sharp, consensus, or two_way). Estimated one-way
// holds (FairSourceOneWayEst) and missing references (FairSourceNone) never
// produce Valid or Positive EV.
type ExpectedValue struct {
	Valid     bool    // true when a market-derived FairRef exists (sharp, consensus, or two_way)
	Positive  bool    // true strictly when Valid && EVPct >= 0.5
	EVPct     float64 // (FairProb * DecimalOdds - 1) * 100
	FairOdds  int     // FairProb converted to American odds for display
	FairLabel string  // e.g. "Pinnacle", "DK + FD no-vig"
	Source    FairSource
}

// ComputeEV computes expected value for leg against fair. Only sharp,
// consensus, and two-way market-derived references with a valid leg price
// produce Valid: true; Positive requires EVPct >= 0.5.
func ComputeEV(leg Leg, fair FairRef) ExpectedValue {
	if !isMarketFairSource(fair.Source) || leg.Odds == 0 {
		return ExpectedValue{Source: fair.Source}
	}
	if !(fair.Prob > 0 && fair.Prob < 1) {
		return ExpectedValue{Source: fair.Source}
	}
	decimal := parlay.AmericanToDecimal(leg.Odds)
	if decimal <= 1 {
		return ExpectedValue{Source: fair.Source}
	}
	evPct := (fair.Prob*decimal - 1) * 100
	return ExpectedValue{
		Valid:     true,
		Positive:  evPct >= minPositiveEVPct-evBoundarySlack,
		EVPct:     evPct,
		FairOdds:  parlay.DecimalToAmerican(1 / fair.Prob),
		FairLabel: fair.Label,
		Source:    fair.Source,
	}
}

func isMarketFairSource(source FairSource) bool {
	switch source {
	case FairSourceSharp, FairSourceConsensus, FairSourceTwoWay:
		return true
	default:
		return false
	}
}
