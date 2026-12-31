package analyzer_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func marketKey(market, team, player, side string, line *float64) analyzer.SharpLineKey {
	key := analyzer.SharpLineKey{
		MarketType: market,
		Team:       team,
		PlayerName: player,
		Side:       side,
	}
	if line != nil {
		key.HasLine = true
		key.LineScaled = int64(math.Round(*line * 1e6))
	}
	return key
}

func gameWithQuote(leg analyzer.Leg, median, hold float64, books int) analyzer.Game {
	player := ""
	if leg.PlayerName != "" {
		player = db.NormalizePlayerName(leg.PlayerName)
	}
	key := marketKey(leg.Market, leg.Team, player, leg.Side, leg.Line)
	return analyzer.Game{
		Quotes: map[analyzer.SharpLineKey]analyzer.MarketQuote{
			key: {MedianImplied: median, HoldPct: hold, BookCount: books},
		},
	}
}

func withQuote(leg analyzer.Leg, median, hold float64, books int) analyzer.Game {
	return gameWithQuote(leg, median, hold, books)
}

func TestGradeLegValueTable(t *testing.T) {
	t.Parallel()

	spreadLine := func(v float64) *float64 { return &v }
	propLine := 265.5

	tests := []struct {
		name        string
		leg         analyzer.Leg
		game        analyzer.Game
		wantScore   int
		wantTag     analyzer.PriceTag
		wantCodes   []string
		wantVerdict string
	}{
		{
			name: "fair +250 prop at 4.5% hold",
			leg: analyzer.Leg{
				ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
				Side: "OVER", Line: &propLine, Odds: 250,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{
					Market:     "PASS_YDS",
					Team:       "BUF",
					PlayerName: "Josh Allen",
					Side:       "OVER",
					Line:       &propLine,
				}
				return withQuote(leg, parlay.ImpliedProb(250), 0.045, 4)
			}(),
			wantScore:   90,
			wantTag:     analyzer.PriceTagFair,
			wantCodes:   []string{},
			wantVerdict: "Fair price. Nothing measured wrong.",
		},
		{
			name: "minus 110 spread at the median",
			leg: analyzer.Leg{
				ID: 2, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-3), Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-3)}
				return withQuote(leg, parlay.ImpliedProb(-110), 0.045, 4)
			}(),
			wantScore: 90,
			wantTag:   analyzer.PriceTagFair,
			wantCodes: []string{},
		},
		{
			name: "minus 500 moneyline grades Rip Off on chalk",
			leg:  analyzer.Leg{ID: 3, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -500},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "ML", Team: "BUF", Side: "TEAM"}
				return withQuote(leg, parlay.ImpliedProb(-500), 0.045, 4)
			}(),
			wantScore:   65,
			wantTag:     analyzer.PriceTagRipOff,
			wantCodes:   []string{"chalk_tax"},
			wantVerdict: "Expensive insurance. Pays almost nothing and can still sink you.",
		},
		{
			name: "minus 800 moneyline grades Rip Off",
			leg:  analyzer.Leg{ID: 4, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -800},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "ML", Team: "BUF", Side: "TEAM"}
				return withQuote(leg, parlay.ImpliedProb(-800), 0.045, 4)
			}(),
			wantScore: 50,
			wantTag:   analyzer.PriceTagRipOff,
			wantCodes: []string{"chalk_tax"},
		},
		{
			name: "minus 3.5 takes the bad hook",
			leg: analyzer.Leg{
				ID: 5, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-3.5), Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-3.5)}
				return withQuote(leg, parlay.ImpliedProb(-110), 0.045, 4)
			}(),
			wantScore: 86,
			wantTag:   analyzer.PriceTagFair,
			wantCodes: []string{"key_bad_hook"},
		},
		{
			name: "plus 2.5 takes the bad hook",
			leg: analyzer.Leg{
				ID: 6, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(2.5), Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(2.5)}
				return withQuote(leg, parlay.ImpliedProb(-110), 0.045, 4)
			}(),
			wantScore: 86,
			wantTag:   analyzer.PriceTagFair,
			wantCodes: []string{"key_bad_hook"},
		},
		{
			name: "minus 2.5 earns the good key",
			leg: analyzer.Leg{
				ID: 7, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-2.5), Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-2.5)}
				return withQuote(leg, parlay.ImpliedProb(-110), 0.045, 4)
			}(),
			wantScore:   93,
			wantTag:     analyzer.PriceTagGood,
			wantCodes:   []string{"key_good_side"},
			wantVerdict: "Right side of the key. Love the number.",
		},
		{
			name: "minus 6.5 earns the good key on the other side of 7",
			leg: analyzer.Leg{
				ID: 16, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-6.5), Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(-6.5)}
				return withQuote(leg, parlay.ImpliedProb(-110), 0.045, 4)
			}(),
			wantScore:   93,
			wantTag:     analyzer.PriceTagGood,
			wantCodes:   []string{"key_good_side"},
			wantVerdict: "Right side of the key. Love the number.",
		},
		{
			name: "plus 7.5 earns the good key",
			leg: analyzer.Leg{
				ID: 8, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(7.5), Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: spreadLine(7.5)}
				return withQuote(leg, parlay.ImpliedProb(-110), 0.045, 4)
			}(),
			wantScore: 93,
			wantTag:   analyzer.PriceTagGood,
			wantCodes: []string{"key_good_side"},
		},
		{
			name: "15 percent hold costs 20",
			leg: analyzer.Leg{
				ID: 9, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
				Side: "OVER", Line: &propLine, Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{
					Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
					Side: "OVER", Line: &propLine,
				}
				return withQuote(leg, parlay.ImpliedProb(-110), 0.15, 4)
			}(),
			wantScore: 70,
			wantTag:   analyzer.PriceTagRipOff,
			wantCodes: []string{"hold_drag"},
		},
		{
			name: "anytime touchdown uses the estimated baseline",
			leg: analyzer.Leg{
				ID: 10, Market: "ANYTIME_TD", Team: "BUF", PlayerName: "James Cook",
				Side: "YES", Odds: 300,
			},
			game:        analyzer.Game{},
			wantScore:   90,
			wantTag:     analyzer.PriceTagFair,
			wantCodes:   []string{"hold_drag_est", "price_thin"},
			wantVerdict: "No market read yet. Nothing was measured against this price.",
		},
		{
			name: "two books gives the thin price info row",
			leg: analyzer.Leg{
				ID: 11, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
				Side: "OVER", Line: &propLine, Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{
					Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
					Side: "OVER", Line: &propLine,
				}
				return withQuote(leg, 0.60, 0.045, 2)
			}(),
			wantScore:   90,
			wantTag:     analyzer.PriceTagFair,
			wantCodes:   []string{"price_thin"},
			wantVerdict: "No market read yet. Nothing was measured against this price.",
		},
		{
			name: "better than median by three points",
			leg: analyzer.Leg{
				ID: 12, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
				Side: "OVER", Line: &propLine, Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{
					Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
					Side: "OVER", Line: &propLine,
				}
				return withQuote(leg, parlay.ImpliedProb(-110)+0.03, 0.045, 4)
			}(),
			wantScore: 94,
			wantTag:   analyzer.PriceTagGood,
			wantCodes: []string{"price_best"},
		},
		{
			name: "better than median by one point",
			leg: analyzer.Leg{
				ID: 13, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
				Side: "OVER", Line: &propLine, Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{
					Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
					Side: "OVER", Line: &propLine,
				}
				return withQuote(leg, parlay.ImpliedProb(-110)+0.01, 0.045, 4)
			}(),
			wantScore: 92,
			wantTag:   analyzer.PriceTagGood,
			wantCodes: []string{"price_good"},
		},
		{
			name: "worse than median by one point",
			leg: analyzer.Leg{
				ID: 14, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
				Side: "OVER", Line: &propLine, Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{
					Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
					Side: "OVER", Line: &propLine,
				}
				return withQuote(leg, parlay.ImpliedProb(-110)-0.01, 0.045, 4)
			}(),
			wantScore:   88,
			wantTag:     analyzer.PriceTagFair,
			wantCodes:   []string{"price_short"},
			wantVerdict: "Slightly over the market, still a fair price.",
		},
		{
			name: "worse than median by two points",
			leg: analyzer.Leg{
				ID: 15, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
				Side: "OVER", Line: &propLine, Odds: -110,
			},
			game: func() analyzer.Game {
				leg := analyzer.Leg{
					Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
					Side: "OVER", Line: &propLine,
				}
				return withQuote(leg, parlay.ImpliedProb(-110)-0.02, 0.045, 4)
			}(),
			wantScore:   85,
			wantTag:     analyzer.PriceTagRipOff,
			wantCodes:   []string{"price_poor"},
			wantVerdict: "Worst price around, and the market knows it.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			report := analyzer.GradeLeg(tc.leg, tc.game, true)
			assert.Equal(t, tc.leg.ID, report.LegID)
			assert.Equal(t, tc.wantScore, report.Value.Score)
			assert.Equal(t, tc.wantTag, report.Value.Tag)

			codes := make([]string, len(report.Value.Rows))
			for i, row := range report.Value.Rows {
				codes[i] = row.Code
			}
			assert.Equal(t, tc.wantCodes, codes)
			if tc.wantVerdict != "" {
				assert.Equal(t, tc.wantVerdict, report.Value.Verdict)
			}

			sum := 90
			for _, row := range report.Value.Rows {
				sum += row.Impact
			}
			assert.Equal(t, report.Value.Score, sum, "sum invariant")
		})
	}
}

