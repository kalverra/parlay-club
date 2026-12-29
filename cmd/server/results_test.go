package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/config"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/reminders"
)

type stubResultsRunner struct {
	disabled bool
	run      func(ctx context.Context, kickoff time.Time, attempt int) (reminders.ResultsReport, error)
}

func (s stubResultsRunner) ResultsEnabled() bool { return !s.disabled }

func (s stubResultsRunner) RunResults(
	ctx context.Context,
	kickoff time.Time,
	attempt int,
) (reminders.ResultsReport, error) {
	return s.run(ctx, kickoff, attempt)
}

type resultsSyncerStub struct{}

func (resultsSyncerStub) SyncResults(context.Context, time.Time) error { return nil }

type resultsGateSender struct{ enabled bool }

func (s resultsGateSender) Enabled() bool { return s.enabled }

func (s resultsGateSender) SendToUsers(context.Context, []int64, push.Message) {}

func TestResultsEndpoint(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	validQuery := "/internal/results?kickoff=" + unixString(kickoff) + "&attempt=1"

	t.Run("404 when REMINDER_TOKEN is empty", func(t *testing.T) {
		t.Parallel()

		called := false
		handler := newResultsHandler(t.Context(), "", false, stubResultsRunner{
			run: func(context.Context, time.Time, int) (reminders.ResultsReport, error) {
				called = true
				return reminders.ResultsReport{}, nil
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
					run: func(context.Context, time.Time, int) (reminders.ResultsReport, error) {
						t.Fatal("the runner must not see an unauthorized request")
						return reminders.ResultsReport{}, nil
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
			run: func(_ context.Context, _ time.Time, attempt int) (reminders.ResultsReport, error) {
				if attempt < 1 || attempt > reminders.ResultsMaxAttempts {
					return reminders.ResultsReport{Attempt: attempt}, reminders.ErrBadResultsTask
				}
				t.Fatal("a bad query must not reach the runner")
				return reminders.ResultsReport{}, nil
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

	t.Run("503 in sandbox mode, when disabled, or when runner is nil", func(t *testing.T) {
		t.Parallel()

		sandboxHandler := newResultsHandler(t.Context(), "super-secret", true, stubResultsRunner{
			run: func(context.Context, time.Time, int) (reminders.ResultsReport, error) {
				t.Fatal("sandbox mode must not run results checks")
				return reminders.ResultsReport{}, nil
			},
		}, zerolog.Nop())
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, validQuery, nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		sandboxHandler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Contains(t, rec.Body.String(), "results checks are disabled")

		disabledHandler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
			disabled: true,
			run: func(context.Context, time.Time, int) (reminders.ResultsReport, error) {
				t.Fatal("a disabled service must not run results checks")
				return reminders.ResultsReport{}, nil
			},
		}, zerolog.Nop())
		rec = httptest.NewRecorder()
		req = httptest.NewRequestWithContext(t.Context(), http.MethodPost, validQuery, nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		disabledHandler.ServeHTTP(rec, req)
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
			run: func(ctx context.Context, got time.Time, attempt int) (reminders.ResultsReport, error) {
				called = true
				assert.True(t, kickoff.Equal(got))
				assert.Equal(t, 2, attempt)
				deadline, ok := ctx.Deadline()
				assert.True(t, ok, "handler should bound the attempt with a deadline")
				assert.WithinDuration(t, time.Now().Add(resultsAttemptTimeout), deadline, 5*time.Second)
				return reminders.ResultsReport{Attempt: attempt, Pending: false}, nil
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

	t.Run("200 exposes retry and give-up report fields", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name     string
			attempt  int
			report   reminders.ResultsReport
			wantBody string
		}{
			{
				name:     "retry",
				attempt:  1,
				report:   reminders.ResultsReport{Attempt: 1, Pending: true, NextAttempt: 2},
				wantBody: `{"attempt":1,"pending":true,"next_attempt":2}`,
			},
			{
				name:     "give up",
				attempt:  8,
				report:   reminders.ResultsReport{Attempt: 8, Pending: true, GaveUp: true},
				wantBody: `{"attempt":8,"pending":true,"gave_up":true}`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				handler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
					run: func(_ context.Context, _ time.Time, attempt int) (reminders.ResultsReport, error) {
						assert.Equal(t, tc.attempt, attempt)
						return tc.report, nil
					},
				}, zerolog.Nop())

				rec := httptest.NewRecorder()
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
					fmt.Sprintf("/internal/results?kickoff=%s&attempt=%d", unixString(kickoff), tc.attempt), nil)
				req.Header.Set("Authorization", "Bearer super-secret")
				handler.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusOK, rec.Code)
				assert.JSONEq(t, tc.wantBody, rec.Body.String())
			})
		}
	})

	t.Run("500 on runner error", func(t *testing.T) {
		t.Parallel()

		handler := newResultsHandler(t.Context(), "super-secret", false, stubResultsRunner{
			run: func(context.Context, time.Time, int) (reminders.ResultsReport, error) {
				return reminders.ResultsReport{}, errors.New("database is locked")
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
		run: func(_ context.Context, got time.Time, attempt int) (reminders.ResultsReport, error) {
			called = true
			assert.True(t, kickoff.Equal(got))
			assert.Equal(t, 1, attempt)
			return reminders.ResultsReport{Attempt: attempt}, nil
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

func TestConfigureReminderSchedulerGatesResultsByPushAndSandbox(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	devBase := config.Config{
		AppEnv:        config.EnvDev,
		BaseURL:       "https://parlay.example.com",
		ReminderToken: "secret",
	}
	prodBase := config.Config{
		AppEnv:        config.EnvProd,
		BaseURL:       "https://parlay.example.com",
		ReminderToken: "secret",
		ReminderQueue: "projects/parlay/locations/us-central1/queues/parlay-club-reminders",
	}

	const (
		wantNoScheduler = "none"
		wantLocal       = "local"
		wantCloud       = "cloud"
	)

	tests := []struct {
		name        string
		cfg         config.Config
		pushEnabled bool
		wantKind    string
		wantResults bool
	}{
		{
			name:        "development push off keeps local timers but results off",
			cfg:         devBase,
			pushEnabled: false,
			wantKind:    wantLocal,
			wantResults: false,
		},
		{
			name: "sandbox",
			cfg: config.Config{
				AppEnv:        config.EnvDev,
				BaseURL:       devBase.BaseURL,
				ReminderToken: devBase.ReminderToken,
				Sandbox:       true,
			},
			pushEnabled: true,
			wantKind:    wantNoScheduler,
			wantResults: false,
		},
		{
			name:        "development token with push on",
			cfg:         devBase,
			pushEnabled: true,
			wantKind:    wantLocal,
			wantResults: true,
		},
		{
			name: "no token",
			cfg: config.Config{
				AppEnv:  config.EnvDev,
				BaseURL: devBase.BaseURL,
			},
			pushEnabled: true,
			wantKind:    wantNoScheduler,
			wantResults: false,
		},
		{
			name:        "production valid queue with push on",
			cfg:         prodBase,
			pushEnabled: true,
			wantKind:    wantCloud,
			wantResults: true,
		},
		{
			name:        "production valid queue with push off",
			cfg:         prodBase,
			pushEnabled: false,
			wantKind:    wantCloud,
			wantResults: false,
		},
		{
			name: "production bad queue path still boots",
			cfg: config.Config{
				AppEnv:        config.EnvProd,
				BaseURL:       prodBase.BaseURL,
				ReminderToken: prodBase.ReminderToken,
				ReminderQueue: "parlay-club-reminders",
			},
			pushEnabled: true,
			wantKind:    wantNoScheduler,
			wantResults: false,
		},
		{
			name: "production missing queue",
			cfg: config.Config{
				AppEnv:        config.EnvProd,
				BaseURL:       prodBase.BaseURL,
				ReminderToken: prodBase.ReminderToken,
			},
			pushEnabled: true,
			wantKind:    wantNoScheduler,
			wantResults: false,
		},
		{
			name: "production missing token",
			cfg: config.Config{
				AppEnv:        config.EnvProd,
				BaseURL:       prodBase.BaseURL,
				ReminderQueue: prodBase.ReminderQueue,
			},
			pushEnabled: true,
			wantKind:    wantNoScheduler,
			wantResults: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reminderService := reminders.New(reminders.Deps{
				Sender:  resultsGateSender{enabled: tt.pushEnabled},
				Results: resultsSyncerStub{},
				Now:     func() time.Time { return now },
				Logger:  zerolog.Nop(),
			})
			scheduler := configureReminderScheduler(tt.cfg, reminderService, zerolog.Nop())
			reminderService.SetScheduler(scheduler)

			assert.Equal(t, tt.wantResults, reminderService.ResultsEnabled())
			switch tt.wantKind {
			case wantCloud:
				require.IsType(t, &reminders.CloudTasks{}, scheduler)
				assert.True(t, scheduler.Durable())
			case wantLocal:
				require.IsType(t, &reminders.LocalTimers{}, scheduler)
				assert.False(t, scheduler.Durable())
			default:
				assert.Nil(t, scheduler)
			}
		})
	}
}
