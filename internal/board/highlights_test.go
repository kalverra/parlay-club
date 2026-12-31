package board_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

// addAQuote gives a selection a market quote clearly better than its price,
// which lifts an ordinary prop to a Good Price.
func addAQuote(games map[string]analyzer.Game, gameID, market, team, player string, line float64) {
	game := games[gameID]
	if game.Quotes == nil {
		game.Quotes = make(map[analyzer.SharpLineKey]analyzer.MarketQuote)
	}
	game.Quotes[analyzer.SharpLineKey{
		MarketType: market,
		Team:       team,
		PlayerName: db.NormalizePlayerName(player),
		Side:       "OVER",
		HasLine:    true,
		LineScaled: int64(math.Round(line * 1e6)),
	}] = analyzer.MarketQuote{MedianImplied: 0.56, HoldPct: 0.04, BookCount: 4}
	games[gameID] = game
}

func TestRowToAnalyzerLeg(t *testing.T) {
	t.Parallel()

	line := 265.5
	row := board.Row{
		GameID:     "g1",
		Market:     "PASS_YDS",
		Team:       "BUF",
		PlayerID:   "qb1",
		PlayerName: "Josh Allen",
		Side:       "OVER",
		Line:       &line,
		Odds:       -115,
		Picked:     42,
	}

	leg := board.RowToAnalyzerLeg(row)
	assert.Equal(t, int64(42), leg.ID)
	assert.Equal(t, "g1", leg.GameID)
	assert.Equal(t, "PASS_YDS", leg.Market)
	assert.Equal(t, "BUF", leg.Team)
	assert.Equal(t, "qb1", leg.PlayerID)
	assert.Equal(t, "Josh Allen", leg.PlayerName)
	assert.Equal(t, "OVER", leg.Side)
	require.NotNil(t, leg.Line)
	assert.InDelta(t, 265.5, *leg.Line, 0.001)
	assert.Equal(t, -115, leg.Odds)
}

func TestSelectHighlightsKeepsAValueLegsAndDeduplicates(t *testing.T) {
	t.Parallel()

	games, rows := highlightFixture()

	got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
		MaxLegs:       4,
		MaxParlays:    -1, // disable parlays for this test
		MaxPerPlayer:  1,
		ExcludePicked: true,
	})

	require.Len(t, got.Legs, 4, "picked row, Rip Off row, and duplicate qb1 market should be filtered")
	for _, leg := range got.Legs {
		assert.Equal(t, analyzer.PriceTagGood, leg.Report.Value.Tag)
		assert.NotEmpty(t, leg.Reason)
		assert.NotEqual(t, -500, leg.Row.Odds, "a Rip Off price never surfaces in cleanest builds")
	}
	assert.Equal(t, "James Cook", got.Legs[0].Row.PlayerName)
	assert.Equal(t, "Xavier Worthy", got.Legs[1].Row.PlayerName)
	assert.Equal(t, "Khalil Shakir", got.Legs[2].Row.PlayerName)
	assert.Equal(t, "Josh Allen", got.Legs[3].Row.PlayerName)
	assert.Equal(t, "PASS_TDS", got.Legs[3].Row.Market, "picked PASS_YDS is excluded")

	// When ExcludePicked is false, Josh Allen's PASS_YDS (Picked=99) outranks
	// his PASS_TDS on payout, and MaxPerPlayer=1 deduplicates the pair.
	gotWithPicked := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
		MaxLegs:       4,
		MaxParlays:    -1,
		MaxPerPlayer:  1,
		ExcludePicked: false,
	})
	require.Len(t, gotWithPicked.Legs, 4)
	assert.Equal(t, "PASS_YDS", gotWithPicked.Legs[0].Row.Market)
}

// highlightFixture builds two games with a mix of fair prices and one heavy
// chalk leg so the A-only filter has something to drop.
func highlightFixture() (map[string]analyzer.Game, []board.Row) {
	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
	}
	addAQuote(games, "g1", "PASS_YDS", "BUF", "Josh Allen", 235.5)
	addAQuote(games, "g1", "PASS_TDS", "BUF", "Josh Allen", 1.5)
	addAQuote(games, "g1", "REC_YDS", "BUF", "Khalil Shakir", 38.5)
	addAQuote(games, "g1", "RUSH_YDS", "BUF", "James Cook", 44.5)
	addAQuote(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 38.5)
	rows := []board.Row{
		{
			GameID: "g1", Market: "PASS_YDS", Team: "BUF", PlayerID: "qb1", PlayerName: "Josh Allen",
			Side: "OVER", Line: new(235.5), Odds: -105, Picked: 99,
		},
		{
			GameID: "g1", Market: "PASS_TDS", Team: "BUF", PlayerID: "qb1", PlayerName: "Josh Allen",
			Side: "OVER", Line: new(1.5), Odds: -120,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "wr1", PlayerName: "Khalil Shakir",
			Side: "OVER", Line: new(38.5), Odds: -115,
		},
		{
			GameID: "g1", Market: "RUSH_YDS", Team: "BUF", PlayerID: "rb1", PlayerName: "James Cook",
			Side: "OVER", Line: new(44.5), Odds: -105,
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr3", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(38.5), Odds: -105,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "wr2", PlayerName: "Mack Hollins",
			Side: "OVER", Line: new(65.5), Odds: -500,
		},
		{
			GameID: "g1", Market: "OTHER", Team: "BUF", PlayerID: "qb1", PlayerName: "Josh Allen",
			Side: "YES", Odds: 150,
		},
	}
	return games, rows
}

