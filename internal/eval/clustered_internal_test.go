package eval

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClusteredErrorHandWorkedThreeGames(t *testing.T) {
	t.Parallel()

	stat := func(s sums) (float64, bool) {
		if s[1] <= 0 {
			return 0, false
		}
		return s[0] / s[1], true
	}
	byGame := map[string]sums{
		"g1": {1, 1},
		"g2": {0, 1},
		"g3": {0, 1},
	}
	total := sums{1, 3}

	se, games, ok := clusteredErrorWithMin(total, byGame, stat, 3)
	require.True(t, ok)
	assert.Equal(t, 3, games)
	// Leave-one-out rates are 0, 0.5, and 0.5, with mean 1/3. Squared
	// deviations sum to 1/9 + 1/36 + 1/36 = 1/6, so
	// se = sqrt((3-1)/3 * 1/6) = 1/3.
	assert.InDelta(t, 1.0/3.0, se, 1e-12)
}

func TestClusteredErrorRequiresMinimumGames(t *testing.T) {
	t.Parallel()

	stat := func(s sums) (float64, bool) {
		if s[1] <= 0 {
			return 0, false
		}
		return s[0] / s[1], true
	}
	byGame := make(map[string]sums, DefaultMinPairGames)
	var total sums
	for i := range DefaultMinPairGames - 1 {
		id := fmt.Sprintf("g-%02d", i)
		gameSums := sums{float64(i + 1), 10}
		byGame[id] = gameSums
		for k := range total {
			total[k] += gameSums[k]
		}
	}

	se, games, ok := clusteredError(total, byGame, stat)
	assert.False(t, ok)
	assert.Zero(t, se)
	assert.Equal(t, DefaultMinPairGames-1, games)

	id := fmt.Sprintf("g-%02d", DefaultMinPairGames-1)
	gameSums := sums{float64(DefaultMinPairGames), 10}
	byGame[id] = gameSums
	for k := range total {
		total[k] += gameSums[k]
	}

	se, games, ok = clusteredError(total, byGame, stat)
	require.True(t, ok)
	assert.Equal(t, DefaultMinPairGames, games)
	assert.Greater(t, se, 0.0)
}

func TestClusteredErrorUndefinedLeaveOneOut(t *testing.T) {
	t.Parallel()

	stat := func(s sums) (float64, bool) {
		if s[1] <= 0 {
			return 0, false
		}
		return s[0] / s[1], true
	}
	byGame := map[string]sums{
		"g1": {1, 3},
		"g2": {0, 0},
		"g3": {0, 0},
	}

	se, games, ok := clusteredErrorWithMin(sums{1, 3}, byGame, stat, 3)
	assert.False(t, ok, "dropping g1 leaves a zero denominator")
	assert.Zero(t, se)
	assert.Equal(t, 3, games)
}

func TestClusteredErrorCopiedPairsDoNotShrinkError(t *testing.T) {
	t.Parallel()

	// sums fields are [pairs, joint hits, leg A wins, leg B wins, 0, 0].
	stat := func(s sums) (float64, bool) {
		if s[0] <= 0 {
			return 0, false
		}
		n := s[0]
		hitA := s[2] / n
		hitB := s[3] / n
		return s[1]/n - hitA*hitB, true
	}
	originalByGame := map[string]sums{
		"g1": {4, 2, 3, 2},
		"g2": {4, 1, 2, 3},
		"g3": {4, 3, 3, 3},
		"g4": {4, 1, 1, 2},
		"g5": {4, 2, 1, 2},
	}
	var originalTotal sums
	for _, gameSums := range originalByGame {
		for k := range originalTotal {
			originalTotal[k] += gameSums[k]
		}
	}

	originalSE, originalGames, ok := clusteredErrorWithMin(originalTotal, originalByGame, stat, 5)
	require.True(t, ok)
	require.Equal(t, 5, originalGames)
	require.Greater(t, originalSE, 0.0)

	// Copying every pair inside each game doubles each game's sums without
	// adding games. An i.i.d. error would shrink by sqrt(2), but the clustered
	// jackknife must not move.
	copiedByGame := make(map[string]sums, len(originalByGame))
	var copiedTotal sums
	for id, gameSums := range originalByGame {
		var doubled sums
		for k := range doubled {
			doubled[k] = gameSums[k] * 2
		}
		copiedByGame[id] = doubled
		for k := range copiedTotal {
			copiedTotal[k] += doubled[k]
		}
	}

	copiedSE, copiedGames, ok := clusteredErrorWithMin(copiedTotal, copiedByGame, stat, 5)
	require.True(t, ok)
	assert.Equal(t, originalGames, copiedGames)
	assert.InDelta(t, originalSE, copiedSE, 1e-12)
}
