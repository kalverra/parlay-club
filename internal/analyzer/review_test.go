package analyzer_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

func TestReviewSlipFromStoreMatchesPipelineAndFillsPositions(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, 10, 4, 15, 0, 0, 0, time.UTC)
	weekID := db.WeekID(2026, nflverse.SeasonTypeRegular, 4)

	require.NoError(t, store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "p-wr", Team: "BUF", FullName: "Keon Coleman", Position: "WR"},
	}))

	games := []db.Game{
		{
			ID:       "g1",
			WeekID:   weekID,
			HomeTeam: "BUF",
			AwayTeam: "MIA",
			Kickoff:  now.Add(2 * time.Hour),
			Status:   db.GameScheduled,
		},
	}

	legs := []db.Leg{
		{
			ID:         1,
			UserID:     10,
			GameID:     new("g1"),
			MarketType: "receiving_yards",
			Selection:  "Keon Coleman Over 54.5 Rec Yds",
			PlayerID:   new("p-wr"),
			Team:       new("BUF"),
			Side:       new("over"),
			Odds:       -110,
		},
		{
			ID:         2,
			UserID:     20,
			GameID:     new("g1"),
			MarketType: "passing_yards",
			Selection:  "Unknown QB Over 224.5 Pass Yds",
			PlayerID:   new("p-missing"),
			Team:       new("BUF"),
			Side:       new("over"),
			Odds:       -115,
		},
		{
			ID:         3,
			UserID:     10,
			GameID:     nil,
			MarketType: "spread",
			Selection:  "KC -3.5",
			Team:       new("KC"),
			Odds:       -110,
		},
	}
	ownerNames := map[int64]string{
		10: "Alice",
		20: "Bob",
	}

	got := analyzer.ReviewSlipFromStore(t.Context(), store, now, weekID, games, legs, ownerNames)

	gamesByID, stats := analyzer.LoadSlipSignals(t.Context(), store, now, weekID, games, legs)
	wantLegs := make([]analyzer.Leg, 0, len(legs))
	for _, leg := range legs {
		wantLegs = append(wantLegs, analyzer.LegFromDB(leg, ownerNames[leg.UserID]))
	}
	analyzer.FillPositions(wantLegs, stats)
	wantReview := analyzer.ReviewSlip(wantLegs, gamesByID)

	assert.Equal(t, wantLegs, got.Legs)
	assert.Equal(t, wantReview, got.Review)

	require.Len(t, got.Legs, 3)
	assert.Equal(t, "Alice", got.Legs[0].Owner)
	assert.Equal(t, "WR", got.Legs[0].Position)
	assert.Equal(t, "Bob", got.Legs[1].Owner)
	assert.Empty(t, got.Legs[1].Position)
	assert.Equal(t, "Alice", got.Legs[2].Owner)
	assert.Empty(t, got.Legs[2].GameID)

	assert.Equal(t, analyzer.BuildChanceBreakdown(got.Legs, got.Review), got.ChanceBreakdown())
}

func TestReviewedSlipForViewer(t *testing.T) {
	t.Parallel()

	sharedParlay := analyzer.ParlayGrade{Letter: "B", Score: 78, Verdict: "Solid"}
	sharedPacing := analyzer.SweatPacing{Line: "Two windows"}
	sharedReports := []analyzer.LegReport{{LegID: 1}, {LegID: 2}, {LegID: 3}}

	lintViewerOnly := analyzer.LintFinding{Code: "viewer_only", LegIDs: []int64{3}}
	lintCrossMember := analyzer.LintFinding{Code: "cross_member", LegIDs: []int64{1, 2}}
	lintOtherOnly := analyzer.LintFinding{Code: "other_only", LegIDs: []int64{2}}

	reviewed := analyzer.ReviewedSlip{
		Legs: []analyzer.Leg{
			{ID: 1, Owner: "Alice", Odds: -110, PlayerName: "Player 1"},
			{ID: 2, Owner: "Bob", Odds: -110, PlayerName: "Player 2"},
			{ID: 3, Owner: "Alice", Odds: +120, PlayerName: "Player 3"},
		},
		Review: analyzer.SlipReview{
			Legs:   sharedReports,
			Parlay: sharedParlay,
			Pacing: sharedPacing,
			Lints:  []analyzer.LintFinding{lintViewerOnly, lintCrossMember, lintOtherOnly},
		},
	}

	t.Run("keeps matching legs and reports in slip order and relevant lints", func(t *testing.T) {
		t.Parallel()

		// Pass viewerLegs in reverse order to verify slip order is preserved.
		filtered := reviewed.ForViewer([]db.Leg{{ID: 3}, {ID: 1}})
		require.Len(t, filtered.Legs, 2)
		assert.Equal(t, int64(1), filtered.Legs[0].ID)
		assert.Equal(t, int64(3), filtered.Legs[1].ID)

		assert.Equal(t, sharedParlay, filtered.Review.Parlay)
		assert.Equal(t, sharedPacing, filtered.Review.Pacing)
		assert.Equal(t, []analyzer.LegReport{sharedReports[0], sharedReports[2]}, filtered.Review.Legs)
		assert.Equal(t, []analyzer.LintFinding{lintViewerOnly, lintCrossMember}, filtered.Review.Lints)
		assert.Equal(t, analyzer.BookCut{}, filtered.Review.Cut)
		assert.Equal(t, analyzer.Callout{}, filtered.Review.Callout)
	})

	t.Run("empty viewer subset returns zero ReviewedSlip", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, analyzer.ReviewedSlip{}, reviewed.ForViewer(nil))
		assert.Equal(t, analyzer.ReviewedSlip{}, reviewed.ForViewer([]db.Leg{}))
	})

	t.Run("disjoint or zero-id viewer subset returns zero ReviewedSlip", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, analyzer.ReviewedSlip{}, reviewed.ForViewer([]db.Leg{{ID: 99}}))
		assert.Equal(t, analyzer.ReviewedSlip{}, reviewed.ForViewer([]db.Leg{{ID: 0}}))
	})

	t.Run("empty reviewed slip returns zero ReviewedSlip", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, analyzer.ReviewedSlip{}, (analyzer.ReviewedSlip{}).ForViewer([]db.Leg{{ID: 1}}))
	})
}
