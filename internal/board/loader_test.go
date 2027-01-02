package board_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
)

func seedLoaderFixture(t *testing.T) (*db.Store, db.Week, db.Game, db.Game, time.Time) {
	t.Helper()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)

	now := time.Date(2026, 11, 15, 16, 0, 0, 0, time.UTC)
	startedKickoff := now.Add(-30 * time.Minute)
	futureKickoff := now.Add(2 * time.Hour)

	g1, err := store.UpsertGame(ctx, db.Game{
		ID:        "g1",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   futureKickoff,
		Status:    db.GameScheduled,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	g2, err := store.UpsertGame(ctx, db.Game{
		ID:        "g2",
		WeekID:    week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "LAC",
		HomeName:  "Kansas City Chiefs",
		AwayName:  "Los Angeles Chargers",
		Kickoff:   startedKickoff,
		Status:    db.GameScheduled,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	err = store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "p_allen", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
		{AthleteID: "p_mahomes", FullName: "Patrick Mahomes", Team: "KC", Position: "QB"},
	})
	require.NoError(t, err)

	fetchedAt := now.Add(-15 * time.Minute)
	spreadLine := -3.5
	altLine := 249.5
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &spreadLine,
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     g1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &spreadLine,
			Price:      -108,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       &altLine,
			Price:      -120,
			IsAlt:      true,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     g1.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       &altLine,
			Price:      -118,
			IsAlt:      true,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     g2.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "KC",
			Side:       "TEAM",
			Price:      -150,
			FetchedAt:  fetchedAt,
		},
		{GameID: g2.ID, Book: "fanduel", MarketType: "ML", Team: "KC", Side: "TEAM", Price: -145, FetchedAt: fetchedAt},
	})
	require.NoError(t, err)

	return store, week, g1, g2, now
}

func TestLoaderLoadWeekCacheSharingAndInvalidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, week, g1, g2, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	// First call misses.
	first, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		HomeBook: "draftkings",
		Now:      now,
	})
	require.NoError(t, err)
	require.Len(t, first.Rows, 1)
	assert.Equal(t, g1.ID, first.Rows[0].GameID)
	hits, misses := loader.CacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(1), misses)

	// Identical key hits even with different Now (zero keeps started g2).
	second, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		HomeBook: "draftkings",
	})
	require.NoError(t, err)
	assert.Len(t, second.Rows, 2)
	hits, misses = loader.CacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(1), misses)

	// Different homeBook misses independently.
	fdBoard, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		HomeBook: "fanduel",
		Now:      now,
	})
	require.NoError(t, err)
	require.Len(t, fdBoard.Rows, 1)
	hits, misses = loader.CacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(2), misses)

	// IncludeAlts uses a separate cache key and includes alt rungs.
	altBoard, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:      week.ID,
		HomeBook:    "draftkings",
		Now:         now,
		IncludeAlts: true,
	})
	require.NoError(t, err)
	assert.Len(t, altBoard.Rows, 2)
	hits, misses = loader.CacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(3), misses)

	// Empty scoped subset returns empty without hitting the cache.
	emptyBoard, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		AllGames: []db.Game{g1, g2},
		Games:    []db.Game{},
		HomeBook: "draftkings",
		Now:      now,
	})
	require.NoError(t, err)
	assert.Empty(t, emptyBoard.Rows)
	hits, misses = loader.CacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(3), misses)

	// Updating odds bumps OddsVersion and invalidates the cached week board.
	line := -3.5
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line,
			Price:      -125,
			FetchedAt:  now,
		},
		{
			GameID:     g1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line,
			Price:      -122,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	refreshed, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		HomeBook: "draftkings",
		Now:      now,
	})
	require.NoError(t, err)
	require.Len(t, refreshed.Rows, 1)
	assert.Equal(t, -125, refreshed.Rows[0].Odds)
	hits, misses = loader.CacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(4), misses)
}

