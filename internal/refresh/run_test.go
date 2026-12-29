package refresh

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/ingest/weather"
	"github.com/kalverra/parlay-club/internal/oddsync"
)

// openTestStore opens a migrated database in a temp dir.
func openTestStore(t *testing.T) *db.Store {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	return store
}

// testService builds a service with no clients; run tests never touch them.
func testService(store *db.Store, now Clock) *Service {
	return New(Deps{Store: store, Now: now, Logger: zerolog.Nop()})
}

// fakeClock is a Clock tests move by hand.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

// Now returns the clock's current time.
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// alwaysDue is a due rule that never inspects the state.
func alwaysDue(context.Context, db.SyncState) (bool, error) {
	return true, nil
}

func TestRunSourcesOnlyRunsDueSources(t *testing.T) {
	t.Parallel()

	service := testService(openTestStore(t), nil)
	var runs atomic.Int32
	src := source{
		key: "test:not-due",
		due: func(context.Context, db.SyncState) (bool, error) {
			return false, nil
		},
		run: func(context.Context) (bool, error) {
			runs.Add(1)
			return true, nil
		},
	}

	service.runSources(t.Context(), time.Now(), []source{src})
	service.wait()

	assert.Zero(t, runs.Load())
}

func TestRunSourcesNeverRunsOneSourceTwiceAtOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping single-flight sleep test in -short mode")
	}
	t.Parallel()

	service := testService(openTestStore(t), nil)

	var (
		runs        atomic.Int32
		running     atomic.Int32
		maxRunning  atomic.Int32
		finished    atomic.Bool
		release     = make(chan struct{})
		entered     = make(chan struct{})
		enteredOnce sync.Once
	)
	src := source{
		key: "test:single-flight",
		// A real source stays stale until it records its sync, then reads
		// fresh. Keeping it due forever would let a caller that slipped past
		// the in-flight run start a second one, so the run count would depend
		// on scheduling instead of single-flight.
		due: func(context.Context, db.SyncState) (bool, error) {
			return !finished.Load(), nil
		},
		run: func(context.Context) (bool, error) {
			runs.Add(1)
			current := running.Add(1)
			for {
				old := maxRunning.Load()
				if current <= old || maxRunning.CompareAndSwap(old, current) {
					break
				}
			}
			enteredOnce.Do(func() { close(entered) })
			<-release
			running.Add(-1)
			finished.Store(true)
			return true, nil
		},
	}

	var callers sync.WaitGroup
	for range 12 {
		callers.Go(func() {
			service.runSources(t.Context(), time.Now(), []source{src})
		})
	}

	<-entered
	// Hold the run open so the other callers can share it through the flight.
	// A caller that still arrives after it returns finds the source fresh and
	// skips a redundant fetch.
	time.Sleep(250 * time.Millisecond)
	close(release)
	callers.Wait()
	service.wait()

	assert.Equal(t, int32(1), maxRunning.Load(), "a source must never run twice at once")
	assert.Equal(t, int32(1), runs.Load(), "callers join the in-flight run")
}

func TestRunOnceWaitsForEverySource(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store := openTestStore(t)
	game := storedGame(0, now)
	var lineCalls atomic.Int32
	lines := &oddsync.MemoryProvider{
		EventsData: []odds.Event{{
			ID: "evt-1", HomeTeam: game.HomeName, AwayTeam: game.AwayName,
			CommenceTime: game.Kickoff,
		}},
		Credits: odds.Credits{Remaining: 400},
		OnLines: func(context.Context) ([]odds.Line, odds.Credits, error) {
			lineCalls.Add(1)
			return []odds.Line{{
				EventID: "evt-1", Book: "draftkings", MarketType: odds.MarketML,
				Team: game.HomeName, Side: odds.SideTeam, Price: -155,
			}}, odds.Credits{Remaining: 397}, nil
		},
	}
	service := New(Deps{
		Store:       store,
		Scoreboard:  fakeScoreboard{board: espnWeek()},
		Forecast:    fakeForecast{forecast: weather.Forecast{TempF: 40, WindMPH: 8}},
		PrimaryOdds: lines,
		Now:         func() time.Time { return now },
		Logger:      zerolog.Nop(),
	})

	require.NoError(t, service.RunOnce(t.Context()), "the pass returns after every source finishes")

	week, err := store.LatestWeek(t.Context())
	require.NoError(t, err)
	games, err := store.GamesForWeek(t.Context(), week.ID)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, db.GameLive, games[0].Status)
	require.NotNil(t, games[0].TempF)
	assert.InDelta(t, 40.0, *games[0].TempF, 1e-9)

	for _, key := range []string{ScoreboardSource, WeatherSource(games[0].ID), OddsLinesSource} {
		state, err := store.SyncState(t.Context(), key)
		require.NoError(t, err, key)
		assert.Equal(t, now, state.FetchedAt, key)
	}

	rows, err := store.OddsForGame(t.Context(), games[0].ID)
	require.NoError(t, err)
	assert.Empty(t, rows, "a started game keeps its pre-kickoff lines")
	assert.Equal(t, int32(1), lineCalls.Load())
}

