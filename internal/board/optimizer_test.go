package board_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func optimizerFixture() ([]board.Row, map[string]analyzer.Game) {
	rows := make([]board.Row, 0, 32)
	games := make(map[string]analyzer.Game, 6)

	for gIdx := range 6 {
		gid := fmt.Sprintf("g%d", gIdx)
		home := fmt.Sprintf("H%d", gIdx)
		away := fmt.Sprintf("A%d", gIdx)
		games[gid] = analyzer.Game{
			ID:   gid,
			Home: home,
			Away: away,
		}

		// High-probability safe-friendly legs (-145 -> ~59% implied) with Good value.
		safePlayer := fmt.Sprintf("Safe WR %d", gIdx)
		rows = append(rows, board.Row{
			GameID:     gid,
			Market:     "RECEPTIONS",
			Team:       home,
			PlayerID:   fmt.Sprintf("p_safe_%d", gIdx),
			PlayerName: safePlayer,
			Position:   "WR",
			Side:       "OVER",
			Line:       new(4.5),
			Odds:       -145,
		})
		addQuoteWithImplied(games, gid, "RECEPTIONS", home, safePlayer, 4.5, 0.65)

		// Balanced / standard legs (-110 -> ~52% implied) with Good value.
		balPlayer := fmt.Sprintf("Bal WR %d", gIdx)
		rows = append(rows, board.Row{
			GameID:     gid,
			Market:     "REC_YDS",
			Team:       away,
			PlayerID:   fmt.Sprintf("p_bal_%d", gIdx),
			PlayerName: balPlayer,
			Position:   "WR",
			Side:       "OVER",
			Line:       new(55.5),
			Odds:       -110,
		})
		addQuoteWithImplied(games, gid, "REC_YDS", away, balPlayer, 55.5, 0.59)

		// Longshot legs (+220 -> ~31% implied) with Good value.
		longPlayer := fmt.Sprintf("Long RB %d", gIdx)
		rows = append(rows, board.Row{
			GameID:     gid,
			Market:     "ANYTIME_TD",
			Team:       home,
			PlayerID:   fmt.Sprintf("p_long_%d", gIdx),
			PlayerName: longPlayer,
			Position:   "RB",
			Side:       "OVER",
			Line:       new(0.5),
			Odds:       220,
		})
		addQuoteWithImplied(games, gid, "ANYTIME_TD", home, longPlayer, 0.5, 0.39)
	}

	return rows, games
}

func assertNoRedLint(t *testing.T, legs []analyzer.Leg, games map[string]analyzer.Game) {
	t.Helper()
	for _, f := range analyzer.Lint(legs, games) {
		assert.NotEqual(t, analyzer.LintRed, f.Severity, "unexpected Red lint: %s (%s)", f.Title, f.Detail)
	}
}

func TestOptimizeParlaysTargetLengthsAndModes(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()
	modes := []board.RiskMode{board.RiskSafe, board.RiskBalanced, board.RiskLongshot}

	for _, mode := range modes {
		for target := 2; target <= 6; target++ {
			t.Run(fmt.Sprintf("%s/%d-legs", mode, target), func(t *testing.T) {
				t.Parallel()

				parlays := board.OptimizeParlays(rows, games, board.OptimizeOptions{
					TargetLegs: target,
					RiskMode:   mode,
				})
				require.NotEmpty(t, parlays, "expected combos for mode=%s target=%d", mode, target)
				assert.LessOrEqual(t, len(parlays), 2)

				for _, p := range parlays {
					assert.Len(t, p.Legs, target)
					assert.True(t, p.Build.Scored)
					assert.True(t, p.Cut.Has)
					assert.Equal(t, p.Cut.Headline, p.Reason)
					assert.NotEmpty(t, p.Label)

					seenPlayers := make(map[string]bool)
					analyzerLegs := make([]analyzer.Leg, 0, len(p.Legs))
					for i, leg := range p.Legs {
						assert.NotEqual(t, analyzer.PriceTagRipOff, leg.Report.Value.Tag)
						if leg.Row.PlayerID != "" {
							assert.False(t, seenPlayers[leg.Row.PlayerID], "duplicate player %s", leg.Row.PlayerID)
							seenPlayers[leg.Row.PlayerID] = true
						}
						al := board.RowToAnalyzerLeg(leg.Row)
						al.ID = int64(i + 1)
						analyzerLegs = append(analyzerLegs, al)
					}
					assertNoRedLint(t, analyzerLegs, games)
				}
			})
		}
	}
}

