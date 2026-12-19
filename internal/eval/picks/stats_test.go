package picks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/eval/picks"
)

func TestWilsonCI95(t *testing.T) {
	t.Parallel()
	low, high := picks.WilsonCI95(0, 0)
	assert.InDelta(t, 0.0, low, 1e-9)
	assert.InDelta(t, 1.0, high, 1e-9)

	low, high = picks.WilsonCI95(50, 100)
	assert.InDelta(t, 0.4038, low, 1e-3)
	assert.InDelta(t, 0.5962, high, 1e-3)

	low, high = picks.WilsonCI95(0, 20)
	assert.InDelta(t, 0.0, low, 1e-9)
	assert.Greater(t, high, 0.1)

	low, high = picks.WilsonCI95(20, 20)
	assert.Less(t, low, 0.9)
	assert.InDelta(t, 1.0, high, 1e-9)
}