func TestSetAfterPassRunsAfterAPass(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	service := New(Deps{
		Store:      openTestStore(t),
		Scoreboard: fakeScoreboard{},
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})

	var calls atomic.Int32
	service.SetAfterPass(func(ctx context.Context) {
		require.NoError(t, ctx.Err())
		calls.Add(1)
	})

	service.kick(t.Context())
	assert.Equal(t, int32(1), calls.Load())
}

func TestRunOnceReturnsJoinedFailures(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store := openTestStore(t)
	service := New(Deps{
		Store:       store,
		Scoreboard:  fakeScoreboard{board: espnWeek()},
		Forecast:    fakeForecast{err: errors.New("forecast is down")},
		PrimaryOdds: &oddsync.MemoryProvider{EventsErr: errors.New("odds are down")},
		Now:         func() time.Time { return now },
		Logger:      zerolog.Nop(),
	})

	err := service.RunOnce(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "forecast is down")
	assert.Contains(t, err.Error(), "odds are down")
}

func TestFailureBacksOffForFiveMinutes(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: novemberTime(4, 12, 0)}
	service := testService(openTestStore(t), clock.Now)

	var runs atomic.Int32
	src := source{
		key: "test:backoff",
		due: alwaysDue,
		run: func(context.Context) (bool, error) {
			runs.Add(1)
			return false, errors.New("source is down")
		},
	}

	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	require.Equal(t, int32(1), runs.Load())

	clock.Advance(4 * time.Minute)
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, int32(1), runs.Load(), "a failure pauses the source for five minutes")

	clock.Advance(time.Minute)
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, int32(2), runs.Load(), "the source retries after the backoff")
}

func TestClearBackoffForgetsEveryPause(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: novemberTime(4, 12, 0)}
	service := testService(openTestStore(t), clock.Now)

	var (
		runs    atomic.Int32
		failing atomic.Bool
	)
	failing.Store(true)
	src := source{
		key: "test:clear-all",
		due: alwaysDue,
		run: func(context.Context) (bool, error) {
			runs.Add(1)
			if failing.Load() {
				return false, errors.New("source is down")
			}
			return true, nil
		},
	}

	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	require.Equal(t, int32(1), runs.Load())

	// Without clearing, the same clock is still inside the five-minute pause.
	failing.Store(false)
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, int32(1), runs.Load())

	service.ClearBackoff()
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, int32(2), runs.Load(), "ClearBackoff releases every paused source")
}

func TestSuccessClearsTheBackoff(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: novemberTime(4, 12, 0)}
	service := testService(openTestStore(t), clock.Now)

	var (
		runs    atomic.Int32
		failing atomic.Bool
	)
	failing.Store(true)
	src := source{
		key: "test:recover",
		due: alwaysDue,
		run: func(context.Context) (bool, error) {
			runs.Add(1)
			if failing.Load() {
				return false, errors.New("source is down")
			}
			return true, nil
		},
	}

	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	require.Equal(t, int32(1), runs.Load())

	clock.Advance(5 * time.Minute)
	failing.Store(false)
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, int32(2), runs.Load())

	// The success cleared the pause, so the very next pass runs again.
	service.runSources(t.Context(), clock.Now(), []source{src})
	service.wait()
	assert.Equal(t, int32(3), runs.Load())
}

