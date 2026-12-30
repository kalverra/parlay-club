package analyzer_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestFairProbsForLegsMatchesReviewSlip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "KC", Side: "TEAM", Price: 140, FetchedAt: now},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Team:       "",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Team:       "",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -105,
			FetchedAt:  now,
		},
	}

	legs := []db.Leg{
		{ID: 1, GameID: new(gameID), MarketType: "ML", Team: new("BUF"), Side: new("TEAM"), Odds: -140},
		{ID: 2, GameID: new(gameID), MarketType: "TOTAL", Side: new("OVER"), Line: new(47.5), Odds: -110},
		{
			ID:         3,
			GameID:     new(gameID),
			MarketType: "ANYTIME_TD",
			PlayerName: new("Josh Allen"),
			Side:       new("YES"),
			Odds:       120,
		},
		{ID: 4, MarketType: "SPREAD", Team: new("DAL"), Line: new(-3.5), Odds: -110},
	}

	aLegs := make([]analyzer.Leg, 0, len(legs))
	for _, l := range legs {
		aLegs = append(aLegs, analyzer.LegFromDB(l, "Ada"))
	}
	gamesByID := map[string]analyzer.Game{
		gameID: {
			ID:          gameID,
			Kickoff:     now.Add(time.Hour),
			Sharp:       analyzer.BuildSharpBenchmarks(odds)[gameID],
			SharpByLine: analyzer.BuildSharpLineBenchmarks(odds)[gameID],
		},
	}

	review := analyzer.ReviewSlip(aLegs, gamesByID)
	fromOdds := analyzer.FairProbsForLegs(legs, odds)

	require.Len(t, review.Legs, len(legs))
	require.Len(t, fromOdds, len(legs))
	for _, report := range review.Legs {
		assert.InDelta(t, report.Hit.Prob, fromOdds[report.LegID], 1e-9, "leg %d", report.LegID)
	}
	// Leg 1 has Pinnacle de-vigged fair prob rather than the -140 implied prob.
	assert.Greater(t, fromOdds[1], parlay.ImpliedProb(-140)+0.005)
	// Leg 4 has no game and falls back to implied prob.
	assert.InDelta(t, parlay.ImpliedProb(-110), fromOdds[4], 1e-9)

	// Reusing FairProbResolver across multiple leg slices matches FairProbsForLegs.
	resolver := analyzer.NewFairProbResolver(odds)
	for _, l := range legs {
		single := resolver.ForLegs([]db.Leg{l})
		require.Len(t, single, 1)
		assert.InDelta(t, fromOdds[l.ID], single[l.ID], 1e-9, "resolver leg %d", l.ID)
	}
	assert.Nil(t, resolver.ForLegs(nil))
	var nilResolver *analyzer.FairProbResolver
	assert.Nil(t, nilResolver.ForLegs(nil))
}

