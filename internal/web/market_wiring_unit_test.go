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
