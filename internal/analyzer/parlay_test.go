package analyzer_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/tz"
)

func independentGames(legs []analyzer.Leg) map[string]analyzer.Game {
	games := make(map[string]analyzer.Game, len(legs))
	for _, leg := range legs {
		games[leg.GameID] = analyzer.Game{ID: leg.GameID}
	}
	return games
}

func TestReviewSlipBuildScoreCases(t *testing.T) {
	t.Parallel()

	t.Run("seven legs for a +280 ticket take the bloat charge", func(t *testing.T) {
		t.Parallel()

		legs := make([]analyzer.Leg, 7)
		for i := range legs {
			legs[i] = analyzer.Leg{
				ID:     int64(i + 1),
				GameID: gameID(i),
				Market: "ML",
				Team:   "BUF",
				Side:   "TEAM",
				Odds:   -476,
			}
		}
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		assert.True(t, review.Build.Scored)
		assert.True(t, review.Build.Bloat)
		assert.Equal(t, 52, review.Build.Score)
	})

	t.Run("four minus 110 legs across games take no bloat", func(t *testing.T) {
		t.Parallel()

		legs := make([]analyzer.Leg, 4)
		games := make(map[string]analyzer.Game, len(legs))
		for i := range legs {
			leg := analyzer.Leg{
				ID:     int64(i + 1),
				GameID: gameID(i),
				Market: "ML",
				Team:   "BUF",
				Side:   "TEAM",
				Odds:   -110,
			}
			legs[i] = leg
			games[leg.GameID] = withQuote(leg, parlay.ImpliedProb(-110), 0.045, 4)
		}
		review := analyzer.ReviewSlip(legs, games)

		assert.True(t, review.Build.Scored)
		assert.False(t, review.Build.Bloat)
		assert.Equal(t, 90, review.Build.Score)
	})

	t.Run("one unpriced leg leaves the rest scored", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110},
			{ID: 2, GameID: "g2", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110},
			{ID: 3, GameID: "g3", Market: "ML", Team: "BUF", Side: "TEAM", Odds: 0},
		}
		games := independentGames(legs)
		games["g1"] = withQuote(legs[0], parlay.ImpliedProb(-110), 0.045, 4)
		games["g2"] = withQuote(legs[1], parlay.ImpliedProb(-110), 0.045, 4)

		review := analyzer.ReviewSlip(legs, games)

		assert.True(t, review.Build.Scored)
		assert.Equal(t, 90, review.Build.Score)
		assert.Empty(t, review.Legs[2].Value.Tag)
	})

	t.Run("a red finding lowers the build score", func(t *testing.T) {
		t.Parallel()

		line := -7.5
		legs := []analyzer.Leg{
			{ID: 1, GameID: "buf-mia", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &line, Odds: -110},
			{ID: 2, GameID: "buf-mia", Market: "TOTAL", Side: "UNDER", Line: new(37.5), Odds: -110},
			{ID: 3, GameID: "g2", Market: "ML", Team: "DAL", Side: "TEAM", Odds: -110},
		}
		games := independentGames(legs)
		games["buf-mia"] = analyzer.Game{ID: "buf-mia", Home: "MIA", Away: "BUF"}

		review := analyzer.ReviewSlip(legs, games)

		require.NotEmpty(t, review.Lints)
		assert.True(t, review.Build.Scored)
		assert.Equal(t, 81, review.Build.Score)
	})

	t.Run("folded under contradiction lowers the build score once", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "buf-mia", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-7.5), Odds: -110},
			{ID: 2, GameID: "buf-mia", Market: "TOTAL", Side: "UNDER", Line: new(44.5), Odds: -110},
			{
				ID: 3, GameID: "buf-mia", Market: "PASS_YDS", Team: "BUF",
				PlayerID: "allen", PlayerName: "Josh Allen", Side: "OVER", Line: new(245.5), Odds: -110,
			},
			{
				ID: 4, GameID: "buf-mia", Market: "REC_YDS", Team: "BUF",
				PlayerID: "coleman", PlayerName: "Keon Coleman", Side: "OVER", Line: new(41.5), Odds: -110,
			},
		}
		games := map[string]analyzer.Game{
			"buf-mia": {ID: "buf-mia", Home: "MIA", Away: "BUF"},
		}

		review := analyzer.ReviewSlip(legs, games)

		assert.True(t, hasLint(review.Lints, "total_contradiction"))
		assert.False(t, hasLint(review.Lints, "fav_spread_under"))
		assert.Equal(t, 81, review.Build.Score)
	})
}

