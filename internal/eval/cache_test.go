package eval

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

func openCacheTestStore(t *testing.T) (*db.Store, func()) {
	t.Helper()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	return store, func() {
		_ = store.Close()
		_ = database.Close()
	}
}

func TestSnapshotCacheColdStartReloadAndWarmHit(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	var loadCalls atomic.Int32
	cache1 := &SnapshotCache{
		loadSlate: func(ctx context.Context, s *db.Store, f Filter) (MarketSlate, error) {
			loadCalls.Add(1)
			return LoadMarketSlate(ctx, s, f)
		},
	}

	// Empty cache and empty DB returns miss without error.
	snap, ok, err := cache1.Get(ctx, store)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)

	now := time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)
	rebuilt, err := cache1.RefreshIfStale(ctx, store, now)
	require.NoError(t, err)
	assert.True(t, rebuilt)
	assert.Equal(t, int32(1), loadCalls.Load())

	// Warm hit does not rescan.
	rebuilt, err = cache1.RefreshIfStale(ctx, store, now.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, rebuilt)
	assert.Equal(t, int32(1), loadCalls.Load())

	// Simulate cold start with a fresh SnapshotCache backed by the same SQLite DB.
	cache2 := &SnapshotCache{
		loadSlate: func(context.Context, *db.Store, Filter) (MarketSlate, error) {
			t.Fatal("cold-start Get or matching RefreshIfStale must not scan archive")
			return MarketSlate{}, nil
		},
	}

	got, ok, err := cache2.Get(ctx, store)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, got)
	assert.Equal(t, SnapshotVersion, got.Version)
	assert.True(t, now.Equal(got.ComputedAt))

	rebuilt, err = cache2.RefreshIfStale(ctx, store, now.Add(2*time.Minute))
	require.NoError(t, err)
	assert.False(t, rebuilt)
}

func TestSnapshotCacheWatermarkInvalidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	var loadCalls atomic.Int32
	cache := &SnapshotCache{
		loadSlate: func(ctx context.Context, s *db.Store, f Filter) (MarketSlate, error) {
			loadCalls.Add(1)
			return LoadMarketSlate(ctx, s, f)
		},
	}

	now := time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)
	rebuilt, err := cache.RefreshIfStale(ctx, store, now)
	require.NoError(t, err)
	assert.True(t, rebuilt)
	assert.Equal(t, int32(1), loadCalls.Load())

	// Transitioning a game to FINAL bumps the watermark and triggers a rebuild.
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "g1",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)

	rebuilt, err = cache.RefreshIfStale(ctx, store, now.Add(time.Hour))
	require.NoError(t, err)
	assert.True(t, rebuilt)
	assert.Equal(t, int32(2), loadCalls.Load())

	snap, ok, err := cache.Get(ctx, store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, 1, snap.Report.Coverage.FinalGames)
}

func TestSnapshotCacheInvalidatesOnSummaryReplacement(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	week, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "g1",
		WeekID:    week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "BAL",
		HomeName:  "Kansas City Chiefs",
		AwayName:  "Baltimore Ravens",
		Kickoff:   time.Date(2025, 9, 7, 20, 20, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)

	var loadCalls atomic.Int32
	cache := &SnapshotCache{
		loadSlate: func(ctx context.Context, s *db.Store, f Filter) (MarketSlate, error) {
			loadCalls.Add(1)
			return LoadMarketSlate(ctx, s, f)
		},
	}

	now := time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)
	rebuilt, err := cache.RefreshIfStale(ctx, store, now)
	require.NoError(t, err)
	require.True(t, rebuilt)

	// Every summary write replaces the prior row, so only a row id can tell the
	// cache that a final box score changed.
	for range 2 {
		require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
			Source:    "espn",
			Key:       db.ArchiveSummaryKey("g1"),
			Method:    http.MethodGet,
			URL:       "https://site.api.espn.com/summary",
			Status:    http.StatusOK,
			FetchedAt: now,
			Body:      []byte(`{"boxscore":{"teams":[]}}`),
		}))

		rebuilt, err = cache.RefreshIfStale(ctx, store, now)
		require.NoError(t, err)
		assert.True(t, rebuilt, "a replaced summary row invalidates the snapshot")
	}
	assert.Equal(t, int32(3), loadCalls.Load())
}

