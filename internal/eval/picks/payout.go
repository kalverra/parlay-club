package picks

import (
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// Standard PrizePicks payout multipliers on a 1.0 unit stake, indexed by
// winning-leg count.
var prizePicksPowerPayouts = map[int]float64{
	2: 3.0,
	3: 5.0,
	4: 10.0,
	5: 20.0,
	6: 37.5,
}

var prizePicksFlexPayouts = map[int]map[int]float64{
	3: {3: 2.25, 2: 1.25},
	4: {4: 5.0, 3: 1.5},
	5: {5: 10.0, 4: 2.0, 3: 0.4},
	6: {6: 25.0, 5: 2.0, 4: 0.4},
}

// PrizePicksPayout settles standard PrizePicks Power (2-6) and Flex (3-6)
// slips with void/push step-downs.
type PrizePicksPayout struct{}

// Settle computes the total return multiplier on a 1.0 unit stake for a
// PrizePicks slip. Any Void or Push leg steps the slip down to the matching
// smaller tier; a slip with fewer than 2 active legs refunds 1.0x. A flex_3
// with 1 Void/Push steps down to power_2.
func (PrizePicksPayout) Settle(slipType string, results []parlay.Result, _ []float64) (float64, bool) {
	family, n, ok := parsePrizePicksTier(slipType)
	if !ok || len(results) != n {
		return 0, false
	}

	active, wins, settled := tallySlipResults(results)
	if !settled {
		return 0, false
	}
	if active < 2 {
		return 1.0, true
	}

	if family == "power" {
		mult, exists := prizePicksPowerPayouts[active]
		if !exists {
			return 0, false
		}
		if wins == active {
			return mult, true
		}
		return 0, true
	}

	// Flex family: PrizePicks steps a 3-pick Flex with 1 DNP down to 2-pick Power.
	if active == 2 {
		if wins == 2 {
			return prizePicksPowerPayouts[2], true
		}
		return 0, true
	}
	tier, exists := prizePicksFlexPayouts[active]
	if !exists {
		return 0, false
	}
	return tier[wins], true
}

// BreakEvenProb returns the implied per-leg hit rate at which a standard
// PrizePicks slip breaks even (expected return = 1.0) under independent legs.
func (PrizePicksPayout) BreakEvenProb(slipType string) (float64, bool) {
	family, n, ok := parsePrizePicksTier(slipType)
	if !ok {
		return 0, false
	}
	if family == "power" {
		mult, exists := prizePicksPowerPayouts[n]
		if !exists || mult <= 0 {
			return 0, false
		}
		return math.Pow(1.0/mult, 1.0/float64(n)), true
	}

	tier, exists := prizePicksFlexPayouts[n]
	if !exists {
		return 0, false
	}
	// Binary search for p in [0, 1] where E[return(p)] == 1.0.
	lo, hi := 0.0, 1.0
	for range 80 {
		mid := (lo + hi) / 2
		if flexExpectedReturn(n, tier, mid) < 1.0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2, true
}

func flexExpectedReturn(n int, tier map[int]float64, p float64) float64 {
	ev := 0.0
	for w, mult := range tier {
		if mult == 0 {
			continue
		}
		comb := float64(binomial(n, w))
		ev += comb * math.Pow(p, float64(w)) * math.Pow(1-p, float64(n-w)) * mult
	}
	return ev
}

func binomial(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	res := 1
	for i := range k {
		res = res * (n - i) / (i + 1)
	}
	return res
}

func parsePrizePicksTier(slipType string) (family string, legs int, ok bool) {
	s := strings.ToLower(strings.TrimSpace(slipType))
	switch {
	case strings.HasPrefix(s, "power_"):
		family = "power"
		legs = parseTierCount(strings.TrimPrefix(s, "power_"))
		_, ok = prizePicksPowerPayouts[legs]
		return family, legs, ok
	case strings.HasPrefix(s, "flex_"):
		family = "flex"
		legs = parseTierCount(strings.TrimPrefix(s, "flex_"))
		_, ok = prizePicksFlexPayouts[legs]
		return family, legs, ok
	default:
		return "", 0, false
	}
}

func parseTierCount(s string) int {
	if len(s) != 1 || s[0] < '0' || s[0] > '9' {
		return 0
	}
	return int(s[0] - '0')
}

// StraightPayout settles a single-leg bet at its decimal odds on a 1.0 unit
// stake.
type StraightPayout struct{}

// Settle returns decimalOdds[0] on Won, 0 on Lost, and 1.0 on Push or Void.
func (StraightPayout) Settle(_ string, results []parlay.Result, decimalOdds []float64) (float64, bool) {
	if len(results) != 1 {
		return 0, false
	}
	switch results[0] {
	case parlay.Won:
		if len(decimalOdds) == 0 || decimalOdds[0] <= 1 {
			return 0, false
		}
		return decimalOdds[0], true
	case parlay.Lost:
		return 0, true
	case parlay.Push, parlay.Void:
		return 1.0, true
	default:
		return 0, false
	}
}

// BreakEvenProb returns false because straight break-even depends on the
// individual pick's odds (use parlay.ImpliedProb).
func (StraightPayout) BreakEvenProb(_ string) (float64, bool) {
	return 0, false
}

// ParlayPayout settles a multi-leg sportsbook parlay by multiplying the decimal
// odds of active (Won/Lost) legs. Push and Void legs drop out; an all-void
// parlay refunds 1.0x.
type ParlayPayout struct{}

// Settle returns the product of active legs' decimal odds when all active legs
// win, 0 if any active leg loses, and 1.0 if all legs push or void.
func (ParlayPayout) Settle(_ string, results []parlay.Result, decimalOdds []float64) (float64, bool) {
	if len(results) == 0 || len(results) != len(decimalOdds) {
		return 0, false
	}
	combined := 1.0
	active := 0
	lost := false
	for i, res := range results {
		switch res {
		case parlay.Won:
			if decimalOdds[i] <= 1 {
				return 0, false
			}
			combined *= decimalOdds[i]
			active++
		case parlay.Lost:
			lost = true
			active++
		case parlay.Push, parlay.Void:
			continue
		default:
			return 0, false
		}
	}
	if active == 0 {
		return 1.0, true
	}
	if lost {
		return 0, true
	}
	return combined, true
}

// BreakEvenProb returns false because parlay break-even depends on the
// combined odds of its legs.
func (ParlayPayout) BreakEvenProb(_ string) (float64, bool) {
	return 0, false
}

func tallySlipResults(results []parlay.Result) (active, wins int, settled bool) {
	for _, res := range results {
		switch res {
		case parlay.Won:
			active++
			wins++
		case parlay.Lost:
			active++
		case parlay.Push, parlay.Void:
			continue
		default:
			return 0, 0, false
		}
	}
	return active, wins, true
}
