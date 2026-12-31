package board_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestSignalFilterParseAndLabel(t *testing.T) {
	t.Parallel()

	assert.Equal(t, board.SignalNone, board.ParseSignalFilter(""))
	assert.Equal(t, board.SignalEV, board.ParseSignalFilter(" EV "))
	assert.Equal(t, board.SignalGoodPrice, board.ParseSignalFilter("good_price"))
	assert.Equal(t, board.SignalStats, board.ParseSignalFilter("promising"))
	assert.Equal(t, board.SignalNone, board.ParseSignalFilter("bogus"))

	assert.Equal(t, "+EV", board.SignalEV.Label())
	assert.Equal(t, "Good Price", board.SignalGoodPrice.Label())
	assert.Equal(t, "Promising Picks", board.SignalStats.Label())
	assert.Empty(t, board.SignalNone.Label())
}

func TestBuildSlateComputesSignalCountsAndFiltersGames(t *testing.T) {
	t.Parallel()

	now := at(t, 8, 12, 0)
	g1 := game("g1", at(t, 8, 13, 0))
	g2 := game("g2", at(t, 8, 16, 0))
	games := []db.Game{g1, g2}

	good := analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood}}
	rows := []board.Row{
		{GameID: "g1", Market: "ML", Text: "g1 EV + good", HasEV: true, Report: good},
		{GameID: "g1", Market: "TOTAL", Text: "g1 stats", HasStatsEdge: true},
		{GameID: "g2", Market: "ML", Text: "g2 picked EV", Picked: 9, HasEV: true, Report: good},
		{GameID: "g2", Market: "TOTAL", Text: "g2 good", Report: good},
	}

	slate := board.BuildSlate(games, rows, nil, board.Query{Now: now})
	require.Len(t, slate.Cards, 2)
	byID := make(map[string]board.GameCard, len(slate.Cards))
	for _, card := range slate.Cards {
		byID[card.ID] = card
	}
	assert.Equal(t, 1, byID["g1"].EVCount)
	assert.Equal(t, 1, byID["g1"].GoodPriceCount)
	assert.Equal(t, 1, byID["g1"].StatsCount)
	assert.Equal(t, 0, byID["g2"].EVCount, "picked rows never count toward a signal chip")
	assert.Equal(t, 1, byID["g2"].GoodPriceCount, "only the unpicked good-price row counts")
	assert.Equal(t, 0, byID["g2"].StatsCount)
	assert.Equal(t, 1, slate.SignalCounts[board.SignalEV])
	assert.Equal(t, 2, slate.SignalCounts[board.SignalGoodPrice])
	assert.Equal(t, 1, slate.SignalCounts[board.SignalStats])

	evOnly := board.BuildSlate(games, rows, nil, board.Query{
		Now:    now,
		Signal: board.SignalEV,
		GameID: "g2",
	})
	require.Len(t, evOnly.Cards, 1, "g2 only has a picked EV row so it is not available")
	assert.Equal(t, "g1", evOnly.Cards[0].ID)
	assert.Nil(t, evOnly.OpenGame, "filtered-out open game does not resolve")
	assert.Empty(t, evOnly.ResolvedGameID)
	assert.Equal(t, 1, evOnly.SignalCounts[board.SignalEV], "chip counts stay pre-filter")

	goodOnly := board.BuildSlate(games, rows, nil, board.Query{
		Now:    now,
		Signal: board.SignalGoodPrice,
		GameID: "g2",
	})
	require.Len(t, goodOnly.Cards, 2)
	require.NotNil(t, goodOnly.OpenGame)
	assert.Equal(t, "g2", goodOnly.ResolvedGameID)

	statsOnly := board.BuildSlate(games, rows, nil, board.Query{Now: now, Signal: board.SignalStats})
	require.Len(t, statsOnly.Cards, 1)
	assert.Equal(t, "g1", statsOnly.Cards[0].ID)
}

