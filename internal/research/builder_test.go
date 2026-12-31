package research

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

func sharpGameWithQuote(
	id, home, away string,
	kickoff time.Time,
	odds []db.Odds,
) analyzer.Game {
	sharpByLine := analyzer.BuildSharpLineBenchmarks(odds)
	quotes := analyzer.BuildMarketQuotes(odds)
	return analyzer.Game{
		ID:          id,
		Home:        home,
		Away:        away,
		Kickoff:     kickoff,
		SharpByLine: sharpByLine[id],
		Quotes:      quotes[id],
	}
}

func TestBuildBestFitsRanksCrossGameAndStrictEVFirst(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	early := now.Add(5 * time.Hour)
	late := now.Add(8 * time.Hour)

	g1Odds := []db.Odds{
		{
			GameID: "g1", Book: "pinnacle", MarketType: market.Spread,
			Team: "BUF", Side: "TEAM", Line: new(-3.5), Price: -105,
		},
		{
			GameID: "g1", Book: "pinnacle", MarketType: market.Spread,
			Team: "KC", Side: "TEAM", Line: new(3.5), Price: -115,
		},
		{
			GameID: "g1", Book: "pinnacle", MarketType: market.Total,
			Side: "OVER", Line: new(47.5), Price: -140,
		},
		{
			GameID: "g1", Book: "pinnacle", MarketType: market.Total,
			Side: "UNDER", Line: new(47.5), Price: 120,
		},
		{
			GameID: "g1", Book: "draftkings", MarketType: market.Total,
			Side: "OVER", Line: new(47.5), Price: -105,
		},
		{
			GameID: "g1", Book: "fanduel", MarketType: market.Total,
			Side: "OVER", Line: new(47.5), Price: -110,
		},
		{
			GameID: "g1", Book: "betmgm", MarketType: market.Total,
			Side: "OVER", Line: new(47.5), Price: -110,
		},
	}
	g2Odds := []db.Odds{
		// Fair prob for SF -3.5 is ~50% (+100); offered at +115 gives strong +EV.
		{
			GameID: "g2", Book: "pinnacle", MarketType: market.Spread,
			Team: "SF", Side: "TEAM", Line: new(-3.5), Price: -104,
		},
		{
			GameID: "g2", Book: "pinnacle", MarketType: market.Spread,
			Team: "LAR", Side: "TEAM", Line: new(3.5), Price: -104,
		},
		{
			GameID: "g2", Book: "draftkings", MarketType: market.Spread,
			Team: "SF", Side: "TEAM", Line: new(-3.5), Price: 115,
		},
		{
			GameID: "g2", Book: "fanduel", MarketType: market.Spread,
			Team: "SF", Side: "TEAM", Line: new(-3.5), Price: 100,
		},
		{
			GameID: "g2", Book: "betmgm", MarketType: market.Spread,
			Team: "SF", Side: "TEAM", Line: new(-3.5), Price: 100,
		},
	}
	g3Odds := []db.Odds{
		// No +EV on DAL -3.5, low-vig market.
		{
			GameID: "g3", Book: "pinnacle", MarketType: market.Spread,
			Team: "DAL", Side: "TEAM", Line: new(-3.5), Price: -105,
		},
		{
			GameID: "g3", Book: "pinnacle", MarketType: market.Spread,
			Team: "NYG", Side: "TEAM", Line: new(3.5), Price: -105,
		},
		{
			GameID: "g3", Book: "draftkings", MarketType: market.Spread,
			Team: "DAL", Side: "TEAM", Line: new(-3.5), Price: -110,
		},
		{
			GameID: "g3", Book: "fanduel", MarketType: market.Spread,
			Team: "DAL", Side: "TEAM", Line: new(-3.5), Price: -110,
		},
		{
			GameID: "g3", Book: "betmgm", MarketType: market.Spread,
			Team: "DAL", Side: "TEAM", Line: new(-3.5), Price: -110,
		},
	}

	games := map[string]analyzer.Game{
		"g1": sharpGameWithQuote("g1", "BUF", "KC", early, g1Odds),
		"g2": sharpGameWithQuote("g2", "SF", "LAR", late, g2Odds),
		"g3": sharpGameWithQuote("g3", "DAL", "NYG", late, g3Odds),
	}

	slipLegs := []analyzer.Leg{
		{
			ID: 1, GameID: "g1", Market: market.Spread,
			Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -105,
		},
	}

	rows := []board.Row{
		// Same game as active slip, even with +EV, should trail cross-game plays.
		{
			GameID: "g1", Market: market.Total, Side: "OVER",
			Line: new(47.5), Odds: -105, Kickoff: early,
		},
		// Already on slip: must be excluded.
		{
			GameID: "g1", Market: market.Spread, Team: "BUF", Side: "TEAM",
			Line: new(-3.5), Odds: -105, Kickoff: early,
		},
		// Cross-game +EV play: must rank #1.
		{
			GameID: "g2", Market: market.Spread, Team: "SF", Side: "TEAM",
			Line: new(-3.5), Odds: 115, Kickoff: late,
		},
		// Cross-game non-+EV play: must rank #2 (ahead of same-game g1 total).
		{
			GameID: "g3", Market: market.Spread, Team: "DAL", Side: "TEAM",
			Line: new(-3.5), Odds: -110, Kickoff: late,
		},
		// ATD one-way estimate: must NEVER show +EV.
		{
			GameID: "g3", Market: market.AnytimeTD, Team: "DAL",
			PlayerID: "p1", PlayerName: "CeeDee Lamb",
			Side: "YES", Odds: 120, Kickoff: late,
		},
	}

	res := BuildBestFits(BestFitsInput{
		Rows:     rows,
		Games:    games,
		SlipLegs: slipLegs,
		Now:      now,
	})

	require.Len(t, res.Cards, 4)
	assert.True(t, res.HasPositiveEV)
	assert.Equal(t, 2, res.EVCount)
	assert.Equal(t, 3, res.GameLinesCount)
	assert.Equal(t, 1, res.PropsCount)

	// Cross-game +EV ranks first.
	assert.Equal(t, "g2", res.Cards[0].Row.GameID)
	assert.True(t, res.Cards[0].CrossGame)
	assert.True(t, res.Cards[0].Price.PositiveEV)
	assert.Equal(t, "+EV", res.Cards[0].Price.PriceLabel)
	assert.True(t, res.Cards[0].Price.HasSpectrum)
	assert.Contains(t, res.Cards[0].Impact.Text, "Different game from your other legs")
	assert.Contains(t, res.Cards[0].Impact.Text, "Book's cut goes from about $")
	assert.NotContains(t, res.Cards[0].Impact.Text, "Grade")

	// Cross-game non-+EV ranks ahead of same-game +EV.
	assert.Equal(t, "g3", res.Cards[1].Row.GameID)
	assert.Equal(t, market.AnytimeTD, res.Cards[1].Row.Market)
	assert.False(t, res.Cards[1].Price.PositiveEV)
	assert.NotEqual(t, "+EV", res.Cards[1].Price.PriceLabel)

	// One-way ATD never claims +EV.
	for _, c := range res.Cards {
		if c.Row.Market == market.AnytimeTD {
			assert.False(t, c.Price.PositiveEV)
			assert.Equal(t, analyzer.FairSourceOneWayEst, c.Price.EVSource)
			assert.NotEqual(t, "+EV", c.Price.PriceLabel)
		}
	}

	// Same-game card lands last with SGP tax warning.
	last := res.Cards[len(res.Cards)-1]
	assert.Equal(t, "g1", last.Row.GameID)
	assert.True(t, last.SameGame)
	assert.Contains(t, last.Impact.Text, "the book trims the payout")
}