func TestOptimizeParlaysFillsFromFairPriceNeverRipOff(t *testing.T) {
	t.Parallel()

	rows := make([]board.Row, 0, 16)
	games := make(map[string]analyzer.Game, 4)
	for gIdx := range 4 {
		gid := fmt.Sprintf("g%d", gIdx)
		home := fmt.Sprintf("H%d", gIdx)
		away := fmt.Sprintf("A%d", gIdx)
		games[gid] = analyzer.Game{ID: gid, Home: home, Away: away}
		rows = append(rows,
			board.Row{
				GameID: gid, Market: "REC_YDS", Team: away, PlayerID: fmt.Sprintf("fair_%d", gIdx),
				PlayerName: fmt.Sprintf("Fair Leg %d", gIdx), Side: "OVER", Line: new(55.5), Odds: -110,
			},
			board.Row{
				GameID: gid, Market: "RECEPTIONS", Team: home, PlayerID: fmt.Sprintf("safe_%d", gIdx),
				PlayerName: fmt.Sprintf("Safe Leg %d", gIdx), Side: "OVER", Line: new(4.5), Odds: -160,
			},
			board.Row{
				GameID: gid, Market: "ANYTIME_TD", Team: home, PlayerID: fmt.Sprintf("long_%d", gIdx),
				PlayerName: fmt.Sprintf("Long Leg %d", gIdx), Side: "YES", Line: new(0.5), Odds: 220,
			},
		)
	}
	// Chalk and a poor price are Rip Off; the optimizer must never emit either.
	rows = append(rows,
		board.Row{
			GameID: "g0", Market: "ML", Team: "H0", Side: "TEAM", Odds: -500,
		},
	)
	addQuoteWithImplied(games, "g1", "REC_YDS", "A1", "Fair Leg 1", 55.5, 0.25)

	for _, mode := range []board.RiskMode{board.RiskBalanced, board.RiskSafe, board.RiskLongshot} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			parlays := board.OptimizeParlays(rows, games, board.OptimizeOptions{
				TargetLegs: 2,
				RiskMode:   mode,
			})
			require.NotEmpty(t, parlays, "expected Fair Price combos for %s", mode)
			for _, p := range parlays {
				for _, leg := range p.Legs {
					assert.Equal(t, analyzer.PriceTagFair, leg.Report.Value.Tag)
				}
			}
		})
	}
}

