package eval

import (
	"math"
	"slices"
)

// sums holds additive totals, so dropping a game is subtraction.
type sums [6]float64

// clusteredError is the leave-one-game-out (jackknife) standard error of stat.
// total is the sum of every game's sums, and byGame holds the games that
// contribute observations to stat. Cross-game observations add their sums to
// every game they touch, so dropping a game drops all observations touching it.
func clusteredError(
	total sums,
	byGame map[string]sums,
	stat func(sums) (float64, bool),
) (se float64, games int, ok bool) {
	return clusteredErrorWithMin(total, byGame, stat, DefaultMinPairGames)
}

// clusteredErrorWithMin is clusteredError with an explicit minimum game count
// so fixtures can lower the threshold.
func clusteredErrorWithMin(
	total sums,
	byGame map[string]sums,
	stat func(sums) (float64, bool),
	minGames int,
) (se float64, games int, ok bool) {
	games = len(byGame)
	if games < minGames || games < 2 {
		return 0, games, false
	}

	keys := make([]string, 0, games)
	for gameID := range byGame {
		keys = append(keys, gameID)
	}
	slices.Sort(keys)

	loo := make([]float64, games)
	sum := 0.0
	for i, gameID := range keys {
		without := total
		gameSums := byGame[gameID]
		for k := range without {
			without[k] -= gameSums[k]
		}
		value, defined := stat(without)
		if !defined || math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, games, false
		}
		loo[i] = value
		sum += value
	}

	mean := sum / float64(games)
	var squaredDeviations float64
	for _, value := range loo {
		diff := value - mean
		squaredDeviations += diff * diff
	}
	se = math.Sqrt(float64(games-1) / float64(games) * squaredDeviations)
	return se, games, true
}
