package board_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestRowStatsCuesFixedOrderAndUnder(t *testing.T) {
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
	allStats := analyzer.PlayerStats{
		Games: map[string][]float64{"REC_YDS": {60, 58, 62, 54}},
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 3,
			RecYds:      40,
			ExpRecYds:   60,
		},
	}
	row := board.Row{
		Market:     "REC_YDS",
		Team:       "BUF",
		Side:       "OVER",
		Line:       new(50.5),
		Position:   "WR",
		PlayerName: "Khalil Shakir",
	}

	cues := board.RowStatsCues(row, game, allStats)
	require.Len(t, cues, 4)
	assert.Equal(t, board.StatsCueLastFive, cues[0].Kind)
	assert.Equal(t, 4, cues[0].L5.Hits)
	assert.Equal(t, 4, cues[0].L5.Total)
	assert.Equal(t, board.StatsCueUsage, cues[1].Kind)
	assert.InDelta(t, 40, cues[1].Opportunity.Actual, 1e-9)
	assert.InDelta(t, 60, cues[1].Opportunity.Expected, 1e-9)
	assert.Equal(t, board.StatsCueDefense, cues[2].Kind)
	assert.Equal(t, "MIA", cues[2].Defense.Opponent)
	assert.Equal(t, 25, cues[2].Defense.Rank)
	assert.Equal(t, board.StatsCueVacated, cues[3].Kind)
	assert.Equal(t, []string{"Other Receiver"}, cues[3].Out)
	assert.True(t, board.RowHasStatsEdge(row, game, allStats))

	underGame := analyzer.Game{
		ID:      "g2",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 8},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-out", FullName: "Other Receiver", Position: "WR", Status: "Out"}},
		},
	}
	underStats := analyzer.PlayerStats{
		Games: map[string][]float64{"REC_YDS": {40, 42, 38, 41}},
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 3,
			RecYds:      60,
			ExpRecYds:   40,
		},
	}
	under := row
	under.Side = "UNDER"
	underCues := board.RowStatsCues(under, underGame, underStats)
	require.Len(t, underCues, 3, "under bets get no vacated-usage cue")
	assert.Equal(t, board.StatsCueLastFive, underCues[0].Kind)
	assert.Equal(t, board.StatsCueUsage, underCues[1].Kind)
	assert.Equal(t, board.StatsCueDefense, underCues[2].Kind)
	assert.True(t, board.RowHasStatsEdge(under, underGame, underStats))
}

