package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestBuildMarketQuotesMediansHoldAndBookCount(t *testing.T) {
	t.Parallel()

	line3 := 3.0
	lineMinus3 := -3.0
	passLine := 265.5
	rows := []db.Odds{
		// Four traditional books quote the full spread two-way.
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &lineMinus3,
			Price:      -110,
		},
		{GameID: "g1", Book: "draftkings", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: &line3, Price: -110},
		{
			GameID:     "g1",
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &lineMinus3,
			Price:      -110,
		},
		{GameID: "g1", Book: "fanduel", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: &line3, Price: -110},
		{GameID: "g1", Book: "betmgm", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: &lineMinus3, Price: -110},
		{GameID: "g1", Book: "betmgm", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: &line3, Price: -110},
		{
			GameID:     "g1",
			Book:       "caesars",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &lineMinus3,
			Price:      -110,
		},
		{GameID: "g1", Book: "caesars", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: &line3, Price: -110},
		// A DFS price must not skew the median or the book count.
		{
			GameID:     "g1",
			Book:       "prizepicks",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &lineMinus3,
			Price:      5000,
		},
		// Three books quote a player prop two-way.
		{
			GameID:     "g2",
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       &passLine,
			Price:      -115,
		},
		{
			GameID:     "g2",
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       &passLine,
			Price:      -105,
		},
		{
			GameID:     "g2",
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       &passLine,
			Price:      -115,
		},
		{
			GameID:     "g2",
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       &passLine,
			Price:      -105,
		},
		{
			GameID:     "g2",
			Book:       "betmgm",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       &passLine,
			Price:      -115,
		},
		{
			GameID:     "g2",
			Book:       "betmgm",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       &passLine,
			Price:      -105,
		},
	}

	got := analyzer.BuildMarketQuotes(rows)
	require.Contains(t, got, "g1")
	require.Contains(t, got, "g2")

	spreadKey := analyzer.SharpLineKey{
		MarketType: "SPREAD", Team: "BUF", Side: "TEAM",
		HasLine: true,
	}
	spreadKey.LineScaled = int64(lineMinus3 * 1e6)
	spread := got["g1"][spreadKey]
	assert.InDelta(t, parlay.ImpliedProb(-110), spread.MedianImplied, 1e-12)
	assert.InDelta(t, 0.0476, spread.HoldPct, 0.0002)
	assert.Equal(t, 4, spread.BookCount)

	propKey := analyzer.SharpLineKey{
		MarketType: "PASS_YDS",
		Team:       "BUF",
		PlayerName: db.NormalizePlayerName("Josh Allen"),
		Side:       "OVER",
		HasLine:    true,
	}
	propKey.LineScaled = int64(passLine * 1e6)
	prop := got["g2"][propKey]
	assert.InDelta(t, parlay.ImpliedProb(-115), prop.MedianImplied, 1e-12)
	assert.InDelta(t, parlay.ImpliedProb(-115)+parlay.ImpliedProb(-105)-1, prop.HoldPct, 0.0002)
	assert.Equal(t, 3, prop.BookCount)
}

func TestBuildMarketQuotesOneSidedAndEmpty(t *testing.T) {
	t.Parallel()

	line := 45.5
	rows := []db.Odds{
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Keon Coleman",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
		},
		{
			GameID:     "g1",
			Book:       "fanduel",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Keon Coleman",
			Side:       "OVER",
			Line:       &line,
			Price:      -120,
		},
	}

	got := analyzer.BuildMarketQuotes(rows)
	require.Contains(t, got, "g1")
	key := analyzer.SharpLineKey{
		MarketType: "REC_YDS",
		Team:       "BUF",
		PlayerName: db.NormalizePlayerName("Keon Coleman"),
		Side:       "OVER",
		HasLine:    true,
	}
	key.LineScaled = int64(line * 1e6)
	quote := got["g1"][key]
	assert.Equal(t, 2, quote.BookCount)
	assert.InDelta(t, (parlay.ImpliedProb(-110)+parlay.ImpliedProb(-120))/2, quote.MedianImplied, 1e-12)
	assert.Zero(t, quote.HoldPct, "one-sided market has no two-way hold")

	assert.Nil(t, analyzer.BuildMarketQuotes(nil))
}

func TestBuildMarketQuotesGameLineShiftDoesNotBorrow(t *testing.T) {
	t.Parallel()

	lineMinus3 := -3.0
	lineMinus3Half := -3.5
	rows := []db.Odds{
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &lineMinus3,
			Price:      -110,
		},
		{
			GameID:     "g1",
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       &lineMinus3Half,
			Price:      100,
		},
	}

	got := analyzer.BuildMarketQuotes(rows)
	require.Contains(t, got, "g1")
	assert.Len(t, got["g1"], 2)
	for key := range got["g1"] {
		assert.Zero(t, got["g1"][key].HoldPct)
	}
}