func TestBuildBestFitsVisualProofsAndHonestNonEV(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(5 * time.Hour)

	games := map[string]analyzer.Game{
		"g1": {
			ID:      "g1",
			Home:    "CIN",
			Away:    "BAL",
			Kickoff: kickoff,
			AwayEPA: &analyzer.TeamDefenseProfile{
				DefPassEPAAllowedRank: 29,
			},
			Injuries: map[string][]analyzer.Injury{
				"CIN": {
					{AthleteID: "higgins", FullName: "Tee Higgins", Position: "WR", Status: "Out"},
				},
			},
		},
	}

	stats := map[string]analyzer.PlayerStats{
		"chase": {
			Position: "WR",
			Games: map[string][]float64{
				// Most recent first: 95, 78, 88, 62, 104
				market.RecYds: {95, 78, 88, 62, 104},
			},
			Usage: &analyzer.PlayerUsage{Last3WOPR: 0.62},
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				RecYds:      72,
				ExpRecYds:   88,
			},
		},
	}

	rows := []board.Row{
		{
			GameID:     "g1",
			Market:     market.RecYds,
			Team:       "CIN",
			PlayerID:   "chase",
			PlayerName: "Ja'Marr Chase",
			Position:   "WR",
			Side:       "OVER",
			Line:       new(74.5),
			Odds:       -110,
			Kickoff:    kickoff,
		},
	}

	res := BuildBestFits(BestFitsInput{
		Rows:   rows,
		Games:  games,
		Stats:  stats,
		Filter: BestFitsFilterStats,
		Now:    now,
	})

	require.Len(t, res.Cards, 1)
	assert.False(t, res.HasPositiveEV)
	assert.Equal(t, 1, res.StatsCount)

	card := res.Cards[0]
	assert.False(t, card.Price.PositiveEV)
	assert.True(t, card.HasStatsProof)

	// L5 proof is chronological (oldest -> newest) with hit/miss flags.
	require.NotNil(t, card.L5)
	assert.Equal(t, "4/5", card.L5.HitRate)
	assert.True(t, card.L5.Favorable)
	require.Len(t, card.L5.Bars, 5)
	assert.InDelta(t, 104.0, card.L5.Bars[0].Value, 0.001)
	assert.Equal(t, "hit", card.L5.Bars[0].Outcome)
	assert.InDelta(t, 62.0, card.L5.Bars[1].Value, 0.001)
	assert.Equal(t, "miss", card.L5.Bars[1].Outcome)
	assert.InDelta(t, 95.0, card.L5.Bars[4].Value, 0.001)

	// FFOpportunity proof favors OVER when expected > actual.
	require.NotNil(t, card.Opportunity)
	assert.Equal(t, "xYds", card.Opportunity.Label)
	assert.True(t, card.Opportunity.Favorable)
	assert.Equal(t, "72 vs 88 xYds", card.Opportunity.Summary)
	require.NotNil(t, card.Opportunity.WOPR)
	assert.InDelta(t, 0.62, *card.Opportunity.WOPR, 0.001)

	// Opponent EPA rank proof favors OVER vs #29 pass D.
	require.NotNil(t, card.Defense)
	assert.Equal(t, "BAL", card.Defense.Team)
	assert.Equal(t, 29, card.Defense.Rank)
	assert.Equal(t, "positive", card.Defense.Tone)
	assert.Contains(t, card.Defense.Label, "#29 pass D")

	// Vacated usage flags Tee Higgins out.
	require.NotNil(t, card.Vacated)
	assert.Equal(t, []string{"Tee Higgins"}, card.Vacated.OutTeammates)
	assert.Equal(t, "Tee Higgins out (WR)", card.Vacated.Summary)
}

