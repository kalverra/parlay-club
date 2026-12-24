package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/config"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/refresh"
	"github.com/kalverra/parlay-club/internal/reminders"
	"github.com/kalverra/parlay-club/internal/slips"
)

type stubResultsRunner struct {
	run func(ctx context.Context, kickoff time.Time, attempt int) (resultsAttemptReport, error)
}

func (s stubResultsRunner) Run(
	ctx context.Context,
	kickoff time.Time,
	attempt int,
) (resultsAttemptReport, error) {
	return s.run(ctx, kickoff, attempt)
}

type scheduledResultsTask struct {
	kickoff time.Time
	attempt int
	at      time.Time
}

type recordingResultsScheduler struct {
	tasks []scheduledResultsTask
	err   error
}

func (s *recordingResultsScheduler) EnqueueResults(
	_ context.Context,
	kickoff time.Time,
	attempt int,
	at time.Time,
) error {
	s.tasks = append(s.tasks, scheduledResultsTask{kickoff: kickoff, attempt: attempt, at: at})
	return s.err
}

type stubResultsRefresher struct {
	calls []time.Time
	fn    func(ctx context.Context, kickoff time.Time) error
}

func (r *stubResultsRefresher) SyncResults(ctx context.Context, kickoff time.Time) error {
	r.calls = append(r.calls, kickoff)
	if r.fn != nil {
		return r.fn(ctx, kickoff)
	}
	return nil
}

type resultsCountingScoreboard struct {
	calls atomic.Int32
	board espn.Scoreboard
}

func (s *resultsCountingScoreboard) Scoreboard(
	context.Context,
	espn.ScoreboardParams,
) (espn.Scoreboard, error) {
	s.calls.Add(1)
	return s.board, nil
}

func resultsBoard(games ...espn.Game) espn.Scoreboard {
	return espn.Scoreboard{
		Season: espn.Season{Year: 2026, Type: 2},
		Week:   espn.Week{Number: 9},
		Games:  games,
	}
}

func resultsESPNGame(
	id, home, away string,
	kickoff time.Time,
	status espn.Status,
	homeScore, awayScore int,
) espn.Game {
	hs, as := homeScore, awayScore
	return espn.Game{
		ID:      id,
		Kickoff: kickoff,
		Status:  status,
		Home: espn.Team{
			ID:           id + "H",
			Abbreviation: home,
			Name:         home + " Team",
			Score:        &hs,
		},
		Away: espn.Team{
			ID:           id + "A",
			Abbreviation: away,
			Name:         away + " Team",
			Score:        &as,
		},
	}
}

func seedResultsPendingLeg(t *testing.T, kickoff time.Time) (*db.Store, db.Leg) {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	owner, err := store.CreateUserWithIdentity(t.Context(), "Ada", "", "", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), owner.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(t.Context(), db.Game{
		ID:         "G1",
		WeekID:     week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    kickoff,
		Status:     db.GameScheduled,
		UpdatedAt:  kickoff.Add(-24 * time.Hour),
	})
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		t.Context(), group.ID, week.ID, nil, "Sunday Slate",
		db.SlateScopeFullWeek, 1, []int64{owner.ID},
	)
	require.NoError(t, err)
	gameID := game.ID
	buf := "BUF"
	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: owner.ID, GameID: &gameID,
		MarketType: "ML", Selection: "BUF ML", Team: &buf,
	})
	require.NoError(t, err)
	return store, leg
}

