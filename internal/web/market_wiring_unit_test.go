package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	assets "github.com/kalverra/parlay-club/web"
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

func TestExpandedMarketsProtectionAndRank(t *testing.T) {
	t.Parallel()

	over := "OVER"
	under := "UNDER"

	newMarkets := []struct {
		market string
		pos    string
	}{
		{"PASS_COMP", "QB"},
		{"PASS_ATT", "QB"},
		{"PASS_INT", "QB"},
		{"PASS_RUSH_YDS", "QB"},
		{"LONGEST_RUSH", "RB"},
		{"RUSH_TDS", "RB"},
		{"TARGETS", ""},
		{"LONGEST_REC", ""},
		{"REC_TDS", ""},
		{"FG_MADE", "K"},
		{"XP_MADE", "K"},
		{"SACKS", ""},
		{"SOLO_TACKLES", ""},
		{"TACKLES_ASSISTS", ""},
	}

	for _, tc := range newMarkets {
		assert.True(t, isProtectionEligibleLeg(db.Leg{MarketType: tc.market, Side: &over}), tc.market)
		assert.False(t, isProtectionEligibleLeg(db.Leg{MarketType: tc.market, Side: &under}), tc.market)
		assert.Equal(t, tc.pos, inferLegPosition(tc.market), tc.market)
	}
	assert.False(t, isProtectionEligibleLeg(db.Leg{MarketType: "SPREAD", Side: &over}))

	order := []string{
		"PASS_YDS", "PASS_TDS", "PASS_ATT", "PASS_COMP", "PASS_INT", "PASS_RUSH_YDS",
		"RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS", "RUSH_TDS", "LONGEST_RUSH",
		"REC_YDS", "RECEPTIONS", "REC_TDS", "TARGETS", "LONGEST_REC",
		"ANYTIME_TD", "KICKER_PTS", "FG_MADE", "XP_MADE",
		"SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS",
	}
	for i := 1; i < len(order); i++ {
		assert.Less(t, propMarketRank(order[i-1]), propMarketRank(order[i]),
			"%s should rank before %s", order[i-1], order[i])
	}
}

func TestExpandedMarketsResearchNFLverseAndOptions(t *testing.T) {
	t.Parallel()

	rows := []db.NFLversePlayerWeek{
		{
			WeekNum:    9,
			Opponent:   "MIA",
			Position:   "QB",
			PassYds:    250,
			PassAtt:    34,
			RushYds:    42,
			RushTDs:    1,
			Targets:    0,
			RecTDs:     0,
			KickerPts:  0,
			Receptions: 0,
		},
	}

	markets, _ := buildNFLverseResearchGameLog(rows, "QB")
	assert.Equal(t, []float64{34}, markets["PASS_ATT"])
	assert.Equal(t, []float64{292}, markets["PASS_RUSH_YDS"])
	assert.Equal(t, []float64{1}, markets["RUSH_TDS"])

	wrRows := []db.NFLversePlayerWeek{
		{WeekNum: 9, Opponent: "MIA", Position: "WR", Targets: 9, RecTDs: 2, RecYds: 112},
	}
	wrMarkets, _ := buildNFLverseResearchGameLog(wrRows, "WR")
	assert.Equal(t, []float64{9}, wrMarkets["TARGETS"])
	assert.Equal(t, []float64{2}, wrMarkets["REC_TDS"])

	defMarkets := positionPrimaryMarkets("LB")
	assert.Equal(t, []string{"SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS"}, defMarkets)

	sample := map[string][]float64{
		"SACKS":           {0.5, 1.0},
		"SOLO_TACKLES":    {5, 6},
		"TACKLES_ASSISTS": {8, 9},
	}
	assert.Equal(t, "SACKS", defaultResearchMarket("DE", sample))

	opts := buildMarketOptions("123", sample, "SACKS")
	require.Len(t, opts, 3)
	assert.Equal(t, "SACKS", opts[0].Market)
	assert.True(t, opts[0].Active)
	assert.Equal(t, "SOLO_TACKLES", opts[1].Market)
	assert.Equal(t, "TACKLES_ASSISTS", opts[2].Market)
}

func TestLegFormRendersAllNewMarkets(t *testing.T) {
	t.Parallel()

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	htmlBytes, err := renderer.RenderPartial("leg-form", LegFormView{Market: "SACKS"})
	require.NoError(t, err)
	html := string(htmlBytes)

	for _, market := range []string{
		"PASS_COMP", "PASS_ATT", "PASS_INT", "PASS_RUSH_YDS",
		"LONGEST_RUSH", "RUSH_TDS",
		"TARGETS", "LONGEST_REC", "REC_TDS",
		"FG_MADE", "XP_MADE",
		"SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS",
	} {
		assert.Contains(t, html, `<option value="`+market+`"`, market)
	}
	assert.Contains(t, html, `<option value="SACKS" selected>SACKS</option>`)
}