func TestOptimizeParlaysPartiallyFilledSlip(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()
	// Add a favorite -7.5 spread on g0 and a conflicting Good-Price g0 TOTAL UNDER
	// so the optimizer must avoid Red conflicts with the open slip.
	rows = append(rows,
		board.Row{
			GameID: "g0",
			Market: "TOTAL",
			Side:   "UNDER",
			Line:   new(44.5),
			Odds:   -105,
		},
	)
	g0 := games["g0"]
	g0.Quotes[analyzer.SharpLineKey{
		MarketType: "TOTAL",
		Side:       "UNDER",
		HasLine:    true,
		LineScaled: 44_500_000,
	}] = analyzer.MarketQuote{MedianImplied: 0.58, HoldPct: 0.04, BookCount: 4}
	games["g0"] = g0

	slipLegs := []analyzer.Leg{
		{
			ID:     1,
			GameID: "g0",
			Market: "SPREAD",
			Team:   "H0",
			Side:   "TEAM",
			Line:   new(-7.5),
			Odds:   -110,
		},
		{
			ID:         2,
			GameID:     "g1",
			Market:     "RECEPTIONS",
			Team:       "H1",
			PlayerID:   "p_safe_1",
			PlayerName: "Safe WR 1",
			Position:   "WR",
			Side:       "OVER",
			Line:       new(4.5),
			Odds:       -145,
		},
	}

	parlays := board.OptimizeParlays(rows, games, board.OptimizeOptions{
		TargetLegs: 5,
		RiskMode:   board.RiskSafe,
		SlipLegs:   slipLegs,
	})
	require.NotEmpty(t, parlays)

	for _, p := range parlays {
		assert.Len(t, p.Legs, 3, "should return only the 3 newly added legs")
		assert.Contains(t, p.Label, "Complete to 5 legs")
		assert.True(t, p.Build.Scored)

		combined := make([]analyzer.Leg, 0, 5)
		combined = append(combined, slipLegs...)
		parlayLegs := make([]parlay.Leg, 0, 5)
		for _, sl := range slipLegs {
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(sl.Odds),
				Result:  parlay.Pending,
			})
		}
		for i, added := range p.Legs {
			assert.NotEqual(t, "p_safe_1", added.Row.PlayerID, "must not duplicate existing slip leg")
			assert.False(
				t,
				added.Row.GameID == "g0" && added.Row.Market == "TOTAL",
				"must reject Red-conflicting g0 TOTAL UNDER",
			)
			al := board.RowToAnalyzerLeg(added.Row)
			al.ID = int64(len(slipLegs) + i + 1)
			combined = append(combined, al)
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(added.Row.Odds),
				Result:  parlay.Pending,
			})
		}
		assertNoRedLint(t, combined, games)

		expectedOdds := parlay.DecimalToAmerican(parlay.CombinedOdds(parlayLegs))
		assert.Equal(t, expectedOdds, p.CombinedOdds)
	}
}

func TestOptimizeParlaysSafeFavorsHitProbAndLowHoldOverLongshot(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()

	safeBuilds := board.OptimizeParlays(rows, games, board.OptimizeOptions{
		TargetLegs: 4,
		RiskMode:   board.RiskSafe,
	})
	longshotBuilds := board.OptimizeParlays(rows, games, board.OptimizeOptions{
		TargetLegs: 4,
		RiskMode:   board.RiskLongshot,
	})
	require.NotEmpty(t, safeBuilds)
	require.NotEmpty(t, longshotBuilds)

	jointProb := func(p board.ParlayHighlight) float64 {
		prob := 1.0
		for _, leg := range p.Legs {
			prob *= leg.Report.Hit.Prob
		}
		return prob
	}
	holdPct := func(p board.ParlayHighlight) float64 {
		legs := make([]analyzer.Leg, len(p.Legs))
		reports := make([]analyzer.LegReport, len(p.Legs))
		for i, l := range p.Legs {
			legs[i] = board.RowToAnalyzerLeg(l.Row)
			reports[i] = l.Report
		}
		return analyzer.TicketHoldPct(legs, reports, games)
	}

	assert.Greater(t, jointProb(safeBuilds[0]), jointProb(longshotBuilds[0]))
	assert.LessOrEqual(t, holdPct(safeBuilds[0]), holdPct(longshotBuilds[0])+0.02)
	assert.Less(
		t,
		parlay.AmericanToDecimal(safeBuilds[0].CombinedOdds),
		parlay.AmericanToDecimal(longshotBuilds[0].CombinedOdds),
	)
}

func TestOptimizeParlaysFailSoftAndDeterminism(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()

	assert.Nil(t, board.OptimizeParlays(rows, games, board.OptimizeOptions{TargetLegs: 1}))
	assert.Nil(t, board.OptimizeParlays(rows, games, board.OptimizeOptions{TargetLegs: 7}))
	assert.Nil(t, board.OptimizeParlays(rows, games, board.OptimizeOptions{
		TargetLegs: 3,
		SlipLegs: []analyzer.Leg{
			{GameID: "g0", Market: "SPREAD", Team: "H0", Side: "TEAM", Odds: -110},
			{GameID: "g1", Market: "SPREAD", Team: "H1", Side: "TEAM", Odds: -110},
			{GameID: "g2", Market: "SPREAD", Team: "H2", Side: "TEAM", Odds: -110},
		},
	}))
	assert.Nil(t, board.OptimizeParlays(rows[:1], games, board.OptimizeOptions{TargetLegs: 5}))

	first := board.OptimizeParlays(rows, games, board.OptimizeOptions{TargetLegs: 4, RiskMode: board.RiskBalanced})
	second := board.OptimizeParlays(rows, games, board.OptimizeOptions{TargetLegs: 4, RiskMode: board.RiskBalanced})
	assert.Equal(t, first, second)
}