func TestFairProbResolverHitChance(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "KC", Side: "TEAM", Price: 140, FetchedAt: now},
		{
			GameID: gameID, Book: "fanduel", MarketType: "TOTAL", Team: "",
			Side: "OVER", Line: new(47.5), Price: -115, FetchedAt: now,
		},
		{
			GameID: gameID, Book: "fanduel", MarketType: "TOTAL", Team: "",
			Side: "UNDER", Line: new(47.5), Price: -105, FetchedAt: now,
		},
	}
	games := map[string]analyzer.Game{
		gameID: {
			ID:          gameID,
			Kickoff:     now.Add(time.Hour),
			Sharp:       analyzer.BuildSharpBenchmarks(odds)[gameID],
			SharpByLine: analyzer.BuildSharpLineBenchmarks(odds)[gameID],
		},
	}
	wantSharp, _, _, ok := parlay.DevigTwoWayPower(-160, 140)
	require.True(t, ok)

	tests := []struct {
		name       string
		leg        db.Leg
		wantNoVig  bool
		wantProb   float64
		wantCounts bool
	}{
		{
			name: "sharp moneyline",
			leg: db.Leg{
				ID: 1, GameID: new(gameID), MarketType: "ML", Team: new("BUF"),
				Side: new("TEAM"), Odds: -140,
			},
			wantNoVig: true, wantProb: wantSharp, wantCounts: true,
		},
		{
			name: "same-book two-way total",
			leg: db.Leg{
				ID: 2, GameID: new(gameID), MarketType: "TOTAL",
				Side: new("OVER"), Line: new(47.5), Odds: -110,
			},
			wantNoVig: true, wantCounts: true,
		},
		{
			name: "one-way anytime touchdown estimate",
			leg: db.Leg{
				ID: 3, GameID: new(gameID), MarketType: "ANYTIME_TD",
				PlayerName: new("Josh Allen"), Side: new("YES"), Odds: 120,
			},
			wantNoVig: true, wantProb: parlay.ImpliedProb(120) / (1 + 0.12), wantCounts: true,
		},
		{
			name: "no game falls back to implied",
			leg: db.Leg{
				ID: 4, MarketType: "SPREAD", Team: new("DAL"), Side: new("TEAM"),
				Line: new(-3.5), Odds: -110,
			},
			wantNoVig: false, wantProb: parlay.ImpliedProb(-110), wantCounts: true,
		},
		{
			name: "unpriced OTHER has no chance",
			leg: db.Leg{
				ID: 5, MarketType: "OTHER", Odds: 0,
			},
			wantNoVig: false, wantProb: 0, wantCounts: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := analyzer.NewFairProbResolver(odds).HitChance(tc.leg)
			assert.Equal(t, tc.wantNoVig, got.NoVig)
			if tc.wantProb > 0 {
				assert.InDelta(t, tc.wantProb, got.Prob, 1e-9)
			} else if !tc.wantNoVig {
				assert.Zero(t, got.Prob)
			}
			assert.Equal(t, tc.wantCounts, got.Percent != "")
			assert.Equal(t, tc.wantCounts, got.Band != 0)
			assert.Equal(t, tc.wantCounts, got.Summary != "")

			gameIDPtr := tc.leg.GameID
			var game analyzer.Game
			if gameIDPtr != nil {
				game = games[*gameIDPtr]
			}
			want := analyzer.GradeLeg(analyzer.LegFromDB(tc.leg, ""), game, gameIDPtr != nil).Hit
			assert.Equal(t, want, got)
		})
	}

	var nilResolver *analyzer.FairProbResolver
	nilGot := nilResolver.HitChance(db.Leg{MarketType: "ML", Odds: -110})
	assert.False(t, nilGot.NoVig)
	assert.InDelta(t, parlay.ImpliedProb(-110), nilGot.Prob, 1e-9)
	assert.Equal(t, "52%", nilGot.Percent)
}

func TestCombineHitChances(t *testing.T) {
	t.Parallel()

	fair := analyzer.HitChance{Prob: 0.5, NoVig: true}
	implied := analyzer.HitChance{Prob: 0.8, NoVig: false}
	tests := []struct {
		name        string
		chances     []analyzer.HitChance
		wantProb    float64
		wantNoVig   bool
		wantPct     string
		wantBand    int
		wantSummary string
	}{
		{
			name:    "empty",
			chances: nil,
		},
		{
			name:     "fair legs stay fair",
			chances:  []analyzer.HitChance{fair, fair},
			wantProb: 0.25, wantNoVig: true, wantPct: "25%", wantBand: 3,
			wantSummary: "A real swing. This is where the fun is.",
		},
		{
			name:     "one implied leg makes the total implied",
			chances:  []analyzer.HitChance{fair, implied},
			wantProb: 0.4, wantNoVig: false, wantPct: "40%", wantBand: 3,
			wantSummary: "A real swing. This is where the fun is.",
		},
		{
			name:     "invalid leg means no chance",
			chances:  []analyzer.HitChance{fair, {}},
			wantProb: 0, wantNoVig: false, wantPct: "", wantBand: 0, wantSummary: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := analyzer.CombineHitChances(tc.chances)
			assert.InDelta(t, tc.wantProb, got.Prob, 1e-12)
			assert.Equal(t, tc.wantNoVig, got.NoVig)
			assert.Equal(t, tc.wantPct, got.Percent)
			assert.Equal(t, tc.wantBand, got.Band)
			assert.Equal(t, tc.wantSummary, got.Summary)
		})
	}
}

