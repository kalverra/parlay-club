package analyzer_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func addQuote(game analyzer.Game, leg analyzer.Leg, median, hold float64, books int) analyzer.Game {
	quoted := withQuote(leg, median, hold, books)
	if game.Quotes == nil {
		game.Quotes = make(map[analyzer.SharpLineKey]analyzer.MarketQuote)
	}
	maps.Copy(game.Quotes, quoted.Quotes)
	return game
}

func cutLeg(id int64, game string) analyzer.Leg {
	return analyzer.Leg{ID: id, GameID: game, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110}
}

func TestReviewSlipBookCutCases(t *testing.T) {
	t.Parallel()

	t.Run("every leg measured", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{cutLeg(1, "g1"), cutLeg(2, "g2"), cutLeg(3, "g3")}
		games := make(map[string]analyzer.Game, len(legs))
		for _, leg := range legs {
			games[leg.GameID] = withQuote(leg, parlay.ImpliedProb(-110), 0.06, 4)
		}
		review := analyzer.ReviewSlip(legs, games)

		assert.True(t, review.Cut.Has)
		assert.InDelta(t, 1-1.0/(1.06*1.06*1.06), review.Cut.Share, 1e-12)
		assert.Equal(t, 16, review.Cut.Dollars)
		assert.Equal(t, "Book keeps about $16 of every $100", review.Cut.Headline)
		assert.Equal(t, "Cut ~$16", review.Cut.Short)
		assert.Equal(t, "A single -110 bet: about $5", review.Cut.Compare)
		assert.Empty(t, review.Cut.Notes)
		require.Len(t, review.Cut.Costly, 3)
		assert.Equal(t, []int64{1, 2, 3}, []int64{
			review.Cut.Costly[0].LegID, review.Cut.Costly[1].LegID, review.Cut.Costly[2].LegID,
		})
		for _, report := range review.Legs {
			assert.True(t, report.Cut.Known)
			assert.False(t, report.Cut.Guessed)
			assert.Positive(t, report.Cut.Share)
		}
		assert.InDelta(t, review.Cut.Share, analyzer.TicketHoldPct(legs, review.Legs, games), 1e-12)
	})

	t.Run("guessed holds carry a plural note", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{cutLeg(1, "g1"), cutLeg(2, "g2")}
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		assert.True(t, review.Cut.Has)
		assert.InDelta(t, 1-1.0/(1.045*1.045), review.Cut.Share, 1e-12)
		assert.Equal(t, "Book keeps about $8 of every $100", review.Cut.Headline)
		assert.Equal(t, []string{"2 legs use a typical cut because no book showed both sides."}, review.Cut.Notes)
		for _, report := range review.Legs {
			assert.True(t, report.Cut.Known)
			assert.True(t, report.Cut.Guessed)
		}
	})

	t.Run("one guessed leg uses the singular note", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{cutLeg(1, "g1"), cutLeg(2, "g2")}
		games := independentGames(legs)
		games["g1"] = withQuote(legs[0], parlay.ImpliedProb(-110), 0.045, 4)
		review := analyzer.ReviewSlip(legs, games)

		assert.Equal(t, []string{"1 leg uses a typical cut because no book showed both sides."}, review.Cut.Notes)
		assert.False(t, review.Legs[0].Cut.Guessed)
		assert.True(t, review.Legs[1].Cut.Guessed)
	})

	t.Run("a priced leg we cannot price is left out with a note and an unpriced leg is silent", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			cutLeg(1, "g1"),
			{ID: 2, GameID: "g2", Market: "OTHER", Side: "OVER", Odds: -110},
			{ID: 3, GameID: "g3", Market: "ML", Team: "BUF", Side: "TEAM", Odds: 0},
		}
		games := independentGames(legs)
		games["g1"] = withQuote(legs[0], parlay.ImpliedProb(-110), 0.045, 4)
		review := analyzer.ReviewSlip(legs, games)

		assert.True(t, review.Cut.Has)
		assert.InDelta(t, 1-1.0/1.045, review.Cut.Share, 1e-12)
		assert.Equal(t, "Book keeps about $4 of every $100", review.Cut.Headline)
		assert.Equal(t, []string{"Not counting 1 leg we can't price."}, review.Cut.Notes)
		assert.False(t, review.Legs[1].Cut.Known)
		assert.False(t, review.Legs[2].Cut.Known)
	})

	t.Run("several skipped legs use the plural note", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			cutLeg(1, "g1"),
			{ID: 2, GameID: "g2", Market: "OTHER", Side: "OVER", Odds: -110},
			{ID: 3, GameID: "g3", Market: "OTHER", Side: "OVER", Odds: 120},
		}
		games := independentGames(legs)
		games["g1"] = withQuote(legs[0], parlay.ImpliedProb(-110), 0.045, 4)
		review := analyzer.ReviewSlip(legs, games)

		assert.Equal(t, []string{"Not counting 2 legs we can't price."}, review.Cut.Notes)
	})

	t.Run("two legs in one game add the same-game note", func(t *testing.T) {
		t.Parallel()

		line := 40.0
		legs := []analyzer.Leg{
			cutLeg(1, "g1"),
			{ID: 2, GameID: "g1", Market: "TOTAL", Side: "UNDER", Line: &line, Odds: -110},
		}
		game := withQuote(legs[0], parlay.ImpliedProb(-110), 0.045, 4)
		game = addQuote(game, legs[1], parlay.ImpliedProb(-110), 0.045, 4)
		games := map[string]analyzer.Game{"g1": game}
		review := analyzer.ReviewSlip(legs, games)

		assert.Equal(t, []string{
			"Books pay less on same-game combos, so the real cut is probably higher.",
		}, review.Cut.Notes)
	})

	t.Run("a cut that rounds below a dollar never says the ticket beats the book", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{cutLeg(1, "g1")}
		games := map[string]analyzer.Game{
			"g1": withQuote(legs[0], parlay.ImpliedProb(-110), 0.004, 4),
		}
		review := analyzer.ReviewSlip(legs, games)

		assert.True(t, review.Cut.Has)
		assert.Positive(t, review.Cut.Share)
		assert.Zero(t, review.Cut.Dollars)
		assert.Equal(t, "Book keeps less than $1 of every $100", review.Cut.Headline)
		assert.Equal(t, "Cut <$1", review.Cut.Short)
		assert.InDelta(t, review.Cut.Share, analyzer.TicketHoldPct(legs, review.Legs, games), 1e-12)
	})

	t.Run("a negative raw cut floors to zero and still leaves TicketHoldPct negative", func(t *testing.T) {
		t.Parallel()

		leg := analyzer.Leg{
			ID: 1, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: 200,
		}
		legs := []analyzer.Leg{leg}
		game := withQuote(leg, parlay.ImpliedProb(200), 0.045, 4)
		game.Sharp = map[analyzer.SharpKey]analyzer.SharpQuote{
			{MarketType: "ML", Team: "BUF", Side: "TEAM"}: {FairProb: 0.9, Tier: 1, BookCount: 4},
		}
		games := map[string]analyzer.Game{"g1": game}
		review := analyzer.ReviewSlip(legs, games)

		raw := 1 - 2.7
		assert.InDelta(t, raw, analyzer.TicketHoldPct(legs, review.Legs, games), 1e-12)
		assert.Less(t, review.Legs[0].Cut.Share, 0.0)
		assert.True(t, review.Cut.Has)
		assert.Zero(t, review.Cut.Share)
		assert.Zero(t, review.Cut.Dollars)
		assert.Empty(t, review.Cut.Costly)
		assert.Equal(t, "Book keeps less than $1 of every $100", review.Cut.Headline)
		assert.Equal(t, "Cut <$1", review.Cut.Short)
	})

	t.Run("no known leg hides the cut", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "g1", Market: "OTHER", Side: "OVER", Odds: -110},
			{ID: 2, GameID: "g2", Market: "ML", Team: "BUF", Side: "TEAM", Odds: 0},
		}
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		assert.Equal(t, analyzer.BookCut{}, review.Cut)
	})

	t.Run("a market with no baseline hold still counts when it has a sharp fair reference", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "g1", Market: "OTHER", Team: "BUF", Side: "OVER", Odds: -110},
		}
		games := map[string]analyzer.Game{
			"g1": {
				ID: "g1",
				Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
					{MarketType: "OTHER", Team: "BUF", Side: "OVER"}: {
						FairProb: 0.5, Tier: 1, BookCount: 4,
					},
				},
			},
		}
		review := analyzer.ReviewSlip(legs, games)

		require.Len(t, review.Legs, 1)
		assert.True(t, review.Cut.Has)
		assert.True(t, review.Legs[0].Cut.Known)
		assert.False(t, review.Legs[0].Cut.Guessed)
		assert.Empty(t, review.Cut.Notes)
		assert.InDelta(t, 1-0.5*parlay.AmericanToDecimal(-110), review.Cut.Share, 1e-12)
		assert.InDelta(t, review.Cut.Share, analyzer.TicketHoldPct(legs, review.Legs, games), 1e-12)
	})

	t.Run("costliest legs sort by share, keep slip order on ties, and cap at three", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "g1", Market: "ML", Team: "AAA", Side: "TEAM", Odds: -110},
			{ID: 2, GameID: "g2", Market: "ML", Team: "BBB", Side: "TEAM", Odds: -110},
			{ID: 3, GameID: "g3", Market: "ML", Team: "CCC", Side: "TEAM", Odds: -110},
			{ID: 4, GameID: "g4", Market: "ML", Team: "DDD", Side: "TEAM", Odds: -110},
		}
		holds := []float64{0.05, 0.20, 0.10, 0.10}
		games := make(map[string]analyzer.Game, len(legs))
		for i, leg := range legs {
			games[leg.GameID] = withQuote(leg, parlay.ImpliedProb(-110), holds[i], 4)
		}
		review := analyzer.ReviewSlip(legs, games)

		require.Len(t, review.Cut.Costly, 3)
		assert.Equal(t, int64(2), review.Cut.Costly[0].LegID)
		assert.Equal(t, int64(3), review.Cut.Costly[1].LegID)
		assert.Equal(t, int64(4), review.Cut.Costly[2].LegID)
		assert.Equal(t, "BBB ML", review.Cut.Costly[0].Label)
		assert.InDelta(t, 0.20/1.20, review.Cut.Costly[0].Share, 1e-12)
		assert.GreaterOrEqual(t, review.Cut.Costly[0].Share, review.Cut.Costly[1].Share)
		assert.GreaterOrEqual(t, review.Cut.Costly[1].Share, review.Cut.Costly[2].Share)
	})

	t.Run("mixed ticket equals TicketHoldPct before the floor", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			cutLeg(1, "g1"),
			cutLeg(2, "g2"),
			{ID: 3, GameID: "g3", Market: "OTHER", Side: "OVER", Odds: -110},
			{ID: 4, GameID: "g4", Market: "ML", Team: "BUF", Side: "TEAM", Odds: 0},
		}
		games := independentGames(legs)
		games["g1"] = withQuote(legs[0], parlay.ImpliedProb(-110), 0.06, 4)
		review := analyzer.ReviewSlip(legs, games)

		want := 1 - (1/1.06)*(1/1.045)
		assert.InDelta(t, want, review.Cut.Share, 1e-12)
		assert.InDelta(t, want, analyzer.TicketHoldPct(legs, review.Legs, games), 1e-12)
		assert.Equal(t, []string{
			"1 leg uses a typical cut because no book showed both sides.",
			"Not counting 1 leg we can't price.",
		}, review.Cut.Notes)
	})
}

