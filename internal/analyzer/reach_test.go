package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func TestReachBands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		prob  float64
		key   string
		label string
	}{
		{name: "empty below zero", prob: 0},
		{name: "empty above one", prob: 1},
		{name: "realistic at the top", prob: 0.62, key: analyzer.ReachRealistic, label: "Realistic"},
		{name: "realistic at the band edge", prob: 0.25, key: analyzer.ReachRealistic, label: "Realistic"},
		{name: "fun shot below the edge", prob: 0.249, key: analyzer.ReachFunShot, label: "Fun shot"},
		{name: "fun shot at its lower edge", prob: 0.10, key: analyzer.ReachFunShot, label: "Fun shot"},
		{name: "long shot below the edge", prob: 0.099, key: analyzer.ReachLongShot, label: "Long shot"},
		{name: "long shot at its lower edge", prob: 0.02, key: analyzer.ReachLongShot, label: "Long shot"},
		{name: "lottery below the edge", prob: 0.019, key: analyzer.ReachLottery, label: "Lottery ticket"},
		{name: "lottery on a long ticket", prob: 0.004, key: analyzer.ReachLottery, label: "Lottery ticket"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			reach := analyzer.ReachFor(tc.prob)
			assert.Equal(t, tc.key, reach.Key)
			assert.Equal(t, tc.label, reach.Label)
			if tc.key == "" {
				assert.Zero(t, reach.Pct)
				return
			}
			assert.InDelta(t, tc.prob, reach.Pct, 1e-12)
		})
	}
}

func TestV2_SlipReachComesFromTheFairJoint(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	oneLeg, oneGame := crossGameSpreadSlip(1)
	single := v2.EvaluateSlip(oneLeg, oneGame, nil)
	assert.Equal(t, analyzer.ReachRealistic, single.Grade.Reach.Key)
	assert.InDelta(t, 0.50, single.Grade.Reach.Pct, 1e-9)

	longLegs, longGames := crossGameSpreadSlip(8)
	long := v2.EvaluateSlip(longLegs, longGames, nil)
	assert.Equal(t, analyzer.ReachLottery, long.Grade.Reach.Key)
	assert.Equal(t, "Lottery ticket", long.Grade.Reach.Label)
	assert.InDelta(t, 0.5*0.5*0.5*0.5*0.5*0.5*0.5*0.5, long.Grade.Reach.Pct, 1e-9)
	assert.Len(t, long.Grade.LegGrades, 8)
}