func gameID(i int) string {
	return fmt.Sprintf("g%d", i)
}

func TestReviewSlipPayoutShare(t *testing.T) {
	t.Parallel()

	legs := []analyzer.Leg{
		{ID: 1, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110},
		{ID: 2, GameID: "g2", Market: "ML", Team: "DAL", Side: "TEAM", Odds: 250},
	}
	review := analyzer.ReviewSlip(legs, independentGames(legs))

	require.Len(t, review.Legs, 2)
	for _, report := range review.Legs {
		assert.Positive(t, report.Hit.PayoutShare)
	}
	assert.InDelta(t, 1, review.Legs[0].Hit.PayoutShare+review.Legs[1].Hit.PayoutShare, 1e-12)
}

func TestPacingWindows(t *testing.T) {
	t.Parallel()

	kickoffs := []time.Time{
		time.Date(2026, time.November, 5, 20, 15, 0, 0, tz.Eastern), // Thursday
		time.Date(2026, time.November, 8, 9, 30, 0, 0, tz.Eastern),  // Sunday morning
		time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern),  // Sunday early
		time.Date(2026, time.November, 8, 16, 25, 0, 0, tz.Eastern), // Sunday late
		time.Date(2026, time.November, 8, 20, 20, 0, 0, tz.Eastern), // Sunday night
		time.Date(2026, time.November, 9, 20, 15, 0, 0, tz.Eastern), // Monday
	}
	review := slipWithKickoffs(kickoffs)

	labels := make([]string, len(review.Pacing.Slots))
	for i, slot := range review.Pacing.Slots {
		labels[i] = slot.Label
	}
	assert.Equal(t, []string{"TNF", "Intl", "Early", "Late", "SNF", "MNF"}, labels)
	assert.Equal(t, "1 TNF · 1 Intl · 1 Early · 1 Late · 1 SNF · 1 MNF", review.Pacing.Line)
}

func TestPacingWindowsAcrossDST(t *testing.T) {
	t.Parallel()

	before := slipWithKickoffs([]time.Time{time.Date(2026, time.October, 25, 13, 0, 0, 0, tz.Eastern)})
	after := slipWithKickoffs([]time.Time{time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern)})
	require.Len(t, before.Pacing.Slots, 1)
	require.Len(t, after.Pacing.Slots, 1)
	assert.Equal(t, "Early", before.Pacing.Slots[0].Label)
	assert.Equal(t, "Early", after.Pacing.Slots[0].Label)

	beforeUTC := slipWithKickoffs([]time.Time{time.Date(2026, time.October, 25, 17, 0, 0, 0, time.UTC)})
	afterUTC := slipWithKickoffs([]time.Time{time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC)})
	require.Len(t, beforeUTC.Pacing.Slots, 1)
	require.Len(t, afterUTC.Pacing.Slots, 1)
	assert.Equal(t, "Early", beforeUTC.Pacing.Slots[0].Label)
	assert.Equal(t, "Early", afterUTC.Pacing.Slots[0].Label)
}

