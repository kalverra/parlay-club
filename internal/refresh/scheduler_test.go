package refresh

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/ingest/weather"
)

type trackedESPN struct {
	delay  time.Duration
	active atomic.Int64
	max    atomic.Int64
	calls  atomic.Int64
}

func (e *trackedESPN) record(ctx context.Context) error {
	e.calls.Add(1)
	cur := e.active.Add(1)
	for {
		prev := e.max.Load()
		if cur <= prev || e.max.CompareAndSwap(prev, cur) {
			break
		}
	}
	defer e.active.Add(-1)

	if e.delay <= 0 {
		return nil
	}
	timer := time.NewTimer(e.delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *trackedESPN) Roster(ctx context.Context, _ string) ([]espn.RosterPlayer, error) {
	return nil, e.record(ctx)
}

func (e *trackedESPN) SummaryInjuries(ctx context.Context, _ string) (string, error) {
	return "", e.record(ctx)
}

func (e *trackedESPN) GameLog(ctx context.Context, _ string) (espn.GameLog, error) {
	return espn.GameLog{}, e.record(ctx)
}

type trackedForecast struct {
	delay   time.Duration
	active  atomic.Int64
	max     atomic.Int64
	calls   atomic.Int64
	mu      sync.Mutex
	times   []time.Time
	onFirst func()
}

func (f *trackedForecast) Forecast(ctx context.Context, _ weather.Venue, _ time.Time) (weather.Forecast, error) {
	n := f.calls.Add(1)
	cur := f.active.Add(1)
	for {
		prev := f.max.Load()
		if cur <= prev || f.max.CompareAndSwap(prev, cur) {
			break
		}
	}
	defer f.active.Add(-1)

	f.mu.Lock()
	f.times = append(f.times, time.Now())
	f.mu.Unlock()

	if n == 1 && f.onFirst != nil {
		f.onFirst()
	}

	if f.delay > 0 {
		timer := time.NewTimer(f.delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return weather.Forecast{}, ctx.Err()
		}
	}
	return weather.Forecast{TempF: 55, WindMPH: 8}, nil
}

func (f *trackedForecast) callTimes() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]time.Time, len(f.times))
	copy(out, f.times)
	return out
}