func TestHitChanceFromReplay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		prob      float64
		noVig     bool
		odds      int
		wantProb  float64
		wantNoVig bool
		wantPct   string
		wantBand  int
		wantLabel string
	}{
		{
			name: "fair saved chance", prob: 0.52, noVig: true, odds: -110,
			wantProb: 0.52, wantNoVig: true, wantPct: "52%", wantBand: 2,
			wantLabel: "Fair no-vig chance",
		},
		{
			name: "implied saved chance", prob: 0.52, noVig: false, odds: 130,
			wantProb: 0.52, wantNoVig: false, wantPct: "52%", wantBand: 2,
			wantLabel: "Implied from the price",
		},
		{
			name: "invalid chance has no percent", prob: 0, noVig: true, odds: -110,
			wantProb: 0, wantNoVig: false, wantPct: "", wantBand: 0, wantLabel: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := analyzer.HitChanceFromReplay(tc.prob, tc.noVig, tc.odds)
			assert.InDelta(t, tc.wantProb, got.Prob, 1e-12)
			assert.Equal(t, tc.wantNoVig, got.NoVig)
			assert.Equal(t, tc.wantPct, got.Percent)
			assert.Equal(t, tc.wantBand, got.Band)
			assert.Equal(t, tc.wantLabel, got.SourceLabel())
			if tc.odds != 0 {
				assert.InDelta(t, parlay.AmericanToDecimal(tc.odds), got.PayoutMult, 1e-12)
			}
		})
	}
}

func TestHitChanceFromPrice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		odds    int
		want    float64
		wantPct string
	}{
		{name: "even money", odds: 100, want: 0.5, wantPct: "50%"},
		{name: "minus 110", odds: -110, want: parlay.ImpliedProb(-110), wantPct: "52%"},
		{name: "plus 150", odds: 150, want: 0.4, wantPct: "40%"},
		{name: "invalid price", odds: 0, want: 0, wantPct: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := analyzer.HitChanceFromPrice(tc.odds)
			assert.InDelta(t, tc.want, got.Prob, 1e-12)
			assert.False(t, got.NoVig)
			assert.Equal(t, tc.wantPct, got.Percent)
			if tc.odds != 0 {
				assert.Equal(t, "Implied from the price", got.SourceLabel())
				assert.InDelta(t, parlay.AmericanToDecimal(tc.odds), got.PayoutMult, 1e-12)
			} else {
				assert.Empty(t, got.SourceLabel())
			}
		})
	}
}

func TestHitChanceFromTwoWay(t *testing.T) {
	t.Parallel()

	balanced := analyzer.HitChanceFromTwoWay(-113, -113)
	assert.True(t, balanced.NoVig)
	assert.InDelta(t, 0.5, balanced.Prob, 1e-6)
	assert.Equal(t, "50%", balanced.Percent)

	skewed := analyzer.HitChanceFromTwoWay(-115, -105)
	assert.True(t, skewed.NoVig)
	assert.Equal(t, "51%", skewed.Percent)

	oneWay := analyzer.HitChanceFromTwoWay(-113, 0)
	assert.False(t, oneWay.NoVig)
	assert.Equal(t, "53%", oneWay.Percent)
}

func TestFormatOddsWithImplied(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		odds int
		want string
	}{
		{name: "positive", odds: 145, want: "+145 (41% implied)"},
		{name: "negative", odds: -110, want: "-110 (52% implied)"},
		{name: "even money", odds: 100, want: "+100 (50% implied)"},
		{name: "invalid price", odds: 0, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, analyzer.FormatOddsWithImplied(tc.odds))
		})
	}
}

