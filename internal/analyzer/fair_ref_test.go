package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestFairRef_GameLinesAndModelIsolation(t *testing.T) {
	t.Parallel()

	g := analyzer.Game{
		ID:   "buf-mia",
		Home: "MIA",
		Away: "BUF",
		Nfelo: &analyzer.Nfelo{
			HomeSpread:  10.5, // wildly disagrees with market (-3.5)
			HomeWinProb: 0.20,
		},
		MarketScript: analyzer.MarketScript{
			HomeSpread: 3.5,
			GameTotal:  48.5,
			HasSpread:  true,
			HasTotal:   true,
		},
		Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
			{MarketType: "SPREAD", Team: "BUF", Side: "TEAM"}: {
				Line:          new(-3.5),
				FairProb:      0.50,
				PowerFairProb: 0.50,
				VigPct:        0.045,
				Source:        "Pinnacle",
				Tier:          1,
			},
		},
	}
	games := map[string]analyzer.Game{g.ID: g}

	// Fair -110 spread grades B; +100 grades A; -125 grades C.
	fair110 := analyzer.ScoreLeg(
		analyzer.Leg{ID: 1, GameID: g.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -110},
		games, nil,
	)
	assert.Equal(t, "B", fair110.Letter)
	assert.Equal(t, analyzer.FairSourceSharp, fair110.FairRef.Source)
	assert.Equal(t, "Pinnacle", fair110.FairRef.Label)
	assert.False(t, fair110.FairRef.Adjusted)
	assert.InDelta(t, 0.50, fair110.CalibratedProb, 1e-9)

	plus100 := analyzer.ScoreLeg(
		analyzer.Leg{ID: 2, GameID: g.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: 100},
		games, nil,
	)
	assert.Equal(t, analyzer.FairSourceSharp, plus100.FairRef.Source)
	assert.Equal(t, "A", plus100.Letter)
	assert.Greater(t, plus100.Score, fair110.Score)

	minus125 := analyzer.ScoreLeg(
		analyzer.Leg{ID: 3, GameID: g.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -125},
		games, nil,
	)
	assert.Equal(t, "C", minus125.Letter)

	// Fair -300 (75%) and +250 (28.57%) both grade A; -25% EV junk price grades F.
	gAsym := analyzer.Game{
		ID:   "kc-den",
		Home: "KC",
		Away: "DEN",
		Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
			{MarketType: "ML", Team: "KC", Side: "TEAM"}: {
				FairProb:      0.75,
				PowerFairProb: 0.75,
				Source:        "Pinnacle",
				Tier:          1,
			},
			{MarketType: "ML", Team: "DEN", Side: "TEAM"}: {
				FairProb:      1.0 / 3.5,
				PowerFairProb: 1.0 / 3.5,
				Source:        "Pinnacle",
				Tier:          1,
			},
		},
	}
	gamesAsym := map[string]analyzer.Game{g.ID: g, gAsym.ID: gAsym}
	fairMinus300 := analyzer.ScoreLeg(
		analyzer.Leg{ID: 10, GameID: gAsym.ID, Market: "ML", Team: "KC", Side: "TEAM", Odds: -300},
		gamesAsym, nil,
	)
	assert.Equal(t, "A", fairMinus300.Letter)

	fairPlus250 := analyzer.ScoreLeg(
		analyzer.Leg{ID: 11, GameID: gAsym.ID, Market: "ML", Team: "DEN", Side: "TEAM", Odds: 250},
		gamesAsym, nil,
	)
	assert.Equal(t, "A", fairPlus250.Letter)

	// -25% EV: fair 50% at -300 (decimal 1.3333 -> EV = -33.3% <= -25%).
	junkPrice := analyzer.ScoreLeg(
		analyzer.Leg{ID: 12, GameID: g.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -300},
		games, nil,
	)
	assert.Equal(t, "F", junkPrice.Letter)

	// Multi-leg +2% EV slip stays A (+105 vs 50% fair = +2.5% EV per leg).
	g2 := g
	g2.ID = "kc-lv"
	gamesTwo := map[string]analyzer.Game{g.ID: g, g2.ID: g2}
	twoPlusEV := analyzer.EvaluateSlip([]analyzer.Leg{
		{ID: 13, GameID: g.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: 105},
		{ID: 14, GameID: g2.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: 105},
	}, gamesTwo, nil)
	assert.Equal(t, "A", twoPlusEV.Grade.Letter)

	// Nfelo does not move the letter's probability.
	gNoNfelo := g
	gNoNfelo.Nfelo = nil
	withoutNfelo := analyzer.ScoreLeg(
		analyzer.Leg{ID: 4, GameID: g.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -110},
		map[string]analyzer.Game{g.ID: gNoNfelo}, nil,
	)
	assert.InDelta(t, withoutNfelo.CalibratedProb, fair110.CalibratedProb, 1e-12)
	assert.Equal(t, withoutNfelo.Pillars[0].Score, fair110.Pillars[0].Score)

	// Game-line shift from -3.5 to -3.0 sets Adjusted=true.
	shifted := analyzer.ScoreLeg(
		analyzer.Leg{ID: 5, GameID: g.ID, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.0), Odds: -110},
		games, nil,
	)
	assert.Equal(t, analyzer.FairSourceSharp, shifted.FairRef.Source)
	assert.True(t, shifted.FairRef.Adjusted)
	assert.Greater(t, shifted.CalibratedProb, 0.50)
}