func TestBuildBestFitsDropsRedConflictsAndFiltersCleanly(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(5 * time.Hour)

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "KC", Kickoff: kickoff},
		"g2": {ID: "g2", Home: "CIN", Away: "BAL", Kickoff: kickoff},
	}
	slipLegs := []analyzer.Leg{
		// Same-game favorite spread + total under 40.5 or opposite spread triggers a Red conflict.
		{
			ID: 1, GameID: "g1", Market: market.Spread,
			Team: "BUF", Side: "TEAM", Line: new(-10.5), Odds: -110,
		},
	}
	rows := []board.Row{
		{
			GameID: "g1", Market: market.Total, Side: "UNDER",
			Line: new(40.5), Odds: -110, Kickoff: kickoff,
		},
		{
			GameID: "g1", Market: market.Spread, Team: "KC", Side: "TEAM",
			Line: new(10.5), Odds: -110, Kickoff: kickoff,
		},
		{
			GameID: "g2", Market: market.RecYds, Team: "CIN",
			PlayerName: "Ja'Marr Chase", Side: "OVER",
			Line: new(75.5), Odds: -110, Kickoff: kickoff,
		},
	}

	// Verify exact conflict behavior against analyzer.ReviewSlip.
	redCandidate := analyzer.Leg{
		ID: -1, GameID: "g1", Market: market.Spread,
		Team: "KC", Side: "TEAM", Line: new(10.5), Odds: -110,
	}
	baseReview := analyzer.ReviewSlip(slipLegs, games)
	nextLegs := append(append([]analyzer.Leg{}, slipLegs...), redCandidate)
	afterReview := analyzer.ReviewSlip(nextLegs, games)
	assert.Greater(t, countBestFitRedLints(afterReview.Lints), countBestFitRedLints(baseReview.Lints))

	res := BuildBestFits(BestFitsInput{
		Rows:     rows,
		Games:    games,
		SlipLegs: slipLegs,
		Filter:   BestFitsFilterProps,
		Now:      now,
	})
	assert.Equal(t, 1, res.PropsCount)
	require.Len(t, res.Cards, 1)
	assert.Equal(t, "Ja'Marr Chase", res.Cards[0].Row.PlayerName)

	// Opposite spread side must have been dropped by Red conflict filter.
	allRes := BuildBestFits(BestFitsInput{
		Rows:     rows,
		Games:    games,
		SlipLegs: slipLegs,
		Now:      now,
	})
	for _, c := range allRes.Cards {
		assert.False(
			t,
			c.Row.Market == market.Spread && c.Row.Team == "KC",
			"opposite spread should be dropped",
		)
	}
}