func TestPacingNotes(t *testing.T) {
	t.Parallel()

	t.Run("a Monday leg with a Sunday slate", func(t *testing.T) {
		t.Parallel()

		review := slipWithKickoffs([]time.Time{
			time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern),
			time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern),
			time.Date(2026, time.November, 8, 16, 25, 0, 0, tz.Eastern),
			time.Date(2026, time.November, 9, 20, 15, 0, 0, tz.Eastern),
		})
		assert.Equal(t, "1 leg waits for Monday night. Long sweat.", review.Pacing.Note)
	})

	t.Run("all legs in the early window on an early-only slip has no note", func(t *testing.T) {
		t.Parallel()

		review := slipWithKickoffs([]time.Time{
			time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern),
			time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern),
			time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern),
		})
		assert.Empty(t, review.Pacing.Note)
	})

	t.Run("all legs in the early window on a multi-window slate", func(t *testing.T) {
		t.Parallel()

		early := time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern)
		late := time.Date(2026, time.November, 8, 16, 25, 0, 0, tz.Eastern)
		legs := []analyzer.Leg{
			{ID: 1, GameID: "g0", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110},
			{ID: 2, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110},
			{ID: 3, GameID: "g2", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110},
		}
		games := map[string]analyzer.Game{
			"g0": {ID: "g0", Kickoff: early},
			"g1": {ID: "g1", Kickoff: early},
			"g2": {ID: "g2", Kickoff: early},
			"g3": {ID: "g3", Kickoff: late},
		}
		review := analyzer.ReviewSlip(legs, games)
		assert.Equal(t, "All eggs in the 1 PM basket. Done by 4:30.", review.Pacing.Note)
	})

	t.Run("a spread-out Sunday slate has no note", func(t *testing.T) {
		t.Parallel()

		review := slipWithKickoffs([]time.Time{
			time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern),
			time.Date(2026, time.November, 8, 20, 20, 0, 0, tz.Eastern),
		})
		assert.Empty(t, review.Pacing.Note)
	})
}

func TestPacingNeverMovesBuildScore(t *testing.T) {
	t.Parallel()

	legs := []analyzer.Leg{
		{ID: 1, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110},
		{ID: 2, GameID: "g2", Market: "ML", Team: "DAL", Side: "TEAM", Odds: -110},
	}
	early := analyzer.ReviewSlip(legs, map[string]analyzer.Game{
		"g1": {ID: "g1", Kickoff: time.Date(2026, time.November, 8, 13, 0, 0, 0, tz.Eastern)},
		"g2": {ID: "g2", Kickoff: time.Date(2026, time.November, 9, 20, 15, 0, 0, tz.Eastern)},
	})
	late := analyzer.ReviewSlip(legs, map[string]analyzer.Game{
		"g1": {ID: "g1", Kickoff: time.Date(2026, time.November, 8, 20, 20, 0, 0, tz.Eastern)},
		"g2": {ID: "g2", Kickoff: time.Date(2026, time.November, 9, 20, 15, 0, 0, tz.Eastern)},
	})
	assert.NotEqual(t, early.Pacing.Line, late.Pacing.Line)
	assert.Equal(t, early.Build, late.Build)
}

func TestCatalogHasGuideAnchors(t *testing.T) {
	t.Parallel()

	anchors := make(map[string]bool)
	codes := make(map[string]bool)
	for _, entry := range analyzer.Catalog() {
		anchors[entry.Anchor] = true
		codes[entry.Code] = true
	}
	for _, anchor := range []string{"hit-chance", "value-grade", "ticket-cost", "sweat-pacing"} {
		assert.True(t, anchors[anchor], "missing anchor %s", anchor)
	}
	for _, code := range []string{
		"chalk_tax", "price_thin", "book_cut", "cut_same_game",
		"callout_conflict", "callout_rip_off", "callout_bloat",
	} {
		assert.True(t, codes[code], "missing code %s", code)
	}
	assert.True(t, anchors["lint-fav_spread_under"])
}

func slipWithKickoffs(kickoffs []time.Time) analyzer.SlipReview {
	legs := make([]analyzer.Leg, len(kickoffs))
	games := make(map[string]analyzer.Game, len(kickoffs))
	for i, kickoff := range kickoffs {
		game := fmt.Sprintf("g%d", i)
		legs[i] = analyzer.Leg{ID: int64(i + 1), GameID: game, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110}
		games[game] = analyzer.Game{ID: game, Kickoff: kickoff}
	}
	return analyzer.ReviewSlip(legs, games)
}