func TestReadMarket(t *testing.T) {
	t.Parallel()

	propLine := 265.5
	leg := analyzer.Leg{
		ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
		Side: "OVER", Line: &propLine, Odds: -110,
	}
	implied := parlay.ImpliedProb(-110)
	noPrice := leg
	noPrice.Odds = 0

	tests := []struct {
		name         string
		leg          analyzer.Leg
		game         analyzer.Game
		wantBooks    int
		wantCompared bool
		wantBetter   float64
		wantHold     float64
		wantRowCode  string
		wantDetail   string
	}{
		{
			name:         "better than median by three points",
			leg:          leg,
			game:         withQuote(leg, implied+0.03, 0.075, 5),
			wantBooks:    5,
			wantCompared: true,
			wantBetter:   3,
			wantHold:     7.5,
			wantRowCode:  "price_best",
			wantDetail:   "You are 3 points better than the median book. Median of 5 books.",
		},
		{
			name:         "better than median by one point",
			leg:          leg,
			game:         withQuote(leg, implied+0.01, 0.045, 4),
			wantBooks:    4,
			wantCompared: true,
			wantBetter:   1,
			wantHold:     4.5,
			wantRowCode:  "price_good",
			wantDetail:   "You are 1 points better than the median book. Median of 4 books.",
		},
		{
			name:         "even with median",
			leg:          leg,
			game:         withQuote(leg, implied, 0.045, 5),
			wantBooks:    5,
			wantCompared: true,
			wantBetter:   0,
			wantHold:     4.5,
			wantRowCode:  "",
		},
		{
			name:         "worse than median by one and a half points",
			leg:          leg,
			game:         withQuote(leg, implied-0.015, 0.045, 5),
			wantBooks:    5,
			wantCompared: true,
			wantBetter:   -1.5,
			wantHold:     4.5,
			wantRowCode:  "price_short",
			wantDetail:   "You are 1.5 points over the median book. Median of 5 books.",
		},
		{
			name:         "worse than median by two points",
			leg:          leg,
			game:         withQuote(leg, implied-0.02, 0.045, 4),
			wantBooks:    4,
			wantCompared: true,
			wantBetter:   -2,
			wantHold:     4.5,
			wantRowCode:  "price_poor",
			wantDetail:   "You are 2 points over the median book. Median of 4 books.",
		},
		{
			name:         "too few books",
			leg:          leg,
			game:         withQuote(leg, implied+0.03, 0.045, 2),
			wantBooks:    2,
			wantCompared: false,
			wantBetter:   0,
			wantHold:     4.5,
			wantRowCode:  "price_thin",
			wantDetail:   "Only 2 books priced this one, so there is no market read.",
		},
		{
			name:         "unknown hold never uses the baseline estimate",
			leg:          leg,
			game:         withQuote(leg, implied+0.03, 0, 4),
			wantBooks:    4,
			wantCompared: true,
			wantBetter:   3,
			wantHold:     0,
			wantRowCode:  "price_best",
			wantDetail:   "You are 3 points better than the median book. Median of 4 books.",
		},
		{
			name:         "no quote",
			leg:          leg,
			game:         analyzer.Game{},
			wantBooks:    0,
			wantCompared: false,
			wantBetter:   0,
			wantHold:     0,
			wantRowCode:  "price_thin",
			wantDetail:   "No book has a two-way price on this one yet.",
		},
		{
			name:         "missing price",
			leg:          noPrice,
			game:         withQuote(leg, implied+0.03, 0.045, 4),
			wantBooks:    4,
			wantCompared: false,
			wantBetter:   0,
			wantHold:     4.5,
			wantRowCode:  "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			read := analyzer.ReadMarket(tc.leg, tc.game)
			assert.Equal(t, tc.wantBooks, read.Books)
			assert.Equal(t, tc.wantCompared, read.Compared)
			assert.InDelta(t, tc.wantBetter, read.PointsBetter, 1e-9)
			assert.InDelta(t, tc.wantHold, read.HoldPct, 1e-9)

			report := analyzer.GradeLeg(tc.leg, tc.game, true)
			var priceRows []analyzer.Explanation
			for _, row := range report.Value.Rows {
				if row.Label == "Price vs. market" {
					priceRows = append(priceRows, row)
				}
			}
			if tc.wantRowCode == "" {
				assert.Empty(t, priceRows)
				return
			}
			require.Len(t, priceRows, 1)
			assert.Equal(t, tc.wantRowCode, priceRows[0].Code)
			assert.Equal(t, tc.wantDetail, priceRows[0].Detail)
		})
	}
}

