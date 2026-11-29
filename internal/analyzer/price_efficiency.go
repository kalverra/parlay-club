package analyzer

import (
	"fmt"
	"math"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// Doubling clamp defaults. D counts how many times a payout doubles. The floor
// keeps a huge favorite from blowing up the scale, and the ceiling stops a long
// shot from collecting extra relief. Both live on V2Config so tuning is a
// config change.
const (
	v2DefaultDoublingMin = 0.125 // about -1100
	v2DefaultDoublingMax = 2.0   // about +300
)

// priceEval holds the numbers behind one Price efficiency row. The same struct
// serves a standalone leg, a leg on a slip, and a whole ticket.
type priceEval struct {
	Points    int     // 0..100 Price efficiency score
	EV        float64 // payout edge against fair value, unscaled
	Doublings float64 // D: how many times this payout doubles
	Decimal   float64 // the decimal payout being priced (or the payout lift)
	HasPrice  bool    // false when no retail odds exist
}

// doublingBounds returns the configured floor and ceiling on D, falling back to
// the defaults when a config leaves them unset.
func (cfg V2Config) doublingBounds() (lo, hi float64) {
	lo, hi = cfg.PayoutDoublingMin, cfg.PayoutDoublingMax
	if lo <= 0 {
		lo = v2DefaultDoublingMin
	}
	if hi <= 0 {
		hi = v2DefaultDoublingMax
	}
	if hi < lo {
		hi = lo
	}
	return lo, hi
}

// priceDoublings counts how many times a decimal payout doubles, clamped to the
// configured bounds. A decimal at or below even money is one doubling.
func priceDoublings(dec float64, cfg V2Config) float64 {
	lo, hi := cfg.doublingBounds()
	if dec <= 1 {
		return 1
	}
	return clampFloat(math.Log2(dec), lo, hi)
}

// scaleToOneDoubling rescales a payout's edge onto one doubling, so a 10× ticket
// and a 2× ticket with the same juice earn the same price score.
func scaleToOneDoubling(ev, doublings float64) float64 {
	if doublings <= 0 {
		return ev
	}
	return math.Pow(max(1e-6, 1+ev), 1/doublings) - 1
}

// priceEfficiencyScore scales an edge to one doubling and reads it off the
// price curve.
func priceEfficiencyScore(ev, doublings float64, cfg V2Config) int {
	return evToPriceScore(scaleToOneDoubling(ev, doublings), cfg)
}

// evalLegPrice prices one leg on its own odds and fair chance.
func evalLegPrice(leg Leg, fairProb float64, cfg V2Config) priceEval {
	if leg.Odds == 0 {
		return priceEval{Points: v2NeutralScore}
	}
	dec := parlay.AmericanToDecimal(leg.Odds)
	ev := parlay.FairEV(fairProb, leg.Odds)
	doublings := priceDoublings(dec, cfg)
	return priceEval{
		Points:    priceEfficiencyScore(ev, doublings, cfg),
		EV:        ev,
		Doublings: doublings,
		Decimal:   dec,
		HasPrice:  true,
	}
}

// evalTicketPrice prices a whole ticket from its joint chance, its payout, and
// the sum of its legs' doublings.
func evalTicketPrice(jointProb, ticketDec, doublings float64, cfg V2Config) priceEval {
	ev := jointProb*ticketDec - 1.0
	return priceEval{
		Points:    priceEfficiencyScore(ev, doublings, cfg),
		EV:        ev,
		Doublings: doublings,
		Decimal:   ticketDec,
		HasPrice:  true,
	}
}

// evalLegOnSlipPrice prices a leg by its marginal effect on the ticket: the
// conditional chance it hits and the payout it lifts, scaled to that lift's
// doublings.
func evalLegOnSlipPrice(condProb, payoutLift float64, cfg V2Config) priceEval {
	ev := condProb*payoutLift - 1.0
	doublings := priceDoublings(payoutLift, cfg)
	return priceEval{
		Points:    priceEfficiencyScore(ev, doublings, cfg),
		EV:        ev,
		Doublings: doublings,
		Decimal:   payoutLift,
		HasPrice:  true,
	}
}

// slipPriceDoublings sums the legs' doublings and shrinks the total by the same
// game payout cut, so a same-game stack that pays less also scores on less
// doublings.
func slipPriceDoublings(evals []v2LegEval, gradedIdxs []int, estTicketDec, combinedDec float64, cfg V2Config) float64 {
	total := 0.0
	for _, idx := range gradedIdxs {
		total += priceDoublings(parlay.AmericanToDecimal(evals[idx].leg.Odds), cfg)
	}
	if total <= 0 {
		return 0
	}
	if estTicketDec > 1 && combinedDec > 1 {
		total *= math.Log(estTicketDec) / math.Log(combinedDec)
	}
	return total
}

// priceComponent builds the Price efficiency row.
func priceComponent(p priceEval, ticket bool, missingLine string) GradeComponent {
	c := GradeComponent{
		Key:    ComponentKeyPriceEfficiency,
		Label:  ComponentLabelPriceEfficiency,
		Points: p.Points,
		Anchor: ComponentAnchorBookCut,
	}
	if !p.HasPrice {
		c.Line = missingLine
		return c
	}
	c.Line = priceComponentLine(p, ticket)
	return c
}

// priceComponentLine writes the one-sentence price row. It names the payout,
// the juice, and the cost per doubling so a short price reads as the reason
// behind a low score.
func priceComponentLine(p priceEval, ticket bool) string {
	subject := "This leg"
	if ticket {
		subject = "The ticket"
	}
	perDoubling := int(math.Round(100 * math.Abs(scaleToOneDoubling(p.EV, p.Doublings))))
	edge := int(math.Round(math.Abs(p.EV) * 100))
	switch {
	case p.EV >= 0.005:
		return fmt.Sprintf(
			"%s pays %.2f× for a %d%% edge, about %d%% per doubling.",
			subject,
			p.Decimal,
			edge,
			perDoubling,
		)
	case p.EV <= -0.005:
		return fmt.Sprintf(
			"%s pays %.2f× against %d%% juice, about %d%% per doubling.",
			subject,
			p.Decimal,
			edge,
			perDoubling,
		)
	default:
		return fmt.Sprintf("%s pays %.2f× right about fair, even per doubling.", subject, p.Decimal)
	}
}

// clampFloat bounds v to [lo, hi].
func clampFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) || v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
