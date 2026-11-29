package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// crossGamePricedSlip builds n spread legs, one per game, at the supplied odds
// and fair reference. The legs span games, so no warning touches them.
func crossGamePricedSlip(n, odds int, fairProb float64) ([]analyzer.Leg, map[string]analyzer.Game) {
	gameIDs := []string{"g1", "g2", "g3", "g4", "g5", "g6"}
	teams := []string{"BUF", "KC", "SF", "BAL", "PHI", "DAL"}
	opps := []string{"MIA", "DEN", "SEA", "CIN", "DAL", "WAS"}

	legs := make([]analyzer.Leg, 0, n)
	games := make(map[string]analyzer.Game, n)
	for i := range n {
		legs = append(legs, analyzer.Leg{
			ID:     int64(i + 1),
			GameID: gameIDs[i],
			Market: "SPREAD",
			Team:   teams[i],
			Side:   "TEAM",
			Line:   new(-3.0),
			Odds:   odds,
		})
		games[gameIDs[i]] = analyzer.Game{
			ID:   gameIDs[i],
			Home: teams[i],
			Away: opps[i],
			Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
				{MarketType: "SPREAD", Team: teams[i], Side: "TEAM"}: {
					Line:          new(-3.0),
					FairProb:      fairProb,
					PowerFairProb: fairProb,
					VigPct:        0.045,
					Source:        "Pinnacle",
					Tier:          1,
				},
			},
		}
	}
	return legs, games
}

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

func TestV2_SlipReachMovesTheScore(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	t.Run("six fair-priced chalk legs pay no reach", func(t *testing.T) {
		t.Parallel()

		legs, games := crossGamePricedSlip(6, -1000, 1.0/1.1)
		eval := v2.EvaluateSlip(legs, games, nil)

		assert.Equal(t, "A", eval.Grade.Letter)
		assert.Equal(t, analyzer.ReachRealistic, eval.Grade.Reach.Key)
		assert.Zero(t, componentPoints(t, eval.Grade.Breakdown, analyzer.ComponentKeyReach))
	})

	t.Run("five -110 legs lose nine reach points", func(t *testing.T) {
		t.Parallel()

		legs, games := crossGamePricedSlip(5, -110, 0.5)
		eval := v2.EvaluateSlip(legs, games, nil)

		assert.Equal(t, analyzer.ReachLongShot, eval.Grade.Reach.Key)
		assert.Equal(t, -9, componentPoints(t, eval.Grade.Breakdown, analyzer.ComponentKeyReach))
		assert.Equal(t, "C", eval.Grade.Letter)
	})

	t.Run("eight -110 legs hit the reach floor", func(t *testing.T) {
		t.Parallel()

		legs, games := crossGameSpreadSlip(8)
		eval := v2.EvaluateSlip(legs, games, nil)

		assert.Equal(t, analyzer.ReachLottery, eval.Grade.Reach.Key)
		assert.Equal(t, -15, componentPoints(t, eval.Grade.Breakdown, analyzer.ComponentKeyReach))
		assert.Equal(t, "C", eval.Grade.Letter)
		assert.Equal(t, analyzer.ReachDescriptorLottery, eval.Grade.Diagnostics.Descriptor)
	})

	t.Run("a one-leg long shot pays its own reach", func(t *testing.T) {
		t.Parallel()

		// +1200 at 9% is a strong price, so the leg stays an A even after
		// Reach charges its four points.
		legs, games := crossGamePricedSlip(1, 1200, 0.09)
		eval := v2.EvaluateSlip(legs, games, nil)

		assert.Equal(t, "A", eval.Grade.Letter)
		assert.Equal(t, analyzer.ReachLongShot, eval.Grade.Reach.Key)
		assert.Equal(t, -4, componentPoints(t, eval.Grade.Breakdown, analyzer.ComponentKeyReach))
		assert.Equal(t, analyzer.ReachDescriptorLongShot, eval.Grade.Diagnostics.Descriptor)
	})

	t.Run("a thin slip has no reach row", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{{
			ID:     1,
			GameID: "g1",
			Market: "PASS_YDS",
			Team:   "BUF",
			Side:   "OVER",
			Line:   new(250.5),
			Odds:   -110,
		}}
		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		}

		eval := v2.EvaluateSlip(legs, games, nil)
		assert.True(t, eval.Grade.ThinData)
		assert.Empty(t, eval.Grade.Reach.Key)
		assert.Empty(t, eval.Grade.Breakdown)
	})
}