func maxLegsInOneGame(p board.ParlayHighlight, slipLegs []analyzer.Leg) int {
	counts := make(map[string]int)
	for _, sl := range slipLegs {
		counts[sl.GameID]++
	}
	for _, leg := range p.Legs {
		counts[leg.Row.GameID]++
	}
	best := 0
	for _, n := range counts {
		if n > best {
			best = n
		}
	}
	return best
}

func TestOptimizeParlaysMultiGameDefaultsCrossGame(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()
	// Make g0 strictly stronger than other games with two good-value legs that
	// could tempt a 2-per-game builder if maxPerGame weren't 1.
	g0 := games["g0"]
	g0.Quotes[analyzer.SharpLineKey{
		MarketType: "TOTAL",
		Side:       "OVER",
		HasLine:    true,
		LineScaled: 48_500_000,
	}] = analyzer.MarketQuote{MedianImplied: 0.65, HoldPct: 0.03, BookCount: 4}
	g0.Quotes[analyzer.SharpLineKey{
		MarketType: "SPREAD",
		Team:       "H0",
		Side:       "TEAM",
		HasLine:    true,
		LineScaled: -3_500_000,
	}] = analyzer.MarketQuote{MedianImplied: 0.65, HoldPct: 0.03, BookCount: 4}
	games["g0"] = g0
	rows = append(rows,
		board.Row{GameID: "g0", Market: "TOTAL", Side: "OVER", Line: new(48.5), Odds: -110},
		board.Row{GameID: "g0", Market: "SPREAD", Team: "H0", Side: "TEAM", Line: new(-3.5), Odds: -110},
	)

	for target := 2; target <= 6; target++ {
		t.Run(fmt.Sprintf("%d-legs", target), func(t *testing.T) {
			t.Parallel()

			parlays := board.OptimizeParlays(rows, games, board.OptimizeOptions{
				TargetLegs: target,
				RiskMode:   board.RiskBalanced,
			})
			require.NotEmpty(t, parlays)
			for _, p := range parlays {
				assert.Len(t, p.Legs, target)
				assert.Equal(t, 1, maxLegsInOneGame(p, nil), "expected cross-game default (1 leg/game)")
			}
		})
	}
}

func TestOptimizeParlaysShortSlateFallback(t *testing.T) {
	t.Parallel()

	allRows, allGames := optimizerFixture()
	shortGames := map[string]analyzer.Game{
		"g0": allGames["g0"],
		"g1": allGames["g1"],
	}
	var shortRows []board.Row
	for _, r := range allRows {
		if r.GameID == "g0" || r.GameID == "g1" {
			shortRows = append(shortRows, r)
		}
	}

	t.Run("empty slip 4 legs on 2 games", func(t *testing.T) {
		t.Parallel()

		parlays := board.OptimizeParlays(shortRows, shortGames, board.OptimizeOptions{
			TargetLegs: 4,
			RiskMode:   board.RiskBalanced,
		})
		require.NotEmpty(t, parlays, "expected fallback to 2 legs/game on 2-game slate")
		for _, p := range parlays {
			assert.Len(t, p.Legs, 4)
			assert.LessOrEqual(t, maxLegsInOneGame(p, nil), 2)
		}
	})

	t.Run("partial slip 4 legs on 2 games", func(t *testing.T) {
		t.Parallel()

		slipLegs := []analyzer.Leg{
			{
				ID:         1,
				GameID:     "g0",
				Market:     "RECEPTIONS",
				Team:       "H0",
				PlayerID:   "p_safe_0",
				PlayerName: "Safe WR 0",
				Position:   "WR",
				Side:       "OVER",
				Line:       new(4.5),
				Odds:       -145,
			},
		}
		parlays := board.OptimizeParlays(shortRows, shortGames, board.OptimizeOptions{
			TargetLegs: 4,
			RiskMode:   board.RiskBalanced,
			SlipLegs:   slipLegs,
		})
		require.NotEmpty(t, parlays, "expected fallback to 2 legs/game when pool alone looks large enough")
		for _, p := range parlays {
			assert.Len(t, p.Legs, 3)
			assert.LessOrEqual(t, maxLegsInOneGame(p, slipLegs), 2)
		}
	})
}