func TestSelectHighlightsFitRankingDropsRedAndLiftsGreen(t *testing.T) {
	t.Parallel()

	games, rows := fitFixture()
	slipLeg := analyzer.Leg{
		ID: 1, Owner: "Ada", GameID: "g1", Market: "PASS_YDS", Team: "BUF",
		PlayerID: "allen", PlayerName: "Josh Allen", Side: "OVER", Line: new(255.5), Odds: -110,
	}

	t.Run("multi-game drops red and ranks cross-game ahead of same-game green", func(t *testing.T) {
		t.Parallel()

		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       3,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			ExcludePicked: true,
			SlipLegs:      []analyzer.Leg{slipLeg},
		})

		require.Len(t, got.Legs, 2, "the blowout-passing candidate adds a Red finding and drops")
		assert.Equal(t, "SPREAD", got.Legs[0].Row.Market)
		assert.Equal(t, "KC", got.Legs[0].Row.Team, "cross-game leg ranks ahead of same-game leg")
		assert.Equal(t, "REC_YDS", got.Legs[1].Row.Market)
		assert.Equal(t, "BUF", got.Legs[1].Row.Team)
		assert.NotContains(t, got.Legs[1].Reason, "Pass-catch stack",
			"multi-game fit mode keeps the standalone price reason")
		assert.Empty(t, got.Parlays, "combos are not scored against the open slip")
		for _, leg := range got.Legs {
			assert.False(t, board.RowToAnalyzerLeg(leg.Row).GameID == slipLeg.GameID &&
				leg.Row.Market == slipLeg.Market &&
				leg.Row.PlayerID == slipLeg.PlayerID,
				"the leg already on the slip must not surface")
		}
	})

	t.Run("SameGameOnly drops red and lifts green stack", func(t *testing.T) {
		t.Parallel()

		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       3,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			SameGameOnly:  true,
			ExcludePicked: true,
			SlipLegs:      []analyzer.Leg{slipLeg},
		})

		require.Len(t, got.Legs, 2, "the blowout-passing candidate adds a Red finding and drops")
		assert.Equal(t, "REC_YDS", got.Legs[0].Row.Market)
		assert.Equal(t, "BUF", got.Legs[0].Row.Team)
		assert.Contains(t, got.Legs[0].Reason, "Pass-catch stack",
			"a Green addition leads and names its stack on SameGameOnly")
		assert.Equal(t, "SPREAD", got.Legs[1].Row.Market)
		assert.Equal(t, "KC", got.Legs[1].Row.Team)
		assert.Empty(t, got.Parlays, "combos are not scored against the open slip")
	})

	t.Run("no slip legs keeps the standalone A path and builds combos", func(t *testing.T) {
		t.Parallel()

		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       4,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			ExcludePicked: true,
		})

		require.Len(t, got.Legs, 4)
		markets := make(map[string]bool, len(got.Legs))
		for _, leg := range got.Legs {
			markets[leg.Row.Market] = true
			assert.Equal(t, analyzer.PriceTagGood, leg.Report.Value.Tag)
		}
		assert.True(t, markets["PASS_YDS"])
		assert.True(t, markets["REC_YDS"])
		assert.True(t, markets["SPREAD"])
		require.NotEmpty(t, got.Parlays, "cross-game Good Price legs build clean combos")
	})
}

// fitFixture builds one same-game pass/catch pair, a blowout spread conflict,
// and one cross-game spread.
func fitFixture() (map[string]analyzer.Game, []board.Row) {
	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
	}
	addAQuote(games, "g1", "PASS_YDS", "BUF", "Josh Allen", 255.5)
	addAQuote(games, "g1", "REC_YDS", "BUF", "Khalil Shakir", 68.5)
	addQuoteWithImplied(games, "g1", "SPREAD", "BUF", "", -10.5, 0.54)
	addQuoteWithImplied(games, "g2", "SPREAD", "KC", "", -3.0, 0.54)
	rows := []board.Row{
		{
			GameID: "g1", Market: "PASS_YDS", Team: "BUF", PlayerID: "allen", PlayerName: "Josh Allen",
			Side: "OVER", Line: new(255.5), Odds: -110,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "shakir", PlayerName: "Khalil Shakir",
			Side: "OVER", Line: new(68.5), Odds: -110,
		},
		{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-10.5), Odds: -110},
		{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.0), Odds: -110},
	}
	return games, rows
}

