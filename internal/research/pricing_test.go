package research_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/research"
)

func gradePricingBet(odds []db.Odds, row board.Row, game db.Game) analyzer.LegReport {
	analyzed := analyzer.Game{
		ID:          game.ID,
		Sharp:       analyzer.BuildSharpBenchmarks(odds)[game.ID],
		SharpByLine: analyzer.BuildSharpLineBenchmarks(odds)[game.ID],
		Quotes:      analyzer.BuildMarketQuotes(odds)[game.ID],
	}
	return analyzer.GradeLeg(board.RowToAnalyzerLeg(row), analyzed, true)
}

func edgeText(hitProb, impliedProb float64) string {
	edge := hitProb - impliedProb
	if math.Abs(edge) < 0.001 {
		return "Even"
	}
	return fmt.Sprintf("%+.1f%%", edge*100)
}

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
		Odds:       -110,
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
	report := gradePricingBet(odds, row, game)
	require.True(t, report.EV.Valid)
	require.True(t, report.Hit.NoVig)

	// DraftKings as home book orders DK first in both Books and SnapshotBooks.
	dkHome := research.BuildPricing(odds, row, "DraftKings", report.Hit, report.EV.Valid)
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
	assert.InDelta(t, report.Hit.Prob, dkHome.DevigFairProb, 1e-12)
	assert.Equal(t, edgeText(report.Hit.Prob, parlay.ImpliedProb(-102)), dkHome.DevigEdge)
	assert.Contains(t, dkHome.DevigNote, "De-vig fair")
	require.Len(t, dkHome.SnapshotBooks, 2)
	assert.Equal(t, "DraftKings", dkHome.SnapshotBooks[0].Book)
	assert.Equal(t, "FanDuel", dkHome.SnapshotBooks[1].Book)
	assert.Equal(t, "DraftKings", dkHome.Books[0].Book)
	assert.True(t, dkHome.Books[0].Home)
	assert.Equal(t, "FanDuel", dkHome.Books[1].Book)
	assert.True(t, dkHome.Books[1].Best)

	// Default / FanDuel home book puts FanDuel first in SnapshotBooks.
	fdHome := research.BuildPricing(odds, row, "", report.Hit, report.EV.Valid)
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
		GameID:     "g1",
		Market:     "REC_YDS",
		Team:       "CIN",
		Side:       "OVER",
		PlayerID:   "p1",
		PlayerName: "Ja'Marr Chase",
		Line:       &line60,
		Odds:       -108,
	}

	emptyReport := gradePricingBet(nil, row, game)
	assert.False(t, research.BuildPricing(nil, row, "FanDuel", emptyReport.Hit, emptyReport.EV.Valid).HasPrices)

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
	report := gradePricingBet(odds, row, game)
	assert.False(t, report.EV.Valid)

	pricing := research.BuildPricing(odds, row, "FanDuel", report.Hit, report.EV.Valid)
	assert.True(t, pricing.HasPrices)
	assert.Equal(t, 2, pricing.BookCount)
	// Same-line pool restricts Consensus and Best to the 60.5 quote.
	assert.Equal(t, "DraftKings", pricing.BestBook)
	assert.Equal(t, -108, pricing.BestOdds)
	require.NotNil(t, pricing.ConsensusLine)
	assert.InDelta(t, 60.5, *pricing.ConsensusLine, 0.001)
	assert.False(t, pricing.HasDevig)
	assert.Empty(t, pricing.DevigEdge)
	assert.Empty(t, pricing.DevigNote)
}

func TestBuildPricingSpreadFairEdge(t *testing.T) {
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
		Odds:   -110,
	}
	odds := []db.Odds{
		{GameID: "g1", Book: "FanDuel", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: &homeLine, Price: -110},
		{GameID: "g1", Book: "FanDuel", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: &awayLine, Price: -110},
	}
	report := gradePricingBet(odds, row, game)
	require.Equal(t, analyzer.FairSourceTwoWay, report.EV.Source)
	require.True(t, report.EV.Valid)

	pricing := research.BuildPricing(odds, row, "FanDuel", report.Hit, report.EV.Valid)
	assert.True(t, pricing.HasDevig)
	assert.InDelta(t, 0.5, pricing.DevigFairProb, 0.001)
	assert.Equal(t, "-2.4%", pricing.DevigEdge)
	assert.Equal(t, "De-vig fair 50% at the best price", pricing.DevigNote)
}

