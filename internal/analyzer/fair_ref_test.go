package analyzer_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestFairProbsForLegsMatchesReviewSlip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "KC", Side: "TEAM", Price: 140, FetchedAt: now},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Team:       "",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Team:       "",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -105,
			FetchedAt:  now,
		},
	}

	legs := []db.Leg{
		{ID: 1, GameID: new(gameID), MarketType: "ML", Team: new("BUF"), Side: new("TEAM"), Odds: -140},
		{ID: 2, GameID: new(gameID), MarketType: "TOTAL", Side: new("OVER"), Line: new(47.5), Odds: -110},
		{
			ID:         3,
			GameID:     new(gameID),
			MarketType: "ANYTIME_TD",
			PlayerName: new("Josh Allen"),
			Side:       new("YES"),
			Odds:       120,
		},
		{ID: 4, MarketType: "SPREAD", Team: new("DAL"), Line: new(-3.5), Odds: -110},
	}

	aLegs := make([]analyzer.Leg, 0, len(legs))
	for _, l := range legs {
		aLegs = append(aLegs, analyzer.LegFromDB(l, "Ada"))
	}
	gamesByID := map[string]analyzer.Game{
		gameID: {
			ID:          gameID,
			Kickoff:     now.Add(time.Hour),
			Sharp:       analyzer.BuildSharpBenchmarks(odds)[gameID],
			SharpByLine: analyzer.BuildSharpLineBenchmarks(odds)[gameID],
		},
	}

	review := analyzer.ReviewSlip(aLegs, gamesByID)
	fromReview := analyzer.FairProbsFromReview(review)
	fromOdds := analyzer.FairProbsForLegs(legs, odds)

	require.Len(t, fromReview, len(legs))
	require.Len(t, fromOdds, len(legs))
	for _, l := range legs {
		assert.InDelta(t, fromReview[l.ID], fromOdds[l.ID], 1e-9, "leg %d", l.ID)
	}
	// Leg 1 has Pinnacle de-vigged fair prob rather than the -140 implied prob.
	assert.Greater(t, fromOdds[1], parlay.ImpliedProb(-140)+0.005)
	// Leg 4 has no game and falls back to implied prob.
	assert.InDelta(t, parlay.ImpliedProb(-110), fromOdds[4], 1e-9)

	// Reusing FairProbResolver across multiple leg slices matches FairProbsForLegs.
	resolver := analyzer.NewFairProbResolver(odds)
	for _, l := range legs {
		single := resolver.ForLegs([]db.Leg{l})
		require.Len(t, single, 1)
		assert.InDelta(t, fromOdds[l.ID], single[l.ID], 1e-9, "resolver leg %d", l.ID)
	}
	assert.Nil(t, resolver.ForLegs(nil))
	var nilResolver *analyzer.FairProbResolver
	assert.Nil(t, nilResolver.ForLegs(nil))
}