func TestSelectHighlightsParlayCombos(t *testing.T) {
	t.Parallel()

	t.Run("a Red combo never surfaces", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		}
		addAQuote(games, "g1", "PASS_YDS", "BUF", "Josh Allen", 255.5)
		addQuoteWithImplied(games, "g1", "SPREAD", "BUF", "", -10.5, 0.54)
		rows := []board.Row{
			{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-10.5), Odds: -110},
			{
				GameID: "g1", Market: "PASS_YDS", Team: "BUF", PlayerID: "allen", PlayerName: "Josh Allen",
				Side: "OVER", Line: new(255.5), Odds: -110,
			},
		}

		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:      2,
			MaxParlays:   2,
			SameGameOnly: true,
		})
		assert.Len(t, got.Legs, 2, "both legs stand alone")
		assert.Empty(t, got.Parlays, "the blowout-pasing conflict keeps the combo out")
	})

	t.Run("a Green same-game stack surfaces with its label", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
		}
		addAQuote(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5)
		addAQuote(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5)
		addAQuote(games, "g1", "TOTAL", "", "", 48.5)
		rows := []board.Row{
			{
				GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb", PlayerName: "Joe Burrow",
				Side: "OVER", Line: new(245.5), Odds: -110,
			},
			{
				GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr", PlayerName: "Ja'Marr Chase",
				Side: "OVER", Line: new(42.5), Odds: -110,
			},
			{GameID: "g1", Market: "TOTAL", Side: "OVER", Line: new(48.5), Odds: -110},
		}

		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:      3,
			MaxParlays:   1,
			SameGameOnly: true,
		})
		require.Len(t, got.Parlays, 1)
		assert.Equal(t, "Shootout stack", got.Parlays[0].Label)
		assert.True(t, got.Parlays[0].Build.Scored)
		assert.True(t, got.Parlays[0].Cut.Has)
		assert.Equal(t, got.Parlays[0].Cut.Headline, got.Parlays[0].Reason)
	})

	t.Run("SameGameOnly prevents cross-game parlays", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {
				ID: "g1", Home: "BUF", Away: "MIA",
				Quotes: map[analyzer.SharpLineKey]analyzer.MarketQuote{
					{MarketType: "SPREAD", Team: "BUF", Side: "TEAM", HasLine: true, LineScaled: -3_500_000}: {
						MedianImplied: 0.54, HoldPct: 0.04, BookCount: 4,
					},
				},
			},
			"g2": {
				ID: "g2", Home: "KC", Away: "LV",
				Quotes: map[analyzer.SharpLineKey]analyzer.MarketQuote{
					{MarketType: "SPREAD", Team: "KC", Side: "TEAM", HasLine: true, LineScaled: -3_500_000}: {
						MedianImplied: 0.54, HoldPct: 0.04, BookCount: 4,
					},
				},
			},
		}
		rows := []board.Row{
			{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -110},
			{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.5), Odds: -110},
		}

		sameGame := board.SelectHighlights(rows, games, nil, board.HighlightOptions{SameGameOnly: true})
		assert.Empty(t, sameGame.Parlays)

		crossGame := board.SelectHighlights(rows, games, nil, board.HighlightOptions{SameGameOnly: false})
		require.Len(t, crossGame.Parlays, 1)
		assert.Equal(t, "2-leg combo", crossGame.Parlays[0].Label)
	})

	t.Run("multi-game Auto combos stay cross-game", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
			"g2": {ID: "g2", Home: "KC", Away: "LV"},
		}
		addAQuote(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5)
		addAQuote(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5)
		addAQuote(games, "g1", "TOTAL", "", "", 48.5)
		rows := []board.Row{
			{
				GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb", PlayerName: "Joe Burrow",
				Side: "OVER", Line: new(245.5), Odds: -110,
			},
			{
				GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr", PlayerName: "Ja'Marr Chase",
				Side: "OVER", Line: new(42.5), Odds: -110,
			},
			{
				GameID: "g1", Market: "TOTAL", Side: "OVER", Line: new(48.5), Odds: -110,
			},
		}

		// Multi-game slate with all Good Price legs in one game yields no same-game Auto combo.
		multi := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:      3,
			MaxParlays:   2,
			SameGameOnly: false,
		})
		assert.Empty(t, multi.Parlays)

		// Adding one Good Price leg in g2 produces only cross-game combos.
		addAQuote(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 44.5)
		rows = append(rows, board.Row{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr2", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(44.5), Odds: -110,
		})
		withCross := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:      3,
			MaxParlays:   2,
			SameGameOnly: false,
		})
		require.NotEmpty(t, withCross.Parlays)
		for _, p := range withCross.Parlays {
			seen := make(map[string]bool, len(p.Legs))
			for _, leg := range p.Legs {
				assert.False(t, seen[leg.Row.GameID], "Auto multi-game combo must not repeat a game")
				seen[leg.Row.GameID] = true
			}
		}
	})
}

func TestSelectHighlightsFailSoft(t *testing.T) {
	t.Parallel()

	empty := board.SelectHighlights(nil, nil, nil, board.HighlightOptions{})
	assert.Empty(t, empty.Legs)
	assert.Empty(t, empty.Parlays)

	noGames := board.SelectHighlights(
		[]board.Row{{GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110}},
		nil,
		nil,
		board.HighlightOptions{},
	)
	assert.Empty(t, noGames.Legs)
	assert.Empty(t, noGames.Parlays)
}

func BenchmarkSelectHighlightsFullSlate(b *testing.B) {
	rows, games, stats := fullSlateHighlightFixture()

	opts := board.HighlightOptions{
		MaxLegs:       3,
		MaxParlays:    2,
		MaxPerPlayer:  1,
		ExcludePicked: true,
	}

	b.ResetTimer()
	for b.Loop() {
		_ = board.SelectHighlights(rows, games, stats, opts)
	}
}