func TestOptimizeParlaysSingleGameSlate(t *testing.T) {
	t.Parallel()

	allRows, allGames := optimizerFixture()
	singleGames := map[string]analyzer.Game{"g0": allGames["g0"]}
	var singleRows []board.Row
	for _, r := range allRows {
		if r.GameID == "g0" {
			singleRows = append(singleRows, r)
		}
	}

	parlays := board.OptimizeParlays(singleRows, singleGames, board.OptimizeOptions{
		TargetLegs: 3,
		RiskMode:   board.RiskBalanced,
	})
	require.NotEmpty(t, parlays, "single-game slate should disable maxPerGame cap")
	for _, p := range parlays {
		assert.Len(t, p.Legs, 3)
		for _, leg := range p.Legs {
			assert.Equal(t, "g0", leg.Row.GameID)
		}
	}
}

// BenchmarkOptimizeParlaysFullSlate measures 5-leg and 6-leg optimization over
// a full 16-game NFL slate across every risk mode.
func BenchmarkOptimizeParlaysFullSlate(b *testing.B) {
	rows, games, _ := fullSlateHighlightFixture()

	for _, target := range []int{5, 6} {
		for _, mode := range []board.RiskMode{board.RiskSafe, board.RiskBalanced, board.RiskLongshot} {
			opts := board.OptimizeOptions{
				TargetLegs:    target,
				ExcludePicked: true,
				RiskMode:      mode,
			}
			b.Run(fmt.Sprintf("target=%d/mode=%s", target, mode), func(b *testing.B) {
				// Warm lazy loads so they do not land inside the timed runs.
				if len(board.OptimizeParlays(rows, games, opts)) > 2 {
					b.Fatal("expected at most 2 parlays")
				}
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					if len(board.OptimizeParlays(rows, games, opts)) > 2 {
						b.Fatal("expected at most 2 parlays")
					}
				}
			})
		}
	}
}

func assertBoostEligibleCombo(
	t *testing.T,
	goal board.BoostGoal,
	slipLegs []analyzer.Leg,
	p board.ParlayHighlight,
	games map[string]analyzer.Game,
) {
	t.Helper()
	boostLegs := make([]board.BoostLeg, 0, len(slipLegs)+len(p.Legs))
	analyzerLegs := make([]analyzer.Leg, 0, len(slipLegs)+len(p.Legs))
	for i, sl := range slipLegs {
		boostLegs = append(boostLegs, board.BoostLeg{GameID: sl.GameID, Odds: sl.Odds})
		sl.ID = int64(i + 1)
		analyzerLegs = append(analyzerLegs, sl)
	}
	for i, l := range p.Legs {
		bl := board.BoostLeg{GameID: l.Row.GameID, Odds: l.Row.Odds}
		if l.Row.DK != nil {
			bl.DKOdds = l.Row.DK.Odds
		}
		if l.Row.FD != nil {
			bl.FDOdds = l.Row.FD.Odds
		}
		boostLegs = append(boostLegs, bl)
		al := board.RowToAnalyzerLeg(l.Row)
		al.ID = int64(len(slipLegs) + i + 1)
		analyzerLegs = append(analyzerLegs, al)
	}
	status := board.EvaluateBoostGoal(goal, boostLegs)
	assert.True(t, status.Eligible, "expected combo to satisfy boost goal; rules=%+v", status.Rules)
	assert.Equal(t, status.CombinedAmerican, p.CombinedOdds)
	assertNoRedLint(t, analyzerLegs, games)
}

