package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func TestFillPositionsCopiesRosterPositions(t *testing.T) {
	t.Parallel()

	legs := []analyzer.Leg{
		{ID: 1, PlayerID: "cook"},
		{ID: 2, PlayerID: "unknown"},
		{ID: 3, PlayerID: "cook", Position: "FB"},
	}
	stats := map[string]analyzer.PlayerStats{
		"cook": {Position: "HB"},
	}

	analyzer.FillPositions(legs, stats)

	assert.Equal(t, "RB", legs[0].Position, "HB normalizes to RB")
	assert.Empty(t, legs[1].Position, "unmatched players fail soft")
	assert.Equal(t, "FB", legs[2].Position, "an existing position is never overwritten")
}