func TestLoaderLoadWeekViewerIsolationAndSubsetFiltering(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, week, g1, g2, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	gameID := g1.ID
	line := -3.5
	viewer1Mine := []db.Leg{{
		ID:         101,
		GameID:     &gameID,
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       &line,
		Odds:       -105, // drifted from current -110
	}}

	b1, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:      week.ID,
		AllGames:    []db.Game{g1, g2},
		Games:       []db.Game{g1},
		HomeBook:    "draftkings",
		Mine:        viewer1Mine,
		Now:         now,
		WithSignals: true,
	})
	require.NoError(t, err)
	require.Len(t, b1.Rows, 1)
	assert.Equal(t, int64(101), b1.Rows[0].Picked)
	assert.True(t, b1.Rows[0].Drifted)

	// Second viewer with no legs must see clean unpicked rows on cache hit.
	b2, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		AllGames: []db.Game{g1, g2},
		HomeBook: "draftkings",
	})
	require.NoError(t, err)
	require.Len(t, b2.Rows, 2)
	for _, row := range b2.Rows {
		assert.Equal(t, int64(0), row.Picked)
		assert.False(t, row.Drifted)
		assert.Nil(t, row.PickedLine)
		assert.Zero(t, row.Report)
	}
}

func TestLoaderLoadGameScopedAndCrossGameSignals(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _, g1, g2, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	// LoadGame never touches the week cache.
	gb, err := loader.LoadGame(ctx, board.GameRequest{
		GameID:   g2.ID,
		HomeBook: "draftkings",
		Now:      time.Time{}, // zero preserves started game
	})
	require.NoError(t, err)
	assert.Equal(t, g2.ID, gb.Game.ID)
	assert.Len(t, gb.Odds, 2)
	assert.Len(t, gb.Roster, 1) // KC only (MIA/BUF excluded)
	require.Len(t, gb.Rows, 1)
	assert.Equal(t, "ML", gb.Rows[0].Market)
	hits, misses := loader.CacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(0), misses)

	// Pre-loaded Game skips GameByID; cross-game SlipLegs and SignalGames load signals for both games.
	g2ID := g2.ID
	pMahomes := "p_mahomes"
	withSignals, err := loader.LoadGame(ctx, board.GameRequest{
		Game:        &g1,
		HomeBook:    "draftkings",
		Now:         now,
		WithSignals: true,
		SignalGames: []db.Game{g1, g2},
		SlipLegs: []db.Leg{{
			ID:         55,
			GameID:     &g2ID,
			PlayerID:   &pMahomes,
			MarketType: "ML",
			Team:       new("KC"),
			Side:       new("TEAM"),
			Odds:       -150,
		}},
	})
	require.NoError(t, err)
	require.Len(t, withSignals.Rows, 1)
	assert.Contains(t, withSignals.Games, g1.ID)
	assert.Contains(t, withSignals.Games, g2.ID)
	hits, misses = loader.CacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(0), misses)

	// Missing game returns db.ErrGameNotFound.
	_, err = loader.LoadGame(ctx, board.GameRequest{GameID: "missing"})
	require.ErrorIs(t, err, db.ErrGameNotFound)
}