func TestReviewSlipCalloutOrder(t *testing.T) {
	t.Parallel()

	t.Run("a clean slip has no callout", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{cutLeg(1, "g1"), cutLeg(2, "g2")}
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		assert.Equal(t, analyzer.Callout{}, review.Callout)
	})

	t.Run("a Red finding alone becomes the conflict callout", func(t *testing.T) {
		t.Parallel()

		legs, games := dogMoneylineSlip(-110)
		review := analyzer.ReviewSlip(legs, games)

		require.NotEqual(t, analyzer.Callout{}, review.Callout)
		assert.Equal(t, analyzer.CalloutConflict, review.Callout.Code)
		assert.Equal(t, "Needs a narrow win", review.Callout.Short)
		assert.Equal(t, "Dog points and the favorite's moneyline", review.Callout.Title)
		assert.Contains(
			t,
			review.Callout.Detail,
			"The underdog needs a close game, but the favorite moneyline needs a win.",
		)
		assert.Contains(t, review.Callout.Detail, "Pick one side of the game.")
		assert.Equal(t, []int64{1, 2}, review.Callout.LegIDs)
	})

	t.Run("a Rip Off leg alone becomes the rip off callout", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -500},
		}
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		assert.Equal(t, analyzer.CalloutRipOff, review.Callout.Code)
		assert.Equal(t, "Overpriced leg", review.Callout.Short)
		assert.Equal(t, "BUF ML", review.Callout.Title)
		assert.Equal(t, review.Legs[0].Value.Verdict, review.Callout.Detail)
		assert.Equal(t, []int64{1}, review.Callout.LegIDs)
	})

	t.Run("several Rip Off legs pick the lowest score and count the rest", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "g1", Market: "ML", Team: "AAA", Side: "TEAM", Odds: -251},
			{ID: 2, GameID: "g2", Market: "ML", Team: "BBB", Side: "TEAM", Odds: -500},
			{ID: 3, GameID: "g3", Market: "ML", Team: "CCC", Side: "TEAM", Odds: -500},
		}
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		require.Equal(t, analyzer.CalloutRipOff, review.Callout.Code)
		// Leg 2 and 3 tie on score, so slip order picks leg 2.
		assert.Equal(t, []int64{2}, review.Callout.LegIDs)
		assert.Equal(t, "BBB ML", review.Callout.Title)
		assert.Contains(t, review.Callout.Detail, review.Legs[1].Value.Verdict)
		assert.Contains(t, review.Callout.Detail, "2 other legs are also overpriced.")
	})

	t.Run("two Rip Off legs use the singular other count", func(t *testing.T) {
		t.Parallel()

		legs := []analyzer.Leg{
			{ID: 1, GameID: "g1", Market: "ML", Team: "AAA", Side: "TEAM", Odds: -500},
			{ID: 2, GameID: "g2", Market: "ML", Team: "BBB", Side: "TEAM", Odds: -500},
		}
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		assert.Equal(t, []int64{1}, review.Callout.LegIDs)
		assert.Contains(t, review.Callout.Detail, "1 other leg is also overpriced.")
	})

	t.Run("bloat alone becomes the bloat callout", func(t *testing.T) {
		t.Parallel()

		legs := bloatLegs(7)
		review := analyzer.ReviewSlip(legs, independentGames(legs))

		assert.Equal(t, analyzer.CalloutBloat, review.Callout.Code)
		assert.Equal(t, "Long build, thin pay", review.Callout.Short)
		assert.Equal(t, "Long build, thin payout", review.Callout.Title)
		assert.Equal(t, "7 legs for 17.1×. That pays like 9 standard legs. Trim a leg.", review.Callout.Detail)
		require.Len(t, review.Callout.LegIDs, 7)
		assert.Equal(t, int64(1), review.Callout.LegIDs[0])
		assert.Equal(t, int64(7), review.Callout.LegIDs[6])
	})

	t.Run("a Red finding beats a Rip Off leg", func(t *testing.T) {
		t.Parallel()

		legs, games := dogMoneylineSlip(-110)
		legs = append(legs, analyzer.Leg{
			ID: 3, GameID: "g2", Market: "ML", Team: "DAL", Side: "TEAM", Odds: -500,
		})
		games["g2"] = analyzer.Game{ID: "g2"}
		review := analyzer.ReviewSlip(legs, games)

		assert.Equal(t, analyzer.CalloutConflict, review.Callout.Code)
		assert.Equal(t, []int64{1, 2}, review.Callout.LegIDs)
	})

	t.Run("a Red finding beats bloat", func(t *testing.T) {
		t.Parallel()

		legs, games := dogMoneylineSlip(-200)
		for i := 3; i <= 7; i++ {
			id := int64(i)
			legs = append(legs, analyzer.Leg{
				ID: id, GameID: gameID(i), Market: "ML", Team: "DAL", Side: "TEAM", Odds: -200,
			})
			games[gameID(i)] = analyzer.Game{ID: gameID(i)}
		}
		review := analyzer.ReviewSlip(legs, games)

		assert.Equal(t, analyzer.CalloutConflict, review.Callout.Code)
	})

	t.Run("a Rip Off leg beats bloat", func(t *testing.T) {
		t.Parallel()

		legs := bloatLegs(7)
		games := independentGames(legs)
		games["g1"] = withQuote(legs[0], parlay.ImpliedProb(-200), 0.15, 4)
		review := analyzer.ReviewSlip(legs, games)

		require.Equal(t, analyzer.PriceTagRipOff, review.Legs[0].Value.Tag)
		assert.Equal(t, analyzer.CalloutRipOff, review.Callout.Code)
		assert.Equal(t, []int64{1}, review.Callout.LegIDs)
	})
}

