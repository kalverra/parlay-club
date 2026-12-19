package picks_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/eval/picks"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func makeResults(won, lost, void int) []parlay.Result {
	out := make([]parlay.Result, 0, won+lost+void)
	for range won {
		out = append(out, parlay.Won)
	}
	for range lost {
		out = append(out, parlay.Lost)
	}
	for range void {
		out = append(out, parlay.Void)
	}
	return out
}

func TestPrizePicksPayout_PowerTiers(t *testing.T) {
	t.Parallel()
	model := picks.PrizePicksPayout{}
	tests := []struct {
		tier string
		wins int
		loss int
		void int
		want float64
	}{
		{"power_2", 2, 0, 0, 3.0},
		{"power_2", 1, 1, 0, 0.0},
		{"power_2", 1, 0, 1, 1.0}, // refund
		{"power_2", 0, 0, 2, 1.0}, // all void refund
		{"power_3", 3, 0, 0, 5.0},
		{"power_3", 2, 1, 0, 0.0},
		{"power_3", 2, 0, 1, 3.0}, // steps down to power_2
		{"power_3", 1, 0, 2, 1.0}, // refund
		{"power_4", 4, 0, 0, 10.0},
		{"power_4", 3, 0, 1, 5.0}, // steps down to power_3
		{"power_5", 5, 0, 0, 20.0},
		{"power_5", 4, 0, 1, 10.0}, // steps down to power_4
		{"power_6", 6, 0, 0, 37.5},
		{"power_6", 5, 0, 1, 20.0}, // steps down to power_5
	}

	for _, tc := range tests {
		got, ok := model.Settle(tc.tier, makeResults(tc.wins, tc.loss, tc.void), nil)
		require.True(t, ok, "tier=%s %d-%d-%d", tc.tier, tc.wins, tc.loss, tc.void)
		assert.InDelta(t, tc.want, got, 1e-9, "tier=%s %d-%d-%d", tc.tier, tc.wins, tc.loss, tc.void)
	}
}

func TestPrizePicksPayout_FlexTiers(t *testing.T) {
	t.Parallel()
	model := picks.PrizePicksPayout{}
	tests := []struct {
		tier string
		wins int
		loss int
		void int
		want float64
	}{
		{"flex_3", 3, 0, 0, 2.25},
		{"flex_3", 2, 1, 0, 1.25},
		{"flex_3", 1, 2, 0, 0.0},
		{"flex_3", 2, 0, 1, 3.0}, // steps down to power_2
		{"flex_3", 1, 1, 1, 0.0},
		{"flex_3", 1, 0, 2, 1.0}, // refund
		{"flex_4", 4, 0, 0, 5.0},
		{"flex_4", 3, 1, 0, 1.5},
		{"flex_4", 2, 2, 0, 0.0},
		{"flex_4", 2, 1, 1, 1.25}, // steps down to flex_3
		{"flex_5", 5, 0, 0, 10.0},
		{"flex_5", 4, 1, 0, 2.0},
		{"flex_5", 3, 2, 0, 0.4},
		{"flex_5", 2, 3, 0, 0.0},
		{"flex_5", 3, 1, 1, 1.5}, // steps down to flex_4
		{"flex_6", 6, 0, 0, 25.0},
		{"flex_6", 5, 1, 0, 2.0},
		{"flex_6", 4, 2, 0, 0.4},
		{"flex_6", 3, 3, 0, 0.0},
		{"flex_6", 4, 1, 1, 2.0}, // steps down to flex_5
	}

	for _, tc := range tests {
		got, ok := model.Settle(tc.tier, makeResults(tc.wins, tc.loss, tc.void), nil)
		require.True(t, ok, "tier=%s %d-%d-%d", tc.tier, tc.wins, tc.loss, tc.void)
		assert.InDelta(t, tc.want, got, 1e-9, "tier=%s %d-%d-%d", tc.tier, tc.wins, tc.loss, tc.void)
	}
}