// fullSlateHighlightFixture builds a 16-game slate with game lines and roughly
// 1,500 prop rows, so highlight selection and the fit path have a full-slate
// budget to hold.
func fullSlateHighlightFixture() ([]board.Row, map[string]analyzer.Game, map[string]analyzer.PlayerStats) {
	const numGames = 16
	const playersPerGame = 12
	games := make(map[string]analyzer.Game, numGames)
	stats := make(map[string]analyzer.PlayerStats, numGames*playersPerGame)
	rows := make([]board.Row, 0, 1550)

	for gIdx := range numGames {
		gid := fmt.Sprintf("g%02d", gIdx)
		home := fmt.Sprintf("H%02d", gIdx)
		away := fmt.Sprintf("A%02d", gIdx)
		games[gid] = analyzer.Game{
			ID:   gid,
			Home: home,
			Away: away,
			HomeEPA: &analyzer.TeamDefenseProfile{
				DefPassEPAAllowedRank: 16 + (gIdx % 16),
				DefRushEPAAllowedRank: 15 + (gIdx % 16),
			},
			AwayEPA: &analyzer.TeamDefenseProfile{
				DefPassEPAAllowedRank: 17 + (gIdx % 16),
				DefRushEPAAllowedRank: 14 + (gIdx % 16),
			},
		}

		// Game lines (6 rows per game = 96)
		rows = append(rows,
			board.Row{GameID: gid, Market: "SPREAD", Team: home, Side: "TEAM", Line: new(-3.5), Odds: -110},
			board.Row{GameID: gid, Market: "SPREAD", Team: away, Side: "TEAM", Line: new(3.5), Odds: -110},
			board.Row{GameID: gid, Market: "TOTAL", Side: "OVER", Line: new(45.5), Odds: -110},
			board.Row{GameID: gid, Market: "TOTAL", Side: "UNDER", Line: new(45.5), Odds: -110},
			board.Row{GameID: gid, Market: "ML", Team: home, Side: "TEAM", Odds: -165},
			board.Row{GameID: gid, Market: "ML", Team: away, Side: "TEAM", Odds: 140},
		)

		// ~90 player prop rows per game -> ~1,536 total rows across 16 games
		for pIdx := range playersPerGame {
			pid := fmt.Sprintf("%s_p%02d", gid, pIdx)
			team := home
			if pIdx >= playersPerGame/2 {
				team = away
			}
			pos := "WR"
			markets := []string{"REC_YDS", "RECEPTIONS", "ANYTIME_TD", "RUSH_YDS"}
			if pIdx%6 == 0 {
				pos = "QB"
				markets = []string{"PASS_YDS", "PASS_TDS", "RUSH_YDS", "ANYTIME_TD"}
			}
			stats[pid] = analyzer.PlayerStats{
				Position: pos,
				Games: map[string][]float64{
					"PASS_YDS":   {280, 275, 260, 255, 250},
					"PASS_TDS":   {2, 2, 2, 1, 2},
					"REC_YDS":    {85, 80, 75, 70, 65},
					"RECEPTIONS": {6, 6, 5, 5, 5},
					"RUSH_YDS":   {75, 70, 65, 60, 55},
				},
			}
			for _, m := range markets {
				rows = append(rows,
					board.Row{
						GameID: gid, Market: m, Team: team,
						PlayerID: pid, PlayerName: "Player " + pid,
						Side: "OVER", Line: new(55.5), Odds: -110,
					},
					board.Row{
						GameID: gid, Market: m, Team: team,
						PlayerID: pid, PlayerName: "Player " + pid,
						Side: "UNDER", Line: new(55.5), Odds: -110,
					},
				)
			}
		}
	}

	return rows, games, stats
}

// BenchmarkSelectHighlightsFitFullSlate measures the fit path across every risk
// mode with 24 candidates scored against an open slip.
func BenchmarkSelectHighlightsFitFullSlate(b *testing.B) {
	rows, games, stats := fullSlateHighlightFixture()

	slipLegs := []analyzer.Leg{
		{
			ID:     1,
			GameID: "g00",
			Market: "SPREAD",
			Team:   "H00",
			Side:   "TEAM",
			Line:   new(-3.5),
			Odds:   -110,
			Owner:  "Ada",
		},
	}

	opts := board.HighlightOptions{
		MaxLegs:       3,
		MaxParlays:    2,
		MaxPerPlayer:  1,
		ExcludePicked: true,
		SlipLegs:      slipLegs,
	}

	for _, mode := range []board.RiskMode{board.RiskBalanced, board.RiskSafe, board.RiskLongshot} {
		modeOpts := opts
		modeOpts.RiskMode = mode
		b.Run(string(mode), func(b *testing.B) {
			// Warm lazy loads so they do not land inside the timed runs.
			if len(board.SelectHighlights(rows, games, stats, modeOpts).Legs) > 3 {
				b.Fatal("expected at most 3 legs")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if len(board.SelectHighlights(rows, games, stats, modeOpts).Legs) > 3 {
					b.Fatal("expected at most 3 legs")
				}
			}
		})
	}
}

