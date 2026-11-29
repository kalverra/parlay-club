package board

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// TestFitCandidateRanksStackPartnerAboveNonPartner proves the candidate's Fit
// carries the stack signal. The assumed SGP hold keeps both same-game fits
// below A, so the strip's A filter hides them while a cross-game A leg still
// fills the slot.
func TestFitCandidateRanksStackPartnerAboveNonPartner(t *testing.T) {
	t.Parallel()

	passLine := 255.5
	recLine := 68.5
	rushLine := 65.5
	games := map[string]analyzer.Game{
		"g1": {
			ID:   "g1",
			Home: "BUF",
			Away: "MIA",
			MarketScript: analyzer.MarketScript{
				HomeSpread: -3.5, GameTotal: 49.5, HomeImpliedTotal: 26.0, AwayImpliedTotal: 23.5,
				HasSpread: true, HasTotal: true,
			},
			HomeEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 28, DefRushEPAAllowedRank: 28},
			AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 20, DefRushEPAAllowedRank: 20},
			Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
				{MarketType: "PASS_YDS", Team: "BUF", PlayerName: "josh allen", Side: "OVER"}: {
					Line: &passLine, FairProb: 0.55, PowerFairProb: 0.55, Source: "Pinnacle", Tier: 1,
				},
				{MarketType: "REC_YDS", Team: "BUF", PlayerName: "khalil shakir", Side: "OVER"}: {
					Line: &recLine, FairProb: 0.55, PowerFairProb: 0.55, Source: "Pinnacle", Tier: 1,
				},
				{MarketType: "RUSH_YDS", Team: "BUF", PlayerName: "james cook", Side: "OVER"}: {
					Line: &rushLine, FairProb: 0.55, PowerFairProb: 0.55, Source: "Pinnacle", Tier: 1,
				},
			},
		},
	}
	stats := map[string]analyzer.PlayerStats{
		"allen": {
			Position: "QB",
			Role:     analyzer.RoleQB,
			Games:    map[string][]float64{"PASS_YDS": {290, 295, 300, 310, 305}},
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 6, PassAtt: 38, PassYds: 300, ExpPassYds: 292, OffensePct: 0.99,
			},
		},
		"shakir": {
			Position: "WR",
			Role:     analyzer.RoleWR1,
			Games:    map[string][]float64{"REC_YDS": {75, 80, 85, 90, 95}},
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 6, Receptions: 7, RecYds: 88, TargetShare: 0.28, ExpRecYds: 84, OffensePct: 0.9,
			},
		},
		"cook": {
			Position: "RB",
			Role:     analyzer.RoleRB1,
			Games:    map[string][]float64{"RUSH_YDS": {85, 90, 95, 100, 88}},
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 6, Carries: 18, RushYds: 92, ExpRushYds: 86, OffensePct: 0.72, CarryShare: 0.68,
			},
		},
	}
	slipLegs := []analyzer.Leg{{
		ID: 1, Owner: "Ada", GameID: "g1", Market: "PASS_YDS", Team: "BUF",
		PlayerID: "allen", PlayerName: "Josh Allen", Side: "OVER", Line: &passLine, Odds: 100,
	}}
	partner := Row{
		GameID: "g1", Market: "REC_YDS", Team: "BUF",
		PlayerID: "shakir", PlayerName: "Khalil Shakir", Side: "OVER", Line: &recLine, Odds: 100,
	}
	nonPartner := Row{
		GameID: "g1", Market: "RUSH_YDS", Team: "BUF",
		PlayerID: "cook", PlayerName: "James Cook", Side: "OVER", Line: &rushLine, Odds: 100,
	}

	partnerGrade, ok := scoreFitCandidate(slipLegs, partner, games, stats)
	require.True(t, ok)
	require.NotNil(t, partnerGrade.Fit)
	nonPartnerGrade, ok := scoreFitCandidate(slipLegs, nonPartner, games, stats)
	require.True(t, ok)
	require.NotNil(t, nonPartnerGrade.Fit)

	assert.Greater(t, partnerGrade.Fit.Score, nonPartnerGrade.Fit.Score,
		"the stack partner should fit the slip better than an equally priced non-partner")
	assert.Equal(t, analyzer.LegRoleStackPiece, partnerGrade.Fit.Role)
	assert.NotEqual(t, analyzer.LegRoleStackPiece, nonPartnerGrade.Fit.Role)
	assert.NotEqual(t, "A", partnerGrade.Fit.Letter,
		"the assumed SGP hold keeps a same-game addition below an A fit")

	candidates := []LegHighlight{
		{Row: nonPartner, Grade: nonPartnerGrade, Reason: "non-partner"},
		{Row: partner, Grade: partnerGrade, Reason: "partner"},
	}
	assert.Empty(t, selectTopFitLegs(candidates, slipLegs, games, stats, 3, 1),
		"the A-fit strip keeps its ceiling even when a stack partner leads the pool")
}
