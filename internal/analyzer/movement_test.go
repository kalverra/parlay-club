package analyzer_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

func moveQuote(line *float64, price int) analyzer.QuotePoint {
	return analyzer.QuotePoint{
		Line:  line,
		Price: price,
		Hit:   analyzer.HitChanceFromPrice(price),
	}
}

func TestEvaluateMovementMatrix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		market          string
		side            string
		isAlt           bool
		from            analyzer.QuotePoint
		to              analyzer.QuotePoint
		wantMoved       bool
		wantNumeric     string
		wantLineChanged bool
		wantPriceOnly   bool
		wantBuyDelta    int
		wantUnplaced    analyzer.MoveDirection
		wantPlaced      analyzer.MoveDirection
	}{
		{
			name:      "spread favorite line moves down",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(-2.5), -110),
			to:        moveQuote(new(-3.5), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "spread favorite line moves up",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(-3.5), -110),
			to:        moveQuote(new(-2.5), -110),
			wantMoved: true, wantNumeric: "up", wantLineChanged: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "spread underdog line moves up",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(2.5), -110),
			to:        moveQuote(new(3.5), -110),
			wantMoved: true, wantNumeric: "up", wantLineChanged: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "spread underdog line moves down",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(3.5), -110),
			to:        moveQuote(new(2.5), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "total over line moves up",
			market:    "TOTAL",
			side:      "OVER",
			from:      moveQuote(new(43.5), -110),
			to:        moveQuote(new(45.5), -110),
			wantMoved: true, wantNumeric: "up", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "total over line moves down",
			market:    "TOTAL",
			side:      "OVER",
			from:      moveQuote(new(45.5), -110),
			to:        moveQuote(new(43.5), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "total under line moves up",
			market:    "TOTAL",
			side:      "UNDER",
			from:      moveQuote(new(43.5), -110),
			to:        moveQuote(new(45.5), -110),
			wantMoved: true, wantNumeric: "up", wantLineChanged: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "total under line moves down",
			market:    "TOTAL",
			side:      "UNDER",
			from:      moveQuote(new(45.5), -110),
			to:        moveQuote(new(43.5), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "team total over line moves down",
			market:    "TEAM_TOTAL",
			side:      "OVER",
			from:      moveQuote(new(24.5), -110),
			to:        moveQuote(new(23.5), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "team total under line moves up",
			market:    "TEAM_TOTAL",
			side:      "UNDER",
			from:      moveQuote(new(20.5), -110),
			to:        moveQuote(new(21.5), -110),
			wantMoved: true, wantNumeric: "up", wantLineChanged: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "player prop over line moves up",
			market:    "PASS_YDS",
			side:      "OVER",
			from:      moveQuote(new(245.5), -110),
			to:        moveQuote(new(247.5), -110),
			wantMoved: true, wantNumeric: "up", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "player prop over line moves down",
			market:    "REC_YDS",
			side:      "OVER",
			from:      moveQuote(new(52.5), -110),
			to:        moveQuote(new(51.5), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "player prop under line moves down",
			market:    "REC_YDS",
			side:      "UNDER",
			from:      moveQuote(new(65.5), -110),
			to:        moveQuote(new(63.5), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "moneyline favorite odds shorten",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, -140),
			to:        moveQuote(nil, -160),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "moneyline favorite odds lengthen",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, -160),
			to:        moveQuote(nil, -140),
			wantMoved: true, wantNumeric: "down", wantPriceOnly: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "moneyline underdog odds lengthen",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, 150),
			to:        moveQuote(nil, 180),
			wantMoved: true, wantNumeric: "down", wantPriceOnly: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "moneyline underdog odds shorten",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, 180),
			to:        moveQuote(nil, 150),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "anytime td odds lengthen",
			market:    "ANYTIME_TD",
			side:      "YES",
			from:      moveQuote(nil, 140),
			to:        moveQuote(nil, 170),
			wantMoved: true, wantNumeric: "down", wantPriceOnly: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "anytime td odds shorten",
			market:    "ANYTIME_TD",
			side:      "YES",
			from:      moveQuote(nil, 170),
			to:        moveQuote(nil, 140),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "same-line spread price worsens",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(-3.5), -110),
			to:        moveQuote(new(-3.5), -130),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "same-line spread price improves",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(-3.5), -130),
			to:        moveQuote(new(-3.5), -110),
			wantMoved: true, wantNumeric: "down", wantPriceOnly: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "alt prop exact-line price improves",
			market:    "REC_YDS",
			side:      "OVER",
			isAlt:     true,
			from:      moveQuote(new(52.5), 120),
			to:        moveQuote(new(52.5), 160),
			wantMoved: true, wantNumeric: "down", wantPriceOnly: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "alt anytime td exact-line price worsens",
			market:    "ANYTIME_TD",
			side:      "YES",
			isAlt:     true,
			from:      moveQuote(new(1.5), 550),
			to:        moveQuote(new(1.5), 450),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:         "alt leg ignores mismatched line",
			market:       "ANYTIME_TD",
			side:         "YES",
			isAlt:        true,
			from:         moveQuote(new(1.5), 400),
			to:           moveQuote(new(2.5), 800),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:         "other market ignored",
			market:       "OTHER",
			side:         "TEAM",
			from:         moveQuote(nil, -110),
			to:           moveQuote(nil, 150),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:         "zero from price ignored",
			market:       "SPREAD",
			side:         "TEAM",
			from:         moveQuote(new(-2.5), 0),
			to:           moveQuote(new(-3.5), -110),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:         "zero to price ignored",
			market:       "SPREAD",
			side:         "TEAM",
			from:         moveQuote(new(-2.5), -110),
			to:           moveQuote(new(-3.5), 0),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:         "line move below half point ignored",
			market:       "SPREAD",
			side:         "TEAM",
			from:         moveQuote(new(-2.5), -110),
			to:           moveQuote(new(-2.75), -110),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:      "line move exactly half point counts",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(-2.5), -110),
			to:        moveQuote(new(-3.0), -110),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "line noise within epsilon compares price only",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(-3.5), -110),
			to:        moveQuote(new(-3.5005), -130),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "line change dominates price change",
			market:    "SPREAD",
			side:      "TEAM",
			from:      moveQuote(new(-2.5), -110),
			to:        moveQuote(new(-3.5), -105),
			wantMoved: true, wantNumeric: "down", wantLineChanged: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:         "one missing line ignored",
			market:       "SPREAD",
			side:         "TEAM",
			from:         moveQuote(nil, -110),
			to:           moveQuote(new(-3.5), -110),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:         "one or two cents of vig jitter ignored",
			market:       "ML",
			side:         "TEAM",
			from:         moveQuote(nil, -110),
			to:           moveQuote(nil, -112),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:         "price move just below threshold ignored",
			market:       "ML",
			side:         "TEAM",
			from:         moveQuote(nil, -110),
			to:           moveQuote(nil, -105),
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
		{
			name:      "price improvement just above threshold counts",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, -110),
			to:        moveQuote(nil, -103),
			wantMoved: true, wantNumeric: "down", wantPriceOnly: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "price worsening just above threshold counts",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, -103),
			to:        moveQuote(nil, -110),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "chalk price move clears same threshold",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, -300),
			to:        moveQuote(nil, -350),
			wantMoved: true, wantNumeric: "up", wantPriceOnly: true, wantBuyDelta: -1,
			wantUnplaced: analyzer.MoveUnfavorable, wantPlaced: analyzer.MoveFavorable,
		},
		{
			name:      "longshot price move clears same threshold",
			market:    "ML",
			side:      "TEAM",
			from:      moveQuote(nil, 300),
			to:        moveQuote(nil, 350),
			wantMoved: true, wantNumeric: "down", wantPriceOnly: true, wantBuyDelta: 1,
			wantUnplaced: analyzer.MoveFavorable, wantPlaced: analyzer.MoveUnfavorable,
		},
		{
			name:      "paired total header without side still shows market shift",
			market:    "TOTAL",
			side:      "",
			from:      moveQuote(new(43.5), -110),
			to:        moveQuote(new(45.5), -110),
			wantMoved: true, wantNumeric: "up", wantLineChanged: true,
			wantUnplaced: analyzer.MoveNeutral, wantPlaced: analyzer.MoveNeutral,
		},
	}

	for _, tc := range tests {
		for _, perspective := range []analyzer.MovePerspective{
			analyzer.MovePerspectiveMarket,
			analyzer.MovePerspectiveUnplaced,
			analyzer.MovePerspectivePlaced,
		} {
			t.Run(tc.name+"/"+string(perspective), func(t *testing.T) {
				t.Parallel()

				comparison := analyzer.CompareQuote(tc.market, tc.side, tc.isAlt, tc.from, tc.to)
				assert.Equal(t, tc.wantMoved, comparison.Moved)
				assert.Equal(t, tc.wantNumeric, comparison.NumericDir)
				assert.Equal(t, tc.wantLineChanged, comparison.LineChanged)
				assert.Equal(t, tc.wantPriceOnly, comparison.PriceOnly)
				assert.Equal(t, tc.wantBuyDelta, comparison.BuyDelta)

				wantDirection := analyzer.MoveNeutral
				switch perspective {
				case analyzer.MovePerspectiveUnplaced:
					wantDirection = tc.wantUnplaced
				case analyzer.MovePerspectivePlaced:
					wantDirection = tc.wantPlaced
				}

				got := analyzer.EvaluateMovement(
					tc.market, tc.side, tc.isAlt, perspective, tc.from, tc.to,
				)
				assert.Equal(t, perspective, got.Perspective)
				assert.Equal(t, wantDirection, got.Direction)
				assert.Equal(t, tc.wantMoved, got.Moved)
				assert.Equal(t, tc.wantNumeric, got.NumericDir)
				assert.Equal(t, tc.wantLineChanged, got.LineChanged)
				assert.Equal(t, tc.wantPriceOnly, got.PriceOnly)
				assert.Equal(t, tc.from, got.From)
				assert.Equal(t, tc.to, got.To)
			})
		}
	}
}