func TestLoaderLoadGameCacheHitInvalidationAndViewerIsolation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _, g1, g2, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	// First call misses.
	first, err := loader.LoadGame(ctx, board.GameRequest{
		Game:        &g1,
		HomeBook:    "draftkings",
		Now:         now,
		IncludeAlts: true,
		WithSignals: true,
	})
	require.NoError(t, err)
	require.Len(t, first.Rows, 2)
	hits, misses := loader.GameCacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(1), misses)

	// Repeated call hits cache and overlays viewer 1's Mine legs without mutating the cache.
	g1ID := g1.ID
	line := -3.5
	viewer1Mine := []db.Leg{{
		ID:         201,
		GameID:     &g1ID,
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       &line,
		Odds:       -100, // drifted from -110
	}}
	v1, err := loader.LoadGame(ctx, board.GameRequest{
		Game:        &g1,
		HomeBook:    "draftkings",
		Mine:        viewer1Mine,
		Now:         now,
		IncludeAlts: true,
		WithSignals: true,
		SignalGames: []db.Game{g1, g2},
	})
	require.NoError(t, err)
	hits, misses = loader.GameCacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(1), misses)
	var sawPicked bool
	for _, row := range v1.Rows {
		if row.Market == "SPREAD" {
			assert.Equal(t, int64(201), row.Picked)
			assert.True(t, row.Drifted)
			sawPicked = true
		}
	}
	require.True(t, sawPicked)
	assert.Contains(t, v1.Games, g1.ID)
	assert.Contains(t, v1.Games, g2.ID)

	// Viewer 2 hits the same cache entry and sees clean unpicked rows and only g1 in Games.
	v2, err := loader.LoadGame(ctx, board.GameRequest{
		Game:        &g1,
		HomeBook:    "draftkings",
		Now:         now,
		IncludeAlts: true,
		WithSignals: true,
	})
	require.NoError(t, err)
	hits, misses = loader.GameCacheStats()
	assert.Equal(t, uint64(2), hits)
	assert.Equal(t, uint64(1), misses)
	for _, row := range v2.Rows {
		assert.Equal(t, int64(0), row.Picked)
		assert.False(t, row.Drifted)
		assert.Nil(t, row.PickedLine)
	}
	assert.Contains(t, v2.Games, g1.ID)
	assert.NotContains(t, v2.Games, g2.ID)

	// Advancing Now past the 5-minute TTL invalidates the cached entry.
	afterTTL, err := loader.LoadGame(ctx, board.GameRequest{
		Game:        &g1,
		HomeBook:    "draftkings",
		Now:         now.Add(6 * time.Minute),
		IncludeAlts: true,
		WithSignals: true,
	})
	require.NoError(t, err)
	require.Len(t, afterTTL.Rows, 2)
	hits, misses = loader.GameCacheStats()
	assert.Equal(t, uint64(2), hits)
	assert.Equal(t, uint64(2), misses)

	// Updating game metadata (UpdatedAt) invalidates the cached entry and replaces it.
	updatedGame := g1
	updatedGame.UpdatedAt = g1.UpdatedAt.Add(time.Minute)
	_, err = loader.LoadGame(ctx, board.GameRequest{
		Game:        &updatedGame,
		HomeBook:    "draftkings",
		Now:         now.Add(6 * time.Minute),
		IncludeAlts: true,
		WithSignals: true,
	})
	require.NoError(t, err)
	hits, misses = loader.GameCacheStats()
	assert.Equal(t, uint64(2), hits)
	assert.Equal(t, uint64(3), misses)

	// Repeated call with updatedGame at the same timestamp now hits the replaced cache entry.
	_, err = loader.LoadGame(ctx, board.GameRequest{
		Game:        &updatedGame,
		HomeBook:    "draftkings",
		Now:         now.Add(6 * time.Minute),
		IncludeAlts: true,
		WithSignals: true,
	})
	require.NoError(t, err)
	hits, misses = loader.GameCacheStats()
	assert.Equal(t, uint64(3), hits)
	assert.Equal(t, uint64(3), misses)

	// Updating odds bumps OddsVersion and invalidates the cached entry.
	newLine := -3.5
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     g1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &newLine,
			Price:      -130,
			FetchedAt:  now.Add(7 * time.Minute),
		},
		{
			GameID:     g1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &newLine,
			Price:      -128,
			FetchedAt:  now.Add(7 * time.Minute),
		},
	})
	require.NoError(t, err)

	refreshed, err := loader.LoadGame(ctx, board.GameRequest{
		Game:        &updatedGame,
		HomeBook:    "draftkings",
		Now:         now.Add(7 * time.Minute),
		IncludeAlts: true,
		WithSignals: true,
	})
	require.NoError(t, err)
	hits, misses = loader.GameCacheStats()
	assert.Equal(t, uint64(3), hits)
	assert.Equal(t, uint64(4), misses)
	var sawUpdated bool
	for _, row := range refreshed.Rows {
		if row.Market == "SPREAD" {
			assert.Equal(t, -130, row.Odds)
			sawUpdated = true
		}
	}
	require.True(t, sawUpdated)
}

