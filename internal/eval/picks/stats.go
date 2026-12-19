package picks

import "math"

const z95 = 1.959963984540054

// WilsonCI95 returns the 95% Wilson score confidence interval (in [0, 1]) for
// wins successes out of n trials. When n <= 0 it returns (0, 1).
func WilsonCI95(wins, n int) (low, high float64) {
	if n <= 0 {
		return 0, 1
	}
	pHat := float64(wins) / float64(n)
	return WilsonCI95Prob(pHat, n)
}

// WilsonCI95Prob returns the 95% Wilson score confidence interval (in [0, 1])
// for an observed proportion pHat over n trials. When n <= 0 it returns (0, 1).
func WilsonCI95Prob(pHat float64, n int) (low, high float64) {
	if n <= 0 {
		return 0, 1
	}
	nf := float64(n)
	z2 := z95 * z95
	denom := 1 + z2/nf
	center := (pHat + z2/(2*nf)) / denom
	half := (z95 * math.Sqrt((pHat*(1-pHat))/nf+z2/(4*nf*nf))) / denom
	return max(0, center-half), min(1, center+half)
}