func TestBuildSignalListCountsFiltersAndLimit(t *testing.T) {
	t.Parallel()

	thu := at(t, 5, 20, 15)
	early := at(t, 8, 13, 0)
	late := at(t, 8, 16, 25)
	games := []db.Game{
		game("g1", early),
		game("g2", early),
		game("g3", late),
		game("g4", thu),
	}
	now := at(t, 4, 12, 0)
	good := analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood}}
	rows := []board.Row{
		{
			GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.0),
			Kickoff: early, Window: board.WindowSundayEarly, Category: board.CategoryLines,
			Text: "r1", HasEV: true, Report: good,
		},
		{
			GameID: "g1", Market: "TOTAL", Side: "OVER", Line: new(47.5),
			Kickoff: early, Window: board.WindowSundayEarly, Category: board.CategoryLines,
			Text: "r2", Report: good,
		},
		{
			GameID: "g2", Market: "ML", Team: "BUF", Side: "TEAM",
			Kickoff: early, Window: board.WindowSundayEarly, Category: board.CategoryLines,
			Text: "r3", Picked: 5, HasEV: true, Report: good,
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "BUF", PlayerName: "Khalil Shakir", Side: "OVER", Line: new(52.5),
			Kickoff: early, Window: board.WindowSundayEarly, Category: board.CategoryReceiving,
			Text: "r4", HasStatsEdge: true, Report: good,
		},
		{
			GameID: "g3", Market: "TOTAL", Side: "UNDER", Line: new(45.5),
			Kickoff: late, Window: board.WindowSundayLate, Category: board.CategoryLines,
			Text: "r5", HasEV: true,
		},
		{
			GameID: "g4", Market: "TEAM_TOTAL", Team: "BUF", Side: "OVER", Line: new(24.5),
			Kickoff: thu, Window: board.WindowThursday, Category: board.CategoryTeamTotals,
			Text: "r6", Report: good,
		},
	}

	for _, window := range []board.Window{"", board.WindowSundayEarly} {
		slate := board.BuildSlate(games, rows, nil, board.Query{Now: now, Window: window})
		for _, signal := range board.SignalFilters {
			list := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
				Signal: signal,
				Window: window,
				Limit:  1000,
			})
			assert.Equal(t, slate.SignalCounts[signal], list.Counts[signal], "signal %s window %q", signal, window)
		}
	}

	goodEarly := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal: board.SignalGoodPrice,
		Window: board.WindowSundayEarly,
		Limit:  1000,
	})
	assert.Equal(t, map[board.SignalFilter]int{
		board.SignalEV:        1,
		board.SignalGoodPrice: 3,
		board.SignalStats:     1,
	}, goodEarly.Counts)
	assert.Equal(t, 3, goodEarly.Total)
	require.Len(t, goodEarly.Legs, 3)
	for _, leg := range goodEarly.Legs {
		assert.NotEqual(t, int64(5), leg.Row.Picked, "picked rows never list")
		assert.NotEqual(t, "r3", leg.Row.Text)
	}

	allGood := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal: board.SignalGoodPrice,
		Limit:  1000,
	})
	assert.Equal(t, map[board.Category]int{
		board.CategoryLines:     3, // r1, r2, and r6's folded team total
		board.CategoryReceiving: 1,
	}, allGood.Categories)
	assert.Equal(t, map[string]int{"g1": 2, "g2": 1, "g4": 1}, allGood.Games)

	receivingG2 := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal:   board.SignalGoodPrice,
		Category: board.CategoryReceiving,
		GameID:   "g2",
	})
	assert.Equal(t, 1, receivingG2.Total)
	require.Len(t, receivingG2.Legs, 1)
	assert.Equal(t, "r4", receivingG2.Legs[0].Row.Text)
	assert.Equal(t, allGood.Categories, receivingG2.Categories, "category counts ignore market and game filters")
	assert.Equal(t, allGood.Games, receivingG2.Games, "game counts ignore market and game filters")

	// A game outside this signal's scope means all games.
	outOfScopeGame := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal: board.SignalGoodPrice,
		GameID: "g3",
	})
	assert.Equal(t, allGood.Total, outOfScopeGame.Total)

	// A known category with no matches is an empty list, while an unknown
	// category means all.
	emptyCategory := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal:   board.SignalGoodPrice,
		Category: board.CategoryDefense,
	})
	assert.Zero(t, emptyCategory.Total)
	unknownCategory := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal:   board.SignalGoodPrice,
		Category: board.Category("bogus"),
	})
	assert.Equal(t, allGood.Total, unknownCategory.Total)

	folded := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal:   board.SignalGoodPrice,
		Category: board.CategoryTeamTotals,
	})
	assert.Equal(t, 3, folded.Total, "team totals fold into lines")

	limited := board.BuildSignalList(rows, nil, nil, board.SignalQuery{
		Signal: board.SignalGoodPrice,
		Limit:  2,
	})
	assert.Equal(t, 4, limited.Total)
	require.Len(t, limited.Legs, 2)
	assert.Equal(t, "r6", limited.Legs[0].Row.Text)
	assert.Equal(t, "r1", limited.Legs[1].Row.Text)

	// A missing or unknown signal opens +EV.
	for _, signal := range []board.SignalFilter{board.SignalNone, board.SignalFilter("bogus")} {
		list := board.BuildSignalList(rows, nil, nil, board.SignalQuery{Signal: signal})
		var texts []string
		for _, leg := range list.Legs {
			texts = append(texts, leg.Row.Text)
		}
		assert.ElementsMatch(t, []string{"r1", "r5"}, texts)
	}
}

