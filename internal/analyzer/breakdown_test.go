package analyzer

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestBuildChanceBreakdownZeroLegs(t *testing.T) {
	t.Parallel()

	review := ReviewSlip(nil, nil)
	got := BuildChanceBreakdown(nil, review)

	assert.Empty(t, got.Steps)
	assert.Zero(t, got.FairCombinedProb)
	assert.Zero(t, got.ImpliedCombinedProb)
	assert.Zero(t, got.CombinedBand)
	assert.False(t, got.HasVigDrag)
	assert.Empty(t, got.SteepestNote)
	assert.Empty(t, got.VigNote)
	assert.Zero(t, got.RedCount)
	assert.Zero(t, got.GreenCount)
}

func TestBuildChanceBreakdownOneLeg(t *testing.T) {
	t.Parallel()

	line := -3.5
	legs := []Leg{
		{ID: 1, GameID: "kc-buf", Market: marketSpread, Team: "KC", Side: "TEAM", Line: &line, Odds: -110},
	}
	games := map[string]Game{
		"kc-buf": {ID: "kc-buf", Home: "KC", Away: "BUF"},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	require.Len(t, got.Steps, 1)
	expectedProb := parlay.ImpliedProb(-110)
	assert.InDelta(t, expectedProb, got.Steps[0].LegProb, 1e-9)
	assert.InDelta(t, expectedProb, got.Steps[0].CumulativeProb, 1e-9)
	assert.InDelta(t, 1-expectedProb, got.Steps[0].DropRatio, 1e-9)
	assert.False(t, got.Steps[0].IsSteepest)
	assert.Equal(t, 2, got.Steps[0].Band)
	assert.Equal(t, 2, got.CombinedBand)
	assert.InDelta(t, expectedProb, got.FairCombinedProb, 1e-9)
	assert.InDelta(t, expectedProb, got.ImpliedCombinedProb, 1e-9)
	assert.Empty(t, got.SteepestNote)
	assert.False(t, got.HasVigDrag)
	assert.Empty(t, got.VigNote)
}

func TestBuildChanceBreakdownTwoLegsFairVsImplied(t *testing.T) {
	t.Parallel()

	legs := []Leg{
		{ID: 10, GameID: "kc-buf", Market: marketML, Team: "KC", Side: "TEAM", Odds: -200},
		{
			ID:         20,
			GameID:     "dal-phi",
			Market:     marketAnytimeTD,
			Team:       "DAL",
			PlayerName: "CeeDee Lamb",
			Side:       sideYes,
			Odds:       240,
		},
	}
	key1 := sharpKeyForLeg(legs[0])
	games := map[string]Game{
		"kc-buf": {
			ID:   "kc-buf",
			Home: "KC",
			Away: "BUF",
			Sharp: map[SharpKey]SharpQuote{
				key1: {FairProb: 0.62, BookCount: 4, Tier: sharpTier1},
			},
		},
		"dal-phi": {ID: "dal-phi", Home: "PHI", Away: "DAL"},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	require.Len(t, got.Steps, 2)
	p1 := 0.62
	p2 := review.Legs[1].Hit.Prob // anytime TD uses estimated fair ref when unquoted or implied
	assert.InDelta(t, p1, got.Steps[0].LegProb, 1e-9)
	assert.InDelta(t, p1, got.Steps[0].CumulativeProb, 1e-9)
	assert.False(t, got.Steps[0].IsSteepest)

	assert.InDelta(t, p2, got.Steps[1].LegProb, 1e-9)
	assert.InDelta(t, p1*p2, got.Steps[1].CumulativeProb, 1e-9)
	assert.True(t, got.Steps[1].IsSteepest)
	assert.InDelta(t, 1-p2, got.Steps[1].DropRatio, 1e-9)

	assert.InDelta(t, p1*p2, got.FairCombinedProb, 1e-9)
	expectedImplied := parlay.ImpliedProb(-200) * parlay.ImpliedProb(240)
	assert.InDelta(t, expectedImplied, got.ImpliedCombinedProb, 1e-9)

	assert.True(t, got.HasVigDrag)
	assert.Contains(t, got.VigNote, "Fair ")
	assert.Contains(t, got.VigNote, "Book implied ")
	assert.Contains(t, got.SteepestNote, "CeeDee Lamb Anytime TD (+240) drops the ticket from 62% to")
	assertValueCopy(t, "steepest note", got.SteepestNote)
	assertValueCopy(t, "vig note", got.VigNote)
}

func TestBuildChanceBreakdownBetterThanFairLeavesHasVigDragFalse(t *testing.T) {
	t.Parallel()

	legs := []Leg{
		{ID: 1, GameID: "kc-buf", Market: marketML, Team: "KC", Side: "TEAM", Odds: -110},
	}
	key := sharpKeyForLeg(legs[0])
	games := map[string]Game{
		"kc-buf": {
			ID:   "kc-buf",
			Home: "KC",
			Away: "BUF",
			Sharp: map[SharpKey]SharpQuote{
				key: {FairProb: 0.60, BookCount: 4, Tier: sharpTier1},
			},
		},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	assert.Greater(t, got.FairCombinedProb, got.ImpliedCombinedProb)
	assert.False(t, got.HasVigDrag, "better-than-fair price must not flag HasVigDrag")
	assert.Contains(t, got.VigNote, "Fair ")
	assert.Contains(t, got.VigNote, "Book implied ")
	assertValueCopy(t, "better-than-fair vig note", got.VigNote)
}

func TestBuildChanceBreakdownSixLegsWithLintsAndUnpriced(t *testing.T) {
	t.Parallel()

	spreadLine := -7.5
	totalUnder := 37.5
	passLine := 245.5
	rushLine := 64.5
	recLine := 41.5
	legs := []Leg{
		{
			ID:     1,
			Owner:  "Adam",
			GameID: "buf-mia",
			Market: marketSpread,
			Team:   "BUF",
			Side:   "TEAM",
			Line:   &spreadLine,
			Odds:   -110,
		},
		{ID: 2, Owner: "Adam", GameID: "buf-mia", Market: marketTotal, Side: sideUnder, Line: &totalUnder, Odds: -110},
		{
			ID:         3,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketPassYds,
			Team:       "BUF",
			PlayerID:   "allen",
			PlayerName: "Josh Allen",
			Side:       sideOver,
			Line:       &passLine,
			Odds:       -115,
		},
		{
			ID:         4,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketRushYds,
			Team:       "BUF",
			PlayerID:   "cook",
			PlayerName: "James Cook",
			Side:       sideOver,
			Line:       &rushLine,
			Odds:       -120,
		},
		{
			ID:         5,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketRecYds,
			Team:       "BUF",
			PlayerID:   "coleman",
			PlayerName: "Keon Coleman",
			Side:       sideOver,
			Line:       &recLine,
			Odds:       260,
		},
		{ID: 6, Owner: "Sam", GameID: "dal-phi", Market: marketML, Team: "DAL", Side: "TEAM", Odds: 150},
		{ID: 7, Owner: "Sam", GameID: "dal-phi", Market: marketML, Team: "PHI", Side: "TEAM", Odds: 0}, // unpriced
	}
	games := map[string]Game{
		"buf-mia": {ID: "buf-mia", Home: "MIA", Away: "BUF"},
		"dal-phi": {ID: "dal-phi", Home: "PHI", Away: "DAL"},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	require.Len(t, got.Steps, 6, "unpriced 7th leg should be excluded from steps")
	product := 1.0
	for i, step := range got.Steps {
		product *= step.LegProb
		assert.InDelta(t, product, step.CumulativeProb, 1e-9, "step %d cumulative", i)
	}
	assert.InDelta(t, product, got.FairCombinedProb, 1e-9)
	assert.Equal(t, 4, got.CombinedBand)
	assert.Equal(t, int64(5), got.Steps[4].LegID)
	assert.True(t, got.Steps[4].IsSteepest, "Keon Coleman +260 has the steepest relative drop")
	assert.Positive(t, got.RedCount, "fav spread + under in buf-mia trips a Red lint")
	assert.Positive(t, got.GreenCount, "pass+rec stack in buf-mia trips a Green lint")
	assertValueCopy(t, "6-leg steepest note", got.SteepestNote)
}

func TestPreviewChanceStep(t *testing.T) {
	t.Parallel()

	p := PreviewChanceStep(0.50, 0.28)
	assert.InDelta(t, 0.50, p.BeforeProb, 1e-9)
	assert.InDelta(t, 0.14, p.AfterProb, 1e-9)
	assert.Equal(t, "50%", p.BeforePercent)
	assert.Equal(t, "14%", p.AfterPercent)
	assert.Equal(t, 2, p.BeforeBand)
	assert.Equal(t, 4, p.AfterBand)
	assert.Equal(t, -36, p.DeltaPP)

	fromOne := PreviewChanceStep(1.0, 0.65)
	assert.Equal(t, "100%", fromOne.BeforePercent)
	assert.Equal(t, "65%", fromOne.AfterPercent)
	assert.Equal(t, 1, fromOne.BeforeBand)
	assert.Equal(t, 1, fromOne.AfterBand)
	assert.Equal(t, -35, fromOne.DeltaPP)

	assert.Zero(t, PreviewChanceStep(0, 0.5))
	assert.Zero(t, PreviewChanceStep(0.5, 0))
	assert.Zero(t, PreviewChanceStep(0.5, 1.0))
	assert.Zero(t, PreviewChanceStep(math.NaN(), 0.5))
}
