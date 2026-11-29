package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestV2_SlipReachCapBands(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	t.Run("six fair-priced chalk legs stay A", func(t *testing.T) {
		t.Parallel()

		legs, games := crossGamePricedSlip(6, -1000, 1.0/1.1)
		eval := v2.EvaluateSlip(legs, games, nil)

		require.Equal(t, "A", eval.Grade.Letter)
		assert.Equal(t, analyzer.ReachRealistic, eval.Grade.Reach.Key)
		assert.Nil(t, eval.Grade.Capped)
		assert.Equal(t, "A", eval.Grade.ShownLetter())
	})

	t.Run("five -110 legs cap at B", func(t *testing.T) {
		t.Parallel()

		legs, games := crossGamePricedSlip(5, -110, 0.5)
		eval := v2.EvaluateSlip(legs, games, nil)

		require.Equal(t, "B", eval.Grade.Letter)
		assert.Equal(t, analyzer.ReachLongShot, eval.Grade.Reach.Key)
		require.NotNil(t, eval.Grade.Capped)
		assert.Equal(t, "B", eval.Grade.Capped.Letter)
		assert.Equal(t, "B", eval.Grade.ShownLetter())
		assert.Less(t, eval.Grade.Capped.Score, eval.Grade.Score)
	})

	t.Run("six -110 legs cap at C", func(t *testing.T) {
		t.Parallel()

		legs, games := crossGamePricedSlip(6, -110, 0.5)
		eval := v2.EvaluateSlip(legs, games, nil)

		require.Equal(t, "B", eval.Grade.Letter)
		assert.Equal(t, analyzer.ReachLottery, eval.Grade.Reach.Key)
		require.NotNil(t, eval.Grade.Capped)
		assert.Equal(t, "C", eval.Grade.Capped.Letter)
		assert.Equal(t, "C", eval.Grade.ShownLetter())
		assert.Equal(t, "Scratch-Off", eval.Grade.Capped.Descriptor)
	})

	t.Run("a one-leg long shot with an A build shows B", func(t *testing.T) {
		t.Parallel()

		// A +900 leg at 9% builds a C, and the fair reference that would build an
		// A at +900 sits above the 10% Fun shot edge. +1200 keeps the build an A
		// while the fair chance stays a Long shot.
		legs, games := crossGamePricedSlip(1, 1200, 0.09)
		eval := v2.EvaluateSlip(legs, games, nil)

		require.Equal(t, "A", eval.Grade.Letter)
		assert.Equal(t, analyzer.ReachLongShot, eval.Grade.Reach.Key)
		require.NotNil(t, eval.Grade.Capped)
		assert.Equal(t, "B", eval.Grade.ShownLetter())
	})

	t.Run("a thin slip has no reach and no cap", func(t *testing.T) {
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
		assert.Nil(t, eval.Grade.Capped)
	})
}