func addQuoteWithImplied(
	games map[string]analyzer.Game,
	gameID, market, team, player string,
	line, medianImplied float64,
) {
	game := games[gameID]
	if game.Quotes == nil {
		game.Quotes = make(map[analyzer.SharpLineKey]analyzer.MarketQuote)
	}
	side := "OVER"
	if market == "SPREAD" || market == "ML" {
		side = "TEAM"
	}
	game.Quotes[analyzer.SharpLineKey{
		MarketType: market,
		Team:       team,
		PlayerName: db.NormalizePlayerName(player),
		Side:       side,
		HasLine:    true,
		LineScaled: int64(math.Round(line * 1e6)),
	}] = analyzer.MarketQuote{MedianImplied: medianImplied, HoldPct: 0.04, BookCount: 4}
	games[gameID] = game
}

func TestParseRiskMode(t *testing.T) {
	t.Parallel()

	assert.Equal(t, board.RiskSafe, board.ParseRiskMode("safe"))
	assert.Equal(t, board.RiskSafe, board.ParseRiskMode("  SAFE "))
	assert.Equal(t, board.RiskLongshot, board.ParseRiskMode("longshot"))
	assert.Equal(t, board.RiskLongshot, board.ParseRiskMode("LongShot"))
	assert.Equal(t, board.RiskBalanced, board.ParseRiskMode("balanced"))
	assert.Equal(t, board.RiskBalanced, board.ParseRiskMode(""))
	assert.Equal(t, board.RiskBalanced, board.ParseRiskMode("bogus"))
}