func bestFitsLargeSlateFixture() BestFitsInput {
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	games := make(map[string]analyzer.Game, 16)
	rows := make([]board.Row, 0, 512)
	for g := range 16 {
		gid := fmt.Sprintf("g%d", g)
		ko := now.Add(time.Duration(4+g) * time.Hour)
		games[gid] = analyzer.Game{
			ID:      gid,
			Home:    fmt.Sprintf("H%d", g),
			Away:    fmt.Sprintf("A%d", g),
			Kickoff: ko,
		}
		for p := range 32 {
			rows = append(rows, board.Row{
				GameID:     gid,
				Market:     market.RecYds,
				Team:       fmt.Sprintf("H%d", g),
				PlayerID:   fmt.Sprintf("p%d-%d", g, p),
				PlayerName: fmt.Sprintf("Player %d-%d", g, p),
				Position:   "WR",
				Side:       "OVER",
				Line:       new(50.5 + float64(p)),
				Odds:       -110,
				Kickoff:    ko,
			})
		}
	}

	return BestFitsInput{
		Rows:  rows,
		Games: games,
		SlipLegs: []analyzer.Leg{
			{
				ID: 1, GameID: "g0", Market: market.Spread,
				Team: "H0", Side: "TEAM", Line: new(-3.5), Odds: -110,
			},
		},
		Now: now,
	}
}

func TestBuildBestFitsLargeSlateDegradation(t *testing.T) {
	t.Parallel()

	res := BuildBestFits(bestFitsLargeSlateFixture())

	assert.Len(t, res.Cards, DefaultBestFitsLimit)
	assert.True(t, res.HasMore)
	assert.Equal(t, maxBestFitReviewPool-DefaultBestFitsLimit, res.RemainingCount)
	// No stats/sharp data: degrades cleanly without nil panics or bogus +EV.
	assert.False(t, res.HasPositiveEV)
	for _, c := range res.Cards {
		assert.Nil(t, c.L5)
		assert.Nil(t, c.Opportunity)
		assert.Nil(t, c.Defense)
		assert.Nil(t, c.Vacated)
		assert.False(t, c.Price.PositiveEV)
	}
}

func BenchmarkBuildBestFitsLargeSlate(b *testing.B) {
	input := bestFitsLargeSlateFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		res := BuildBestFits(input)
		if len(res.Cards) != DefaultBestFitsLimit {
			b.Fatalf("got %d cards, want %d", len(res.Cards), DefaultBestFitsLimit)
		}
	}
}

func TestBuildBestFitsCategoryFilterNotStarvedByReviewPool(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(5 * time.Hour)

	games := map[string]analyzer.Game{
		"g1": {
			ID:      "g1",
			Home:    "CIN",
			Away:    "BAL",
			Kickoff: kickoff,
			AwayEPA: &analyzer.TeamDefenseProfile{
				DefPassEPAAllowedRank: 30,
			},
			Injuries: map[string][]analyzer.Injury{
				"CIN": {
					{AthleteID: "out-wr", FullName: "Injured WR", Position: "WR", Status: "Out"},
				},
			},
		},
	}

	stats := make(map[string]analyzer.PlayerStats, 32)
	rows := make([]board.Row, 0, 34)
	for i := range 32 {
		pid := fmt.Sprintf("wr-%d", i)
		stats[pid] = analyzer.PlayerStats{
			Position: "WR",
			Games: map[string][]float64{
				market.RecYds: {90, 85, 88, 92, 95},
			},
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				RecYds:      70,
				ExpRecYds:   88,
			},
		}
		rows = append(rows, board.Row{
			GameID:     "g1",
			Market:     market.RecYds,
			Team:       "CIN",
			PlayerID:   pid,
			PlayerName: fmt.Sprintf("Receiver %d", i),
			Position:   "WR",
			Side:       "OVER",
			Line:       new(65.5),
			Odds:       -110,
			Kickoff:    kickoff,
		})
	}
	rows = append(rows, board.Row{
		GameID:  "g1",
		Market:  market.Spread,
		Team:    "CIN",
		Side:    "TEAM",
		Line:    new(-2.5),
		Odds:    -110,
		Kickoff: kickoff,
	})

	res := BuildBestFits(BestFitsInput{
		Rows:   rows,
		Games:  games,
		Stats:  stats,
		Filter: BestFitsFilterLines,
		Now:    now,
	})

	assert.Equal(t, 33, res.TotalCount)
	assert.Equal(t, 32, res.PropsCount)
	assert.Equal(t, 1, res.GameLinesCount)
	require.Len(t, res.Cards, 1)
	assert.Equal(t, market.Spread, res.Cards[0].Row.Market)
	assert.True(t, res.Cards[0].IsGameLine)
}