func TestLoaderConcurrentRefreshRace(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, week, g1, g2, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	const readers = 6
	const iterations = 15
	var wg sync.WaitGroup
	wg.Add(readers + 1)

	// Writer repeatedly updates odds price so OddsVersion advances during reads.
	finalPrice := -135
	go func() {
		defer wg.Done()
		line := -3.5
		for i := range iterations {
			price := -110 - i
			if i == iterations-1 {
				price = finalPrice
			}
			fetchedAt := now.Add(time.Duration(i) * time.Second)
			_, err := store.UpsertOdds(ctx, []db.Odds{
				{
					GameID:     g1.ID,
					Book:       "draftkings",
					MarketType: "SPREAD",
					Team:       "BUF",
					Side:       "TEAM",
					Line:       &line,
					Price:      price,
					FetchedAt:  fetchedAt,
				},
				{
					GameID:     g1.ID,
					Book:       "fanduel",
					MarketType: "SPREAD",
					Team:       "BUF",
					Side:       "TEAM",
					Line:       &line,
					Price:      price,
					FetchedAt:  fetchedAt,
				},
			})
			assert.NoError(t, err)
		}
	}()

	g1ID := g1.ID
	line := -3.5
	for r := range readers {
		go func(id int) {
			defer wg.Done()
			var mine []db.Leg
			if id%2 == 0 {
				mine = []db.Leg{{
					ID:         int64(id + 1),
					GameID:     &g1ID,
					MarketType: "SPREAD",
					Team:       new("BUF"),
					Side:       new("TEAM"),
					Line:       &line,
					Odds:       -100,
				}}
			}
			for range iterations {
				wb, err := loader.LoadWeek(ctx, board.WeekRequest{
					WeekID:      week.ID,
					AllGames:    []db.Game{g1, g2},
					Games:       []db.Game{g1},
					HomeBook:    "draftkings",
					Mine:        mine,
					Now:         now,
					WithSignals: id%3 == 0,
				})
				assert.NoError(t, err)
				assert.Len(t, wb.Rows, 1)
				if len(mine) == 0 && len(wb.Rows) == 1 {
					assert.Equal(t, int64(0), wb.Rows[0].Picked)
				}
			}
		}(r)
	}
	wg.Wait()

	// After all updates complete, LoadWeek must reflect the final odds price.
	settled, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		HomeBook: "draftkings",
		Now:      now,
	})
	require.NoError(t, err)
	require.Len(t, settled.Rows, 1)
	assert.Equal(t, finalPrice, settled.Rows[0].Odds)
}

func TestLoaderLoadGameConcurrentRace(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _, g1, _, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	const readers = 6
	const iterations = 15
	var wg sync.WaitGroup
	wg.Add(readers + 1)

	finalPrice := -140
	go func() {
		defer wg.Done()
		line := -3.5
		for i := range iterations {
			price := -110 - i
			if i == iterations-1 {
				price = finalPrice
			}
			fetchedAt := now.Add(time.Duration(i) * time.Second)
			_, err := store.UpsertOdds(ctx, []db.Odds{
				{
					GameID:     g1.ID,
					Book:       "draftkings",
					MarketType: "SPREAD",
					Team:       "BUF",
					Side:       "TEAM",
					Line:       &line,
					Price:      price,
					FetchedAt:  fetchedAt,
				},
				{
					GameID:     g1.ID,
					Book:       "fanduel",
					MarketType: "SPREAD",
					Team:       "BUF",
					Side:       "TEAM",
					Line:       &line,
					Price:      price,
					FetchedAt:  fetchedAt,
				},
			})
			assert.NoError(t, err)
		}
	}()

	g1ID := g1.ID
	line := -3.5
	for r := range readers {
		go func(id int) {
			defer wg.Done()
			var mine []db.Leg
			if id%2 == 0 {
				mine = []db.Leg{{
					ID:         int64(id + 1),
					GameID:     &g1ID,
					MarketType: "SPREAD",
					Team:       new("BUF"),
					Side:       new("TEAM"),
					Line:       &line,
					Odds:       -100,
				}}
			}
			for range iterations {
				gb, err := loader.LoadGame(ctx, board.GameRequest{
					Game:        &g1,
					HomeBook:    "draftkings",
					Mine:        mine,
					Now:         now,
					IncludeAlts: true,
					WithSignals: id%3 == 0,
				})
				assert.NoError(t, err)
				for _, row := range gb.Rows {
					if len(mine) == 0 {
						assert.Equal(t, int64(0), row.Picked)
					}
				}
			}
		}(r)
	}
	wg.Wait()

	settled, err := loader.LoadGame(ctx, board.GameRequest{
		Game:     &g1,
		HomeBook: "draftkings",
		Now:      now,
	})
	require.NoError(t, err)
	require.Len(t, settled.Rows, 1)
	assert.Equal(t, finalPrice, settled.Rows[0].Odds)
}

