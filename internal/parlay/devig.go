package parlay

import "math"

const (
	powerMinK   = 0.05
	powerMaxK   = 20.0
	powerMaxCap = 1e6
	devigIters  = 80
	devigTol    = 1e-13
)

func twoWayImplied(priceA, priceB int) (pA, pB, overround float64, ok bool) {
	pA = ImpliedProb(priceA)
	pB = ImpliedProb(priceB)
	if pA <= 0 || pB <= 0 {
		return 0, 0, 0, false
	}
	overround = pA + pB
	if overround < minTwoWayOverround || overround > maxTwoWayOverround {
		return 0, 0, 0, false
	}
	return pA, pB, overround, true
}

// VigPct returns the overround vig (pA + pB - 1) for a two-way market.
// It returns ok=false if either price is invalid or the combined overround
// falls outside [0.95, 1.25].
func VigPct(priceA, priceB int) (vig float64, ok bool) {
	_, _, overround, ok := twoWayImplied(priceA, priceB)
	if !ok {
		return 0, false
	}
	return overround - 1, true
}

// DevigTwoWayPower solves pA^k + pB^k = 1 via bisection on k in (0.05, 20)
// and returns (pA^k, pB^k, vigPct, ok). It returns ok=false if either price
// is invalid or the combined overround falls outside [0.95, 1.25].
func DevigTwoWayPower(priceA, priceB int) (probA, probB, vig float64, ok bool) {
	pA, pB, overround, ok := twoWayImplied(priceA, priceB)
	if !ok {
		return 0, 0, 0, false
	}
	vig = overround - 1
	if math.Abs(vig) <= devigTol {
		return pA, pB, 0, true
	}

	lo, hi := powerMinK, powerMaxK
	for math.Pow(pA, hi)+math.Pow(pB, hi) > 1 && hi < powerMaxCap {
		hi *= 2
	}

	var k float64
	for range devigIters {
		k = (lo + hi) / 2
		sum := math.Pow(pA, k) + math.Pow(pB, k)
		if math.Abs(sum-1) <= devigTol {
			break
		}
		if sum > 1 {
			lo = k
		} else {
			hi = k
		}
	}
	return math.Pow(pA, k), math.Pow(pB, k), vig, true
}