func TestGradeLegNoValueWithoutMarketPrice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		leg     analyzer.Leg
		game    analyzer.Game
		hasGame bool
	}{
		{
			name: "no price",
			leg:  analyzer.Leg{ID: 1, Market: "PASS_YDS", Team: "BUF", Side: "OVER", Odds: 0},
			game: analyzer.Game{},
		},
		{
			name:    "other market",
			leg:     analyzer.Leg{ID: 2, Market: "OTHER", Odds: -110},
			game:    analyzer.Game{},
			hasGame: true,
		},
		{
			name: "no game",
			leg:  analyzer.Leg{ID: 3, Market: "PASS_YDS", Team: "BUF", Side: "OVER", Odds: -110},
			game: analyzer.Game{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			report := analyzer.GradeLeg(tc.leg, tc.game, tc.hasGame)
			assert.Empty(t, report.Value.Tag)
			assert.Zero(t, report.Value.Score)
			assert.Nil(t, report.Value.Rows)
		})
	}

	report := analyzer.GradeLeg(
		analyzer.Leg{ID: 4, Market: "PASS_YDS", Team: "BUF", Side: "OVER", Odds: -10000},
		analyzer.Game{},
		false,
	)
	assert.Equal(t, 1, report.Hit.Band)
	assert.Equal(t, ">99%", report.Hit.Percent)
}

