package analyzer_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/modelv2"
)

func cloneBundleWithGates(t *testing.T, gates *modelv2.GateFile) *modelv2.ArtifactBundle {
	t.Helper()
	base, err := modelv2.LoadEmbedded()
	require.NoError(t, err)
	cloned := *base
	cloned.Gates = gates
	return &cloned
}

func leanPropFixture() (analyzer.Leg, map[string]analyzer.Game, map[string]analyzer.PlayerStats) {
	line := 215.5
	game := analyzer.Game{
		ID:     "buf-mia",
		Home:   "MIA",
		Away:   "BUF",
		Indoor: true,
		MarketScript: analyzer.MarketScript{
			HasSpread:        true,
			HomeSpread:       3.5,
			HasTotal:         true,
			GameTotal:        49.5,
			HomeImpliedTotal: 23.0,
			AwayImpliedTotal: 26.5,
		},
		HomeEPA: &analyzer.TeamDefenseProfile{
			PlaysPerGame:      62.0,
			PassRate:          0.58,
			DefPassEPAAllowed: 0.10,
			DefRushEPAAllowed: -0.02,
		},
		AwayEPA: &analyzer.TeamDefenseProfile{
			PlaysPerGame:      64.0,
			PassRate:          0.60,
			DefPassEPAAllowed: 0.05,
			DefRushEPAAllowed: -0.04,
		},
		Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
			{
				MarketType: "PASS_YDS",
				Team:       "BUF",
				PlayerName: "josh allen",
				Side:       "OVER",
			}: {
				Line:          &line,
				FairProb:      0.50,
				PowerFairProb: 0.50,
				Source:        "Pinnacle",
				Tier:          1,
			},
		},
	}
	leg := analyzer.Leg{
		ID:         1,
		GameID:     "buf-mia",
		Market:     "PASS_YDS",
		Team:       "BUF",
		PlayerID:   "allen-1",
		PlayerName: "Josh Allen",
		Side:       "OVER",
		Line:       &line,
		Odds:       -110,
	}
	stats := map[string]analyzer.PlayerStats{
		"allen-1": {
			Position: "QB",
			Role:     analyzer.RoleQB,
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 8,
				OffensePct:  1.0,
				PassAtt:     36.0,
				PassYds:     285.0,
				PassTDs:     2.2,
				ExpPassYds:  275.0,
				ExpPassTDs:  2.0,
				TotalEPA:    10.5,
				CPOE:        4.2,
				Carries:     6.5,
				RushYds:     38.0,
				RZOpps:      2.0,
			},
		},
	}
	return leg, map[string]analyzer.Game{game.ID: game}, stats
}

func TestModelLean_NoGateMatchingGateAndMismatchedHash(t *testing.T) {
	t.Parallel()

	leg, games, stats := leanPropFixture()
	base, err := modelv2.LoadEmbedded()
	require.NoError(t, err)
	require.NotEmpty(t, base.SHA256)

	noGateEngine := analyzer.NewEngineV2WithBundle(analyzer.DefaultV2Config, cloneBundleWithGates(t, nil))
	noGateGrade := noGateEngine.ScoreLeg(leg, games, stats)
	require.NotNil(t, noGateGrade.Lean)
	assert.Equal(t, "PASS_YDS", noGateGrade.Lean.Market)
	assert.Equal(t, "v2 prop model", noGateGrade.Lean.Source)
	assert.False(t, noGateGrade.Lean.CountsToward)
	assert.Equal(t, "Explain-only until it beats real lines", noGateGrade.Lean.GateNote)
	assert.InDelta(t, noGateGrade.FairRef.Prob, noGateGrade.CalibratedProb, 1e-9)

	// Baseline without stats (no model) must match no-gate Score/Letter.
	noModelGrade := noGateEngine.ScoreLeg(leg, games, nil)
	assert.Nil(t, noModelGrade.Lean)
	assert.Equal(t, noModelGrade.Score, noGateGrade.Score)
	assert.Equal(t, noModelGrade.Letter, noGateGrade.Letter)

	matchingGates := &modelv2.GateFile{
		ArtifactSHA256: base.SHA256,
		Markets: map[string]modelv2.MarketGate{
			"PASS_YDS": {
				Passed: true,
				Provenance: modelv2.Provenance{
					DataSource: "archive",
					Samples:    412,
					Weeks:      []string{"2026-REG-10", "2026-REG-14"},
				},
				LogLossSkill: 0.015,
				FlatROI:      0.032,
			},
		},
	}
	matchingEngine := analyzer.NewEngineV2WithBundle(analyzer.DefaultV2Config, cloneBundleWithGates(t, matchingGates))
	matchingGrade := matchingEngine.ScoreLeg(leg, games, stats)
	require.NotNil(t, matchingGrade.Lean)
	assert.True(t, matchingGrade.Lean.CountsToward)
	assert.Equal(t, "Passed real-line check on 412 legs (Wk 10–14)", matchingGrade.Lean.GateNote)
	shift := math.Abs(matchingGrade.CalibratedProb - matchingGrade.FairRef.Prob)
	assert.LessOrEqual(t, shift, analyzer.DefaultV2Config.MaxLeanShift+1e-12)

	mismatchedGates := &modelv2.GateFile{
		ArtifactSHA256: "0000000000000000",
		Markets:        matchingGates.Markets,
	}
	mismatchedEngine := analyzer.NewEngineV2WithBundle(
		analyzer.DefaultV2Config,
		cloneBundleWithGates(t, mismatchedGates),
	)
	mismatchedGrade := mismatchedEngine.ScoreLeg(leg, games, stats)
	require.NotNil(t, mismatchedGrade.Lean)
	assert.False(t, mismatchedGrade.Lean.CountsToward)
	assert.Equal(t, "Explain-only until it beats real lines", mismatchedGrade.Lean.GateNote)
	assert.InDelta(t, mismatchedGrade.FairRef.Prob, mismatchedGrade.CalibratedProb, 1e-9)
	assert.Equal(t, noGateGrade.Score, mismatchedGrade.Score)
}

