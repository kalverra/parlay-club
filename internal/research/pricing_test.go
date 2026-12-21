package research_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/research"
)

func TestBuildPricingMultiBookMedianAndSnapshotOrder(t *testing.T) {
	t.Parallel()

	line := 64.5
	game := db.Game{ID: "g1", HomeTeam: "CIN", AwayTeam: "BAL"}
	row := board.Row{
		GameID:     game.ID,
		Market:     "REC_YDS",
		Team:       "CIN",
		Side:       "OVER",
		PlayerID:   "p1",
		PlayerName: "Ja'Marr Chase",
		Line:       &line,
	}
	odds := []db.Odds{
		{
			GameID:     "g1",
			Book:       "DraftKings",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line,
			Price:      -110,
		},
		{
			GameID:     "g1",
			Book:       "DraftKings",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "UNDER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line,
			Price:      -110,
		},
		{
			GameID:     "g1",
			Book:       "FanDuel",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line,
			Price:      -102,
		},
		{
			GameID:     "g1",
			Book:       "FanDuel",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "UNDER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line,
			Price:      -118,
		},
		{
			GameID:     "g1",
			Book:       "BetMGM",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line,
			Price:      -115,
		},
	}

	// DraftKings as home book orders DK first in both Books and SnapshotBooks.
	dkHome := research.BuildPricing(odds, row, game, "DraftKings")
	assert.True(t, dkHome.HasPrices)
	assert.Equal(t, 3, dkHome.BookCount)
	assert.Equal(t, "DraftKings", dkHome.HomeBook)
	assert.Equal(t, -110, dkHome.HomeOdds)
	require.NotNil(t, dkHome.HomeLine)
	assert.InDelta(t, 64.5, *dkHome.HomeLine, 0.001)
	assert.Equal(t, "FanDuel", dkHome.BestBook)
	assert.Equal(t, -102, dkHome.BestOdds)
	assert.Equal(t, -110, dkHome.ConsensusOdds)
	require.NotNil(t, dkHome.ConsensusLine)
	assert.InDelta(t, 64.5, *dkHome.ConsensusLine, 0.001)
	assert.True(t, dkHome.HasDevig)
	assert.NotEmpty(t, dkHome.DevigEdge)
	assert.Contains(t, dkHome.DevigNote, "De-vig fair")
	require.Len(t, dkHome.SnapshotBooks, 2)
	assert.Equal(t, "DraftKings", dkHome.SnapshotBooks[0].Book)
	assert.Equal(t, "FanDuel", dkHome.SnapshotBooks[1].Book)
	assert.Equal(t, "DraftKings", dkHome.Books[0].Book)
	assert.True(t, dkHome.Books[0].Home)
	assert.Equal(t, "FanDuel", dkHome.Books[1].Book)
	assert.True(t, dkHome.Books[1].Best)

	// Default / FanDuel home book puts FanDuel first in SnapshotBooks.
	fdHome := research.BuildPricing(odds, row, game, "")
	require.Len(t, fdHome.SnapshotBooks, 2)
	assert.Equal(t, "FanDuel", fdHome.SnapshotBooks[0].Book)
	assert.Equal(t, "DraftKings", fdHome.SnapshotBooks[1].Book)
}

func TestBuildPricingExactLineFilteringAndNoMatch(t *testing.T) {
	t.Parallel()

	line60 := 60.5
	line70 := 70.5
	game := db.Game{ID: "g1", HomeTeam: "CIN", AwayTeam: "BAL"}
	row := board.Row{
		GameID:     game.ID,
		Market:     "REC_YDS",
		Team:       "CIN",
		Side:       "OVER",
		PlayerID:   "p1",
		PlayerName: "Ja'Marr Chase",
		Line:       &line60,
	}

	assert.False(t, research.BuildPricing(nil, row, game, "FanDuel").HasPrices)

	odds := []db.Odds{
		{
			GameID:     "g1",
			Book:       "DraftKings",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line60,
			Price:      -108,
		},
		{
			GameID:     "g1",
			Book:       "DraftKings",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line70,
			Price:      +140,
		},
		{
			GameID:     "g1",
			Book:       "FanDuel",
			MarketType: "REC_YDS",
			Team:       "CIN",
			Side:       "OVER",
			PlayerName: "Ja'Marr Chase",
			Line:       &line70,
			Price:      +135,
		},
	}

	pricing := research.BuildPricing(odds, row, game, "FanDuel")
	assert.True(t, pricing.HasPrices)
	assert.Equal(t, 2, pricing.BookCount)
	// Same-line pool restricts Consensus and Best to the 60.5 quote.
	assert.Equal(t, "DraftKings", pricing.BestBook)
	assert.Equal(t, -108, pricing.BestOdds)
	require.NotNil(t, pricing.ConsensusLine)
	assert.InDelta(t, 60.5, *pricing.ConsensusLine, 0.001)
}

func TestBuildPricingSpreadDevigEvenEdge(t *testing.T) {
	t.Parallel()

	homeLine := -3.5
	awayLine := 3.5
	game := db.Game{ID: "g1", HomeTeam: "BUF", AwayTeam: "MIA"}
	row := board.Row{
		GameID: game.ID,
		Market: "SPREAD",
		Team:   "BUF",
		Side:   "TEAM",
		Line:   &homeLine,
	}
	odds := []db.Odds{
		{GameID: "g1", Book: "FanDuel", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: &homeLine, Price: -110},
		{GameID: "g1", Book: "FanDuel", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: &awayLine, Price: -110},
	}

	pricing := research.BuildPricing(odds, row, game, "FanDuel")
	assert.True(t, pricing.HasDevig)
	assert.InDelta(t, 0.5, pricing.DevigFairProb, 0.001)
	assert.Equal(t, "-2.4%", pricing.DevigEdge)
	assert.Equal(t, "De-vig fair 50% at the best price", pricing.DevigNote)
}
