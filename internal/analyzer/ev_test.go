package analyzer_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestComputeEV(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		odds         int
		fair         analyzer.FairRef
		wantValid    bool
		wantPositive bool
		wantEVPct    float64
		wantFairOdds int
	}{
		{
			name: "sharp positive EV above threshold",
			odds: 110,
			fair: analyzer.FairRef{
				Prob:   0.50,
				Source: analyzer.FairSourceSharp,
				Label:  "Pinnacle",
			},
			wantValid:    true,
			wantPositive: true,
			wantEVPct:    5.0,
			wantFairOdds: 100,
		},
		{
			name: "consensus positive EV exactly at threshold",
			odds: 101,
			fair: analyzer.FairRef{
				Prob:   0.50,
				Source: analyzer.FairSourceConsensus,
				Label:  "DK + FD no-vig",
			},
			wantValid:    true,
			wantPositive: true,
			wantEVPct:    0.5,
			wantFairOdds: 100,
		},
		{
			name: "two_way slightly positive below threshold is not Positive",
			odds: 100,
			fair: analyzer.FairRef{
				Prob:   0.502,
				Source: analyzer.FairSourceTwoWay,
				Label:  "fanduel",
			},
			wantValid:    true,
			wantPositive: false,
			wantEVPct:    0.4,
			wantFairOdds: -101,
		},
		{
			name: "sharp zero EV is valid and not Positive",
			odds: -110,
			fair: analyzer.FairRef{
				Prob:   parlay.ImpliedProb(-110),
				Source: analyzer.FairSourceSharp,
				Label:  "Pinnacle",
			},
			wantValid:    true,
			wantPositive: false,
			wantEVPct:    0.0,
			wantFairOdds: -110,
		},
		{
			name: "sharp negative EV is valid and not Positive",
			odds: -120,
			fair: analyzer.FairRef{
				Prob:   0.50,
				Source: analyzer.FairSourceSharp,
				Label:  "Pinnacle",
			},
			wantValid:    true,
			wantPositive: false,
			wantEVPct:    (0.50*parlay.AmericanToDecimal(-120) - 1) * 100,
			wantFairOdds: 100,
		},
		{
			name: "one_way_est never produces valid or positive EV",
			odds: 200,
			fair: analyzer.FairRef{
				Prob:   0.80,
				Source: analyzer.FairSourceOneWayEst,
				Label:  "typical ATD book cut",
			},
			wantValid:    false,
			wantPositive: false,
		},
		{
			name: "none source never produces valid or positive EV",
			odds: 150,
			fair: analyzer.FairRef{
				Prob:   0.60,
				Source: analyzer.FairSourceNone,
			},
			wantValid:    false,
			wantPositive: false,
		},
		{
			name: "missing odds returns invalid EV",
			odds: 0,
			fair: analyzer.FairRef{
				Prob:   0.55,
				Source: analyzer.FairSourceSharp,
				Label:  "Pinnacle",
			},
			wantValid:    false,
			wantPositive: false,
		},
		{
			name: "invalid zero prob returns invalid EV",
			odds: 110,
			fair: analyzer.FairRef{
				Prob:   0,
				Source: analyzer.FairSourceSharp,
				Label:  "Pinnacle",
			},
			wantValid:    false,
			wantPositive: false,
		},
		{
			name: "invalid prob of 1 returns invalid EV",
			odds: 110,
			fair: analyzer.FairRef{
				Prob:   1,
				Source: analyzer.FairSourceConsensus,
				Label:  "consensus",
			},
			wantValid:    false,
			wantPositive: false,
		},
		{
			name: "NaN prob returns invalid EV",
			odds: 110,
			fair: analyzer.FairRef{
				Prob:   math.NaN(),
				Source: analyzer.FairSourceTwoWay,
				Label:  "fanduel",
			},
			wantValid:    false,
			wantPositive: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := analyzer.ComputeEV(analyzer.Leg{Odds: tc.odds}, tc.fair)
			assert.Equal(t, tc.fair.Source, got.Source)
			assert.Equal(t, tc.wantValid, got.Valid)
			assert.Equal(t, tc.wantPositive, got.Positive)
			if tc.wantValid {
				assert.InDelta(t, tc.wantEVPct, got.EVPct, 1e-6)
				assert.Equal(t, tc.wantFairOdds, got.FairOdds)
				assert.Equal(t, tc.fair.Label, got.FairLabel)
			} else {
				assert.Zero(t, got.EVPct)
				assert.Zero(t, got.FairOdds)
				assert.Empty(t, got.FairLabel)
			}
		})
	}
}

func TestGradeLegWiresExpectedValue(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "KC", Side: "TEAM", Price: 140, FetchedAt: now},
	}
	game := analyzer.Game{
		ID:          gameID,
		Kickoff:     now.Add(time.Hour),
		Sharp:       analyzer.BuildSharpBenchmarks(odds)[gameID],
		SharpByLine: analyzer.BuildSharpLineBenchmarks(odds)[gameID],
		Quotes:      analyzer.BuildMarketQuotes(odds)[gameID],
	}

	t.Run("sharp fair ref populates positive EV without changing hit chance", func(t *testing.T) {
		t.Parallel()
		leg := analyzer.Leg{
			ID: 1, GameID: gameID, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -140,
		}
		ref := analyzer.ResolveFairRef(leg, game)
		require.Equal(t, analyzer.FairSourceSharp, ref.Source)

		report := analyzer.GradeLeg(leg, game, true)
		assert.True(t, report.Hit.NoVig)
		assert.InDelta(t, ref.Prob, report.Hit.Prob, 1e-9)
		assert.True(t, report.EV.Valid)
		assert.True(t, report.EV.Positive)
		assert.Equal(t, analyzer.FairSourceSharp, report.EV.Source)
		assert.Equal(t, ref.Label, report.EV.FairLabel)
		assert.InDelta(t, (ref.Prob*parlay.AmericanToDecimal(-140)-1)*100, report.EV.EVPct, 1e-6)
		assert.Equal(t, parlay.DecimalToAmerican(1/ref.Prob), report.EV.FairOdds)
	})

	t.Run("one-way anytime TD estimate leaves EV invalid", func(t *testing.T) {
		t.Parallel()
		leg := analyzer.Leg{
			ID: 2, GameID: gameID, Market: "ANYTIME_TD", Team: "BUF",
			PlayerName: "Josh Allen", Side: "YES", Odds: 120,
		}
		report := analyzer.GradeLeg(leg, game, true)
		assert.True(t, report.Hit.NoVig)
		assert.Equal(t, analyzer.FairSourceOneWayEst, report.EV.Source)
		assert.False(t, report.EV.Valid)
		assert.False(t, report.EV.Positive)
	})

	t.Run("leg without game leaves EV invalid", func(t *testing.T) {
		t.Parallel()
		leg := analyzer.Leg{
			ID: 3, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110,
		}
		report := analyzer.GradeLeg(leg, analyzer.Game{}, false)
		assert.False(t, report.EV.Valid)
		assert.False(t, report.EV.Positive)
		assert.Equal(t, analyzer.FairSourceNone, report.EV.Source)
	})
}