func TestBuildBestFitsUnderPropExcludesVacatedUsageProof(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(5 * time.Hour)

	games := map[string]analyzer.Game{
		"g1": {
			ID:      "g1",
			Home:    "CIN",
			Away:    "BAL",
			Kickoff: kickoff,
			Injuries: map[string][]analyzer.Injury{
				"CIN": {
					{AthleteID: "higgins", FullName: "Tee Higgins", Position: "WR", Status: "Out"},
				},
			},
		},
	}

	rows := []board.Row{
		{
			GameID:     "g1",
			Market:     market.RecYds,
			Team:       "CIN",
			PlayerID:   "chase",
			PlayerName: "Ja'Marr Chase",
			Position:   "WR",
			Side:       "UNDER",
			Line:       new(74.5),
			Odds:       -110,
			Kickoff:    kickoff,
		},
	}

	res := BuildBestFits(BestFitsInput{
		Rows:  rows,
		Games: games,
		Now:   now,
	})

	require.Len(t, res.Cards, 1)
	assert.Nil(t, res.Cards[0].Vacated)
	assert.False(t, res.Cards[0].HasStatsProof)
}

func TestBuildFitImpactDescribesBookCutWithoutTone(t *testing.T) {
	t.Parallel()

	base := analyzer.SlipReview{Cut: analyzer.BookCut{Has: true, Dollars: 14}}
	after := analyzer.SlipReview{Cut: analyzer.BookCut{Has: true, Dollars: 17}}
	impact := buildFitImpact(base, after, 1, false, false, time.Time{}, nil)
	assert.Equal(t, "Book's cut goes from about $14 to about $17 of every $100", impact.Text)
	assert.Empty(t, impact.Tone, "a cut change carries no positive tone")

	same := buildFitImpact(base, base, 1, false, false, time.Time{}, nil)
	assert.Empty(t, same.Text, "the cut line hides when the dollars do not change")
	assert.Empty(t, same.Tone)

	start := buildFitImpact(
		analyzer.SlipReview{},
		analyzer.SlipReview{Cut: analyzer.BookCut{Has: true, Dollars: 5}},
		0,
		false,
		false,
		time.Time{},
		nil,
	)
	assert.Equal(t, "Book's cut starts at about $5 of every $100", start.Text)
	assert.Empty(t, start.Tone)

	subDollar := buildFitImpact(
		analyzer.SlipReview{Cut: analyzer.BookCut{Has: true}},
		analyzer.SlipReview{Cut: analyzer.BookCut{Has: true, Dollars: 4}},
		1,
		false,
		false,
		time.Time{},
		nil,
	)
	assert.Equal(t, "Book's cut goes from less than $1 to about $4 of every $100", subDollar.Text)
}

func TestBuildPriceSpectrumBlanksFairPriceLabel(t *testing.T) {
	t.Parallel()

	reportFor := func(tag analyzer.PriceTag) analyzer.LegReport {
		return analyzer.LegReport{Value: analyzer.ValueGrade{Tag: tag}}
	}
	quote := analyzer.MarketQuote{HoldPct: 0.06} // above the low-vig line

	assert.Empty(t, buildPriceSpectrum(-110, reportFor(analyzer.PriceTagFair), quote, true).PriceLabel)
	assert.Equal(t, "Good Price", buildPriceSpectrum(-110, reportFor(analyzer.PriceTagGood), quote, true).PriceLabel)
	assert.Equal(t, "Rip Off", buildPriceSpectrum(-110, reportFor(analyzer.PriceTagRipOff), quote, true).PriceLabel)

	lowVigQuote := analyzer.MarketQuote{HoldPct: 0.04}
	assert.Equal(t, "Low Vig", buildPriceSpectrum(-110, reportFor(analyzer.PriceTagFair), lowVigQuote, true).PriceLabel)
	assert.Equal(
		t,
		"Good Price · Low Vig",
		buildPriceSpectrum(-110, reportFor(analyzer.PriceTagGood), lowVigQuote, true).PriceLabel,
	)

	evReport := reportFor(analyzer.PriceTagFair)
	evReport.EV.Positive = true
	assert.Equal(t, "+EV", buildPriceSpectrum(-110, evReport, quote, true).PriceLabel)
}
