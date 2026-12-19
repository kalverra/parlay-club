package picks

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartOfWeekProxyMapperPositionsAndFallbacks(t *testing.T) {
	t.Parallel()
	mapper := StartOfWeekProxyMapper{}

	slate := GameSlate{
		GameID:   "g1",
		Season:   2025,
		Week:     1,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Legs: []SlateLeg{
			// Alt QB line must be ignored.
			{
				PlayerID:   "qb1",
				PlayerName: "Josh Allen",
				Team:       "BUF",
				Position:   "QB",
				Market:     MarketPassYds,
				Side:       SideOver,
				Line:       new(299.5),
				Odds:       250,
				IsAlt:      true,
			},
			// Primary QB PASS_YDS UNDER must be ignored.
			{
				PlayerID:   "qb1",
				PlayerName: "Josh Allen",
				Team:       "BUF",
				Position:   "QB",
				Market:     MarketPassYds,
				Side:       SideUnder,
				Line:       new(245.5),
				Odds:       -110,
			},
			// Primary QB PASS_YDS OVER.
			{
				PlayerID:   "qb1",
				PlayerName: "Josh Allen",
				Team:       "BUF",
				Position:   "QB",
				Market:     MarketPassYds,
				Side:       SideOver,
				Line:       new(245.5),
				Odds:       -115,
				FairProb:   0.52,
			},
			{
				PlayerID:   "qb1",
				PlayerName: "Josh Allen",
				Team:       "BUF",
				Position:   "QB",
				Market:     MarketPassTDs,
				Side:       SideOver,
				Line:       new(1.5),
				Odds:       -140,
				FairProb:   0.56,
			},

			// QB with only fallback PASS_TDS OVER.
			{
				PlayerID:   "qb2",
				PlayerName: "Tua Tagovailoa",
				Team:       "MIA",
				Position:   "QB",
				Market:     MarketPassTDs,
				Side:       SideOver,
				Line:       new(1.5),
				Odds:       -110,
				FairProb:   0.50,
			},

			// RB primary RUSH_REC_YDS and fallback RUSH_YDS.
			{
				PlayerID:   "rb1",
				PlayerName: "James Cook",
				Team:       "BUF",
				Position:   "RB",
				Market:     MarketRushYds,
				Side:       SideOver,
				Line:       new(64.5),
				Odds:       -110,
			},
			{
				PlayerID:   "rb1",
				PlayerName: "James Cook",
				Team:       "BUF",
				Position:   "RB",
				Market:     MarketRushRecYds,
				Side:       SideOver,
				Line:       new(89.5),
				Odds:       -115,
				FairProb:   0.53,
			},
			{
				PlayerID:   "rb2",
				PlayerName: "De'Von Achane",
				Team:       "MIA",
				Position:   "RB",
				Market:     MarketRushYds,
				Side:       SideOver,
				Line:       new(59.5),
				Odds:       -105,
				FairProb:   0.51,
			},

			// WR primary REC_YDS, TE fallback RECEPTIONS.
			{
				PlayerID:   "wr1",
				PlayerName: "Khalil Shakir",
				Team:       "BUF",
				Position:   "WR",
				Market:     MarketRecYds,
				Side:       SideOver,
				Line:       new(54.5),
				Odds:       -115,
				FairProb:   0.52,
			},
			{
				PlayerID:   "te1",
				PlayerName: "Dalton Kincaid",
				Team:       "BUF",
				Position:   "TE",
				Market:     MarketReceptions,
				Side:       SideOver,
				Line:       new(4.5),
				Odds:       -110,
				FairProb:   0.50,
			},

			// K primary KICKER_PTS.
			{
				PlayerID:   "k1",
				PlayerName: "Tyler Bass",
				Team:       "BUF",
				Position:   "K",
				Market:     MarketKickerPts,
				Side:       SideOver,
				Line:       new(7.5),
				Odds:       -110,
				FairProb:   0.50,
			},
		},
	}

	tests := []struct {
		name       string
		pick       Pick
		wantOK     bool
		wantMarket string
		wantLine   float64
		wantOdds   int
	}{
		{
			name:       "QB primary PASS_YDS ignores alt and under",
			pick:       Pick{Player: "Josh Allen", Team: "BUF", Position: "QB"},
			wantOK:     true,
			wantMarket: MarketPassYds,
			wantLine:   245.5,
			wantOdds:   -115,
		},
		{
			name:       "QB fallback PASS_TDS when PASS_YDS missing",
			pick:       Pick{Player: "Tua Tagovailoa"},
			wantOK:     true,
			wantMarket: MarketPassTDs,
			wantLine:   1.5,
			wantOdds:   -110,
		},
		{
			name:       "RB primary RUSH_REC_YDS over RUSH_YDS",
			pick:       Pick{Player: "James Cook", Team: "BUF"},
			wantOK:     true,
			wantMarket: MarketRushRecYds,
			wantLine:   89.5,
			wantOdds:   -115,
		},
		{
			name:       "RB fallback RUSH_YDS",
			pick:       Pick{Player: "De'Von Achane", Team: "MIA"},
			wantOK:     true,
			wantMarket: MarketRushYds,
			wantLine:   59.5,
			wantOdds:   -105,
		},
		{
			name:       "WR primary REC_YDS",
			pick:       Pick{Player: "Khalil Shakir"},
			wantOK:     true,
			wantMarket: MarketRecYds,
			wantLine:   54.5,
			wantOdds:   -115,
		},
		{
			name:       "TE fallback RECEPTIONS",
			pick:       Pick{Player: "Dalton Kincaid"},
			wantOK:     true,
			wantMarket: MarketReceptions,
			wantLine:   4.5,
			wantOdds:   -110,
		},
		{
			name:       "K primary KICKER_PTS",
			pick:       Pick{Player: "Tyler Bass"},
			wantOK:     true,
			wantMarket: MarketKickerPts,
			wantLine:   7.5,
			wantOdds:   -110,
		},
		{
			name:   "missing player returns false",
			pick:   Pick{Player: "Unknown Player", Position: "WR"},
			wantOK: false,
		},
		{
			name:   "team mismatch returns false",
			pick:   Pick{Player: "Josh Allen", Team: "MIA", Position: "QB"},
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := mapper.Map(tc.pick, slate)
			require.Equal(t, tc.wantOK, ok)
			if !tc.wantOK {
				return
			}
			assert.True(t, got.ProxyUsed)
			assert.Equal(t, tc.wantMarket, got.Market)
			assert.Equal(t, SideOver, got.Side)
			require.NotNil(t, got.Line)
			assert.InDelta(t, tc.wantLine, *got.Line, 1e-9)
			assert.Equal(t, tc.wantOdds, got.Odds)
		})
	}
}