func TestSnapshotCacheVersionAndCorruptJSONInvalidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	wm, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	now := time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)

	// Persist an older version with the current watermark.
	require.NoError(t, store.UpsertEvalSnapshot(ctx, db.EvalSnapshotRow{
		ScopeKey:    MarketScopeKey,
		Watermark:   wm,
		Version:     "v0",
		PayloadJSON: `{}`,
		ComputedAt:  now,
	}))

	cache := &SnapshotCache{}
	snap, ok, err := cache.Get(ctx, store)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)

	rebuilt, err := cache.RefreshIfStale(ctx, store, now)
	require.NoError(t, err)
	assert.True(t, rebuilt)

	// Corrupted JSON with matching version must also degrade to a cache miss and rebuild.
	cache.Invalidate()
	require.NoError(t, store.UpsertEvalSnapshot(ctx, db.EvalSnapshotRow{
		ScopeKey:    MarketScopeKey,
		Watermark:   wm,
		Version:     SnapshotVersion,
		PayloadJSON: `{not-valid-json`,
		ComputedAt:  now,
	}))

	snap, ok, err = cache.Get(ctx, store)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)

	rebuilt, err = cache.RefreshIfStale(ctx, store, now.Add(time.Minute))
	require.NoError(t, err)
	assert.True(t, rebuilt)

	snap, ok, err = cache.Get(ctx, store)
	require.NoError(t, err)
	assert.True(t, ok)
	require.NotNil(t, snap)
}

func TestSnapshotCacheV1SnapshotInvalidatedByV2(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	require.Equal(t, "v2", SnapshotVersion)

	wm, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	now := time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)

	// The old 9-policy v1 payload must not be served under v2.
	require.NoError(t, store.UpsertEvalSnapshot(ctx, db.EvalSnapshotRow{
		ScopeKey:    MarketScopeKey,
		Watermark:   wm,
		Version:     "v1",
		PayloadJSON: `{"policy_backtests":[]}`,
		ComputedAt:  now,
	}))

	cache := &SnapshotCache{}
	snap, ok, err := cache.Get(ctx, store)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, snap)

	rebuilt, err := cache.RefreshIfStale(ctx, store, now)
	require.NoError(t, err)
	assert.True(t, rebuilt)

	snap, ok, err = cache.Get(ctx, store)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, snap)
	assert.Equal(t, "v2", snap.Version)
	assert.Len(t, snap.Report.PolicyBacktests, 17)
}

func TestSnapshotCacheSingleflightDeduplication(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	var loadCalls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})

	cache := &SnapshotCache{
		loadSlate: func(ctx context.Context, s *db.Store, f Filter) (MarketSlate, error) {
			if loadCalls.Add(1) == 1 {
				close(started)
				<-release
			}
			return LoadMarketSlate(ctx, s, f)
		},
	}

	const workers = 8
	var wg sync.WaitGroup
	wg.Add(workers)
	errs := make([]error, workers)
	now := time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)

	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = cache.RefreshIfStale(ctx, store, now)
		}(i)
	}

	<-started
	close(release)
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, int32(1), loadCalls.Load())

	snap, ok, err := cache.Get(ctx, store)
	require.NoError(t, err)
	assert.True(t, ok)
	require.NotNil(t, snap)
}

func TestNewSnapshotCacheWithGamePace(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	var seenFilter Filter
	cache := NewSnapshotCache(WithGamePace(15 * time.Millisecond))
	assert.Equal(t, 15*time.Millisecond, cache.GamePace)
	cache.loadSlate = func(ctx context.Context, s *db.Store, f Filter) (MarketSlate, error) {
		seenFilter = f
		return LoadMarketSlate(ctx, s, f)
	}

	rebuilt, err := cache.RefreshIfStale(ctx, store, time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.True(t, rebuilt)
	assert.Equal(t, 15*time.Millisecond, seenFilter.GamePace)

	zeroCache := NewSnapshotCache(WithGamePace(0), WithGamePace(-5*time.Millisecond))
	assert.Zero(t, zeroCache.GamePace)
}

func TestSnapshotCacheDefaultTimeoutsAndOptions(t *testing.T) {
	t.Parallel()

	defaults := NewSnapshotCache()
	assert.Equal(t, 90*time.Second, defaults.replayTimeout())
	assert.Equal(t, 10*time.Second, defaults.saveTimeout())

	configured := NewSnapshotCache(
		WithReplayTimeout(250*time.Millisecond),
		WithSaveTimeout(75*time.Millisecond),
	)
	assert.Equal(t, 250*time.Millisecond, configured.replayTimeout())
	assert.Equal(t, 75*time.Millisecond, configured.saveTimeout())

	ignored := NewSnapshotCache(
		WithReplayTimeout(0),
		WithReplayTimeout(-time.Second),
		WithSaveTimeout(0),
		WithSaveTimeout(-time.Second),
	)
	assert.Equal(t, 90*time.Second, ignored.replayTimeout())
	assert.Equal(t, 10*time.Second, ignored.saveTimeout())
}

func TestSnapshotCacheSaveSurvivesReplayNearDeadline(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	var (
		replayDeadline time.Time
		saveCalled     bool
	)
	cache := NewSnapshotCache(
		WithReplayTimeout(500*time.Millisecond),
		WithSaveTimeout(2*time.Second),
	)
	cache.loadSlate = func(rctx context.Context, _ *db.Store, _ Filter) (MarketSlate, error) {
		var ok bool
		replayDeadline, ok = rctx.Deadline()
		require.True(t, ok, "replay context must have a deadline")
		require.NoError(t, rctx.Err())
		return MarketSlate{}, nil
	}
	cache.saveSnapshot = func(sctx context.Context, s *db.Store, row db.EvalSnapshotRow) error {
		saveCalled = true
		if wait := time.Until(replayDeadline) + 15*time.Millisecond; wait > 0 {
			time.Sleep(wait)
		}
		saveDeadline, ok := sctx.Deadline()
		require.True(t, ok, "save context must have a deadline")
		assert.True(t, saveDeadline.After(replayDeadline), "save deadline must be independent of replay deadline")
		require.NoError(t, sctx.Err(), "save context must still be live after replay deadline elapses")
		return s.UpsertEvalSnapshot(sctx, row)
	}

	now := time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC)
	rebuilt, err := cache.RefreshIfStale(ctx, store, now)
	require.NoError(t, err)
	assert.True(t, rebuilt)
	assert.True(t, saveCalled)

	snap, ok, err := cache.Get(ctx, store)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, snap)
	assert.True(t, now.Equal(snap.ComputedAt))
}