func TestHitChanceBandsAndPayout(t *testing.T) {
	t.Parallel()

	noGame := analyzer.GradeLeg(analyzer.Leg{ID: 1, Market: "PASS_YDS", Odds: 250}, analyzer.Game{}, false)
	assert.InDelta(t, parlay.ImpliedProb(250), noGame.Hit.Prob, 1e-12)
	assert.False(t, noGame.Hit.NoVig)
	assert.Equal(t, "29%", noGame.Hit.Percent)
	assert.Equal(t, 3, noGame.Hit.Band)
	assert.Equal(t, "A real swing. This is where the fun is.", noGame.Hit.Summary)
	assert.InDelta(t, 3.5, noGame.Hit.PayoutMult, 1e-12)
	assert.Zero(t, noGame.Hit.PayoutShare)

	clamped := analyzer.GradeLeg(analyzer.Leg{ID: 2, Market: "ML", Odds: -10000}, analyzer.Game{}, false)
	assert.Equal(t, ">99%", clamped.Hit.Percent)
	assert.Equal(t, 1, clamped.Hit.Band)

	longShot := analyzer.GradeLeg(analyzer.Leg{ID: 3, Market: "ML", Odds: 25000}, analyzer.Game{}, false)
	assert.Equal(t, "<1%", longShot.Hit.Percent)
	assert.Equal(t, 4, longShot.Hit.Band)
	assert.Equal(t, "Long shot. Small stake, big dream.", longShot.Hit.Summary)

	leg := analyzer.Leg{ID: 4, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -150}
	game := analyzer.Game{
		SharpByLine: map[analyzer.SharpLineKey]analyzer.SharpQuote{
			marketKey("ML", "BUF", "", "TEAM", nil): {
				FairProb: 0.62, PowerFairProb: 0.62, Tier: 1, BookCount: 2,
			},
		},
	}
	withRef := analyzer.GradeLeg(leg, game, true)
	assert.InDelta(t, 0.62, withRef.Hit.Prob, 1e-12)
	assert.True(t, withRef.Hit.NoVig)
	assert.Equal(t, "62%", withRef.Hit.Percent)
	assert.Equal(t, 2, withRef.Hit.Band)
	assert.Equal(t, "About a coin flip. The payout carries the upside.", withRef.Hit.Summary)
}