func TestBuildSignalListSortOrder(t *testing.T) {
	t.Parallel()

	early := at(t, 8, 13, 0)
	later := at(t, 8, 15, 0)

	evRow := func(gameID, text, kickoff string, evPct, hit float64) board.Row {
		kickoffTime := early
		if kickoff == "late" {
			kickoffTime = later
		}
		return board.Row{
			GameID: gameID, Market: "ML", Team: gameID, Side: "TEAM",
			Kickoff: kickoffTime, Window: board.WindowSundayEarly,
			Category: board.CategoryLines, Text: text, HasEV: true,
			Report: analyzer.LegReport{
				EV:  analyzer.ExpectedValue{Valid: true, Positive: true, EVPct: evPct},
				Hit: analyzer.HitChance{Prob: hit},
			},
		}
	}
	evRows := []board.Row{
		evRow("gA", "a", "early", 5, 0.4),
		evRow("gB", "b", "late", 5, 0.6),
		evRow("gC", "c", "late", 3, 0.9),
		evRow("gD", "d", "late", 5, 0.6),
	}
	tests := []struct {
		name  string
		sort  board.SignalSort
		order []string
	}{
		{"strength", board.SignalSortStrength, []string{"b", "d", "a", "c"}},
		{"chance", board.SignalSortChance, []string{"c", "b", "d", "a"}},
		{"kickoff", board.SignalSortKickoff, []string{"a", "c", "b", "d"}},
		{"unknown defaults to strength", board.SignalSort("bogus"), []string{"b", "d", "a", "c"}},
	}
	for _, tc := range tests {
		list := board.BuildSignalList(evRows, nil, nil, board.SignalQuery{
			Signal: board.SignalEV,
			Sort:   tc.sort,
		})
		assert.Equal(t, tc.order, legTexts(list.Legs), tc.name)
	}
	assert.Equal(t, board.SignalSortStrength, board.ParseSignalSort(""))
	assert.Equal(t, board.SignalSortChance, board.ParseSignalSort(" chance "))
	assert.Equal(t, board.SignalSortKickoff, board.ParseSignalSort("kickoff"))
	assert.Equal(t, board.SignalSortStrength, board.ParseSignalSort("bogus"))

	line := 265.5
	implied := parlay.ImpliedProb(-110)
	quotes := make(map[analyzer.SharpLineKey]analyzer.MarketQuote)
	goodRow := func(player, text string, score int, points, hit float64, kickoff string) board.Row {
		gameID := "gGood"
		kickoffTime := early
		if kickoff == "late" {
			kickoffTime = later
		}
		quotes[analyzer.SharpLineKey{
			MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: db.NormalizePlayerName(player), Side: "OVER",
			HasLine:    true,
			LineScaled: int64(math.Round(line * 1e6)),
		}] = analyzer.MarketQuote{
			MedianImplied: implied + points/100,
			HoldPct:       0.045,
			BookCount:     4,
		}
		return board.Row{
			GameID: gameID, Market: "PASS_YDS", Team: "BUF", PlayerName: player,
			Side: "OVER", Line: new(line), Odds: -110,
			Kickoff: kickoffTime, Window: board.WindowSundayEarly,
			Category: board.CategoryPassing, Text: text,
			Report: analyzer.LegReport{
				Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: score},
				Hit:   analyzer.HitChance{Prob: hit},
			},
		}
	}
	goodRows := []board.Row{
		goodRow("P1", "p1", 92, 0, 0.5, "early"),
		goodRow("P2", "p2", 92, 3, 0.4, "early"),
		goodRow("P3", "p3", 90, 5, 0.9, "early"),
		goodRow("P4", "p4", 90, 5, 0.9, "late"),
	}
	goodGames := map[string]analyzer.Game{
		"gGood": {ID: "gGood", Quotes: quotes},
	}
	goodList := board.BuildSignalList(goodRows, goodGames, nil, board.SignalQuery{
		Signal: board.SignalGoodPrice,
	})
	assert.Equal(t, []string{"p2", "p1", "p3", "p4"}, legTexts(goodList.Legs))
	assert.InDelta(t, 3, goodList.Legs[0].Reason.Market.PointsBetter, 1e-9)
	assert.True(t, goodList.Legs[0].Reason.Market.Compared)
	assert.False(t, goodList.Legs[0].Reason.KeyNumber)

	statsGame := analyzer.Game{
		ID:      "gStats",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 25},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-out", FullName: "Other Receiver", Position: "WR", Status: "Out"}},
		},
	}
	statsRow := func(id, text string, hit float64) board.Row {
		return board.Row{
			GameID: "gStats", Market: "REC_YDS", Team: "BUF", PlayerID: "p" + id,
			PlayerName: "S" + id, Side: "OVER", Line: new(50.5), Position: "WR",
			Kickoff: early, Window: board.WindowSundayEarly,
			Category: board.CategoryReceiving, Text: text, HasStatsEdge: true,
			Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: hit}},
		}
	}
	statsRows := []board.Row{
		statsRow("1", "s1", 0.3),
		statsRow("2", "s2", 0.5),
		statsRow("3", "s3", 0.5),
		statsRow("4", "s4", 0.8),
	}
	l5Only := analyzer.PlayerStats{Games: map[string][]float64{"REC_YDS": {60, 55, 40}}}
	allCues := analyzer.PlayerStats{
		Games: map[string][]float64{"REC_YDS": {60, 55, 40}},
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 3,
			RecYds:      40,
			ExpRecYds:   60,
		},
	}
	stats := map[string]analyzer.PlayerStats{
		"p2": l5Only,
		"p3": allCues,
	}
	statsGames := map[string]analyzer.Game{"gStats": statsGame}
	statsList := board.BuildSignalList(statsRows, statsGames, stats, board.SignalQuery{
		Signal: board.SignalStats,
	})
	assert.Equal(t, []string{"s3", "s4", "s2", "s1"}, legTexts(statsList.Legs))
	assert.Len(t, statsList.Legs[0].Reason.Cues, 4)
	assert.Len(t, statsList.Legs[1].Reason.Cues, 2)
	assert.Len(t, statsList.Legs[2].Reason.Cues, 3)
	assert.Len(t, statsList.Legs[3].Reason.Cues, 2)

	// Shuffled input gives the same order for every sort and signal.
	fixtures := []struct {
		name  string
		rows  []board.Row
		games map[string]analyzer.Game
		stats map[string]analyzer.PlayerStats
		sig   board.SignalFilter
	}{
		{"ev", evRows, nil, nil, board.SignalEV},
		{"good price", goodRows, goodGames, nil, board.SignalGoodPrice},
		{"promising", statsRows, statsGames, stats, board.SignalStats},
	}
	for _, fixture := range fixtures {
		for _, sortMode := range []board.SignalSort{
			board.SignalSortStrength, board.SignalSortChance, board.SignalSortKickoff,
		} {
			want := board.BuildSignalList(fixture.rows, fixture.games, fixture.stats, board.SignalQuery{
				Signal: fixture.sig,
				Sort:   sortMode,
			})
			wantTexts := legTexts(want.Legs)
			for shift := range len(fixture.rows) {
				for reverse := range 2 {
					shuffled := make([]board.Row, len(fixture.rows))
					for i := range shuffled {
						at := i
						if reverse == 1 {
							at = len(fixture.rows) - 1 - i
						}
						shuffled[i] = fixture.rows[(at+shift)%len(fixture.rows)]
					}
					got := board.BuildSignalList(shuffled, fixture.games, fixture.stats, board.SignalQuery{
						Signal: fixture.sig,
						Sort:   sortMode,
					})
					assert.Equal(t, wantTexts, legTexts(got.Legs), "%s %s", fixture.name, sortMode)
				}
			}
		}
	}
}