func TestOptimizeParlaysBoostSGPAndSGPPlus(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()

	t.Run("SGP locks to one game and respects required game", func(t *testing.T) {
		t.Parallel()

		goal := board.BoostGoal{
			Book:           "draftkings",
			BoostPct:       50,
			Type:           board.BoostSGP,
			MinLegs:        3,
			MinCombinedOdd: 300,
			RequiredGameID: "g2",
		}
		got := board.OptimizeParlays(rows, games, board.OptimizeOptions{
			RiskMode: board.RiskBalanced,
			Boost:    &goal,
		})
		require.NotEmpty(t, got)
		for _, p := range got {
			assert.Len(t, p.Legs, 3)
			for _, l := range p.Legs {
				assert.Equal(t, "g2", l.Row.GameID)
			}
			assertBoostEligibleCombo(t, goal, nil, p, games)
		}
	})

	t.Run("SGP+ defaults to 3 legs with 2 in one game and 1 in another", func(t *testing.T) {
		t.Parallel()

		goal := board.BoostGoal{
			Book:           "fanduel",
			BoostPct:       25,
			Type:           board.BoostSGPPlus,
			MinLegs:        3,
			MinCombinedOdd: 300,
			RequiredGameID: "g5",
		}
		got := board.OptimizeParlays(rows, games, board.OptimizeOptions{
			RiskMode: board.RiskBalanced,
			Boost:    &goal,
		})
		require.NotEmpty(t, got)
		for _, p := range got {
			assert.Len(t, p.Legs, 3)
			assertBoostEligibleCombo(t, goal, nil, p, games)
		}
	})

	t.Run("SGP+ completes partial slip across games", func(t *testing.T) {
		t.Parallel()

		slipLegs := []analyzer.Leg{
			{
				ID:         1,
				GameID:     "g0",
				Market:     "RECEPTIONS",
				Team:       "H0",
				PlayerID:   "p_safe_0",
				PlayerName: "Safe WR 0",
				Position:   "WR",
				Side:       "OVER",
				Line:       new(4.5),
				Odds:       -145,
			},
		}
		goal := board.BoostGoal{
			Book:           "draftkings",
			BoostPct:       25,
			Type:           board.BoostSGPPlus,
			MinLegs:        3,
			MinCombinedOdd: 250,
		}
		got := board.OptimizeParlays(rows, games, board.OptimizeOptions{
			TargetLegs: 4,
			RiskMode:   board.RiskBalanced,
			SlipLegs:   slipLegs,
			Boost:      &goal,
		})
		require.NotEmpty(t, got)
		for _, p := range got {
			assert.Len(t, p.Legs, 3)
			assertBoostEligibleCombo(t, goal, slipLegs, p, games)
		}
	})

	t.Run("TargetLegs raised to Boost.MinLegs when lower", func(t *testing.T) {
		t.Parallel()

		goal := board.BoostGoal{
			Book:    "fanduel",
			Type:    board.BoostAny,
			MinLegs: 4,
		}
		got := board.OptimizeParlays(rows, games, board.OptimizeOptions{
			TargetLegs: 2,
			RiskMode:   board.RiskBalanced,
			Boost:      &goal,
		})
		require.NotEmpty(t, got)
		for _, p := range got {
			assert.Len(t, p.Legs, 4)
			assertBoostEligibleCombo(t, goal, nil, p, games)
		}
	})
}