func TestRunKickRunsFullPassSynchronously(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store := openTestStore(t)
	var lineCalls atomic.Int32
	lines := &oddsync.MemoryProvider{
		Credits: odds.Credits{Remaining: 400},
		OnLines: func(context.Context) ([]odds.Line, odds.Credits, error) {
			lineCalls.Add(1)
			return nil, odds.Credits{Remaining: 397}, nil
		},
	}

	var mu sync.Mutex
	var order []string
	record := func(step string) {
		mu.Lock()
		defer mu.Unlock()
		order = append(order, step)
	}

	service := New(Deps{
		Store:       store,
		Scoreboard:  fakeScoreboard{board: espnWeek()},
		Forecast:    fakeForecast{err: errors.New("forecast down")},
		PrimaryOdds: lines,
		Now:         func() time.Time { return now },
		Logger:      zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	var evalDone atomic.Bool
	service.refreshEval = func(_ context.Context, _ time.Time) (bool, error) {
		record("eval")
		evalDone.Store(true)
		return true, nil
	}
	service.SetAfterPass(func(ctx context.Context) {
		require.NoError(t, ctx.Err())
		assert.True(t, evalDone.Load(), "notifyAfterPass must run after synchronous eval")
		record("afterPass")
	})

	require.NoError(t, service.RunKick(t.Context()), "individual source failures stay fail-soft")
	assert.True(t, evalDone.Load())
	assert.Equal(t, []string{"eval", "afterPass"}, order)
	assert.Zero(t, lineCalls.Load(), "RunKick must omit odds:lines outside pre-fill")

	_, err := store.SyncState(t.Context(), ScoreboardSource)
	require.NoError(t, err)
}

func TestRunKickCoalescesEvalSnapshotWithInFlightRun(t *testing.T) {
	t.Parallel()

	now := novemberTime(8, 14, 0)
	store := openTestStore(t)
	service := New(Deps{
		Store:      store,
		Scoreboard: fakeScoreboard{board: espnWeek()},
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	var evalCalls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	service.refreshEval = func(ctx context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
			return false, ctx.Err()
		}
		return false, nil
	}

	service.triggerEvalSnapshot(now)
	<-started

	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, int32(1), evalCalls.Load(), "RunKick must coalesce with an in-flight eval")
	assert.True(t, service.evalRunning.Load())

	close(release)
	service.wait()
	assert.False(t, service.evalRunning.Load())
}

func TestRunKickRespectsEvalSnapshotBackoff(t *testing.T) {
	t.Parallel()

	now := novemberTime(8, 14, 0)
	service := New(Deps{
		Store:      openTestStore(t),
		Scoreboard: fakeScoreboard{board: espnWeek()},
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	var evalCalls atomic.Int32
	service.refreshEval = func(context.Context, time.Time) (bool, error) {
		evalCalls.Add(1)
		return false, errors.New("eval failed")
	}

	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, int32(1), evalCalls.Load())
	assert.True(t, service.paused(EvalSnapshotSource, now))

	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, int32(1), evalCalls.Load(), "backoff must skip retry within 5 minutes")
}

func TestRunKickCancelledOnShutdown(t *testing.T) {
	t.Parallel()

	t.Run("after shutdown", func(t *testing.T) {
		t.Parallel()

		scoreboard := &countingScoreboard{board: espnWeek()}
		service := New(Deps{
			Store:      openTestStore(t),
			Scoreboard: scoreboard,
			Now:        func() time.Time { return novemberTime(7, 11, 0) },
			Logger:     zerolog.Nop(),
		})
		var afterPassCalls atomic.Int32
		service.SetAfterPass(func(context.Context) { afterPassCalls.Add(1) })

		require.NoError(t, service.Shutdown(context.Background()))
		require.ErrorIs(t, service.RunKick(t.Context()), context.Canceled)
		assert.Zero(t, scoreboard.calls.Load())
		assert.Zero(t, afterPassCalls.Load())
	})

	t.Run("in flight", func(t *testing.T) {
		t.Parallel()

		scoreboard := &blockingScoreboard{entered: make(chan struct{}), left: make(chan struct{})}
		service := New(Deps{
			Store:      openTestStore(t),
			Scoreboard: scoreboard,
			Now:        func() time.Time { return novemberTime(7, 11, 0) },
			Logger:     zerolog.Nop(),
		})

		done := make(chan error, 1)
		go func() {
			done <- service.RunKick(t.Context())
		}()
		<-scoreboard.entered

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		require.NoError(t, service.Shutdown(ctx))

		select {
		case <-scoreboard.left:
		default:
			t.Fatal("Shutdown returned while RunKick scoreboard fetch was still running")
		}
		select {
		case err := <-done:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(2 * time.Second):
			t.Fatal("RunKick did not return after Shutdown")
		}
	})
}

func TestRunKickReturnsErrorOnStoreFailure(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	require.NoError(t, store.Close())

	service := New(Deps{
		Store:      store,
		Scoreboard: fakeScoreboard{board: espnWeek()},
		Now:        func() time.Time { return novemberTime(7, 11, 0) },
		Logger:     zerolog.Nop(),
	})

	err := service.RunKick(t.Context())
	require.Error(t, err)
	assert.ErrorContains(t, err, "read current games")
}

type cancelOnForecast struct {
	cancel context.CancelFunc
}

func (c cancelOnForecast) Forecast(_ context.Context, _ weather.Venue, _ time.Time) (weather.Forecast, error) {
	c.cancel()
	return weather.Forecast{}, context.Canceled
}

func TestRunKickSkipsEvalWhenCancelledDuringSources(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	service := New(Deps{
		Store:      openTestStore(t),
		Scoreboard: fakeScoreboard{board: espnWeek()},
		Forecast:   cancelOnForecast{cancel: cancel},
		Now:        func() time.Time { return novemberTime(7, 11, 0) },
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	var evalCalls atomic.Int32
	service.refreshEval = func(_ context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		return true, nil
	}

	err := service.RunKick(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, evalCalls.Load(), "RunKick must not start eval after ctx is cancelled")
}

func TestRunKickDefersEvalWhenNFLverseRuns(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: novemberTime(8, 14, 0)}
	nflv := &fakeNFLverseClient{}
	service := New(Deps{
		Store:      openTestStore(t),
		Scoreboard: fakeScoreboard{board: espnWeek()},
		NFLverse:   nflv,
		Now:        clock.Now,
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	var evalCalls atomic.Int32
	service.refreshEval = func(_ context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		return true, nil
	}

	// First pass runs nflverse (never synced), so eval must be deferred.
	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, 1, nflv.calls)
	assert.Zero(t, evalCalls.Load(), "RunKick must defer eval on a pass that ran nflverse")

	// Next pass sees fresh nflverse, so eval runs inline.
	clock.Advance(20 * time.Minute)
	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, 1, nflv.calls)
	assert.Equal(t, int32(1), evalCalls.Load(), "RunKick must run eval once nflverse is fresh")

	// Once nflverse is stale again (6h on game day), eval is deferred again.
	clock.Advance(7 * time.Hour)
	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, 2, nflv.calls)
	assert.Equal(t, int32(1), evalCalls.Load(), "RunKick must defer eval again when nflverse re-runs")
}

func TestRunKickDefersEvalWhenPrefillRunsNFLverse(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: novemberTime(8, 6, 30)}
	board := espnWeek()
	board.Games[0].Status = espn.Scheduled
	nflv := &fakeNFLverseClient{}
	service := New(Deps{
		Store:      openTestStore(t),
		Scoreboard: fakeScoreboard{board: board},
		NFLverse:   nflv,
		Now:        clock.Now,
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	var evalCalls atomic.Int32
	service.refreshEval = func(_ context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		return true, nil
	}

	// Game-day pre-fill runs nflverse, so eval must be deferred.
	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, 1, nflv.calls)
	assert.Zero(t, evalCalls.Load(), "RunKick must defer eval when pre-fill ran nflverse")

	// Next pass skips pre-fill and nflverse, so eval runs inline.
	clock.Advance(20 * time.Minute)
	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, 1, nflv.calls)
	assert.Equal(t, int32(1), evalCalls.Load(), "RunKick must run eval on the following pass")
}

func TestRunKickDefersEvalWhenFailedPrefillRanNFLverse(t *testing.T) {
	t.Parallel()

	clock := &fakeClock{now: novemberTime(8, 6, 30)}
	board := espnWeek()
	board.Games[0].Status = espn.Scheduled
	nflv := &fakeNFLverseClient{}
	service := New(Deps{
		Store:       openTestStore(t),
		Scoreboard:  fakeScoreboard{board: board},
		PrimaryOdds: &oddsync.MemoryProvider{EventsErr: errors.New("odds are down")},
		NFLverse:    nflv,
		Now:         clock.Now,
		Logger:      zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	var evalCalls atomic.Int32
	service.refreshEval = func(_ context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		return true, nil
	}

	// Pre-fill fails odds with zero progress after running nflverse and falls
	// through to freeSourcesFor; eval must still be deferred on this pass.
	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, 1, nflv.calls)
	assert.Zero(t, evalCalls.Load(), "RunKick must defer eval when a failed pre-fill already ran nflverse")

	// Next pass (while pre-fill is in backoff and nflverse is fresh) runs eval inline.
	clock.Advance(2 * time.Minute)
	require.NoError(t, service.RunKick(t.Context()))
	assert.Equal(t, 1, nflv.calls)
	assert.Equal(t, int32(1), evalCalls.Load(), "RunKick must run eval on the following pass")
}