func TestBuildSignalListReasons(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{ID: "g1", Home: "BUF", Away: "MIA"}
	evRow := board.Row{
		GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM",
		Category: board.CategoryLines, HasEV: true,
		Report: analyzer.LegReport{
			EV: analyzer.ExpectedValue{Valid: true, Positive: true, EVPct: 4.2, FairLabel: "Pinnacle"},
		},
	}
	ev := board.BuildSignalList([]board.Row{evRow}, map[string]analyzer.Game{"g1": game}, nil, board.SignalQuery{
		Signal: board.SignalEV,
	})
	require.Len(t, ev.Legs, 1)
	assert.InDelta(t, 4.2, ev.Legs[0].Reason.EV.EVPct, 1e-9)
	assert.Equal(t, "Pinnacle", ev.Legs[0].Reason.EV.FairLabel)

	spreadRow := board.Row{
		GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5),
		Category: board.CategoryLines,
		Report:   analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 93}},
	}
	good := board.BuildSignalList([]board.Row{spreadRow}, map[string]analyzer.Game{"g1": game}, nil, board.SignalQuery{
		Signal: board.SignalGoodPrice,
	})
	require.Len(t, good.Legs, 1)
	assert.True(t, good.Legs[0].Reason.KeyNumber)
	assert.False(t, good.Legs[0].Reason.Market.Compared, "no quote means no market read")

	statsGame := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 25},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-out", FullName: "Other Receiver", Position: "WR", Status: "Out"}},
		},
	}
	statsRow := board.Row{
		GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "p1", PlayerName: "Khalil Shakir",
		Side: "OVER", Line: new(50.5), Position: "WR", Category: board.CategoryReceiving,
		HasStatsEdge: true,
	}
	promising := board.BuildSignalList(
		[]board.Row{statsRow},
		map[string]analyzer.Game{"g1": statsGame},
		nil,
		board.SignalQuery{Signal: board.SignalStats},
	)
	require.Len(t, promising.Legs, 1)
	assert.GreaterOrEqual(t, len(promising.Legs[0].Reason.Cues), 2,
		"every Promising Picks leg carries at least two cues")
}