func TestPrizePicksPayout_PushAndPending(t *testing.T) {
	t.Parallel()
	model := picks.PrizePicksPayout{}

	got, ok := model.Settle("power_3", []parlay.Result{parlay.Won, parlay.Won, parlay.Push}, nil)
	require.True(t, ok)
	assert.InDelta(t, 3.0, got, 1e-9)

	_, ok = model.Settle("power_3", []parlay.Result{parlay.Won, parlay.Won, parlay.Pending}, nil)
	assert.False(t, ok)

	_, ok = model.Settle("power_7", makeResults(7, 0, 0), nil)
	assert.False(t, ok)

	_, ok = model.Settle("power_3", []parlay.Result{parlay.Won, parlay.Won}, nil)
	assert.False(t, ok)

	_, ok = model.Settle("power_2", []parlay.Result{parlay.Won}, nil)
	assert.False(t, ok)
}

func TestPrizePicksPayout_BreakEvenProb(t *testing.T) {
	t.Parallel()
	model := picks.PrizePicksPayout{}

	p, ok := model.BreakEvenProb("power_2")
	require.True(t, ok)
	assert.InDelta(t, math.Sqrt(1.0/3.0), p, 1e-9)

	p, ok = model.BreakEvenProb("power_4")
	require.True(t, ok)
	assert.InDelta(t, math.Pow(0.1, 0.25), p, 1e-9)

	// Flex break-even should lie strictly in (0.5, 0.6) for standard tables.
	for _, tier := range []string{"flex_3", "flex_4", "flex_5", "flex_6"} {
		prob, ok := model.BreakEvenProb(tier)
		require.True(t, ok, tier)
		assert.Greater(t, prob, 0.5, tier)
		assert.Less(t, prob, 0.65, tier)
	}

	_, ok = model.BreakEvenProb("unknown")
	assert.False(t, ok)
}

func TestStraightPayout(t *testing.T) {
	t.Parallel()
	model := picks.StraightPayout{}
	dec := parlay.AmericanToDecimal(-110)

	got, ok := model.Settle("straight", []parlay.Result{parlay.Won}, []float64{dec})
	require.True(t, ok)
	assert.InDelta(t, dec, got, 1e-9)

	got, ok = model.Settle("straight", []parlay.Result{parlay.Lost}, []float64{dec})
	require.True(t, ok)
	assert.InDelta(t, 0.0, got, 1e-9)

	got, ok = model.Settle("straight", []parlay.Result{parlay.Push}, []float64{dec})
	require.True(t, ok)
	assert.InDelta(t, 1.0, got, 1e-9)

	_, ok = model.Settle("straight", []parlay.Result{parlay.Pending}, []float64{dec})
	assert.False(t, ok)

	_, ok = model.BreakEvenProb("straight")
	assert.False(t, ok)
}

func TestParlayPayout(t *testing.T) {
	t.Parallel()
	model := picks.ParlayPayout{}
	d1 := parlay.AmericanToDecimal(-110)
	d2 := parlay.AmericanToDecimal(150)

	got, ok := model.Settle("parlay", []parlay.Result{parlay.Won, parlay.Won}, []float64{d1, d2})
	require.True(t, ok)
	assert.InDelta(t, d1*d2, got, 1e-9)

	// Void leg drops out
	got, ok = model.Settle("parlay", []parlay.Result{parlay.Won, parlay.Void}, []float64{d1, d2})
	require.True(t, ok)
	assert.InDelta(t, d1, got, 1e-9)

	// All void/push refunds 1.0x
	got, ok = model.Settle("parlay", []parlay.Result{parlay.Push, parlay.Void}, []float64{d1, d2})
	require.True(t, ok)
	assert.InDelta(t, 1.0, got, 1e-9)

	// Any loss settles to 0
	got, ok = model.Settle("parlay", []parlay.Result{parlay.Won, parlay.Lost}, []float64{d1, d2})
	require.True(t, ok)
	assert.InDelta(t, 0.0, got, 1e-9)

	_, ok = model.Settle("parlay", []parlay.Result{parlay.Won, parlay.NeedsGrading}, []float64{d1, d2})
	assert.False(t, ok)
}