func TestOptimizeParlaysBoostMinLegOddUsesBookQuote(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()
	// Give g0's safe leg a DK quote below -200 and an FD quote above -200.
	for i := range rows {
		if rows[i].GameID == "g0" && rows[i].PlayerID == "p_safe_0" {
			rows[i].DK = &board.BookQuote{Book: "draftkings", Odds: -250}
			rows[i].FD = &board.BookQuote{Book: "fanduel", Odds: -150}
		}
	}

	dkGoal := board.BoostGoal{
		Book:           "draftkings",
		Type:           board.BoostSGP,
		MinLegs:        3,
		MinLegOdd:      -200,
		RequiredGameID: "g0",
	}
	assert.Empty(t, board.OptimizeParlays(rows, games, board.OptimizeOptions{
		RiskMode: board.RiskBalanced,
		Boost:    &dkGoal,
	}), "g0 only has 2 legs meeting DK -200 floor")

	fdGoal := board.BoostGoal{
		Book:           "fanduel",
		Type:           board.BoostSGP,
		MinLegs:        3,
		MinLegOdd:      -200,
		RequiredGameID: "g0",
	}
	got := board.OptimizeParlays(rows, games, board.OptimizeOptions{
		RiskMode: board.RiskBalanced,
		Boost:    &fdGoal,
	})
	require.NotEmpty(t, got)
	for _, p := range got {
		assertBoostEligibleCombo(t, fdGoal, nil, p, games)
	}
}

func TestOptimizeParlaysBoostImpossibleConstraints(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()
	singleGames := map[string]analyzer.Game{"g0": games["g0"]}
	var singleRows []board.Row
	for _, r := range rows {
		if r.GameID == "g0" {
			singleRows = append(singleRows, r)
		}
	}

	cases := []struct {
		name  string
		rows  []board.Row
		games map[string]analyzer.Game
		opts  board.OptimizeOptions
	}{
		{
			name:  "SGP+ on single-game slate",
			rows:  singleRows,
			games: singleGames,
			opts: board.OptimizeOptions{
				TargetLegs: 3,
				Boost:      &board.BoostGoal{Book: "draftkings", Type: board.BoostSGPPlus},
			},
		},
		{
			name:  "SGP+ with TargetLegs 2",
			rows:  rows,
			games: games,
			opts: board.OptimizeOptions{
				TargetLegs: 2,
				Boost:      &board.BoostGoal{Book: "draftkings", Type: board.BoostSGPPlus},
			},
		},
		{
			name:  "SGP with slip legs from two games",
			rows:  rows,
			games: games,
			opts: board.OptimizeOptions{
				TargetLegs: 3,
				SlipLegs: []analyzer.Leg{
					{GameID: "g0", Market: "SPREAD", Team: "H0", Side: "TEAM", Odds: -110},
					{GameID: "g1", Market: "SPREAD", Team: "H1", Side: "TEAM", Odds: -110},
				},
				Boost: &board.BoostGoal{Book: "draftkings", Type: board.BoostSGP},
			},
		},
		{
			name:  "SGP with required game conflicting with slip leg",
			rows:  rows,
			games: games,
			opts: board.OptimizeOptions{
				TargetLegs: 3,
				SlipLegs: []analyzer.Leg{
					{GameID: "g0", Market: "SPREAD", Team: "H0", Side: "TEAM", Odds: -110},
				},
				Boost: &board.BoostGoal{Book: "draftkings", Type: board.BoostSGP, RequiredGameID: "g1"},
			},
		},
		{
			name:  "unreachable MinCombinedOdd",
			rows:  rows,
			games: games,
			opts: board.OptimizeOptions{
				TargetLegs: 3,
				Boost:      &board.BoostGoal{Book: "fanduel", Type: board.BoostAny, MinCombinedOdd: 50000},
			},
		},
		{
			name:  "unreachable MinLegOdd",
			rows:  rows,
			games: games,
			opts: board.OptimizeOptions{
				TargetLegs: 3,
				Boost:      &board.BoostGoal{Book: "fanduel", Type: board.BoostAny, MinLegOdd: 1000},
			},
		},
		{
			name:  "existing slip leg below MinLegOdd",
			rows:  rows,
			games: games,
			opts: board.OptimizeOptions{
				TargetLegs: 3,
				SlipLegs: []analyzer.Leg{
					{GameID: "g0", Market: "ML", Team: "H0", Side: "TEAM", Odds: -250},
				},
				Boost: &board.BoostGoal{Book: "fanduel", Type: board.BoostAny, MinLegOdd: -200},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Nil(t, board.OptimizeParlays(tc.rows, tc.games, tc.opts))
		})
	}
}