func TestFairRef_PropsTier4TwoWayAndModelIsolation(t *testing.T) {
	t.Parallel()

	// DraftKings posts 54.5 (-115/-115 -> 0.50 fair); FanDuel posts 55.5 (-120/-110).
	rows := []db.Odds{
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(54.5),
			Price:      -115,
		},
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "UNDER",
			Line:       new(54.5),
			Price:      -115,
		},
		{
			GameID:     "g1",
			Book:       "fanduel",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(55.5),
			Price:      -120,
		},
		{
			GameID:     "g1",
			Book:       "fanduel",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "UNDER",
			Line:       new(55.5),
			Price:      -110,
		},
	}

	sharpLine := analyzer.BuildSharpLineBenchmarks(rows)
	require.NotNil(t, sharpLine["g1"])

	g := analyzer.Game{
		ID:          "g1",
		Home:        "MIA",
		Away:        "BUF",
		Sharp:       analyzer.BuildSharpBenchmarks(rows)["g1"],
		SharpByLine: sharpLine["g1"],
	}
	games := map[string]analyzer.Game{g.ID: g}

	// Leg at 54.5 resolves to DraftKings' 54.5 two-way de-vig even though FanDuel is at 55.5.
	leg545 := analyzer.Leg{
		ID: 1, GameID: "g1", Market: "REC_YDS", Team: "BUF",
		PlayerID: "shakir", PlayerName: "Khalil Shakir", Side: "OVER", Line: new(54.5), Odds: -110,
	}
	statsWithModel := map[string]analyzer.PlayerStats{
		"shakir": {
			Position: "WR",
			Role:     analyzer.RoleWR1,
			Games:    map[string][]float64{"REC_YDS": {95, 102, 88, 91, 99}},
			EWMA:     &analyzer.PlayerEWMAUsage{GamesPlayed: 6, RecYds: 94.0, Receptions: 7.0, Targets: 9.5},
		},
	}

	withStats := analyzer.ScoreLeg(leg545, games, statsWithModel)
	withoutStats := analyzer.ScoreLeg(leg545, games, nil)

	assert.Equal(t, analyzer.FairSourceTwoWay, withStats.FairRef.Source)
	assert.Equal(t, "DK no-vig", withStats.FairRef.Label)
	assert.InDelta(t, 0.50, withStats.CalibratedProb, 1e-6)
	assert.False(t, withStats.ThinData)
	// Prop model does not move CalibratedProb or price score.
	assert.InDelta(t, withoutStats.CalibratedProb, withStats.CalibratedProb, 1e-12)
	assert.Equal(t, withoutStats.Score, withStats.Score)
	assert.Equal(t, withoutStats.Letter, withStats.Letter)
}