func TestValueScoreIgnoresWinProbability(t *testing.T) {
	t.Parallel()

	line := 265.5
	for _, price := range []int{400, 300, 250, 200, 150, 125, 110, 100, -105, -110, -125, -150, -200, -240} {
		leg := analyzer.Leg{
			ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
			Side: "OVER", Line: &line, Odds: price,
		}
		game := withQuote(leg, parlay.ImpliedProb(price), 0.045, 4)
		report := analyzer.GradeLeg(leg, game, true)

		assert.Equal(t, 90, report.Value.Score, "price %d must score on price, not chance", price)
		assert.Equal(t, analyzer.PriceTagFair, report.Value.Tag, "price %d has no positive measured row", price)
		assert.Empty(t, report.Value.Rows, "price %d has no reason to move", price)
	}

	chalky := analyzer.Leg{
		ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
		Side: "OVER", Line: &line, Odds: -260,
	}
	report := analyzer.GradeLeg(chalky, withQuote(chalky, parlay.ImpliedProb(-260), 0.045, 4), true)
	assert.Equal(t, 82, report.Value.Score)
	require.Len(t, report.Value.Rows, 1)
	assert.Equal(t, "chalk_tax", report.Value.Rows[0].Code)
}

func TestValueFactsOrdersByImpact(t *testing.T) {
	t.Parallel()

	line := -3.5
	leg := analyzer.Leg{
		ID: 1, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &line, Odds: -500,
	}
	game := withQuote(leg, 0.8033, 0.15, 4)
	report := analyzer.GradeLeg(leg, game, true)

	require.NotEmpty(t, report.Value.Rows)
	facts := report.Value.Facts()
	require.Len(t, facts, 3)
	assert.Equal(t, "chalk_tax", facts[0].Code)
	assert.Equal(t, "hold_drag", facts[1].Code)
	assert.Equal(t, "price_poor", facts[2].Code)
}

func TestValueFactsFallsBackToInfoRow(t *testing.T) {
	t.Parallel()

	line := 265.5
	leg := analyzer.Leg{
		ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
		Side: "OVER", Line: &line, Odds: -110,
	}
	game := withQuote(leg, 0.60, 0.045, 2)
	report := analyzer.GradeLeg(leg, game, true)

	facts := report.Value.Facts()
	require.Len(t, facts, 1)
	assert.Equal(t, "price_thin", facts[0].Code)
	assert.Zero(t, facts[0].Impact)
	assert.Contains(t, facts[0].Detail, "2 books")
}

func TestValueFactsKeepsBothInfoRows(t *testing.T) {
	t.Parallel()

	leg := analyzer.Leg{
		ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
		Side: "OVER", Line: new(265.5), Odds: -110,
	}
	report := analyzer.GradeLeg(leg, analyzer.Game{}, true)

	facts := report.Value.Facts()
	require.Len(t, facts, 2)
	assert.Equal(t, "hold_drag_est", facts[0].Code)
	assert.Zero(t, facts[0].Impact)
	assert.Equal(t, "price_thin", facts[1].Code)
	assert.Zero(t, facts[1].Impact)
}