type gatedNFLverse struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (n *gatedNFLverse) Players(ctx context.Context) ([]nflverse.Player, error) {
	n.once.Do(func() {
		if n.started != nil {
			close(n.started)
		}
	})
	if n.release != nil {
		select {
		case <-n.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, nil
}

func (*gatedNFLverse) TeamStats(context.Context, int) ([]nflverse.TeamWeek, error) {
	return nil, nil
}

func (*gatedNFLverse) PlayerStats(context.Context, int) ([]nflverse.PlayerWeek, error) {
	return nil, nil
}

func (*gatedNFLverse) SnapCounts(context.Context, int) ([]nflverse.SnapCount, error) {
	return nil, nil
}

func (*gatedNFLverse) FFOpportunity(context.Context, int) ([]nflverse.PlayerOpportunity, error) {
	return nil, nil
}

func (*gatedNFLverse) NextGenPassing(context.Context, int) ([]nflverse.NGSPassing, error) {
	return nil, nil
}

func (*gatedNFLverse) NextGenRushing(context.Context, int) ([]nflverse.NGSRushing, error) {
	return nil, nil
}

func (*gatedNFLverse) NextGenReceiving(context.Context, int) ([]nflverse.NGSReceiving, error) {
	return nil, nil
}

func seedSchedulerSlate(t *testing.T, now time.Time, outdoorCount, indoorCount int) (*db.Store, espn.Scoreboard) {
	t.Helper()

	store := openTestStore(t)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	var boardGames []espn.Game
	for i := range outdoorCount + indoorCount {
		id := fmt.Sprintf("401999%02d", i+1)
		homeID := strconv.Itoa(100 + i*2)
		awayID := strconv.Itoa(101 + i*2)
		homeTeam := fmt.Sprintf("H%02d", i+1)
		awayTeam := fmt.Sprintf("A%02d", i+1)
		indoor := i >= outdoorCount

		game := db.Game{
			ID:         id,
			WeekID:     week.ID,
			HomeTeam:   homeTeam,
			AwayTeam:   awayTeam,
			HomeName:   homeTeam + " Home",
			AwayName:   awayTeam + " Away",
			HomeESPNID: homeID,
			AwayESPNID: awayID,
			Kickoff:    now.Add(2 * time.Hour),
			Status:     db.GameScheduled,
			VenueID:    new("11938"),
			VenueName:  new("Test Stadium"),
			Indoor:     indoor,
			UpdatedAt:  now,
		}
		_, err := store.UpsertGame(t.Context(), game)
		require.NoError(t, err)

		boardGames = append(boardGames, espn.Game{
			ID:      id,
			Kickoff: game.Kickoff,
			Status:  espn.Scheduled,
			Home:    espn.Team{ID: homeID, Abbreviation: homeTeam, Name: game.HomeName},
			Away:    espn.Team{ID: awayID, Abbreviation: awayTeam, Name: game.AwayName},
			Venue:   espn.Venue{ID: "11938", Name: "Test Stadium", Indoor: indoor},
		})
	}

	board := espn.Scoreboard{
		Season: espn.Season{Year: 2026, Type: 2},
		Week:   espn.Week{Number: 9},
		Games:  boardGames,
	}
	return store, board
}

func TestRunScheduledSourcesConcurrencyAndLaneIsolation(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	for _, mode := range []string{"Kick", "RunOnce"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			store, board := seedSchedulerSlate(t, now, 8, 2)
			espnClient := &trackedESPN{delay: 15 * time.Millisecond}
			forecastClient := &trackedForecast{}
			nflClient := &gatedNFLverse{
				started: make(chan struct{}),
				release: make(chan struct{}),
			}

			service := New(Deps{
				Store:       store,
				Scoreboard:  &fakeScoreboard{board: board},
				ESPN:        espnClient,
				Forecast:    forecastClient,
				NFLverse:    nflClient,
				WeatherPace: DisableWeatherPace,
				Now:         func() time.Time { return now },
				Logger:      zerolog.Nop(),
			})

			// Expect 10 summaries + 20 rosters = 30 fast ESPN calls.
			const expectedFastCalls = 30

			var doneErr chan error
			if mode == "Kick" {
				service.Kick()
			} else {
				doneErr = make(chan error, 1)
				go func() {
					doneErr <- service.RunOnce(t.Context())
				}()
			}

			// Wait for nflverse to enter laneBulk while held blocked.
			select {
			case <-nflClient.started:
			case <-time.After(3 * time.Second):
				t.Fatal("nflverse did not start in laneBulk")
			}

			// Fast sources must complete without waiting on blocked laneBulk.
			require.Eventually(t, func() bool {
				return espnClient.calls.Load() == expectedFastCalls &&
					espnClient.active.Load() == 0 &&
					forecastClient.calls.Load() == 8
			}, 3*time.Second, 10*time.Millisecond, "fast and weather lanes should finish while bulk is blocked")

			close(nflClient.release)

			if mode == "Kick" {
				service.wait()
			} else {
				require.ErrorIs(t, <-doneErr, odds.ErrNoAPIKey)
			}

			assert.LessOrEqual(t, espnClient.max.Load(), int64(fastSourceConcurrency))
			assert.GreaterOrEqual(t, espnClient.max.Load(), int64(2))
			assert.Equal(t, int64(1), forecastClient.max.Load())
		})
	}
}

func TestWeatherLaneSkipAwarePacing(t *testing.T) {
	t.Parallel()

	t.Run("skips indoor and fresh games with zero delay", func(t *testing.T) {
		t.Parallel()

		now := novemberTime(7, 11, 0)
		store, _ := seedSchedulerSlate(t, now, 0, 8)
		forecastClient := &trackedForecast{}

		service := New(Deps{
			Store:       store,
			Forecast:    forecastClient,
			WeatherPace: 500 * time.Millisecond,
			Now:         func() time.Time { return now },
			Logger:      zerolog.Nop(),
		})

		week, games, err := service.currentWeek(t.Context())
		require.NoError(t, err)
		sources, err := service.freeSourcesFor(t.Context(), week, games, now)
		require.NoError(t, err)

		start := time.Now()
		errs := service.runScheduledSources(t.Context(), now, sources)
		elapsed := time.Since(start)

		require.Empty(t, errs)
		assert.Zero(t, forecastClient.calls.Load())
		assert.Less(t, elapsed, 450*time.Millisecond)
	})

	t.Run("paces consecutive due outdoor fetches", func(t *testing.T) {
		t.Parallel()

		now := novemberTime(7, 11, 0)
		store, _ := seedSchedulerSlate(t, now, 3, 2)
		forecastClient := &trackedForecast{}
		const pace = 40 * time.Millisecond

		service := New(Deps{
			Store:       store,
			Forecast:    forecastClient,
			WeatherPace: pace,
			Now:         func() time.Time { return now },
			Logger:      zerolog.Nop(),
		})

		week, games, err := service.currentWeek(t.Context())
		require.NoError(t, err)
		sources, err := service.freeSourcesFor(t.Context(), week, games, now)
		require.NoError(t, err)

		errs := service.runScheduledSources(t.Context(), now, sources)
		require.Empty(t, errs)
		assert.Equal(t, int64(3), forecastClient.calls.Load())
		assert.Equal(t, int64(1), forecastClient.max.Load())

		times := forecastClient.callTimes()
		require.Len(t, times, 3)
		assert.GreaterOrEqual(t, times[1].Sub(times[0]), 35*time.Millisecond)
		assert.GreaterOrEqual(t, times[2].Sub(times[1]), 35*time.Millisecond)
	})

	t.Run("disable pace runs without delay", func(t *testing.T) {
		t.Parallel()

		now := novemberTime(7, 11, 0)
		store, _ := seedSchedulerSlate(t, now, 4, 0)
		forecastClient := &trackedForecast{}

		service := New(Deps{
			Store:       store,
			Forecast:    forecastClient,
			WeatherPace: DisableWeatherPace,
			Now:         func() time.Time { return now },
			Logger:      zerolog.Nop(),
		})
		assert.Zero(t, service.weatherPace)

		week, games, err := service.currentWeek(t.Context())
		require.NoError(t, err)
		sources, err := service.freeSourcesFor(t.Context(), week, games, now)
		require.NoError(t, err)

		errs := service.runScheduledSources(t.Context(), now, sources)

		require.Empty(t, errs)
		assert.Equal(t, int64(4), forecastClient.calls.Load())
	})
}