func TestModelLean_NfeloSpreadAndML(t *testing.T) {
	t.Parallel()

	base, err := modelv2.LoadEmbedded()
	require.NoError(t, err)

	spreadLine := -3.5
	totalLine := 46.5
	game := analyzer.Game{
		ID:   "buf-mia",
		Home: "MIA",
		Away: "BUF",
		Nfelo: &analyzer.Nfelo{
			HomeSpread:  10.5, // BUF -10.5 according to nfelo
			HomeWinProb: 0.24, // BUF 76% to win
		},
		MarketScript: analyzer.MarketScript{
			HasTotal:  true,
			GameTotal: 49.0,
		},
		Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
			{MarketType: "SPREAD", Team: "BUF", Side: "TEAM"}: {
				Line:          &spreadLine,
				FairProb:      0.50,
				PowerFairProb: 0.50,
				Source:        "Pinnacle",
				Tier:          1,
			},
			{MarketType: "ML", Team: "BUF", Side: "TEAM"}: {
				FairProb:      0.52,
				PowerFairProb: 0.52,
				Source:        "Pinnacle",
				Tier:          1,
			},
			{MarketType: "TOTAL", Side: "OVER"}: {
				Line:          &totalLine,
				FairProb:      0.50,
				PowerFairProb: 0.50,
				Source:        "Pinnacle",
				Tier:          1,
			},
		},
	}
	games := map[string]analyzer.Game{game.ID: game}

	spreadLeg := analyzer.Leg{
		ID:     1,
		GameID: "buf-mia",
		Market: "SPREAD",
		Team:   "BUF",
		Side:   "TEAM",
		Line:   &spreadLine,
		Odds:   -110,
	}
	mlLeg := analyzer.Leg{ID: 2, GameID: "buf-mia", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110}
	totalLeg := analyzer.Leg{ID: 3, GameID: "buf-mia", Market: "TOTAL", Side: "OVER", Line: &totalLine, Odds: -110}

	noGateEngine := analyzer.NewEngineV2WithBundle(analyzer.DefaultV2Config, cloneBundleWithGates(t, nil))
	spreadGrade := noGateEngine.ScoreLeg(spreadLeg, games, nil)
	require.NotNil(t, spreadGrade.Lean)
	assert.Equal(t, "nfelo:SPREAD", spreadGrade.Lean.Market)
	assert.Equal(t, "nfelo", spreadGrade.Lean.Source)
	assert.False(t, spreadGrade.Lean.CountsToward)
	assert.Greater(t, spreadGrade.Lean.ModelProb, 0.60)
	assert.InDelta(t, 0.50, spreadGrade.CalibratedProb, 1e-9)

	mlGrade := noGateEngine.ScoreLeg(mlLeg, games, nil)
	require.NotNil(t, mlGrade.Lean)
	assert.Equal(t, "nfelo:ML", mlGrade.Lean.Market)
	assert.Equal(t, "nfelo", mlGrade.Lean.Source)
	assert.InDelta(t, 0.76, mlGrade.Lean.ModelProb, 1e-9)
	assert.False(t, mlGrade.Lean.CountsToward)
	assert.InDelta(t, 0.52, mlGrade.CalibratedProb, 1e-9)

	totalGrade := noGateEngine.ScoreLeg(totalLeg, games, nil)
	assert.Nil(t, totalGrade.Lean, "nfelo lean only applies to SPREAD and ML")

	passedNfelo := &modelv2.GateFile{
		ArtifactSHA256: base.SHA256,
		Markets: map[string]modelv2.MarketGate{
			"nfelo:SPREAD": {
				Passed:     true,
				Provenance: modelv2.Provenance{DataSource: "archive", Samples: 300},
			},
		},
	}
	gatedEngine := analyzer.NewEngineV2WithBundle(analyzer.DefaultV2Config, cloneBundleWithGates(t, passedNfelo))
	gatedSpread := gatedEngine.ScoreLeg(spreadLeg, games, nil)
	require.NotNil(t, gatedSpread.Lean)
	assert.True(t, gatedSpread.Lean.CountsToward)
	assert.InDelta(t, 0.50+analyzer.DefaultV2Config.MaxLeanShift, gatedSpread.CalibratedProb, 1e-9)
}