func TestBuildPricingEdgeMatchesHitChanceAcrossMarketSources(t *testing.T) {
	t.Parallel()

	game := db.Game{ID: "g1", HomeTeam: "BUF", AwayTeam: "KC"}
	mkRow := func(odds int) board.Row {
		return board.Row{
			GameID: game.ID,
			Market: "ML",
			Team:   "BUF",
			Side:   "TEAM",
			Odds:   odds,
		}
	}
	quote := func(book, team string, price int) db.Odds {
		return db.Odds{
			GameID:     game.ID,
			Book:       book,
			MarketType: "ML",
			Team:       team,
			Side:       "TEAM",
			Price:      price,
		}
	}
	tests := []struct {
		name       string
		odds       []db.Odds
		row        board.Row
		wantSource analyzer.FairSource
	}{
		{
			name: "sharp beside consensus and two-way quotes",
			odds: []db.Odds{
				quote("pinnacle", "BUF", -160),
				quote("pinnacle", "KC", 140),
				quote("draftkings", "BUF", -140),
				quote("draftkings", "KC", 120),
				quote("fanduel", "BUF", -142),
				quote("fanduel", "KC", 122),
				quote("betmgm", "BUF", -138),
				quote("betmgm", "KC", 118),
			},
			row:        mkRow(-150),
			wantSource: analyzer.FairSourceSharp,
		},
		{
			name: "consensus",
			odds: []db.Odds{
				quote("draftkings", "BUF", -110),
				quote("draftkings", "KC", 100),
				quote("fanduel", "BUF", -110),
				quote("fanduel", "KC", 100),
				quote("betmgm", "BUF", -110),
				quote("betmgm", "KC", 100),
			},
			row:        mkRow(-110),
			wantSource: analyzer.FairSourceConsensus,
		},
		{
			name: "same-book two-way",
			odds: []db.Odds{
				quote("fanduel", "BUF", -110),
				quote("fanduel", "KC", -110),
			},
			row:        mkRow(-110),
			wantSource: analyzer.FairSourceTwoWay,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			report := gradePricingBet(tc.odds, tc.row, game)
			require.Equal(t, tc.wantSource, report.EV.Source)
			require.True(t, report.EV.Valid)
			require.True(t, report.Hit.NoVig)

			pricing := research.BuildPricing(tc.odds, tc.row, "", report.Hit, report.EV.Valid)
			require.True(t, pricing.HasDevig)
			assert.InDelta(t, report.Hit.Prob, pricing.DevigFairProb, 1e-12)
			assert.Equal(t, edgeText(report.Hit.Prob, parlay.ImpliedProb(pricing.BestOdds)), pricing.DevigEdge)
			expectedEdge := report.Hit.Prob - parlay.ImpliedProb(pricing.BestOdds)
			if math.Abs(expectedEdge) < 0.001 {
				assert.Equal(t, "Even", pricing.DevigEdge)
			} else {
				assert.Equal(t, fmt.Sprintf("%+.1f%%", expectedEdge*100), pricing.DevigEdge)
			}
		})
	}
}

func TestBuildPricingHidesEdgeWithoutMarketReference(t *testing.T) {
	t.Parallel()

	t.Run("one-way quote", func(t *testing.T) {
		t.Parallel()
		game := db.Game{ID: "g1", HomeTeam: "BUF", AwayTeam: "KC"}
		row := board.Row{
			GameID: game.ID,
			Market: "ML",
			Team:   "BUF",
			Side:   "TEAM",
			Odds:   -110,
		}
		odds := []db.Odds{
			{GameID: "g1", Book: "FanDuel", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -110},
		}
		report := gradePricingBet(odds, row, game)
		require.False(t, report.EV.Valid)
		pricing := research.BuildPricing(odds, row, "FanDuel", report.Hit, report.EV.Valid)
		assert.True(t, pricing.HasPrices)
		assert.False(t, pricing.HasDevig)
		assert.Empty(t, pricing.DevigEdge)
	})

	t.Run("one-way touchdown estimate is not a market reference", func(t *testing.T) {
		t.Parallel()
		game := db.Game{ID: "g1", HomeTeam: "BUF", AwayTeam: "KC"}
		row := board.Row{
			GameID:     game.ID,
			Market:     "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Odds:       200,
		}
		odds := []db.Odds{
			{
				GameID: "g1", Book: "FanDuel", MarketType: "ANYTIME_TD",
				Team: "BUF", PlayerName: "Josh Allen", Side: "YES", Price: 200,
			},
		}
		report := gradePricingBet(odds, row, game)
		require.True(t, report.Hit.NoVig)
		require.Equal(t, analyzer.FairSourceOneWayEst, report.EV.Source)
		require.False(t, report.EV.Valid)
		pricing := research.BuildPricing(odds, row, "FanDuel", report.Hit, report.EV.Valid)
		assert.True(t, pricing.HasPrices)
		assert.False(t, pricing.HasDevig)
		assert.Empty(t, pricing.DevigEdge)
	})

	t.Run("spreads on different lines are never paired", func(t *testing.T) {
		t.Parallel()
		homeLine := -3.5
		awayLine := 2.5
		game := db.Game{ID: "g1", HomeTeam: "BUF", AwayTeam: "MIA"}
		row := board.Row{
			GameID: game.ID,
			Market: "SPREAD",
			Team:   "BUF",
			Side:   "TEAM",
			Line:   &homeLine,
			Odds:   -110,
		}
		odds := []db.Odds{
			{
				GameID:     "g1",
				Book:       "FanDuel",
				MarketType: "SPREAD",
				Team:       "BUF",
				Side:       "TEAM",
				Line:       &homeLine,
				Price:      -110,
			},
			{
				GameID:     "g1",
				Book:       "FanDuel",
				MarketType: "SPREAD",
				Team:       "MIA",
				Side:       "TEAM",
				Line:       &awayLine,
				Price:      -110,
			},
			{
				GameID:     "g1",
				Book:       "DraftKings",
				MarketType: "SPREAD",
				Team:       "BUF",
				Side:       "TEAM",
				Line:       &homeLine,
				Price:      -108,
			},
			{
				GameID:     "g1",
				Book:       "DraftKings",
				MarketType: "SPREAD",
				Team:       "MIA",
				Side:       "TEAM",
				Line:       &awayLine,
				Price:      -112,
			},
		}
		report := gradePricingBet(odds, row, game)
		require.False(t, report.EV.Valid)
		pricing := research.BuildPricing(odds, row, "", report.Hit, report.EV.Valid)
		assert.True(t, pricing.HasPrices)
		assert.False(t, pricing.HasDevig)
		assert.Empty(t, pricing.DevigEdge)
	})
}