func TestResolveFairRefAltLinesAndMultiTDs(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		// Primary two-way line at 250.5.
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(250.5), Price: -115, IsAlt: false, FetchedAt: now,
		},
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "UNDER", Line: new(250.5), Price: -105, IsAlt: false, FetchedAt: now,
		},
		// Two-way alt line at 224.5.
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(224.5), Price: -200, IsAlt: true, FetchedAt: now,
		},
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "UNDER", Line: new(224.5), Price: 165, IsAlt: true, FetchedAt: now,
		},
		// One-sided alt line at 199.5 (no UNDER).
		{
			GameID: gameID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(199.5), Price: -350, IsAlt: true, FetchedAt: now,
		},
	}

	game := analyzer.Game{
		ID:          gameID,
		Kickoff:     now.Add(time.Hour),
		Sharp:       analyzer.BuildSharpBenchmarks(odds)[gameID],
		SharpByLine: analyzer.BuildSharpLineBenchmarks(odds)[gameID],
		Quotes:      analyzer.BuildMarketQuotes(odds)[gameID],
	}

	t.Run("two-way alt line resolves exact-line fair ref", func(t *testing.T) {
		t.Parallel()
		leg := analyzer.Leg{
			ID: 1, GameID: gameID, Market: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(224.5), Odds: -190,
		}
		ref := analyzer.ResolveFairRef(leg, game)
		assert.Equal(t, analyzer.FairSourceTwoWay, ref.Source)
		require.NotNil(t, ref.Line)
		assert.InDelta(t, 224.5, *ref.Line, 1e-9)
		wantProb, _, _, ok := parlay.DevigTwoWayPower(-200, 165)
		require.True(t, ok)
		assert.InDelta(t, wantProb, ref.Prob, 1e-9)
	})

	t.Run("one-sided alt line falls back to implied prob", func(t *testing.T) {
		t.Parallel()
		leg := analyzer.Leg{
			ID: 2, GameID: gameID, Market: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(199.5), Odds: -350,
		}
		ref := analyzer.ResolveFairRef(leg, game)
		assert.Equal(t, analyzer.FairSourceNone, ref.Source)

		report := analyzer.GradeLeg(leg, game, true)
		assert.False(t, report.Hit.NoVig)
		assert.InDelta(t, parlay.ImpliedProb(-350), report.Hit.Prob, 1e-9)
	})

	t.Run("primary anytime TD keeps 12% estimate while 2+ and 3+ TDs fall back to implied", func(t *testing.T) {
		t.Parallel()
		primaryTD := analyzer.Leg{
			ID: 3, GameID: gameID, Market: "ANYTIME_TD", Team: "BUF",
			PlayerName: "James Cook", Side: "YES", Odds: 120,
		}
		primaryRef := analyzer.ResolveFairRef(primaryTD, game)
		assert.Equal(t, analyzer.FairSourceOneWayEst, primaryRef.Source)
		assert.InDelta(t, parlay.ImpliedProb(120)/1.12, primaryRef.Prob, 1e-9)

		twoTD := analyzer.Leg{
			ID: 4, GameID: gameID, Market: "ANYTIME_TD", Team: "BUF",
			PlayerName: "James Cook", Side: "YES", Line: new(1.5), Odds: 450,
		}
		twoRef := analyzer.ResolveFairRef(twoTD, game)
		assert.Equal(t, analyzer.FairSourceNone, twoRef.Source)
		twoReport := analyzer.GradeLeg(twoTD, game, true)
		assert.False(t, twoReport.Hit.NoVig)
		assert.InDelta(t, parlay.ImpliedProb(450), twoReport.Hit.Prob, 1e-9)

		threeTD := analyzer.Leg{
			ID: 5, GameID: gameID, Market: "ANYTIME_TD", Team: "BUF",
			PlayerName: "James Cook", Side: "YES", Line: new(2.5), Odds: 1800,
		}
		threeRef := analyzer.ResolveFairRef(threeTD, game)
		assert.Equal(t, analyzer.FairSourceNone, threeRef.Source)
		threeReport := analyzer.GradeLeg(threeTD, game, true)
		assert.False(t, threeReport.Hit.NoVig)
		assert.InDelta(t, parlay.ImpliedProb(1800), threeReport.Hit.Prob, 1e-9)
	})
}