func TestSelectHighlightsRiskModes(t *testing.T) {
	t.Parallel()

	t.Run("balanced matches zero-value default", func(t *testing.T) {
		t.Parallel()

		games, rows := highlightFixture()
		def := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       3,
			MaxParlays:    2,
			ExcludePicked: true,
		})
		bal := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       3,
			MaxParlays:    2,
			ExcludePicked: true,
			RiskMode:      board.RiskBalanced,
		})
		assert.Equal(t, def, bal)
	})

	t.Run("safe prefers higher hit chance good price and caps combos at 2 legs", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
			"g2": {ID: "g2", Home: "KC", Away: "LV"},
			"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
		}
		addQuoteWithImplied(games, "g1", "PASS_YDS", "BUF", "Josh Allen", 225.5, 0.67)
		addQuoteWithImplied(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 42.5, 0.60)
		addQuoteWithImplied(games, "g3", "RUSH_YDS", "PHI", "Saquon Barkley", 85.5, 0.70)
		addQuoteWithImplied(games, "g1", "ANYTIME_TD", "BUF", "James Cook", 0.5, 0.38)

		rows := []board.Row{
			{
				GameID: "g1", Market: "PASS_YDS", Team: "BUF", PlayerID: "qb1", PlayerName: "Josh Allen",
				Side: "OVER", Line: new(225.5), Odds: -180,
			},
			{
				GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr1", PlayerName: "Xavier Worthy",
				Side: "OVER", Line: new(42.5), Odds: -135,
			},
			{
				GameID: "g3", Market: "RUSH_YDS", Team: "PHI", PlayerID: "rb1", PlayerName: "Saquon Barkley",
				Side: "OVER", Line: new(85.5), Odds: -200,
			},
			{
				GameID: "g1", Market: "ANYTIME_TD", Team: "BUF", PlayerID: "rb2", PlayerName: "James Cook",
				Side: "OVER", Line: new(0.5), Odds: 185,
			},
			{
				GameID: "g2", Market: "PASS_YDS", Team: "KC", PlayerID: "qb2", PlayerName: "Patrick Mahomes",
				Side: "OVER", Line: new(255.5), Odds: -500,
			},
		}

		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:    3,
			MaxParlays: 2,
			RiskMode:   board.RiskSafe,
		})

		require.Len(t, got.Legs, 3)
		assert.Equal(t, "Saquon Barkley", got.Legs[0].Row.PlayerName)
		assert.Equal(t, "Josh Allen", got.Legs[1].Row.PlayerName)
		assert.Equal(t, "Xavier Worthy", got.Legs[2].Row.PlayerName)
		for _, leg := range got.Legs {
			assert.Equal(t, analyzer.PriceTagGood, leg.Report.Value.Tag)
			assert.GreaterOrEqual(t, leg.Report.Hit.Prob, 0.55)
			assert.NotEqual(t, -500, leg.Row.Odds, "Rip Off chalk never surfaces in Safe mode")
		}

		require.NotEmpty(t, got.Parlays)
		for _, p := range got.Parlays {
			assert.Len(t, p.Legs, 2, "Safe mode caps combos to 2 legs")
		}
	})

	t.Run("safe widens to 45% and Fair Price fallback but never admits Rip Off", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
			"g2": {ID: "g2", Home: "KC", Away: "LV"},
		}
		addQuoteWithImplied(games, "g1", "REC_YDS", "BUF", "Khalil Shakir", 48.5, 0.51)
		addQuoteWithImplied(games, "g2", "RUSH_YDS", "KC", "Isiah Pacheco", 55.5, 0.60)

		rows := []board.Row{
			{
				GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "wr1", PlayerName: "Khalil Shakir",
				Side: "OVER", Line: new(48.5), Odds: 110,
			},
			{
				GameID: "g2", Market: "RUSH_YDS", Team: "KC", PlayerID: "rb1", PlayerName: "Isiah Pacheco",
				Side: "OVER", Line: new(55.5), Odds: -160,
			},
			{
				GameID: "g2", Market: "PASS_YDS", Team: "KC", PlayerID: "qb2", PlayerName: "Patrick Mahomes",
				Side: "OVER", Line: new(255.5), Odds: -500,
			},
		}

		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:    3,
			MaxParlays: -1,
			RiskMode:   board.RiskSafe,
		})

		require.Len(t, got.Legs, 2, "Good Price >=45% and Fair Price >=55% surface; Rip Off is excluded")
		assert.Equal(t, "Khalil Shakir", got.Legs[0].Row.PlayerName)
		assert.Equal(t, analyzer.PriceTagGood, got.Legs[0].Report.Value.Tag)
		assert.Equal(t, "Isiah Pacheco", got.Legs[1].Row.PlayerName)
		assert.Equal(t, analyzer.PriceTagFair, got.Legs[1].Report.Value.Tag)
	})

	t.Run("longshot prefers <=40% Good Price and widens to <50%", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
			"g2": {ID: "g2", Home: "KC", Away: "LV"},
			"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
		}
		addQuoteWithImplied(games, "g1", "ANYTIME_TD", "BUF", "James Cook", 0.5, 0.39)
		addQuoteWithImplied(games, "g2", "ANYTIME_TD", "KC", "Xavier Worthy", 0.5, 0.34)
		addQuoteWithImplied(games, "g3", "REC_YDS", "PHI", "A.J. Brown", 85.5, 0.51)
		addQuoteWithImplied(games, "g3", "PASS_YDS", "PHI", "Jalen Hurts", 225.5, 0.67)

		rows := []board.Row{
			{
				GameID: "g1", Market: "ANYTIME_TD", Team: "BUF", PlayerID: "rb1", PlayerName: "James Cook",
				Side: "OVER", Line: new(0.5), Odds: 175,
			},
			{
				GameID: "g2", Market: "ANYTIME_TD", Team: "KC", PlayerID: "wr1", PlayerName: "Xavier Worthy",
				Side: "OVER", Line: new(0.5), Odds: 220,
			},
			{
				GameID: "g3", Market: "REC_YDS", Team: "PHI", PlayerID: "wr2", PlayerName: "A.J. Brown",
				Side: "OVER", Line: new(85.5), Odds: 110,
			},
			{
				GameID: "g3", Market: "PASS_YDS", Team: "PHI", PlayerID: "qb1", PlayerName: "Jalen Hurts",
				Side: "OVER", Line: new(225.5), Odds: -180,
			},
		}

		// With MaxLegs: 2, both <=40% legs satisfy the target without widening.
		strict := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:    2,
			MaxParlays: -1,
			RiskMode:   board.RiskLongshot,
		})
		require.Len(t, strict.Legs, 2)
		for _, leg := range strict.Legs {
			assert.Equal(t, analyzer.PriceTagGood, leg.Report.Value.Tag)
			assert.LessOrEqual(t, leg.Report.Hit.Prob, 0.40)
		}

		// With MaxLegs: 3, it widens to <50% to include A.J. Brown (+110), while
		// still excluding the -180 favorite Jalen Hurts.
		widened := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:    3,
			MaxParlays: 2,
			RiskMode:   board.RiskLongshot,
		})
		require.Len(t, widened.Legs, 3)
		for _, leg := range widened.Legs {
			assert.Less(t, leg.Report.Hit.Prob, 0.50)
			assert.NotEqual(t, "Jalen Hurts", leg.Row.PlayerName)
		}
		require.NotEmpty(t, widened.Parlays)
	})

	t.Run("fit path respects RiskMode while dropping Red and lifting Green", func(t *testing.T) {
		t.Parallel()

		games := map[string]analyzer.Game{
			"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
			"g2": {ID: "g2", Home: "KC", Away: "LV"},
		}
		addQuoteWithImplied(games, "g1", "REC_YDS", "BUF", "Khalil Shakir", 55.5, 0.63)
		addQuoteWithImplied(games, "g1", "SPREAD", "BUF", "", -10.5, 0.63)
		addQuoteWithImplied(games, "g2", "SPREAD", "KC", "", -3.5, 0.63)
		addQuoteWithImplied(games, "g2", "ANYTIME_TD", "KC", "Travis Kelce", 0.5, 0.38)

		slipLeg := analyzer.Leg{
			ID: 1, Owner: "Ada", GameID: "g1", Market: "PASS_YDS", Team: "BUF",
			PlayerID: "allen", PlayerName: "Josh Allen", Side: "OVER", Line: new(255.5), Odds: -110,
		}

		rows := []board.Row{
			{
				GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "shakir", PlayerName: "Khalil Shakir",
				Side: "OVER", Line: new(55.5), Odds: -150,
			},
			{
				GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-10.5), Odds: -150,
			},
			{
				GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.5), Odds: -150,
			},
			{
				GameID: "g2", Market: "ANYTIME_TD", Team: "KC", PlayerID: "kelce", PlayerName: "Travis Kelce",
				Side: "OVER", Line: new(0.5), Odds: 185,
			},
		}

		safeFit := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:  3,
			RiskMode: board.RiskSafe,
			SlipLegs: []analyzer.Leg{slipLeg},
		})
		require.Len(
			t,
			safeFit.Legs,
			2,
			"Red blowout_passing spread drops and longshot Travis Kelce is outside Safe window",
		)
		assert.Equal(t, "KC", safeFit.Legs[0].Row.Team, "cross-game leg ranks ahead on multi-game slate")
		assert.Equal(t, "Khalil Shakir", safeFit.Legs[1].Row.PlayerName)
		assert.NotContains(t, safeFit.Legs[1].Reason, "Pass-catch stack")

		sameGameSafeFit := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:      3,
			RiskMode:     board.RiskSafe,
			SameGameOnly: true,
			SlipLegs:     []analyzer.Leg{slipLeg},
		})
		require.Len(t, sameGameSafeFit.Legs, 2)
		assert.Equal(t, "Khalil Shakir", sameGameSafeFit.Legs[0].Row.PlayerName)
		assert.Contains(t, sameGameSafeFit.Legs[0].Reason, "Pass-catch stack")
		assert.Equal(t, "KC", sameGameSafeFit.Legs[1].Row.Team)

		longFit := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:  3,
			RiskMode: board.RiskLongshot,
			SlipLegs: []analyzer.Leg{slipLeg},
		})
		require.Len(t, longFit.Legs, 1)
		assert.Equal(t, "Travis Kelce", longFit.Legs[0].Row.PlayerName)
	})
}