func TestQuotePointFromPrice(t *testing.T) {
	t.Parallel()

	line := -3.5
	got := analyzer.QuotePointFromPrice(&line, -110)
	require.NotNil(t, got.Line)
	assert.InDelta(t, -3.5, *got.Line, 1e-9)
	assert.Equal(t, -110, got.Price)
	assert.Equal(t, analyzer.HitChanceFromPrice(-110), got.Hit)
	assert.Equal(t, "52%", got.Hit.Percent)

	moneyline := analyzer.QuotePointFromPrice(nil, 150)
	assert.Nil(t, moneyline.Line)
	assert.Equal(t, 150, moneyline.Price)
	assert.Equal(t, analyzer.HitChanceFromPrice(150), moneyline.Hit)
}

func TestEvaluateMovementPreservesHitChance(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "KC", Side: "TEAM", Price: 140, FetchedAt: now},
	}
	resolver := analyzer.NewFairProbResolver(odds)
	fromHit := resolver.HitChance(db.Leg{
		ID: 1, GameID: new(gameID), MarketType: "ML", Team: new("BUF"),
		Side: new("TEAM"), Odds: -140,
	})
	toHit := resolver.HitChance(db.Leg{
		ID: 1, GameID: new(gameID), MarketType: "ML", Team: new("BUF"),
		Side: new("TEAM"), Odds: -160,
	})
	require.True(t, fromHit.NoVig)
	require.True(t, toHit.NoVig)
	require.NotEmpty(t, fromHit.Percent)
	require.NotEmpty(t, toHit.Percent)

	from := analyzer.QuotePoint{Price: -140, Hit: fromHit}
	to := analyzer.QuotePoint{Price: -160, Hit: toHit}
	got := analyzer.EvaluateMovement(
		"ML", "TEAM", false, analyzer.MovePerspectivePlaced, from, to,
	)
	assert.Equal(t, fromHit, got.From.Hit)
	assert.Equal(t, toHit, got.To.Hit)
	assert.Equal(t, analyzer.MoveFavorable, got.Direction)

	customFrom := analyzer.QuotePoint{
		Price: -110,
		Hit:   analyzer.HitChance{Prob: 0.61, NoVig: true, Percent: "61%", Band: 2},
	}
	customTo := analyzer.QuotePoint{
		Price: -130,
		Hit:   analyzer.HitChance{Prob: 0.55, NoVig: true, Percent: "55%", Band: 2},
	}
	custom := analyzer.EvaluateMovement(
		"ML", "TEAM", false, analyzer.MovePerspectiveUnplaced, customFrom, customTo,
	)
	assert.Equal(t, customFrom.Hit, custom.From.Hit)
	assert.Equal(t, customTo.Hit, custom.To.Hit)
	assert.Equal(t, analyzer.MoveUnfavorable, custom.Direction)
}