func TestResultsEndpoint(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	validQuery := "/internal/results?kickoff=" + unixString(kickoff) + "&attempt=1"

	t.Run("404 when REMINDER_TOKEN is empty", func(t *testing.T) {
		t.Parallel()

		called := false
		handler := newResultsHandler(t.Context(), "", false, stubResultsRunner{
			run: func(context.Context, time.Time, int) (resultsAttemptReport, error) {
				called = true
				return resultsAttemptReport{}, nil
			},
		}, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, validQuery, nil)
		req.Header.Set("Authorization", "Bearer anything")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.False(t, called)
	})

	t.Run("401 on missing or invalid bearer token", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			auth string
		}{
			{name: "missing header"},
			{name: "wrong scheme", auth: "Basic dXNlcjpwYXNz"},
			{name: "empty bearer", auth: "Bearer "},
			{name: "wrong token", auth: "Bearer wrong-secret"},
			{name: "prefix match only", auth: "Bearer super-secret-extra"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				handler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
					run: func(context.Context, time.Time, int) (resultsAttemptReport, error) {
						t.Fatal("the runner must not see an unauthorized request")
						return resultsAttemptReport{}, nil
					},
				}, zerolog.Nop())

				rec := httptest.NewRecorder()
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, validQuery, nil)
				if tc.auth != "" {
					req.Header.Set("Authorization", tc.auth)
				}
				handler.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
			})
		}
	})

	t.Run("400 on bad kickoff or attempt", func(t *testing.T) {
		t.Parallel()

		handler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
			run: func(context.Context, time.Time, int) (resultsAttemptReport, error) {
				t.Fatal("a bad query must not reach the runner")
				return resultsAttemptReport{}, nil
			},
		}, zerolog.Nop())

		for _, query := range []string{
			"", "?attempt=1",
			"?kickoff=0&attempt=1", "?kickoff=bogus&attempt=1",
			"?kickoff=1", "?kickoff=1&attempt=0", "?kickoff=1&attempt=9", "?kickoff=1&attempt=bogus",
		} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
				"/internal/results"+query, nil)
			req.Header.Set("Authorization", "Bearer super-secret")
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusBadRequest, rec.Code, query)
		}
	})

	t.Run("503 in sandbox mode or when runner is nil", func(t *testing.T) {
		t.Parallel()

		sandboxHandler := newResultsHandler(t.Context(), "super-secret", true, stubResultsRunner{
			run: func(context.Context, time.Time, int) (resultsAttemptReport, error) {
				t.Fatal("sandbox mode must not run results checks")
				return resultsAttemptReport{}, nil
			},
		}, zerolog.Nop())
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, validQuery, nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		sandboxHandler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Contains(t, rec.Body.String(), "results checks are disabled")

		nilRunnerHandler := newResultsHandler(t.Context(), "super-secret", false, nil, zerolog.Nop())
		rec = httptest.NewRecorder()
		req = httptest.NewRequestWithContext(t.Context(), http.MethodPost, validQuery, nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		nilRunnerHandler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Contains(t, rec.Body.String(), "results checks are disabled")
	})

	t.Run("200 on runner completion with a bounded context", func(t *testing.T) {
		t.Parallel()

		called := false
		handler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
			run: func(ctx context.Context, got time.Time, attempt int) (resultsAttemptReport, error) {
				called = true
				assert.True(t, kickoff.Equal(got))
				assert.Equal(t, 2, attempt)
				deadline, ok := ctx.Deadline()
				assert.True(t, ok, "handler should bound the attempt with a deadline")
				assert.WithinDuration(t, time.Now().Add(resultsAttemptTimeout), deadline, 5*time.Second)
				return resultsAttemptReport{Attempt: attempt, Pending: false}, nil
			},
		}, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/internal/results?kickoff="+unixString(kickoff)+"&attempt=2", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"attempt":2,"pending":false}`, rec.Body.String())
		assert.True(t, called)
	})

	t.Run("500 on runner error", func(t *testing.T) {
		t.Parallel()

		handler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
			run: func(context.Context, time.Time, int) (resultsAttemptReport, error) {
				return resultsAttemptReport{}, errors.New("database is locked")
			},
		}, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, validQuery, nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"database is locked"}`, rec.Body.String())
	})
}

func TestResultsRouteSitsOutsideAuthAndCSRF(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	called := false
	handler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
		run: func(_ context.Context, got time.Time, attempt int) (resultsAttemptReport, error) {
			called = true
			assert.True(t, kickoff.Equal(got))
			assert.Equal(t, 1, attempt)
			return resultsAttemptReport{Attempt: attempt}, nil
		},
	}, zerolog.Nop())
	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		handler,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
	req.Header.Set("Authorization", "Bearer super-secret")
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"attempt":1,"pending":false}`, rec.Body.String())
	assert.True(t, called)
}