func TestSnapshotCacheParentCancelAbortsSave(t *testing.T) {
	t.Parallel()

	t.Run("during save", func(t *testing.T) {
		t.Parallel()
		store, cleanup := openCacheTestStore(t)
		defer cleanup()

		parentCtx, cancel := context.WithCancel(t.Context())
		defer cancel()

		cache := NewSnapshotCache(
			WithReplayTimeout(2*time.Second),
			WithSaveTimeout(5*time.Second),
		)
		cache.loadSlate = func(context.Context, *db.Store, Filter) (MarketSlate, error) {
			return MarketSlate{}, nil
		}
		cache.saveSnapshot = func(sctx context.Context, s *db.Store, row db.EvalSnapshotRow) error {
			cancel()
			<-sctx.Done()
			require.ErrorIs(t, sctx.Err(), context.Canceled)
			return s.UpsertEvalSnapshot(sctx, row)
		}

		rebuilt, err := cache.RefreshIfStale(parentCtx, store, time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC))
		assert.False(t, rebuilt)
		require.ErrorIs(t, err, context.Canceled)

		snap, ok, getErr := cache.Get(t.Context(), store)
		require.NoError(t, getErr)
		assert.False(t, ok)
		assert.Nil(t, snap)
	})

	t.Run("before save", func(t *testing.T) {
		t.Parallel()
		store, cleanup := openCacheTestStore(t)
		defer cleanup()

		parentCtx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var saveCalled bool
		cache := NewSnapshotCache(
			WithReplayTimeout(2*time.Second),
			WithSaveTimeout(5*time.Second),
		)
		cache.loadSlate = func(context.Context, *db.Store, Filter) (MarketSlate, error) {
			cancel()
			return MarketSlate{}, nil
		}
		cache.saveSnapshot = func(context.Context, *db.Store, db.EvalSnapshotRow) error {
			saveCalled = true
			return nil
		}

		rebuilt, err := cache.RefreshIfStale(parentCtx, store, time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC))
		assert.False(t, rebuilt)
		require.ErrorIs(t, err, context.Canceled)
		assert.False(t, saveCalled)
	})
}

func TestEvaluateSlateWithContextCancellation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	seedGameCacheFixture(t, store)

	slate, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)
	require.NotEmpty(t, slate.Games)

	got, err := EvaluateSlateWithContext(ctx, slate, Options{MinPairSamples: DefaultMinPairSamples})
	require.NoError(t, err)
	assert.Equal(t, EvaluateSlate(slate), got)

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()

	_, err = EvaluateSlateWithContext(canceledCtx, slate, Options{MinPairSamples: DefaultMinPairSamples})
	require.ErrorIs(t, err, context.Canceled)
}

func TestSnapshotCacheCombinedReplayAndEvaluateDeadline(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	seedGameCacheFixture(t, store)
	slate, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)

	var saveCalled bool
	cache := NewSnapshotCache(
		WithReplayTimeout(80*time.Millisecond),
		WithSaveTimeout(2*time.Second),
	)
	cache.loadSlate = func(rctx context.Context, _ *db.Store, _ Filter) (MarketSlate, error) {
		deadline, ok := rctx.Deadline()
		require.True(t, ok)
		if wait := time.Until(deadline) + 15*time.Millisecond; wait > 0 {
			time.Sleep(wait)
		}
		<-rctx.Done()
		// Simulate a loader returning right as the combined deadline elapses;
		// EvaluateSlateWithContext must still see the expired replayCtx.
		return slate, nil
	}
	cache.saveSnapshot = func(context.Context, *db.Store, db.EvalSnapshotRow) error {
		saveCalled = true
		return nil
	}

	rebuilt, err := cache.RefreshIfStale(ctx, store, time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC))
	assert.False(t, rebuilt)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.False(t, saveCalled)
}
