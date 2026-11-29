package analyzer_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// mathTableGame builds a one-market game whose sharp quote sits at fairProb, so
// the math table controls the fair reference exactly.
func mathTableGame(id, team, opp, market string, line *float64, fairProb float64) analyzer.Game {
	return analyzer.Game{
		ID:   id,
		Home: team,
		Away: opp,
		Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
			{MarketType: market, Team: team, Side: "TEAM"}: {
				Line:          line,
				FairProb:      fairProb,
				PowerFairProb: fairProb,
				VigPct:        0.045,
				Source:        "Pinnacle",
				Tier:          1,
			},
		},
	}
}

// mathTableSlip builds n cross-game spread legs at odds, each with the supplied
// fair chance. Cross-game legs settle independently, so the joint is the
// product and no script credit lands.
func mathTableSlip(n, odds int, fairProb float64) ([]analyzer.Leg, map[string]analyzer.Game) {
	teams := []string{"BUF", "KC", "SF", "BAL", "PHI", "DAL", "MIA", "NYJ"}
	opps := []string{"MIA", "DEN", "SEA", "CIN", "DAL", "WAS", "NE", "CLE"}

	legs := make([]analyzer.Leg, 0, n)
	games := make(map[string]analyzer.Game, n)
	for i := range n {
		id := fmt.Sprintf("mt-g%d", i+1)
		line := -3.0
		legs = append(legs, analyzer.Leg{
			ID:     int64(i + 1),
			GameID: id,
			Market: "SPREAD",
			Team:   teams[i],
			Side:   "TEAM",
			Line:   &line,
			Odds:   odds,
		})
		games[id] = mathTableGame(id, teams[i], opps[i], "SPREAD", &line, fairProb)
	}
	return legs, games
}

// TestPriceEfficiencyMathTable reproduces the design's worked numbers. Price
// efficiency and the total Score are asserted on every row, so Reach is locked
// in alongside the price curve.
func TestPriceEfficiencyMathTable(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	slip := func(n, odds int, fairProb float64) analyzer.SlipGrade {
		t.Helper()
		legs, games := mathTableSlip(n, odds, fairProb)
		return v2.EvaluateSlip(legs, games, nil).Grade
	}
	leg := func(odds int, fairProb float64) analyzer.LegGrade {
		t.Helper()
		line := -3.0
		game := mathTableGame("solo", "BUF", "MIA", "SPREAD", &line, fairProb)
		return v2.ScoreLeg(analyzer.Leg{
			ID: 1, GameID: "solo", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &line, Odds: odds,
		}, map[string]analyzer.Game{"solo": game}, nil)
	}
	anytimeTD := func(fairProb float64) analyzer.LegGrade {
		t.Helper()
		const player = "khalil shakir"
		game := analyzer.Game{
			ID:   "solo",
			Home: "BUF",
			Away: "MIA",
			Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
				{MarketType: "ANYTIME_TD", Team: "BUF", PlayerName: player, Side: "YES"}: {
					FairProb:      fairProb,
					PowerFairProb: fairProb,
					VigPct:        0.045,
					Source:        "DK + FD no-vig",
					Tier:          4,
				},
			},
		}
		return v2.ScoreLeg(analyzer.Leg{
			ID:         1,
			GameID:     "solo",
			Market:     "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "YES",
			Odds:       2000,
		}, map[string]analyzer.Game{"solo": game}, nil)
	}
	priceRow := func(g analyzer.LegGrade) int {
		t.Helper()
		require.NotEmpty(t, g.Breakdown)
		assert.Equal(t, analyzer.ComponentKeyPriceEfficiency, g.Breakdown[0].Key)
		return g.Breakdown[0].Points
	}
	slipPriceRow := func(g analyzer.SlipGrade) int {
		t.Helper()
		require.NotEmpty(t, g.Breakdown)
		assert.Equal(t, analyzer.ComponentKeyPriceEfficiency, g.Breakdown[0].Key)
		return g.Breakdown[0].Points
	}

	tests := []struct {
		name      string
		build     func() (price, score int)
		wantPrice int
		wantScore int
	}{
		{
			name: "slip: 8 x -300",
			build: func() (int, int) {
				g := slip(8, -300, 0.7326)
				return slipPriceRow(g), g.Score
			},
			wantPrice: 75,
			wantScore: 70,
		},
		{
			name: "slip: 2 x +150",
			build: func() (int, int) {
				g := slip(2, 150, 0.3912)
				return slipPriceRow(g), g.Score
			},
			wantPrice: 83,
			wantScore: 81,
		},
		{
			name: "slip: 8 x -110",
			build: func() (int, int) {
				g := slip(8, -110, 0.5)
				return slipPriceRow(g), g.Score
			},
			wantPrice: 76,
			wantScore: 61,
		},
		{
			name: "leg: +100 at -2% edge",
			build: func() (int, int) {
				g := leg(100, 0.49)
				return priceRow(g), g.Score
			},
			wantPrice: 82,
			wantScore: 82,
		},
		{
			name: "leg: -300 sharp at +1% edge",
			build: func() (int, int) {
				g := leg(-300, 0.76)
				return priceRow(g), g.Score
			},
			wantPrice: 92,
			wantScore: 92,
		},
		{
			name: "leg: -1000 at -2% edge",
			build: func() (int, int) {
				g := leg(-1000, 0.89)
				return priceRow(g), g.Score
			},
			wantPrice: 56,
			wantScore: 56,
		},
		{
			name: "leg: +2000 ATD at -20% edge",
			build: func() (int, int) {
				g := anytimeTD(0.038)
				return priceRow(g), g.Score
			},
			wantPrice: 64,
			wantScore: 56,
		},
		{
			name: "fixed slot on a long ticket: -300",
			build: func() (int, int) {
				g := slip(8, -300, 0.7326)
				require.NotNil(t, g.LegGrades[0].Fit)
				return g.LegGrades[0].Breakdown[0].Points, g.LegGrades[0].Score
			},
			wantPrice: 75,
			wantScore: 74,
		},
		{
			name: "fixed slot on a long ticket: +150",
			build: func() (int, int) {
				g := slip(8, 150, 0.3912)
				require.NotNil(t, g.LegGrades[1].Fit)
				return g.LegGrades[1].Breakdown[0].Points, g.LegGrades[1].Score
			},
			wantPrice: 83,
			wantScore: 79,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			price, score := tc.build()
			assert.InDelta(t, tc.wantPrice, price, 1, "Price efficiency")
			if tc.wantScore != 0 {
				assert.InDelta(t, tc.wantScore, score, 1, "Score")
			}
		})
	}
}
