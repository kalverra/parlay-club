package web

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestRushRecYdsProtectionTier(t *testing.T) {
	t.Parallel()

	over := new("OVER")
	under := new("UNDER")

	assert.True(t, isProtectionEligibleLeg(db.Leg{MarketType: "RUSH_REC_YDS", Side: over}))
	assert.False(t, isProtectionEligibleLeg(db.Leg{MarketType: "RUSH_REC_YDS", Side: under}))
	assert.Equal(t, "RB", inferLegPosition("RUSH_REC_YDS"))
}

func TestPropMarketRankPlacesRushRecYds(t *testing.T) {
	t.Parallel()

	rushAtt := propMarketRank("RUSH_ATT")
	combined := propMarketRank("RUSH_REC_YDS")
	receiving := propMarketRank("REC_YDS")

	assert.Less(t, rushAtt, combined, "combined yards read after rushing attempts")
	assert.Less(t, combined, receiving, "combined yards read before receiving yards")
}

func TestAltAndMultiTDProtectionEligibility(t *testing.T) {
	t.Parallel()

	over := new("OVER")
	under := new("UNDER")
	yes := new("YES")

	assert.True(t, isProtectionEligibleLeg(db.Leg{
		MarketType: "PASS_YDS",
		Side:       over,
		Line:       new(199.5),
		IsAlt:      true,
	}))
	assert.False(t, isProtectionEligibleLeg(db.Leg{
		MarketType: "PASS_YDS",
		Side:       under,
		Line:       new(199.5),
		IsAlt:      true,
	}))
	assert.True(t, isProtectionEligibleLeg(db.Leg{
		MarketType: "ANYTIME_TD",
		Side:       yes,
		Line:       new(1.5),
		IsAlt:      true,
	}))
	assert.True(t, isProtectionEligibleLeg(db.Leg{
		MarketType: "ANYTIME_TD",
		Side:       yes,
		Line:       new(2.5),
		IsAlt:      true,
	}))
}