func TestValueFactsPutsMovingRowsBeforeInfoRows(t *testing.T) {
	t.Parallel()

	line := -3.5
	leg := analyzer.Leg{
		ID: 1, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &line, Odds: -110,
	}
	game := withQuote(leg, parlay.ImpliedProb(-110), 0.045, 2)
	report := analyzer.GradeLeg(leg, game, true)
	require.NotEmpty(t, report.Value.Rows)

	facts := report.Value.Facts()
	require.Len(t, facts, 2)
	assert.Equal(t, "key_bad_hook", facts[0].Code)
	assert.Equal(t, -4, facts[0].Impact)
	assert.Equal(t, "price_thin", facts[1].Code)
	assert.Zero(t, facts[1].Impact)
}

func TestValueFactsCapsAtThree(t *testing.T) {
	t.Parallel()

	line := -3.5
	leg := analyzer.Leg{
		ID: 1, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &line, Odds: -500,
	}
	game := withQuote(leg, parlay.ImpliedProb(-500), 0.15, 2)
	report := analyzer.GradeLeg(leg, game, true)
	require.Len(t, report.Value.Rows, 4)

	facts := report.Value.Facts()
	require.Len(t, facts, 3)
	for _, fact := range facts {
		assert.NotZero(t, fact.Impact, "moving rows must fill all three slots")
	}
}

func TestPriceTagHelpersAndBoundaries(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []analyzer.PriceTag{
		analyzer.PriceTagGood,
		analyzer.PriceTagFair,
		analyzer.PriceTagRipOff,
	}, analyzer.PriceTags())

	assert.Equal(t, "good", analyzer.PriceTagGood.Slug())
	assert.Equal(t, "fair", analyzer.PriceTagFair.Slug())
	assert.Equal(t, "rip_off", analyzer.PriceTagRipOff.Slug())
	assert.Empty(t, analyzer.PriceTag("").Slug())
	assert.Empty(t, analyzer.PriceTag("unknown").Slug())

	for _, tc := range []struct {
		raw    string
		want   analyzer.PriceTag
		wantOK bool
	}{
		{raw: "good", want: analyzer.PriceTagGood, wantOK: true},
		{raw: "Good Price", want: analyzer.PriceTagGood, wantOK: true},
		{raw: "  FAIR ", want: analyzer.PriceTagFair, wantOK: true},
		{raw: "fair price", want: analyzer.PriceTagFair, wantOK: true},
		{raw: "rip_off", want: analyzer.PriceTagRipOff, wantOK: true},
		{raw: "RIP OFF", want: analyzer.PriceTagRipOff, wantOK: true},
		{raw: "", wantOK: false},
		{raw: "A", wantOK: false},
	} {
		got, ok := analyzer.ParsePriceTag(tc.raw)
		assert.Equal(t, tc.wantOK, ok, "raw=%q", tc.raw)
		assert.Equal(t, tc.want, got, "raw=%q", tc.raw)
	}

	propLine := 265.5
	propLeg := analyzer.Leg{
		ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
		Side: "OVER", Line: &propLine, Odds: -110,
	}
	badHookSpread := -3.5
	badHookLeg := analyzer.Leg{
		ID: 3, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &badHookSpread, Odds: -110,
	}
	goodKeySpread := -2.5
	goodKeyLeg := analyzer.Leg{
		ID: 4, Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &goodKeySpread, Odds: -110,
	}
	chalkLeg := analyzer.Leg{ID: 5, Market: "ML", Team: "BUF", Side: "TEAM", Odds: -260}

	boundaries := []struct {
		name      string
		leg       analyzer.Leg
		game      analyzer.Game
		wantScore int
		wantTag   analyzer.PriceTag
	}{
		{
			name: "positive row at 88 is Good Price",
			leg:  badHookLeg,
			game: withQuote(badHookLeg, parlay.ImpliedProb(-110)+0.01, 0.045, 4),
			// key_bad_hook (-4) and price_good (+2) net to 88.
			wantScore: 88,
			wantTag:   analyzer.PriceTagGood,
		},
		{
			name:      "chalk alone is Rip Off",
			leg:       chalkLeg,
			game:      withQuote(chalkLeg, parlay.ImpliedProb(-260), 0.045, 4),
			wantScore: 82,
			wantTag:   analyzer.PriceTagRipOff,
		},
		{
			name:      "price poor alone is Rip Off",
			leg:       propLeg,
			game:      withQuote(propLeg, parlay.ImpliedProb(-110)-0.02, 0.045, 4),
			wantScore: 85,
			wantTag:   analyzer.PriceTagRipOff,
		},
		{
			name:      "measured hold two points over is Fair Price",
			leg:       propLeg,
			game:      withQuote(propLeg, parlay.ImpliedProb(-110), 0.07, 4),
			wantScore: 86,
			wantTag:   analyzer.PriceTagFair,
		},
		{
			name:      "measured hold three points over is Rip Off",
			leg:       propLeg,
			game:      withQuote(propLeg, parlay.ImpliedProb(-110), 0.08, 4),
			wantScore: 84,
			wantTag:   analyzer.PriceTagRipOff,
		},
		{
			name: "two stacked non-material negatives are Rip Off",
			leg:  badHookLeg,
			game: withQuote(badHookLeg, parlay.ImpliedProb(-110)-0.01, 0.045, 4),
			// key_bad_hook (-4) and price_short (-2) net to 84.
			wantScore: 84,
			wantTag:   analyzer.PriceTagRipOff,
		},
		{
			name: "positive row beside a material negative is Rip Off",
			leg:  goodKeyLeg,
			game: withQuote(goodKeyLeg, parlay.ImpliedProb(-110), 0.08, 4),
			// key_good_side (+3) and measured hold_drag (-6) net to 87.
			wantScore: 87,
			wantTag:   analyzer.PriceTagRipOff,
		},
	}

	for _, tc := range boundaries {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			report := analyzer.GradeLeg(tc.leg, tc.game, true)
			assert.Equal(t, tc.wantScore, report.Value.Score)
			assert.Equal(t, tc.wantTag, report.Value.Tag)
		})
	}
}

