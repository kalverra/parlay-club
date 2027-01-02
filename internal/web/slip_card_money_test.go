package web

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestBuildSlipCardMoney(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		legs       []db.Leg
		wager      *db.Wager
		wantPrice  string
		wantChance string
		wantPayout string
		wantWager  bool
	}{
		{
			name: "no odds returns empty",
			legs: []db.Leg{{ID: 1, Odds: 0}},
		},
		{
			name:       "unplaced legs use combined quote and preview stake",
			legs:       []db.Leg{{ID: 1, Odds: 100}, {ID: 2, Odds: 100}},
			wantPrice:  "+300",
			wantChance: "25%",
			wantPayout: "$10 → $40",
			wantWager:  false,
		},
		{
			name:       "logged wager overrides legs and preview stake",
			legs:       []db.Leg{{ID: 1, Odds: 100}, {ID: 2, Odds: 100}},
			wager:      &db.Wager{Stake: 10, Odds: 450},
			wantPrice:  "+450",
			wantChance: "18%",
			wantPayout: "$10 → $55",
			wantWager:  true,
		},
		{
			name:       "boosted wager shows effective price and payout",
			legs:       []db.Leg{{ID: 1, Odds: 100}},
			wager:      &db.Wager{Stake: 10, Odds: 200, BoostPct: 50},
			wantPrice:  "+300",
			wantChance: "25%",
			wantPayout: "$10 → $40",
			wantWager:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := buildSlipCardMoney(tc.legs, nil, tc.wager)
			if tc.wantPrice == "" {
				assert.Empty(t, got.PriceChance.Price)
				assert.Empty(t, got.PayoutLabel)
				return
			}
			assert.Equal(t, tc.wantPrice, got.PriceChance.Price)
			assert.Equal(t, tc.wantChance, got.PriceChance.Chance)
			assert.Equal(t, tc.wantPayout, got.PayoutLabel)
			assert.Equal(t, tc.wantWager, got.HasWager)
		})
	}
}