func TestResultsAttemptSkipsRefreshWhenNoPendingLegs(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	sb := &resultsCountingScoreboard{}
	now := time.Date(2026, 11, 8, 21, 30, 0, 0, time.UTC)
	svc := refresh.New(refresh.Deps{
		Store:      store,
		Scoreboard: sb,
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})
	scheduler := &recordingResultsScheduler{}
	runner := newResultsAttemptRunner(resultsAttemptConfig{
		store:     store,
		refresher: svc,
		scheduler: scheduler,
		now:       func() time.Time { return now },
		logger:    zerolog.Nop(),
	})
	handler := newResultsHandler(t.Context(), "super-secret", false, runner, zerolog.Nop())

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
	req.Header.Set("Authorization", "Bearer super-secret")
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"attempt":1,"pending":false}`, rec.Body.String())
	assert.Zero(t, sb.calls.Load(), "no pending legs must not call ESPN")
	assert.Empty(t, scheduler.tasks)
}

func TestResultsAttemptRetriesLiveGame(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)
	store, leg := seedResultsPendingLeg(t, kickoff)
	sb := &resultsCountingScoreboard{
		board: resultsBoard(
			resultsESPNGame("G1", "BUF", "MIA", kickoff, espn.Live, 14, 10),
		),
	}
	nowFn := func() time.Time { return now }
	svc := refresh.New(refresh.Deps{
		Store:      store,
		Scoreboard: sb,
		Slips:      slips.New(store, nil, nowFn),
		Now:        nowFn,
		Logger:     zerolog.Nop(),
	})
	scheduler := &recordingResultsScheduler{}
	runner := newResultsAttemptRunner(resultsAttemptConfig{
		store:     store,
		refresher: svc,
		scheduler: scheduler,
		now:       nowFn,
		logger:    zerolog.Nop(),
	})
	handler := newResultsHandler(t.Context(), "super-secret", false, runner, zerolog.Nop())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
	req.Header.Set("Authorization", "Bearer super-secret")
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"attempt":1,"pending":true,"next_attempt":2}`, rec.Body.String())
	require.Len(t, scheduler.tasks, 1)
	assert.True(t, kickoff.Equal(scheduler.tasks[0].kickoff))
	assert.Equal(t, 2, scheduler.tasks[0].attempt)
	assert.Equal(t, now.Add(reminders.ResultsRetryDelay), scheduler.tasks[0].at)
	assert.Equal(t, int32(1), sb.calls.Load())

	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Pending, got.Result)
}

func TestResultsAttemptGradesFinalGameAndStopsRepeats(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)
	store, leg := seedResultsPendingLeg(t, kickoff)
	sb := &resultsCountingScoreboard{
		board: resultsBoard(
			resultsESPNGame("G1", "BUF", "MIA", kickoff, espn.Final, 27, 20),
			resultsESPNGame("G2", "DAL", "PHI", kickoff.Add(4*time.Hour), espn.Scheduled, 0, 0),
		),
	}
	nowFn := func() time.Time { return now }
	svc := refresh.New(refresh.Deps{
		Store:      store,
		Scoreboard: sb,
		Slips:      slips.New(store, nil, nowFn),
		Now:        nowFn,
		Logger:     zerolog.Nop(),
	})
	scheduler := &recordingResultsScheduler{}
	runner := newResultsAttemptRunner(resultsAttemptConfig{
		store:     store,
		refresher: svc,
		scheduler: scheduler,
		now:       nowFn,
		logger:    zerolog.Nop(),
	})
	handler := newResultsHandler(t.Context(), "super-secret", false, runner, zerolog.Nop())

	post := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		handler.ServeHTTP(rec, req)
		return rec
	}

	first := post()
	assert.Equal(t, http.StatusOK, first.Code)
	assert.JSONEq(t, `{"attempt":1,"pending":false}`, first.Body.String())
	assert.Empty(t, scheduler.tasks)
	assert.Equal(t, int32(1), sb.calls.Load())

	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, got.Result)

	repeated := post()
	assert.Equal(t, http.StatusOK, repeated.Code)
	assert.JSONEq(t, `{"attempt":1,"pending":false}`, repeated.Body.String())
	assert.Equal(t, int32(1), sb.calls.Load(), "a repeated task finds no pending legs and stops")
	assert.Empty(t, scheduler.tasks)
}

func TestResultsAttemptGivesUpAfterMaxAttempts(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(10 * time.Hour)
	store, _ := seedResultsPendingLeg(t, kickoff)
	var logs bytes.Buffer
	logger := zerolog.New(&logs)
	refresher := &stubResultsRefresher{}
	scheduler := &recordingResultsScheduler{}
	runner := newResultsAttemptRunner(resultsAttemptConfig{
		store:     store,
		refresher: refresher,
		scheduler: scheduler,
		now:       func() time.Time { return now },
		logger:    logger,
	})
	handler := newResultsHandler(t.Context(), "super-secret", false, runner, logger)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		"/internal/results?kickoff="+unixString(kickoff)+"&attempt="+itoa(reminders.ResultsMaxAttempts), nil)
	req.Header.Set("Authorization", "Bearer super-secret")
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"attempt":8,"pending":true,"gave_up":true}`, rec.Body.String())
	assert.Empty(t, scheduler.tasks, "the last attempt must not enqueue a ninth")
	assert.Len(t, refresher.calls, 1)
	assert.Equal(t, 1, strings.Count(logs.String(), "gave up"))
}

func TestResultsAttemptEnqueueOutcomes(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)

	t.Run("duplicate task is not an error", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		scheduler := &recordingResultsScheduler{err: reminders.ErrAlreadyExists}
		runner := newResultsAttemptRunner(resultsAttemptConfig{
			store:     store,
			refresher: &stubResultsRefresher{},
			scheduler: scheduler,
			now:       func() time.Time { return now },
			logger:    zerolog.Nop(),
		})
		handler := newResultsHandler(t.Context(), "super-secret", false, runner, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"attempt":1,"pending":true,"next_attempt":2}`, rec.Body.String())
	})

	t.Run("failed enqueue returns 500 for a retry", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		scheduler := &recordingResultsScheduler{err: errors.New("queue is down")}
		runner := newResultsAttemptRunner(resultsAttemptConfig{
			store:     store,
			refresher: &stubResultsRefresher{},
			scheduler: scheduler,
			now:       func() time.Time { return now },
			logger:    zerolog.Nop(),
		})
		handler := newResultsHandler(t.Context(), "super-secret", false, runner, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), "queue is down")
	})
}