func TestValueChalkTaxOnJuicedSafeAlt(t *testing.T) {
	t.Parallel()

	altLine := 174.5
	leg := analyzer.Leg{
		ID: 1, Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
		Side: "OVER", Line: &altLine, Odds: -450,
	}
	// Fairly priced relative to market, 4.5% hold (no hold_drag), 4 books.
	game := withQuote(leg, parlay.ImpliedProb(-450), 0.045, 4)
	report := analyzer.GradeLeg(leg, game, true)

	assert.Equal(t, analyzer.PriceTagRipOff, report.Value.Tag)
	assert.Equal(t, 65, report.Value.Score)
	require.NotEmpty(t, report.Value.Rows)
	assert.Equal(t, "chalk_tax", report.Value.Rows[0].Code)
	assert.Equal(t, -25, report.Value.Rows[0].Impact)
}

func TestBaselineHoldForExpandedMarkets(t *testing.T) {
	t.Parallel()

	line := 1.5
	cases := []struct {
		market     string
		wantDetail string
	}{
		{
			"PASS_COMP",
			"Typical hold here is about 8.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"PASS_ATT",
			"Typical hold here is about 8.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"PASS_RUSH_YDS",
			"Typical hold here is about 8.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"LONGEST_RUSH",
			"Typical hold here is about 8.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"TARGETS",
			"Typical hold here is about 8.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"LONGEST_REC",
			"Typical hold here is about 8.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"PASS_INT",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"RUSH_TDS",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"REC_TDS",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"FG_MADE",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"XP_MADE",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"SACKS",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"SOLO_TACKLES",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
		{
			"TACKLES_ASSISTS",
			"Typical hold here is about 9.0% (est.), above the 5% line. That is a guess and does not move the tag.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.market, func(t *testing.T) {
			t.Parallel()
			leg := analyzer.Leg{
				ID: 1, Market: tc.market, Team: "BUF", PlayerName: "Test Player",
				Side: "OVER", Line: &line, Odds: -110,
			}
			report := analyzer.GradeLeg(leg, analyzer.Game{}, true)
			require.NotEmpty(t, report.Value.Rows)
			assert.Equal(t, "hold_drag_est", report.Value.Rows[0].Code)
			assert.Zero(t, report.Value.Rows[0].Impact)
			assert.Equal(t, tc.wantDetail, report.Value.Rows[0].Detail)
			assert.Equal(t, 90, report.Value.Score, "estimated hold must not move the score")
			assert.Equal(t, 90+report.Value.Rows[0].Impact, report.Value.Score,
				"score must stay 90 plus row impacts")
		})
	}
}
