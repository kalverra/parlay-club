package progress_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/progress"
)

func TestMarketSpread(t *testing.T) {
	t.Parallel()

	line := func(v float64) *float64 { return &v }

	spread, ok := progress.MarketSpread(market.Spread, line(-3.5))
	require.True(t, ok)
	assert.InDelta(t, 13.5, spread, 1e-9)

	ml, ok := progress.MarketSpread(market.ML, nil)
	require.True(t, ok)
	assert.InDelta(t, 13.5, ml, 1e-9)

	total, ok := progress.MarketSpread(market.Total, line(45.5))
	require.True(t, ok)
	assert.InDelta(t, 13.5, total, 1e-9)

	teamTotal, ok := progress.MarketSpread(market.TeamTotal, line(24.5))
	require.True(t, ok)
	assert.InDelta(t, 9.5, teamTotal, 1e-9)

	passYds, ok := progress.MarketSpread(market.PassYds, line(300))
	require.True(t, ok)
	assert.InDelta(t, 0.30*300, passYds, 1e-9)

	receptions, ok := progress.MarketSpread(market.Receptions, line(5))
	require.True(t, ok)
	assert.InDelta(t, 0.40*5, receptions, 1e-9)

	passTDs, ok := progress.MarketSpread(market.PassTDs, line(2))
	require.True(t, ok)
	assert.InDelta(t, math.Sqrt(2), passTDs, 1e-9)

	_, ok = progress.MarketSpread(market.AnytimeTD, nil)
	assert.False(t, ok, "touchdown scorer bets have no closeness spread")
	_, ok = progress.MarketSpread(market.Other, line(1))
	assert.False(t, ok, "free-text bets have no closeness spread")
	_, ok = progress.MarketSpread(market.PassYds, nil)
	assert.False(t, ok, "props without a line have no spread")
}