func TestBuildSignalListFiltersByCueKind(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 28},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-out", FullName: "Other Receiver", Position: "WR", Status: "Out"}},
		},
	}
	stats := map[string]analyzer.PlayerStats{
		"p1": {
			Games: map[string][]float64{"REC_YDS": {80, 75, 72, 68, 60}},
		},
	}
	both := board.Row{
		GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "p1", PlayerName: "WR One",
		Side: "OVER", Line: new(50.5), Position: "WR", Category: board.CategoryReceiving,
		Text: "WR One Over 50.5", HasStatsEdge: true,
	}
	defVacated := board.Row{
		GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "p2", PlayerName: "WR Two",
		Side: "OVER", Line: new(35.5), Position: "WR", Category: board.CategoryReceiving,
		Text: "WR Two Over 35.5", HasStatsEdge: true,
	}

	all := board.BuildSignalList(
		[]board.Row{both, defVacated},
		map[string]analyzer.Game{"g1": game},
		stats,
		board.SignalQuery{Signal: board.SignalStats},
	)
	require.Len(t, all.Legs, 2)
	assert.Equal(t, 1, all.CueCounts[board.StatsCueLastFive])
	assert.Equal(t, 2, all.CueCounts[board.StatsCueDefense])
	assert.Equal(t, 2, all.CueCounts[board.StatsCueVacated])

	filtered := board.BuildSignalList(
		[]board.Row{both, defVacated},
		map[string]analyzer.Game{"g1": game},
		stats,
		board.SignalQuery{Signal: board.SignalStats, Cue: board.StatsCueLastFive},
	)
	require.Len(t, filtered.Legs, 1)
	assert.Equal(t, "WR One Over 50.5", filtered.Legs[0].Row.Text)
	assert.Equal(t, 1, filtered.Total)
}

func legTexts(legs []board.SignalLeg) []string {
	texts := make([]string, len(legs))
	for i, leg := range legs {
		texts[i] = leg.Row.Text
	}
	return texts
}
