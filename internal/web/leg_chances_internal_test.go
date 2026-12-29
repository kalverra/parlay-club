package web

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

func TestSettledLegHitsUseReplayAndFallBackToImplied(t *testing.T) {
	t.Parallel()

	legs := []db.Leg{
		{ID: 1, Odds: -110},
		{ID: 2, Odds: +150},
	}
	hits := settledLegHits(legs, map[int64]replay.LegReviewSummary{
		1: {HitChanceProb: 0.58, NoVig: true},
	})
	assert.Equal(t, "58%", hits[1].Percent)
	assert.True(t, hits[1].NoVig)
	assert.Equal(t, "40%", hits[2].Percent)
	assert.False(t, hits[2].NoVig)

	view := newPriceChanceView(legs[0].Odds, hits[1]).withPreGame()
	assert.Equal(t, "58%", view.Chance)
	assert.False(t, view.Implied)
	assert.Equal(t, "58% pre-game at -110", view.AriaLabel)

	implied := newPriceChanceView(legs[1].Odds, hits[2]).withPreGame()
	assert.True(t, implied.Implied)
	assert.Equal(t, "40% implied pre-game at +150", implied.AriaLabel)
}

func TestCombinedLegHitsMatchBreakdownFairTotal(t *testing.T) {
	t.Parallel()

	legs := []db.Leg{
		{ID: 1, Odds: -110, Result: parlay.Pending},
		{ID: 2, Odds: +150, Result: parlay.Pending},
	}
	hits := map[int64]analyzer.HitChance{
		1: analyzer.HitChanceFromReplay(0.58, true, -110),
		2: analyzer.HitChanceFromReplay(0.40, false, 150),
	}
	combined := combineLegHitsForOdds(legs, hits)
	analyzerLegs := []analyzer.Leg{
		{ID: 1, Odds: -110, Market: "ML", Team: "BUF"},
		{ID: 2, Odds: 150, Market: "ML", Team: "MIA"},
	}
	report := analyzer.SlipReview{Legs: []analyzer.LegReport{
		{LegID: 1, Hit: hits[1]},
		{LegID: 2, Hit: hits[2]},
	}}
	breakdown := analyzer.BuildChanceBreakdown(analyzerLegs, report)
	assert.InDelta(t, breakdown.FairCombinedProb, combined.Prob, 1e-9)
	assert.False(t, combined.NoVig, "one implied leg makes the combined chance implied")

	// The combined chance matches the same legs' raw HitChances.
	assert.InDelta(t, 0.58*0.40, combined.Prob, 1e-9)
}