func TestSelectHighlightsFillsFromFairPriceNeverRipOff(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
		"g4": {ID: "g4", Home: "SF", Away: "SEA"},
	}
	// Quotes make the longshot props a material price_poor Rip Off, while the
	// unquoted ML and TD props grade Fair Price with no positive measured row.
	addQuoteWithImplied(games, "g1", "REC_YDS", "BUF", "Rip Off Longshot", 42.5, 0.25)
	rows := []board.Row{
		{GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -150, Text: "BUF ML"},
		{GameID: "g2", Market: "ML", Team: "KC", Side: "TEAM", Odds: -150, Text: "KC ML"},
		{GameID: "g3", Market: "ML", Team: "PHI", Side: "TEAM", Odds: -150, Text: "PHI ML"},
		{GameID: "g1", Market: "ML", Team: "MIA", Side: "TEAM", Odds: -500, Text: "MIA chalk"},
		{
			GameID: "g1", Market: "ANYTIME_TD", Team: "BUF", PlayerID: "l1", PlayerName: "Long One",
			Side: "YES", Odds: 220, Text: "Long One",
		},
		{
			GameID: "g2", Market: "ANYTIME_TD", Team: "KC", PlayerID: "l2", PlayerName: "Long Two",
			Side: "YES", Odds: 220, Text: "Long Two",
		},
		{
			GameID: "g3", Market: "ANYTIME_TD", Team: "PHI", PlayerID: "l3", PlayerName: "Long Three",
			Side: "YES", Odds: 220, Text: "Long Three",
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "l4", PlayerName: "Rip Off Longshot",
			Side: "OVER", Line: new(42.5), Odds: 220, Text: "Rip Off Longshot",
		},
	}

	for _, tc := range []struct {
		name string
		mode board.RiskMode
	}{
		{name: "balanced", mode: board.RiskBalanced},
		{name: "safe", mode: board.RiskSafe},
		{name: "longshot", mode: board.RiskLongshot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
				MaxLegs:    3,
				MaxParlays: 1,
				RiskMode:   tc.mode,
			})
			require.Len(t, got.Legs, 3)
			if tc.mode == board.RiskLongshot {
				assert.Equal(t, "Long One", got.Legs[0].Row.Text)
			}
			for _, leg := range got.Legs {
				assert.Equal(t, analyzer.PriceTagFair, leg.Report.Value.Tag)
				assert.NotEqual(t, -500, leg.Row.Odds, "Rip Off chalk never surfaces")
				assert.NotEqual(t, "Rip Off Longshot", leg.Row.Text, "Rip Off price_poor never surfaces")
			}
		})
	}

	t.Run("fit path fills from Fair Price and drops Rip Off", func(t *testing.T) {
		t.Parallel()
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       3,
			RiskMode:      board.RiskBalanced,
			ExcludePicked: true,
			SlipLegs: []analyzer.Leg{{
				ID: 1, Owner: "Ada", GameID: "g4", Market: "ML", Team: "SF", Side: "TEAM", Odds: -110,
			}},
		})
		require.Len(t, got.Legs, 3)
		for _, leg := range got.Legs {
			assert.Equal(t, analyzer.PriceTagFair, leg.Report.Value.Tag)
			assert.NotEqual(t, analyzer.PriceTagRipOff, leg.Report.Value.Tag)
		}
	})
}