func TestResultsAttemptContinuesAfterRefreshFailure(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)

	t.Run("failing refresher", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		var logs bytes.Buffer
		logger := zerolog.New(&logs)
		refresher := &stubResultsRefresher{
			fn: func(context.Context, time.Time) error {
				return errors.New("espn is down")
			},
		}
		scheduler := &recordingResultsScheduler{}
		runner := newResultsAttemptRunner(resultsAttemptConfig{
			store:     store,
			refresher: refresher,
			scheduler: scheduler,
			now:       func() time.Time { return now },
			logger:    logger,
		})
		handler := newResultsHandler(t.Context(), "super-secret", false, runner, logger)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"attempt":1,"pending":true,"next_attempt":2}`, rec.Body.String())
		assert.Len(t, refresher.calls, 1)
		require.Len(t, scheduler.tasks, 1)
		assert.Equal(t, 2, scheduler.tasks[0].attempt)
		assert.Contains(t, logs.String(), "espn is down")
	})

	t.Run("refresh timeout", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		var refreshTimedOut bool
		refresher := &stubResultsRefresher{
			fn: func(ctx context.Context, _ time.Time) error {
				child, cancel := context.WithTimeout(ctx, time.Millisecond)
				defer cancel()
				<-child.Done()
				refreshTimedOut = errors.Is(child.Err(), context.DeadlineExceeded)
				return child.Err()
			},
		}
		scheduler := &recordingResultsScheduler{}
		runner := newResultsAttemptRunner(resultsAttemptConfig{
			store:     store,
			refresher: refresher,
			scheduler: scheduler,
			now:       func() time.Time { return now },
			logger:    zerolog.Nop(),
		})
		handler := newResultsHandler(t.Context(), "super-secret", false, runner, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
			"/internal/results?kickoff="+unixString(kickoff)+"&attempt=1", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"attempt":1,"pending":true,"next_attempt":2}`, rec.Body.String())
		assert.True(t, refreshTimedOut)
		require.Len(t, scheduler.tasks, 1)
		assert.Equal(t, 2, scheduler.tasks[0].attempt)
	})
}

func TestConfigureReminderSchedulerGatesResultsByPushAndSandbox(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	devBase := config.Config{
		AppEnv:        config.EnvDev,
		BaseURL:       "https://parlay.example.com",
		ReminderToken: "secret",
	}

	tests := []struct {
		name        string
		cfg         config.Config
		pushEnabled bool
		want        bool
	}{
		{name: "push off", cfg: devBase, pushEnabled: false, want: false},
		{
			name: "sandbox",
			cfg: config.Config{
				AppEnv:        config.EnvDev,
				BaseURL:       devBase.BaseURL,
				ReminderToken: devBase.ReminderToken,
				Sandbox:       true,
			},
			pushEnabled: true,
			want:        false,
		},
		{
			name:        "development token with push on",
			cfg:         devBase,
			pushEnabled: true,
			want:        true,
		},
		{
			name: "no token",
			cfg: config.Config{
				AppEnv:  config.EnvDev,
				BaseURL: devBase.BaseURL,
			},
			pushEnabled: true,
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reminderService := reminders.New(reminders.Deps{
				Store:  store,
				Logger: zerolog.Nop(),
			})
			got := configureReminderScheduler(
				tt.cfg,
				reminderService,
				tt.pushEnabled,
				store,
				nil,
				func() time.Time { return now },
				zerolog.Nop(),
			)
			if tt.want {
				assert.NotNil(t, got)
			} else {
				assert.Nil(t, got)
			}
		})
	}
}