func TestFairRef_AnytimeTDUnverifiedPriceCap(t *testing.T) {
	t.Parallel()

	g := analyzer.Game{ID: "g1", Home: "MIA", Away: "BUF"}
	games := map[string]analyzer.Game{g.ID: g}

	// Even at +150, ANYTIME_TD uses one_way_est and is capped at B with "Unverified Price".
	tdLeg := analyzer.Leg{
		ID: 1, GameID: "g1", Market: "ANYTIME_TD", Team: "BUF",
		PlayerID: "cook", PlayerName: "James Cook", Side: "YES", Odds: 150,
	}
	lg := analyzer.ScoreLeg(tdLeg, games, nil)
	require.False(t, lg.ThinData)
	assert.Equal(t, analyzer.FairSourceOneWayEst, lg.FairRef.Source)
	assert.Equal(t, "typical ATD book cut", lg.FairRef.Label)
	wantProb := parlay.ImpliedProb(150) / (1 + analyzer.DefaultV2Config.AnytimeTDTypicalHold)
	assert.InDelta(t, wantProb, lg.CalibratedProb, 1e-6)
	assert.LessOrEqual(t, lg.Score, 84)
	assert.NotEqual(t, "A", lg.Letter)
	assert.Equal(t, "Unverified Price", lg.Diagnostics.Descriptor)
}

func TestFairRef_ThinDataLegAndSlip(t *testing.T) {
	t.Parallel()

	// Only one-sided prop odds -> no two-way pair -> ThinData.
	rows := []db.Odds{
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(54.5),
			Price:      -115,
		},
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
		},
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       new(3.5),
			Price:      -110,
		},
	}
	g := analyzer.Game{
		ID:          "g1",
		Home:        "MIA",
		Away:        "BUF",
		Sharp:       analyzer.BuildSharpBenchmarks(rows)["g1"],
		SharpByLine: analyzer.BuildSharpLineBenchmarks(rows)["g1"],
	}
	games := map[string]analyzer.Game{g.ID: g}

	thinLeg := analyzer.Leg{
		ID: 1, GameID: "g1", Market: "REC_YDS", Team: "BUF",
		PlayerID: "shakir", PlayerName: "Khalil Shakir", Side: "OVER", Line: new(54.5), Odds: -115,
	}
	validLeg := analyzer.Leg{
		ID: 2, GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -110,
	}

	lg := analyzer.ScoreLeg(thinLeg, games, nil)
	assert.True(t, lg.ThinData)
	assert.Empty(t, lg.Letter)
	assert.Equal(t, analyzer.FairSourceNone, lg.FairRef.Source)
	assert.Contains(t, lg.ThinReason, "54.5")
	require.Len(t, lg.Diagnostics.SignalPills, 1)
	assert.Equal(t, "Not enough data to grade", lg.Diagnostics.SignalPills[0].Label)
	assert.Equal(t, analyzer.ToneNeutral, lg.Diagnostics.SignalPills[0].Tone)

	// Slip with a thin leg keeps per-leg letters for valid legs, but has no ticket letter.
	eval := analyzer.EvaluateSlip([]analyzer.Leg{validLeg, thinLeg}, games, nil)
	require.Len(t, eval.Grade.LegGrades, 2)
	assert.Equal(t, "B", eval.Grade.LegGrades[0].Letter)
	assert.Empty(t, eval.Grade.LegGrades[1].Letter)
	assert.True(t, eval.Grade.LegGrades[1].ThinData)
	assert.True(t, eval.Grade.ThinData)
	assert.Empty(t, eval.Grade.Letter)
	assert.Equal(t, "Not enough data to grade the whole ticket", eval.Grade.ThinReason)

	// OTHER leg stays ungraded without ThinData or pills.
	otherLeg := analyzer.ScoreLeg(analyzer.Leg{ID: 3, Market: "OTHER", Odds: -110}, games, nil)
	assert.False(t, otherLeg.ThinData)
	assert.Empty(t, otherLeg.Letter)
	assert.Empty(t, otherLeg.Diagnostics.SignalPills)
}