func TestSelectHighlightsRankGoodPriceAheadOfScore90FairInWidenedPools(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
		"g4": {ID: "g4", Home: "SF", Away: "SEA"},
	}
	// Earned Good Price at 88: +250 implies 28.6%. A 30% median gives a
	// price_good +2 row, and a 7% measured hold gives hold_drag -4.
	goodQuote := analyzer.MarketQuote{MedianImplied: 0.30, HoldPct: 0.07, BookCount: 4}
	g1 := games["g1"]
	g1.Quotes = map[analyzer.SharpLineKey]analyzer.MarketQuote{
		{
			MarketType: "ANYTIME_TD",
			Team:       "BUF",
			PlayerName: db.NormalizePlayerName("Good One"),
			Side:       "OVER",
			HasLine:    true,
			LineScaled: int64(math.Round(0.5 * 1e6)),
		}: goodQuote,
	}
	games["g1"] = g1
	rows := []board.Row{
		{
			GameID: "g1", Market: "ANYTIME_TD", Team: "BUF", PlayerID: "good", PlayerName: "Good One",
			Side: "OVER", Line: new(0.5), Odds: 250, Text: "Good One",
		},
		{
			GameID: "g2", Market: "ANYTIME_TD", Team: "KC", PlayerID: "fair1", PlayerName: "Fair One",
			Side: "OVER", Line: new(0.5), Odds: 250, Text: "Fair One",
		},
		{
			GameID: "g3", Market: "ANYTIME_TD", Team: "PHI", PlayerID: "fair2", PlayerName: "Fair Two",
			Side: "OVER", Line: new(0.5), Odds: 250, Text: "Fair Two",
		},
		{
			GameID: "g1", Market: "ANYTIME_TD", Team: "BUF", PlayerID: "fair3", PlayerName: "Fair Three",
			Side: "OVER", Line: new(0.5), Odds: 250, Text: "Fair Three",
		},
	}

	check := func(t *testing.T, got board.HighlightSet) {
		t.Helper()
		require.NotEmpty(t, got.Legs)
		assert.Equal(t, "Good One", got.Legs[0].Row.Text)
		assert.Equal(t, analyzer.PriceTagGood, got.Legs[0].Report.Value.Tag)
		assert.Equal(t, 88, got.Legs[0].Report.Value.Score)
		for _, leg := range got.Legs[1:] {
			assert.Equal(t, analyzer.PriceTagFair, leg.Report.Value.Tag)
			assert.Equal(t, 90, leg.Report.Value.Score)
		}
	}

	t.Run("balanced", func(t *testing.T) {
		t.Parallel()
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs: 3, MaxParlays: -1, RiskMode: board.RiskBalanced,
		})
		check(t, got)
	})
	t.Run("longshot", func(t *testing.T) {
		t.Parallel()
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs: 3, MaxParlays: -1, RiskMode: board.RiskLongshot,
		})
		check(t, got)
	})
	t.Run("fit path", func(t *testing.T) {
		t.Parallel()
		slipLeg := analyzer.Leg{
			ID: 1, Owner: "Ada", GameID: "g4", Market: "PASS_YDS", Team: "SF",
			PlayerID: "qb4", PlayerName: "Slip Passer", Side: "OVER", Line: new(250.5), Odds: -110,
		}
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs: 3, MaxParlays: -1, RiskMode: board.RiskBalanced,
			SlipLegs: []analyzer.Leg{slipLeg},
		})
		check(t, got)
	})
}

func TestSelectHighlightsBoostConstraints(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
	}
	addAQuote(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5)
	addAQuote(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5)
	addAQuote(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 44.5)
	rows := []board.Row{
		{
			GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110,
			DK: &board.BookQuote{Book: "draftkings", Odds: -110},
			FD: &board.BookQuote{Book: "fanduel", Odds: -250},
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110,
			DK: &board.BookQuote{Book: "draftkings", Odds: -110},
			FD: &board.BookQuote{Book: "fanduel", Odds: -110},
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr2", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(44.5), Odds: -110,
			DK: &board.BookQuote{Book: "draftkings", Odds: -110},
			FD: &board.BookQuote{Book: "fanduel", Odds: -110},
		},
	}

	t.Run("SGP+ builds 3-leg SGP+ combo even in Safe mode", func(t *testing.T) {
		t.Parallel()

		goal := board.BoostGoal{
			Book:           "draftkings",
			BoostPct:       25,
			Type:           board.BoostSGPPlus,
			MinLegs:        3,
			MinCombinedOdd: 400,
			MinLegOdd:      -200,
		}
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:    3,
			MaxParlays: 2,
			RiskMode:   board.RiskSafe,
			Boost:      &goal,
		})
		require.Len(t, got.Parlays, 1)
		assert.Len(t, got.Parlays[0].Legs, 3)
	})

	t.Run("book-matched MinLegOdd filters FD row below floor", func(t *testing.T) {
		t.Parallel()

		goal := board.BoostGoal{
			Book:      "fanduel",
			Type:      board.BoostSGPPlus,
			MinLegs:   3,
			MinLegOdd: -200,
		}
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:    3,
			MaxParlays: 2,
			Boost:      &goal,
		})
		assert.Empty(t, got.Parlays)
		assert.Len(t, got.Legs, 2)
	})

	t.Run("SGP locks combos to required game", func(t *testing.T) {
		t.Parallel()

		goal := board.BoostGoal{
			Book:           "draftkings",
			Type:           board.BoostSGP,
			MinLegs:        2,
			RequiredGameID: "g1",
		}
		got := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:    3,
			MaxParlays: 2,
			Boost:      &goal,
		})
		require.Len(t, got.Parlays, 1)
		for _, leg := range got.Parlays[0].Legs {
			assert.Equal(t, "g1", leg.Row.GameID)
		}
	})
}