func TestModelLean_InputAdequacyNilLean(t *testing.T) {
	t.Parallel()

	leg, games, _ := leanPropFixture()
	engine := analyzer.NewEngineV2(analyzer.DefaultV2Config)

	t.Run("missing stats yields nil lean", func(t *testing.T) {
		t.Parallel()
		g := engine.ScoreLeg(leg, games, nil)
		assert.Nil(t, g.Lean)
		assert.InDelta(t, 0.0, g.RawModelProb, 1e-12)
		assert.NotEmpty(t, g.Letter)
	})

	t.Run("zero games played yields nil lean", func(t *testing.T) {
		t.Parallel()
		stats := map[string]analyzer.PlayerStats{
			"allen-1": {
				Position: "QB",
				Role:     analyzer.RoleQB,
				EWMA: &analyzer.PlayerEWMAUsage{
					GamesPlayed: 0,
					PassYds:     270.0,
				},
			},
		}
		g := engine.ScoreLeg(leg, games, stats)
		assert.Nil(t, g.Lean)
		assert.InDelta(t, 0.0, g.RawModelProb, 1e-12)
	})

	t.Run("below 75 percent non-NaN features yields nil lean", func(t *testing.T) {
		t.Parallel()
		// Player has GamesPlayed=2 via Games slice, but EWMA is nil and no
		// defense/weather/script features are populated -> >25% features are NaN.
		bareGame := analyzer.Game{
			ID:    "buf-mia",
			Home:  "MIA",
			Away:  "BUF",
			Sharp: games["buf-mia"].Sharp,
		}
		stats := map[string]analyzer.PlayerStats{
			"allen-1": {
				Position: "QB",
				Role:     analyzer.RoleQB,
				Games: map[string][]float64{
					"PASS_YDS": {260.0, 275.0},
				},
			},
		}
		g := engine.ScoreLeg(leg, map[string]analyzer.Game{bareGame.ID: bareGame}, stats)
		assert.Nil(t, g.Lean)
		assert.InDelta(t, 0.0, g.RawModelProb, 1e-12)
	})
}

func TestModelLean_MultiLegSlipUsesGatedProb(t *testing.T) {
	t.Parallel()

	leg1, games, stats := leanPropFixture()
	// Add a second independent game with a fair -110 spread so it's a 2-leg slip.
	g2 := analyzer.Game{
		ID:   "kc-den",
		Home: "DEN",
		Away: "KC",
		Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
			{MarketType: "SPREAD", Team: "KC", Side: "TEAM"}: {
				Line:          new(-3.5),
				FairProb:      0.50,
				PowerFairProb: 0.50,
				Source:        "Pinnacle",
				Tier:          1,
			},
		},
	}
	games[g2.ID] = g2
	leg2 := analyzer.Leg{
		ID: 2, GameID: g2.ID, Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.5), Odds: -110,
	}
	slip := []analyzer.Leg{leg1, leg2}

	base, err := modelv2.LoadEmbedded()
	require.NoError(t, err)

	noGateEngine := analyzer.NewEngineV2WithBundle(analyzer.DefaultV2Config, cloneBundleWithGates(t, nil))
	noGateEval := noGateEngine.EvaluateSlip(slip, games, stats)

	gatedEngine := analyzer.NewEngineV2WithBundle(analyzer.DefaultV2Config, cloneBundleWithGates(t, &modelv2.GateFile{
		ArtifactSHA256: base.SHA256,
		Markets: map[string]modelv2.MarketGate{
			"PASS_YDS": {
				Passed: true,
				Provenance: modelv2.Provenance{
					DataSource: "archive",
					Samples:    412,
					Weeks:      []string{"2026-REG-10", "2026-REG-14"},
				},
				LogLossSkill: 0.015,
				FlatROI:      0.032,
			},
		},
	}))
	gatedEval := gatedEngine.EvaluateSlip(slip, games, stats)

	assert.NotEqual(t, noGateEval.Grade.CalibratedProb, gatedEval.Grade.CalibratedProb)
	assert.InDelta(t, gatedEval.Grade.LegGrades[0].CalibratedProb*0.50, gatedEval.Grade.CalibratedProb, 1e-9)
	assert.Greater(t, gatedEval.Grade.Score, noGateEval.Grade.Score)
}