func TestBulkLaneTimeoutIsolation(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, week, game := weekTestStore(t, now)
	service := New(Deps{
		Store:       store,
		WeatherPace: DisableWeatherPace,
		Now:         func() time.Time { return now },
		Logger:      zerolog.Nop(),
	})

	assert.Equal(t, bulkSyncTimeout, service.nflverseSource(week, []db.Game{game}, now).timeout)
	assert.Greater(t, bulkSyncTimeout, syncTimeout)
	assert.Zero(t, service.weatherSource(game, now).timeout)
	assert.Zero(t, service.summarySource(game, now, false).timeout)

	var bulkCompleted atomic.Bool
	sources := []source{
		{
			key:     "test:fast-timeout",
			lane:    laneFast,
			timeout: 50 * time.Millisecond,
			due:     func(context.Context, db.SyncState) (bool, error) { return true, nil },
			run: func(ctx context.Context) (bool, error) {
				<-ctx.Done()
				return false, ctx.Err()
			},
		},
		{
			key:     "test:bulk-long",
			lane:    laneBulk,
			timeout: 5 * time.Second,
			due:     func(context.Context, db.SyncState) (bool, error) { return true, nil },
			run: func(ctx context.Context) (bool, error) {
				timer := time.NewTimer(150 * time.Millisecond)
				defer timer.Stop()
				select {
				case <-timer.C:
					bulkCompleted.Store(true)
					return true, nil
				case <-ctx.Done():
					return false, ctx.Err()
				}
			},
		},
	}

	errs := service.runScheduledSources(t.Context(), now, sources)
	require.Len(t, errs, 1)
	require.ErrorIs(t, errs[0], context.DeadlineExceeded)
	assert.True(t, bulkCompleted.Load(), "bulk lane should succeed past fast lane timeout")
}

func TestShutdownCancelsWeatherPaceSleepImmediately(t *testing.T) {
	t.Parallel()

	now := novemberTime(7, 11, 0)
	store, board := seedSchedulerSlate(t, now, 2, 0)
	firstDone := make(chan struct{})
	forecastClient := &trackedForecast{
		onFirst: func() {
			close(firstDone)
		},
	}

	const pace = 10 * time.Second
	service := New(Deps{
		Store:       store,
		Scoreboard:  &fakeScoreboard{board: board},
		Forecast:    forecastClient,
		WeatherPace: pace,
		Now:         func() time.Time { return now },
		Logger:      zerolog.Nop(),
	})

	service.Kick()
	select {
	case <-firstDone:
	case <-time.After(5 * time.Second):
		t.Fatal("first weather call did not start")
	}

	// Give the weather worker a brief moment to finish writing game 1 and enter
	// the pace sleep before Shutdown cancels it.
	time.Sleep(25 * time.Millisecond)

	const shutdownBudget = 2 * time.Second
	shutdownCtx, cancel := context.WithTimeout(t.Context(), shutdownBudget)
	defer cancel()
	start := time.Now()
	require.NoError(t, service.Shutdown(shutdownCtx))
	assert.Less(t, time.Since(start), shutdownBudget)
	assert.Equal(t, int64(1), forecastClient.calls.Load(), "second weather call should not run after shutdown")
	assert.False(t, service.paused(WeatherSource("40199901"), now))
	assert.False(t, service.paused(WeatherSource("40199902"), now))
}