func dogMoneylineSlip(odds int) ([]analyzer.Leg, map[string]analyzer.Game) {
	line := 3.0
	legs := []analyzer.Leg{
		{
			ID: 1, GameID: "g1", Market: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: &line, Odds: odds,
		},
		{
			ID: 2, GameID: "g1", Market: "ML", Team: "MIA",
			Side: "TEAM", Odds: odds,
		},
	}
	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "MIA", Away: "BUF"},
	}
	return legs, games
}

func bloatLegs(count int) []analyzer.Leg {
	legs := make([]analyzer.Leg, count)
	for i := range legs {
		legs[i] = analyzer.Leg{
			ID: int64(i + 1), GameID: gameID(i + 1), Market: "ML",
			Team: "BUF", Side: "TEAM", Odds: -200,
		}
	}
	return legs
}

func TestForViewerRebuildsCutAndCallout(t *testing.T) {
	t.Parallel()

	redLegs, redGames := dogMoneylineSlip(-110)
	legs := append([]analyzer.Leg{}, redLegs...)
	legs = append(legs, analyzer.Leg{
		ID: 3, GameID: "g2", Market: "ML", Team: "DAL", Side: "TEAM", Odds: -500,
	})
	games := map[string]analyzer.Game{"g1": redGames["g1"], "g2": {ID: "g2"}}
	whole := analyzer.ReviewSlip(legs, games)
	reviewed := analyzer.ReviewedSlip{Legs: legs, Review: whole}

	require.Equal(t, analyzer.CalloutConflict, whole.Callout.Code)
	require.Len(t, whole.Legs, 3)

	t.Run("viewer gets only their reports, cut, and callout", func(t *testing.T) {
		t.Parallel()

		alice := reviewed.ForViewer([]db.Leg{{ID: 1}, {ID: 2}})
		require.Len(t, alice.Review.Legs, 2)
		assert.Equal(t, int64(1), alice.Review.Legs[0].LegID)
		assert.Equal(t, int64(2), alice.Review.Legs[1].LegID)
		assert.Equal(t, whole.Legs[0].Cut, alice.Review.Legs[0].Cut)
		assert.Equal(t, whole.Legs[1].Cut, alice.Review.Legs[1].Cut)
		assert.Equal(t, analyzer.CalloutConflict, alice.Review.Callout.Code)
		assert.Equal(t, []int64{1, 2}, alice.Review.Callout.LegIDs)

		wantShare := 1 - (1-alice.Review.Legs[0].Cut.Share)*(1-alice.Review.Legs[1].Cut.Share)
		assert.InDelta(t, wantShare, alice.Review.Cut.Share, 1e-12)
		assert.NotEqual(t, whole.Cut.Share, alice.Review.Cut.Share)
	})

	t.Run("a viewer never gets a teammate Rip Off callout or cut", func(t *testing.T) {
		t.Parallel()

		bob := reviewed.ForViewer([]db.Leg{{ID: 3}})
		require.Len(t, bob.Review.Legs, 1)
		assert.Equal(t, int64(3), bob.Review.Legs[0].LegID)
		assert.Equal(t, analyzer.CalloutRipOff, bob.Review.Callout.Code)
		assert.Equal(t, []int64{3}, bob.Review.Callout.LegIDs)
		assert.Empty(t, bob.Review.Lints)
		assert.InDelta(t, bob.Review.Legs[0].Cut.Share, bob.Review.Cut.Share, 1e-12)
	})

	t.Run("a viewer with no legs gets no cut and no callout", func(t *testing.T) {
		t.Parallel()

		for _, viewerLegs := range [][]db.Leg{nil, {}, {{ID: 99}}, {{ID: 0}}} {
			got := reviewed.ForViewer(viewerLegs)
			assert.Equal(t, analyzer.ReviewedSlip{}, got)
		}
	})

	t.Run("a viewer with both legs matches the whole slip", func(t *testing.T) {
		t.Parallel()

		both := reviewed.ForViewer([]db.Leg{{ID: 3}, {ID: 2}, {ID: 1}})
		require.Len(t, both.Review.Legs, 3)
		assert.Equal(t, whole.Cut, both.Review.Cut)
		assert.Equal(t, whole.Callout, both.Review.Callout)
	})

	t.Run("reports pair by leg ID even when the report slice is reordered", func(t *testing.T) {
		t.Parallel()

		shuffled := whole
		shuffled.Legs = []analyzer.LegReport{whole.Legs[2], whole.Legs[0], whole.Legs[1]}
		reordered := analyzer.ReviewedSlip{Legs: legs, Review: shuffled}

		alice := reordered.ForViewer([]db.Leg{{ID: 1}, {ID: 2}})
		require.Len(t, alice.Review.Legs, 2)
		assert.Equal(t, int64(1), alice.Review.Legs[0].LegID)
		assert.Equal(t, int64(2), alice.Review.Legs[1].LegID)
		assert.Equal(t, whole.Legs[0].Cut, alice.Review.Legs[0].Cut)
		assert.Equal(t, whole.Legs[1].Cut, alice.Review.Legs[1].Cut)
	})

	t.Run("a mismatched report slice yields the zero slip", func(t *testing.T) {
		t.Parallel()

		short := whole
		short.Legs = whole.Legs[:2]
		got := analyzer.ReviewedSlip{Legs: legs, Review: short}.ForViewer([]db.Leg{{ID: 1}})
		assert.Equal(t, analyzer.ReviewedSlip{}, got)
	})

	t.Run("a ticket drops findings that name another player's leg", func(t *testing.T) {
		t.Parallel()

		cross := whole
		cross.Lints = append(append([]analyzer.LintFinding{}, whole.Lints...), analyzer.LintFinding{
			Code:     "cross_ticket",
			Severity: analyzer.LintRed,
			Title:    "Cross-ticket conflict",
			Detail:   "Names both players.",
			LegIDs:   []int64{1, 3},
		})
		reviewed := analyzer.ReviewedSlip{Legs: legs, Review: cross}

		alice := reviewed.ForTicket([]db.Leg{{ID: 1}, {ID: 2}})
		require.Len(t, alice.Review.Lints, 2)
		for _, lint := range alice.Review.Lints {
			assert.NotEqual(t, "cross_ticket", lint.Code)
		}
		assert.Equal(t, []int64{1, 2}, alice.Review.Callout.LegIDs)
		assert.NotContains(t, alice.Review.Callout.Detail, "Names both players.")
	})
}

func TestCalloutCopyNeverLectures(t *testing.T) {
	t.Parallel()

	legs := bloatLegs(7)
	review := analyzer.ReviewSlip(legs, independentGames(legs))
	require.NotEmpty(t, review.Callout.Detail)
	for _, text := range []string{
		review.Callout.Short, review.Callout.Title, review.Callout.Detail,
		review.Cut.Headline, review.Cut.Short,
	} {
		assert.NotEmpty(t, strings.TrimSpace(text))
		lower := strings.ToLower(text)
		assert.NotContains(t, lower, "let it ride")
		assert.NotContains(t, lower, "grade")
	}
}