func TestLoaderAttachesCachedFirstSeenOpeningQuotes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, week, g1, _, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	findRow := func(rows []board.Row, market string, isAlt bool) board.Row {
		t.Helper()
		for _, row := range rows {
			if row.Market == market && row.IsAlt == isAlt {
				return row
			}
		}
		require.FailNow(t, "missing row", "market %s alt %v", market, isAlt)
		return board.Row{}
	}

	weekBoard, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:      week.ID,
		HomeBook:    "draftkings",
		IncludeAlts: true,
		Now:         now,
	})
	require.NoError(t, err)
	spread := findRow(weekBoard.Rows, "SPREAD", false)
	require.NotNil(t, spread.OpeningLine)
	assert.InDelta(t, -3.5, *spread.OpeningLine, 0.001)
	assert.Equal(t, -110, spread.OpeningPrice)
	alt := findRow(weekBoard.Rows, "PASS_YDS", true)
	assert.Nil(t, alt.OpeningLine)
	assert.Zero(t, alt.OpeningPrice)

	// A real line and price change appends history, but the opening quote stays
	// the first-seen snapshot and the cached board invalidates on OddsVersion.
	newLine := -4.5
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: g1.ID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: &newLine, Price: -120, FetchedAt: now.Add(time.Minute),
		},
		{
			GameID: g1.ID, Book: "fanduel", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: &newLine, Price: -118, FetchedAt: now.Add(time.Minute),
		},
	})
	require.NoError(t, err)

	updated, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		HomeBook: "draftkings",
		Now:      now.Add(time.Minute),
	})
	require.NoError(t, err)
	spread = findRow(updated.Rows, "SPREAD", false)
	require.NotNil(t, spread.Line)
	assert.InDelta(t, -4.5, *spread.Line, 0.001)
	assert.Equal(t, -120, spread.Odds)
	require.NotNil(t, spread.OpeningLine)
	assert.InDelta(t, -3.5, *spread.OpeningLine, 0.001)
	assert.Equal(t, -110, spread.OpeningPrice)

	// Each home book receives its own book's opening quote.
	fanDuelBoard, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:   week.ID,
		HomeBook: "fanduel",
		Now:      now.Add(time.Minute),
	})
	require.NoError(t, err)
	fdSpread := findRow(fanDuelBoard.Rows, "SPREAD", false)
	require.NotNil(t, fdSpread.OpeningLine)
	assert.InDelta(t, -3.5, *fdSpread.OpeningLine, 0.001)
	assert.Equal(t, -108, fdSpread.OpeningPrice)
	assert.Equal(t, -118, fdSpread.Odds)

	// LoadGame attaches the same first-seen quote for the scoped game.
	gameBoard, err := loader.LoadGame(ctx, board.GameRequest{
		Game:        &g1,
		HomeBook:    "draftkings",
		IncludeAlts: true,
		Now:         now.Add(time.Minute),
	})
	require.NoError(t, err)
	gameSpread := findRow(gameBoard.Rows, "SPREAD", false)
	require.NotNil(t, gameSpread.OpeningLine)
	assert.InDelta(t, -3.5, *gameSpread.OpeningLine, 0.001)
	assert.Equal(t, -110, gameSpread.OpeningPrice)
	gameAlt := findRow(gameBoard.Rows, "PASS_YDS", true)
	assert.Zero(t, gameAlt.OpeningPrice)
}

func TestLoaderCachesWeekSignalsAndInvalidatesOnSignalWrites(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, week, g1, _, now := seedLoaderFixture(t)
	loader := board.NewLoader(store)

	first, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:      week.ID,
		HomeBook:    "draftkings",
		Now:         now,
		WithSignals: true,
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Rows)
	hits, misses := loader.WeekSignalsCacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(1), misses)

	// Second call at the same SignalsVersion hits the week-signals cache.
	second, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:      week.ID,
		HomeBook:    "draftkings",
		Now:         now,
		WithSignals: true,
	})
	require.NoError(t, err)
	require.Len(t, second.Rows, len(first.Rows))
	hits, misses = loader.WeekSignalsCacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(1), misses)

	// A weather update bumps SignalsVersion and invalidates the cached signals.
	changed, err := store.SetGameWeather(ctx, g1.ID, 42, 22, 30, 0.1, now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, changed)

	third, err := loader.LoadWeek(ctx, board.WeekRequest{
		WeekID:      week.ID,
		HomeBook:    "draftkings",
		Now:         now,
		WithSignals: true,
	})
	require.NoError(t, err)
	require.NotNil(t, third.Games[g1.ID].Weather)
	assert.InDelta(t, 22.0, third.Games[g1.ID].Weather.WindMPH, 0.001)
	hits, misses = loader.WeekSignalsCacheStats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(2), misses)
}
