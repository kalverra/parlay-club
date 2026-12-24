package progress

import (
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/market"
)

// MarketSpread returns the typical standard deviation of the final number for
// market at line. It mirrors the live-progress variance model so Record Book
// closeness scores can compare gaps across markets on one scale. It returns
// false for markets with no continuous or count spread, such as free-text bets
// and anytime touchdown scorer bets.
func MarketSpread(marketID string, line *float64) (float64, bool) {
	m := strings.ToUpper(strings.TrimSpace(marketID))
	switch m {
	case market.Spread, market.ML:
		return sigmaMargin, true
	case market.Total:
		return sigmaGameTotal, true
	case market.TeamTotal:
		return sigmaTeamTotal, true
	case "", market.Other, market.AnytimeTD:
		return 0, false
	}
	if line == nil {
		return 0, false
	}
	if _, ok := discreteCountUnits[m]; ok {
		// Poisson counts have variance equal to their mean. The line is the
		// best line-only estimate; clamp tiny lines so a 0.5 line still has a
		// unit-scale spread.
		return math.Sqrt(math.Max(*line, 1.0)), true
	}
	spec, ok := propSpecs[m]
	if !ok {
		return 0, false
	}
	return spec.cv * math.Max(*line, 1.0), true
}
