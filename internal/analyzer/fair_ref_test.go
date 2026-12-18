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

func TestResolveFairRefAltLinesAndMultiTDs(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		// Primary two-way line at 250.5.
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(250.5), Price: -115, IsAlt: false, FetchedAt: now,
		},
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "UNDER", Line: new(250.5), Price: -105, IsAlt: false, FetchedAt: now,
		},
		// Two-way alt line at 224.5.
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(224.5), Price: -200, IsAlt: true, FetchedAt: now,
		},
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "UNDER", Line: new(224.5), Price: 165, IsAlt: true, FetchedAt: now,
		},
		// One-sided alt line at 199.5 (no UNDER).
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(199.5), Price: -350, IsAlt: true, FetchedAt: now,
		},
	}

	game := analyzer.Game{
		ID:          gameID,
		Kickoff:     now.Add(time.Hour),
		Sharp:       analyzer.BuildSharpBenchmarks(odds)[gameID],
		SharpByLine: analyzer.BuildSharpLineBenchmarks(odds)[gameID],
		Quotes:      analyzer.BuildMarketQuotes(odds)[gameID],
	}

	t.Run("two-way alt line resolves exact-line fair ref", func(t *testing.T) {
		t.Parallel()
		leg := analyzer.Leg{
			ID: 1, GameID: gameID, Market: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(224.5), Odds: -190,
		}
		ref := analyzer.ResolveFairRef(leg, game)
		assert.Equal(t, analyzer.FairSourceTwoWay, ref.Source)
		require.NotNil(t, ref.Line)
		assert.InDelta(t, 224.5, *ref.Line, 1e-9)
		wantProb, _, _, ok := parlay.DevigTwoWayPower(-200, 165)
		require.True(t, ok)
		assert.InDelta(t, wantProb, ref.Prob, 1e-9)
	})

	t.Run("one-sided alt line falls back to implied prob", func(t *testing.T) {
		t.Parallel()
		leg := analyzer.Leg{
			ID: 2, GameID: gameID, Market: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(199.5), Odds: -350,
		}
		ref := analyzer.ResolveFairRef(leg, game)
		assert.Equal(t, analyzer.FairSourceNone, ref.Source)

		report := analyzer.GradeLeg(leg, game, true)
		assert.False(t, report.Hit.NoVig)
		assert.InDelta(t, parlay.ImpliedProb(-350), report.Hit.Prob, 1e-9)
	})

	t.Run("primary anytime TD keeps 12% estimate while 2+ and 3+ TDs fall back to implied", func(t *testing.T) {
		t.Parallel()
		primaryTD := analyzer.Leg{
			ID: 3, GameID: gameID, Market: "ANYTIME_TD", Team: "BUF",
			PlayerName: "James Cook", Side: "YES", Odds: 120,
		}
		primaryRef := analyzer.ResolveFairRef(primaryTD, game)
		assert.Equal(t, analyzer.FairSourceOneWayEst, primaryRef.Source)
		assert.InDelta(t, parlay.ImpliedProb(120)/1.12, primaryRef.Prob, 1e-9)

		twoTD := analyzer.Leg{
			ID: 4, GameID: gameID, Market: "ANYTIME_TD", Team: "BUF",
			PlayerName: "James Cook", Side: "YES", Line: new(1.5), Odds: 450,
		}
		twoRef := analyzer.ResolveFairRef(twoTD, game)
		assert.Equal(t, analyzer.FairSourceNone, twoRef.Source)
		twoReport := analyzer.GradeLeg(twoTD, game, true)
		assert.False(t, twoReport.Hit.NoVig)
		assert.InDelta(t, parlay.ImpliedProb(450), twoReport.Hit.Prob, 1e-9)

		threeTD := analyzer.Leg{
			ID: 5, GameID: gameID, Market: "ANYTIME_TD", Team: "BUF",
			PlayerName: "James Cook", Side: "YES", Line: new(2.5), Odds: 1800,
		}
		threeRef := analyzer.ResolveFairRef(threeTD, game)
		assert.Equal(t, analyzer.FairSourceNone, threeRef.Source)
		threeReport := analyzer.GradeLeg(threeTD, game, true)
		assert.False(t, threeReport.Hit.NoVig)
		assert.InDelta(t, parlay.ImpliedProb(1800), threeReport.Hit.Prob, 1e-9)
	})
}
