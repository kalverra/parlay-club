package board

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// TestSelectTopFitLegsDropsRedAndLiftsGreen pins the fit strip's ranking: a
// candidate that adds a Red finding drops, a candidate that adds a Green
// finding leads even when its standalone Value score is lower, and the rest
// rank by Value score.
func TestSelectTopFitLegsDropsRedAndLiftsGreen(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
	}
	slipLegs := []analyzer.Leg{{
		ID: 1, Owner: "Ada", GameID: "g1", Market: "PASS_YDS", Team: "BUF",
		PlayerID: "allen", PlayerName: "Josh Allen", Side: "OVER", Line: new(255.5), Odds: -110,
	}}

	greenRow := Row{
		GameID: "g1", Market: "REC_YDS", Team: "BUF",
		PlayerID: "shakir", PlayerName: "Khalil Shakir", Side: "OVER", Line: new(68.5), Odds: -500,
	}
	redRow := Row{
		GameID: "g1", Market: "RUSH_YDS", Team: "BUF",
		PlayerID: "cook", PlayerName: "James Cook", Side: "OVER", Line: new(65.5), Odds: -110,
	}
	plainRow := Row{
		GameID: "g2", Market: "SPREAD", Team: "KC",
		Side: "TEAM", Line: new(-3.5), Odds: -110,
	}

	red, green := candidateLint(slipLegs, redRow, games)
	assert.True(t, red, "pass and run on one team is Red")
	assert.Empty(t, green)

	red, green = candidateLint(slipLegs, greenRow, games)
	assert.False(t, red)
	assert.Equal(t, "Pass-catch stack", green)

	red, green = candidateLint(slipLegs, plainRow, games)
	assert.False(t, red)
	assert.Empty(t, green)

	candidates := []LegHighlight{
		{Row: plainRow, Report: analyzer.GradeLeg(RowToAnalyzerLeg(plainRow), games["g2"], true), Reason: "plain"},
		{Row: greenRow, Report: analyzer.GradeLeg(RowToAnalyzerLeg(greenRow), games["g1"], true), Reason: "green"},
		{Row: redRow, Report: analyzer.GradeLeg(RowToAnalyzerLeg(redRow), games["g1"], true), Reason: "red"},
	}
	require.Equal(t, analyzer.PriceTagFair, candidates[0].Report.Value.Tag)
	assert.Less(t, candidates[1].Report.Value.Score, candidates[0].Report.Value.Score,
		"the green candidate has the lower Value score")

	got := selectTopFitLegs(candidates, slipLegs, games, 3, 1, RiskBalanced)
	require.Len(t, got, 2, "the Red candidate drops")
	assert.Equal(t, "REC_YDS", got[0].Row.Market)
	assert.Equal(t, "BUF", got[0].Row.Team, "the Green addition leads")
	assert.Contains(t, got[0].Reason, "Pass-catch stack")
	assert.Equal(t, "KC", got[1].Row.Team)
}