func TestDetailFiltersRowsBySignal(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("g1", kickoff)
	roster := []db.RosterPlayer{
		{AthleteID: "qb1", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
		{AthleteID: "wr1", FullName: "Khalil Shakir", Team: "BUF", Position: "WR"},
	}
	rows := board.Build([]db.Game{g}, []db.Odds{
		odds("g1", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -110),
		odds("g1", "fanduel", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(55.5), -110),
	}, roster, "fanduel", nil, kickoff.Add(-time.Hour))
	require.Len(t, rows, 2)
	for i := range rows {
		switch rows[i].PlayerName {
		case "Josh Allen":
			rows[i].HasEV = true
		case "Khalil Shakir":
			rows[i].HasStatsEdge = true
		}
	}

	evDetail := board.Detail(g, rows, board.Query{
		Now:      kickoff.Add(-time.Hour),
		Category: board.CategoryPassing,
		Signal:   board.SignalEV,
	})
	assert.Equal(t, board.SignalEV, evDetail.Signal)
	require.Len(t, evDetail.Players, 1)
	assert.Equal(t, "Josh Allen", evDetail.Players[0].Name)
	assert.Equal(t, 1, evDetail.Game.EVCount, "card counts stay pre-filter")

	statsDetail := board.Detail(g, rows, board.Query{
		Now:      kickoff.Add(-time.Hour),
		Category: board.CategoryReceiving,
		Signal:   board.SignalStats,
	})
	require.Len(t, statsDetail.Players, 1)
	assert.Equal(t, "Khalil Shakir", statsDetail.Players[0].Name)

	// A signal filter with no matching rows yields an empty detail rather
	// than falling back to unfiltered rows.
	none := board.Detail(g, rows, board.Query{
		Now:      kickoff.Add(-time.Hour),
		Category: board.CategoryReceiving,
		Signal:   board.SignalGoodPrice,
	})
	assert.Empty(t, none.Players)
	assert.Empty(t, none.Sections)
}

func TestScoreRowsWithStatsTagsSignalFlags(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("g1", kickoff)
	roster := []db.RosterPlayer{
		{AthleteID: "wr1", FullName: "Khalil Shakir", Team: "BUF", Position: "WR"},
	}
	built := board.Build([]db.Game{g}, []db.Odds{
		odds("g1", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
		odds("g1", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(50.5), -110),
		odds("g1", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "UNDER", new(50.5), -110),
	}, roster, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 3)

	games := map[string]analyzer.Game{
		"g1": {
			ID:   "g1",
			Home: "BUF",
			Away: "MIA",
			Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
				{MarketType: "SPREAD", Team: "BUF", Side: "TEAM"}: {
					Line: new(-3.0), FairProb: 0.60, PowerFairProb: 0.60, Source: "Pinnacle", Tier: 1,
				},
			},
		},
	}
	stats := map[string]analyzer.PlayerStats{
		"wr1": {
			Games: map[string][]float64{"REC_YDS": {60, 55, 40}},
			EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 3,
				RecYds:      40,
				ExpRecYds:   60,
			},
		},
	}

	scored := board.ScoreRowsWithStats(built, games, stats)
	require.Len(t, scored, 3)
	for _, row := range scored {
		switch {
		case row.Market == "SPREAD":
			assert.True(t, row.HasEV, "+EV at -110 vs a 60% fair price clears the +0.5% threshold")
			assert.False(t, row.HasStatsEdge)
		case row.Market == "REC_YDS" && row.Side == "OVER":
			assert.False(t, row.HasEV, "no fair reference means no +EV claim")
			assert.True(t, row.HasStatsEdge, "median 55 clearing 50.5 plus favorable opportunity qualifies")
		case row.Market == "REC_YDS" && row.Side == "UNDER":
			assert.False(t, row.HasStatsEdge, "opposite side does not qualify")
		}
	}
}

func TestRowHasStatsEdgeRequiresTwoSignalsAndSkipsRipOff(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 25},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-out", FullName: "Other Receiver", Position: "WR", Status: "Out"}},
		},
	}
	plainGame := analyzer.Game{ID: "g1", Home: "BUF", Away: "MIA"}
	emptyStats := analyzer.PlayerStats{}
	oppStats := analyzer.PlayerStats{EWMA: &analyzer.PlayerEWMAUsage{
		GamesPlayed: 3,
		RecYds:      40,
		ExpRecYds:   60,
	}}
	l5OnlyStats := analyzer.PlayerStats{Games: map[string][]float64{"REC_YDS": {60, 55, 40}}}
	l5AndOppStats := analyzer.PlayerStats{
		Games: map[string][]float64{"REC_YDS": {60, 55, 40}},
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 3,
			RecYds:      40,
			ExpRecYds:   60,
		},
	}
	base := board.Row{
		Market:     "REC_YDS",
		Team:       "BUF",
		Side:       "OVER",
		Line:       new(50.5),
		Position:   "WR",
		PlayerName: "Khalil Shakir",
	}

	// Single signals alone never trigger Stats Edge.
	assert.False(t, board.RowHasStatsEdge(base, plainGame, oppStats), "opportunity alone is not enough")
	assert.False(t, board.RowHasStatsEdge(base, plainGame, l5OnlyStats), "L5 alone is not enough")
	assert.False(t, board.RowHasStatsEdge(base, analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 25},
	}, emptyStats), "defense matchup alone is not enough")
	assert.False(t, board.RowHasStatsEdge(base, analyzer.Game{
		ID:   "g1",
		Home: "BUF",
		Away: "MIA",
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-out", FullName: "Other Receiver", Position: "WR", Status: "Out"}},
		},
	}, emptyStats), "vacated usage alone is not enough")

	// Two independent signals agreeing trigger Stats Edge.
	assert.True(t, board.RowHasStatsEdge(base, game, emptyStats), "defense + vacated usage qualifies")
	assert.True(t, board.RowHasStatsEdge(base, plainGame, l5AndOppStats), "L5 + opportunity qualifies")

	// Rip Off prices are excluded even when multiple signals agree.
	ripOff := base
	ripOff.DK = &board.BookQuote{Odds: -120}
	ripOff.FD = &board.BookQuote{Odds: -115}
	ripOff.Report = analyzer.LegReport{
		Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff},
	}
	assert.False(t, board.RowHasStatsEdge(ripOff, game, l5AndOppStats), "Rip Off price is never a Stats Edge")

	// Questionable injury does not count toward the two-signal bar.
	questionableGame := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 25},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-q", FullName: "Questionable Receiver", Position: "WR", Status: "Questionable"}},
		},
	}
	assert.False(
		t,
		board.RowHasStatsEdge(base, questionableGame, emptyStats),
		"defense + questionable is only 1 signal",
	)

	// Unders never count vacated usage toward the bar.
	under := base
	under.Side = "UNDER"
	assert.False(t, board.RowHasStatsEdge(under, game, emptyStats), "under gets no vacated usage or weak-defense boost")
}
