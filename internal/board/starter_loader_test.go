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

func starterLoaderFixture() (map[string]analyzer.Game, []board.Row, time.Time) {
	base := time.Date(2026, 11, 15, 16, 0, 0, 0, time.UTC)
	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA", Kickoff: base.Add(2 * time.Hour)},
		"g2": {ID: "g2", Home: "KC", Away: "LV", Kickoff: base.Add(4 * time.Hour)},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL", Kickoff: base.Add(6 * time.Hour)},
	}
	rows := []board.Row{
		{
			GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM",
			Line: new(-2.5), Odds: -110, Text: "BUF -2.5", Kickoff: games["g1"].Kickoff,
		},
		{
			GameID: "g1", Market: "TOTAL", Side: "OVER",
			Line: new(45.5), Odds: -110, Text: "Over 45.5", Kickoff: games["g1"].Kickoff,
		},
		{
			GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM",
			Line: new(-3.0), Odds: -115, Text: "KC -3", Kickoff: games["g2"].Kickoff,
		},
		{
			GameID: "g2", Market: "TOTAL", Side: "OVER",
			Line: new(45.5), Odds: -110, Text: "Over 45.5", Kickoff: games["g2"].Kickoff,
		},
		{
			GameID: "g3", Market: "ML", Team: "PHI", Side: "TEAM",
			Odds: -150, Text: "PHI ML", Kickoff: games["g3"].Kickoff,
		},
		{
			GameID: "g1", Market: "ML", Team: "MIA", Side: "TEAM",
			Odds: -600, Text: "MIA ML", Kickoff: games["g1"].Kickoff,
		},
	}
	return games, rows, base
}

func bumpStarterOddsVersion(t *testing.T, store *db.Store, gameID string, at time.Time) {
	t.Helper()
	line := -4.5
	_, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: gameID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: &line, Price: -120, FetchedAt: at,
		},
		{
			GameID: gameID, Book: "fanduel", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: &line, Price: -118, FetchedAt: at,
		},
	})
	require.NoError(t, err)
}

func TestLoaderStarterBaseCache(t *testing.T) {
	t.Parallel()
	store, week, g1, _, dbNow := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	games, rows, now := starterLoaderFixture()
	req := board.StarterRequest{
		WeekID:   week.ID,
		HomeBook: "draftkings",
		Now:      now,
		Rows:     rows,
		Games:    games,
	}

	// First unconstrained load misses and populates the cache.
	first := loader.LoadStarterBases(req)
	require.NotEmpty(t, first)
	hits, misses := loader.StarterCacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(1), misses)

	// Repeated unconstrained load hits the cache.
	second := loader.LoadStarterBases(req)
	assert.Equal(t, first, second)
	hits, misses = loader.StarterCacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(1), misses)

	// OddsVersion advance invalidates the cached shelf.
	bumpStarterOddsVersion(t, store, g1.ID, dbNow)
	third := loader.LoadStarterBases(req)
	assert.Equal(t, first, third)
	hits, misses = loader.StarterCacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(2), misses)

	// Still before the earliest scoped kickoff hits the rebuilt entry.
	beforeKickoff := req
	beforeKickoff.Now = now.Add(time.Hour)
	fourth := loader.LoadStarterBases(beforeKickoff)
	assert.Equal(t, first, fourth)
	hits, misses = loader.StarterCacheStats()
	assert.Equal(t, uint64(2), hits)
	assert.Equal(t, uint64(2), misses)

	// Reaching the earliest scoped kickoff invalidates the entry.
	atKickoff := req
	atKickoff.Now = now.Add(2 * time.Hour)
	_ = loader.LoadStarterBases(atKickoff)
	hits, misses = loader.StarterCacheStats()
	assert.Equal(t, uint64(2), hits)
	assert.Equal(t, uint64(3), misses)

	// Different locked games in the same week never share a cache entry.
	g1Req := req
	g1Req.Options.LockedGameID = "g1"
	beforeHits, beforeMisses := loader.StarterCacheStats()
	g1Bases := loader.LoadStarterBases(g1Req)
	require.NotEmpty(t, g1Bases)
	for _, base := range g1Bases {
		for _, leg := range base.Legs {
			assert.Equal(t, "g1", leg.Row.GameID)
		}
	}
	hits, misses = loader.StarterCacheStats()
	assert.Equal(t, beforeHits, hits)
	assert.Equal(t, beforeMisses+1, misses)

	g2Req := req
	g2Req.Options.LockedGameID = "g2"
	g2Bases := loader.LoadStarterBases(g2Req)
	require.NotEmpty(t, g2Bases)
	assert.NotEqual(t, g1Bases, g2Bases)
	for _, base := range g2Bases {
		for _, leg := range base.Legs {
			assert.Equal(t, "g2", leg.Row.GameID)
		}
	}
	hits, misses = loader.StarterCacheStats()
	assert.Equal(t, beforeHits, hits)
	assert.Equal(t, beforeMisses+2, misses)

	// Repeating the first locked game hits its own entry.
	assert.Equal(t, g1Bases, loader.LoadStarterBases(g1Req))
	hits, misses = loader.StarterCacheStats()
	assert.Equal(t, beforeHits+1, hits)
	assert.Equal(t, beforeMisses+2, misses)

	// Constrained requests bypass the cache entirely.
	bypassOpts := []board.StarterBaseOptions{
		{SlipLegs: []analyzer.Leg{{
			ID: 1, GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM",
			Line: new(-2.5), Odds: -110,
		}}},
		{ExactLegs: 2},
		{MinHitPct: 1},
		{MaxHitPct: 99},
		{TicketMinHitPct: 1},
		{TicketMaxHitPct: 99},
		{Boost: &board.BoostGoal{
			Book: "draftkings", BoostPct: 25, Type: board.BoostAny, MinLegs: 2,
		}},
	}
	beforeHits, beforeMisses = loader.StarterCacheStats()
	for _, opts := range bypassOpts {
		bypassReq := req
		bypassReq.Options = opts
		got := loader.LoadStarterBases(bypassReq)
		want := board.BuildStarterBases(req.Rows, req.Games, opts)
		assert.Equal(t, want, got)
		afterHits, afterMisses := loader.StarterCacheStats()
		assert.Equal(t, beforeHits, afterHits)
		assert.Equal(t, beforeMisses, afterMisses)
	}
}
