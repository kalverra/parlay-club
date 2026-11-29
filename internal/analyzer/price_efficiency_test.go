package analyzer

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// TestPriceEfficiencyEvenMoneyAnchor pins the leg anchor: an even-money leg
// scores exactly what the old per-leg price curve scored, because its payout is
// one doubling.
func TestPriceEfficiencyEvenMoneyAnchor(t *testing.T) {
	t.Parallel()

	cfg := DefaultV2Config
	leg := Leg{Odds: 100}
	for i := range 61 {
		fairProb := 0.375 + float64(i)*0.0025 // -25% to +5% EV
		want := evToPriceScore(parlay.FairEV(fairProb, leg.Odds), cfg)
		got := evalLegPrice(leg, fairProb, cfg).Points
		assert.Equal(t, want, got, "even-money leg at fair %.4f", fairProb)
	}
}

// TestPriceEfficiencyNoCliffs sweeps the chalk price and the ticket hit chance
// to prove the score has no step cliffs near the old caps.
func TestPriceEfficiencyNoCliffs(t *testing.T) {
	t.Parallel()

	cfg := DefaultV2Config

	t.Run("leg odds -220 to -240", func(t *testing.T) {
		t.Parallel()

		prev := evalLegPrice(Leg{Odds: -220}, 0.70, cfg).Points
		for odds := -221; odds >= -240; odds-- {
			got := evalLegPrice(Leg{Odds: odds}, 0.70, cfg).Points
			assert.LessOrEqual(t, absStep(got-prev), 1, "leg odds stepped to %d", odds)
			prev = got
		}
	})

	t.Run("slip hit chance 10.5% to 9.5%", func(t *testing.T) {
		t.Parallel()

		dec := parlay.AmericanToDecimal(-300)
		ticket := math.Pow(dec, 8)
		doublings := slipDoublingsForTest(-300, 8)
		prev := evalTicketPrice(0.105, ticket, doublings, cfg).Points
		for i := 1; i <= 10; i++ {
			prob := 0.105 - float64(i)*0.001
			got := evalTicketPrice(prob, ticket, doublings, cfg).Points
			assert.LessOrEqual(t, absStep(got-prev), 1, "slip hit chance stepped to %.3f", prob)
			prev = got
		}
	})

	t.Run("slip hit chance 2.1% to 1.9%", func(t *testing.T) {
		t.Parallel()

		// Six -110 legs put the ticket near fair at a 2% joint chance, so this
		// sweep crosses the price curve instead of sitting on its ceiling.
		dec := parlay.AmericanToDecimal(-110)
		ticket := math.Pow(dec, 6)
		doublings := slipDoublingsForTest(-110, 6)
		prev := evalTicketPrice(0.021, ticket, doublings, cfg).Points
		for i := 1; i <= 20; i++ {
			prob := 0.021 - float64(i)*0.0001
			got := evalTicketPrice(prob, ticket, doublings, cfg).Points
			assert.LessOrEqual(t, absStep(got-prev), 1, "slip hit chance stepped to %.4f", prob)
			prev = got
		}
	})
}

// TestPriceDoublingsClamp holds the floor and ceiling on D, including the
// unset-config fallback.
func TestPriceDoublingsClamp(t *testing.T) {
	t.Parallel()

	cfg := DefaultV2Config
	assert.InDelta(t, v2DefaultDoublingMin, priceDoublings(1.05, cfg), 1e-12, "a huge favorite floors at 1/8")
	assert.InDelta(t, v2DefaultDoublingMax, priceDoublings(21, cfg), 1e-12, "a long shot ceilings at 2")
	assert.InDelta(t, 1.0, priceDoublings(2, cfg), 1e-12, "even money is one doubling")
	assert.InDelta(t, 1.0, priceDoublings(2, V2Config{}), 1e-12, "unset config falls back")
	assert.InDelta(t, v2DefaultDoublingMin, priceDoublings(1.05, V2Config{}), 1e-12)
}

// TestPriceEfficiencyOrder keeps the build order: a better price never scores
// lower at the same hit chance.
func TestPriceEfficiencyOrder(t *testing.T) {
	t.Parallel()

	cfg := DefaultV2Config
	dec := 4.0
	doublings := priceDoublings(dec, cfg)
	prev := -1
	for i := range 50 {
		joint := 0.10 + float64(i)*0.002
		got := priceEfficiencyScore(joint*dec-1, doublings, cfg)
		assert.GreaterOrEqual(t, got, prev, "a longer payout at the same chance never scores lower")
		prev = got
	}
}

// slipDoublingsForTest builds n single-leg cross-game evals at odds and returns
// the ticket doublings.
func slipDoublingsForTest(odds, n int) float64 {
	evals := make([]v2LegEval, n)
	idxs := make([]int, n)
	for i := range n {
		evals[i] = v2LegEval{leg: Leg{Odds: odds}}
		idxs[i] = i
	}
	ticket := math.Pow(parlay.AmericanToDecimal(odds), float64(n))
	return slipPriceDoublings(evals, idxs, ticket, ticket, DefaultV2Config)
}

// absStep measures one sweep step's movement.
func absStep(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
