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
	assert.Equal(t, board.SignalStats, board.ParseSignalFilter("stats"))
	assert.Equal(t, board.SignalNone, board.ParseSignalFilter("bogus"))

	assert.Equal(t, "+EV", board.SignalEV.Label())
	assert.Equal(t, "Good Price", board.SignalGoodPrice.Label())
	assert.Equal(t, "Stats Edge", board.SignalStats.Label())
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
		odds("g1", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(50.5), 120),
	}, roster, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 2)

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
		"wr1": {Games: map[string][]float64{"REC_YDS": {60, 55, 40}}},
	}

	scored := board.ScoreRowsWithStats(built, games, stats)
	require.Len(t, scored, 2)
	for _, row := range scored {
		switch row.Market {
		case "SPREAD":
			assert.True(t, row.HasEV, "+EV at -110 vs a 60% fair price clears the +0.5% threshold")
			assert.False(t, row.HasStatsEdge)
		case "REC_YDS":
			assert.False(t, row.HasEV, "no fair reference means no +EV claim")
			assert.True(t, row.HasStatsEdge, "median 55 clears a 50.5 line")
		}
	}
}

func TestRowHasStatsEdgeBranches(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{
		ID:   "g1",
		Home: "BUF",
		Away: "MIA",
	}
	emptyStats := analyzer.PlayerStats{}

	t.Run("opportunity", func(t *testing.T) {
		t.Parallel()
		overStats := analyzer.PlayerStats{EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 3,
			RecYds:      40,
			ExpRecYds:   60,
		}}
		underFavorable := analyzer.PlayerStats{EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 3,
			RecYds:      60,
			ExpRecYds:   40,
		}}
		underUnfavorable := analyzer.PlayerStats{EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 3,
			RecYds:      40,
			ExpRecYds:   60,
		}}
		cases := []struct {
			name  string
			side  string
			stats analyzer.PlayerStats
			want  bool
		}{
			{name: "over beats expectation", side: "OVER", stats: overStats, want: true},
			{name: "under trails expectation", side: "UNDER", stats: underFavorable, want: true},
			{name: "under beats expectation", side: "UNDER", stats: underUnfavorable, want: false},
			{name: "sparse sample ignored", side: "OVER", stats: analyzer.PlayerStats{EWMA: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 2,
				RecYds:      40,
				ExpRecYds:   60,
			}}, want: false},
		}
		for _, tc := range cases {
			row := board.Row{Market: "REC_YDS", Team: "BUF", Side: tc.side}
			assert.Equal(t, tc.want, board.RowHasStatsEdge(row, game, tc.stats), tc.name)
		}
	})

	t.Run("defense", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			side string
			rank int
			want bool
		}{
			{name: "under vs top-12 defense", side: "UNDER", rank: 12, want: true},
			{name: "under vs middle defense", side: "UNDER", rank: 13, want: false},
			{name: "under vs rank 20 defense", side: "UNDER", rank: 20, want: false},
			{name: "under vs bottom defense", side: "UNDER", rank: 21, want: false},
			{name: "over vs rank 12 defense", side: "OVER", rank: 12, want: false},
			{name: "over vs rank 20 defense", side: "OVER", rank: 20, want: false},
			{name: "over vs bottom defense", side: "OVER", rank: 21, want: true},
		}
		for _, tc := range cases {
			gameWithDefense := game
			gameWithDefense.AwayEPA = &analyzer.TeamDefenseProfile{
				DefPassEPAAllowedRank: tc.rank,
			}
			row := board.Row{Market: "PASS_YDS", Team: "BUF", Side: tc.side}
			assert.Equal(t, tc.want, board.RowHasStatsEdge(row, gameWithDefense, emptyStats), tc.name)
		}
	})

	t.Run("vacated usage", func(t *testing.T) {
		t.Parallel()
		injuredGame := game
		injuredGame.Injuries = map[string][]analyzer.Injury{
			"BUF": {
				{AthleteID: "wr-out", FullName: "Other Receiver", Position: "WR", Status: "Out"},
				{AthleteID: "wr-q", FullName: "Questionable Receiver", Position: "WR", Status: "Questionable"},
			},
		}
		base := board.Row{
			Market:     "REC_YDS",
			Team:       "BUF",
			Side:       "OVER",
			Position:   "WR",
			PlayerName: "Khalil Shakir",
		}
		assert.True(t, board.RowHasStatsEdge(base, injuredGame, emptyStats))

		under := base
		under.Side = "UNDER"
		assert.False(t, board.RowHasStatsEdge(under, injuredGame, emptyStats), "under bets never count vacated usage")

		gameLine := base
		gameLine.Market = "ML"
		assert.False(
			t,
			board.RowHasStatsEdge(gameLine, injuredGame, emptyStats),
			"team markets never count vacated usage",
		)

		questionableGame := game
		questionableGame.Injuries = map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-q", FullName: "Questionable Receiver", Position: "WR", Status: "Questionable"}},
		}
		assert.False(t, board.RowHasStatsEdge(base, questionableGame, emptyStats))
	})
}
