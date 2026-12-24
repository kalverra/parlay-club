package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/cloudtasks"
)

type stubRefreshRunner struct {
	run func(ctx context.Context) error
}

func (s stubRefreshRunner) RunKick(ctx context.Context) error {
	return s.run(ctx)
}

type stubTaskEnqueuer struct {
	mu    sync.Mutex
	calls []cloudtasks.TaskSpec
	fn    func(ctx context.Context, spec cloudtasks.TaskSpec) error
}

func (s *stubTaskEnqueuer) Enqueue(ctx context.Context, spec cloudtasks.TaskSpec) error {
	s.mu.Lock()
	s.calls = append(s.calls, spec)
	fn := s.fn
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, spec)
	}
	return nil
}

func (s *stubTaskEnqueuer) specs() []cloudtasks.TaskSpec {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]cloudtasks.TaskSpec, len(s.calls))
	copy(out, s.calls)
	return out
}

func TestRefreshEndpoint(t *testing.T) {
	t.Parallel()

	t.Run("404 when REFRESH_TOKEN is empty", func(t *testing.T) {
		t.Parallel()

		called := false
		handler := newRefreshHandler(t.Context(), "", false, stubRefreshRunner{
			run: func(context.Context) error {
				called = true
				return nil
			},
		}, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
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
			{name: "prefix match only", auth: "Bearer refresh-secret-extra"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				handler := newRefreshHandler(t.Context(), "refresh-secret", false, stubRefreshRunner{
					run: func(context.Context) error {
						t.Fatal("the runner must not see an unauthorized request")
						return nil
					},
				}, zerolog.Nop())

				rec := httptest.NewRecorder()
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
				if tc.auth != "" {
					req.Header.Set("Authorization", tc.auth)
				}
				handler.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
			})
		}
	})

	t.Run("503 in sandbox mode or when runner is nil", func(t *testing.T) {
		t.Parallel()

		sandboxHandler := newRefreshHandler(t.Context(), "refresh-secret", true, stubRefreshRunner{
			run: func(context.Context) error {
				t.Fatal("sandbox mode must not run refresh")
				return nil
			},
		}, zerolog.Nop())
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
		req.Header.Set("Authorization", "Bearer refresh-secret")
		sandboxHandler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)

		nilRunnerHandler := newRefreshHandler(t.Context(), "refresh-secret", false, nil, zerolog.Nop())
		rec = httptest.NewRecorder()
		req = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
		req.Header.Set("Authorization", "Bearer refresh-secret")
		nilRunnerHandler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	})

	t.Run("200 on RunKick completion", func(t *testing.T) {
		t.Parallel()

		called := false
		handler := newRefreshHandler(t.Context(), "refresh-secret", false, stubRefreshRunner{
			run: func(ctx context.Context) error {
				called = true
				deadline, ok := ctx.Deadline()
				assert.True(t, ok, "handler should bound RunKick with a deadline")
				assert.WithinDuration(t, time.Now().Add(refreshTaskTimeout), deadline, 5*time.Second)
				return nil
			},
		}, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
		req.Header.Set("Authorization", "Bearer refresh-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
		assert.True(t, called)
	})

	t.Run("500 on fatal store error", func(t *testing.T) {
		t.Parallel()

		handler := newRefreshHandler(t.Context(), "refresh-secret", false, stubRefreshRunner{
			run: func(context.Context) error {
				return errors.New("database is locked")
			},
		}, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
		req.Header.Set("Authorization", "Bearer refresh-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"error":"database is locked"}`, rec.Body.String())
	})

	t.Run("stopCtx cancels in-flight RunKick", func(t *testing.T) {
		t.Parallel()

		stopCtx, stopCancel := context.WithCancel(t.Context())
		handler := newRefreshHandler(stopCtx, "refresh-secret", false, stubRefreshRunner{
			run: func(ctx context.Context) error {
				stopCancel()
				<-ctx.Done()
				return ctx.Err()
			},
		}, zerolog.Nop())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
		req.Header.Set("Authorization", "Bearer refresh-secret")
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Body.String(), context.Canceled.Error())
	})
}

func TestRefreshRouteSitsOutsideAuthAndCSRF(t *testing.T) {
	t.Parallel()

	called := false
	handler := newRefreshHandler(t.Context(), "refresh-secret", false, stubRefreshRunner{
		run: func(context.Context) error {
			called = true
			return nil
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
		handler,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/refresh", nil)
	req.Header.Set("Authorization", "Bearer refresh-secret")
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
	assert.True(t, called)
}

func TestRefreshDispatcher(t *testing.T) {
	t.Parallel()

	baseTime := time.Date(2026, 12, 20, 15, 0, 12, 0, time.UTC)

	t.Run("enqueues once on cold start and skips within 60s cooldown", func(t *testing.T) {
		t.Parallel()

		now := baseTime
		enqueuer := &stubTaskEnqueuer{}
		var fallbacks int
		d := newRefreshDispatcher(refreshDispatcherConfig{
			enqueuer:  enqueuer,
			baseCtx:   t.Context(),
			targetURL: "https://parlay.example.com/internal/refresh",
			token:     "refresh-secret",
			fallback:  func() { fallbacks++ },
			now:       func() time.Time { return now },
			logger:    zerolog.Nop(),
		})

		d.Dispatch()
		now = baseTime.Add(30 * time.Second)
		d.Dispatch()
		now = baseTime.Add(59 * time.Second)
		d.Dispatch()

		specs := enqueuer.specs()
		require.Len(t, specs, 1)
		assert.Equal(t, fmt.Sprintf("refresh-%d", baseTime.UTC().Unix()/60), specs[0].Key)
		assert.Equal(t, "https://parlay.example.com/internal/refresh", specs[0].URL)
		assert.Equal(t, "refresh-secret", specs[0].BearerToken)
		assert.True(t, specs[0].ScheduleTime.IsZero(), "immediate task must omit schedule time")
		assert.Equal(t, refreshTaskTimeout, specs[0].DispatchDeadline)
		assert.Zero(t, fallbacks)

		now = baseTime.Add(60 * time.Second)
		d.Dispatch()
		specs = enqueuer.specs()
		require.Len(t, specs, 2)
		assert.Equal(t, fmt.Sprintf("refresh-%d", now.UTC().Unix()/60), specs[1].Key)
	})

	t.Run("handles ErrAlreadyExists silently without fallback", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		var fallbacks int
		enqueuer := &stubTaskEnqueuer{
			fn: func(context.Context, cloudtasks.TaskSpec) error {
				return cloudtasks.ErrAlreadyExists
			},
		}
		d := newRefreshDispatcher(refreshDispatcherConfig{
			enqueuer:  enqueuer,
			baseCtx:   t.Context(),
			targetURL: "https://parlay.example.com/internal/refresh",
			token:     "refresh-secret",
			fallback:  func() { fallbacks++ },
			now:       func() time.Time { return baseTime },
			logger:    zerolog.New(&logs),
		})

		d.Dispatch()
		d.Dispatch()

		assert.Len(t, enqueuer.specs(), 1, "409 still satisfies the 60s cooldown")
		assert.Zero(t, fallbacks)
		assert.Empty(t, logs.String())
	})

	t.Run("falls back to in-process kick on enqueue error and resets cooldown", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		var fallbacks int
		var calls atomic.Int32
		enqueuer := &stubTaskEnqueuer{
			fn: func(context.Context, cloudtasks.TaskSpec) error {
				if calls.Add(1) == 1 {
					return errors.New("cloud tasks unavailable")
				}
				return nil
			},
		}
		d := newRefreshDispatcher(refreshDispatcherConfig{
			enqueuer:  enqueuer,
			baseCtx:   t.Context(),
			targetURL: "https://parlay.example.com/internal/refresh",
			token:     "refresh-secret",
			fallback:  func() { fallbacks++ },
			now:       func() time.Time { return baseTime },
			logger:    zerolog.New(&logs),
		})

		d.Dispatch()
		assert.Equal(t, 1, fallbacks)
		assert.Contains(t, logs.String(), "cloud tasks enqueue failed")

		d.Dispatch()
		assert.Len(t, enqueuer.specs(), 2, "failed enqueue rolls back cooldown so the next request retries")
		assert.Equal(t, 1, fallbacks)
	})

	t.Run("concurrent cold-start calls enqueue only once", func(t *testing.T) {
		t.Parallel()

		started := make(chan struct{}, 1)
		release := make(chan struct{})
		enqueuer := &stubTaskEnqueuer{
			fn: func(context.Context, cloudtasks.TaskSpec) error {
				select {
				case started <- struct{}{}:
				default:
				}
				<-release
				return nil
			},
		}
		d := newRefreshDispatcher(refreshDispatcherConfig{
			enqueuer:  enqueuer,
			baseCtx:   t.Context(),
			targetURL: "https://parlay.example.com/internal/refresh",
			token:     "refresh-secret",
			now:       func() time.Time { return baseTime },
			logger:    zerolog.Nop(),
		})

		var wg sync.WaitGroup
		wg.Go(d.Dispatch)
		<-started
		// Second call during the in-flight enqueue must skip immediately.
		d.Dispatch()
		close(release)
		wg.Wait()

		assert.Len(t, enqueuer.specs(), 1)
	})

	t.Run("caps enqueue with timeout and falls back", func(t *testing.T) {
		t.Parallel()

		var fallbacks int
		enqueuer := &stubTaskEnqueuer{
			fn: func(ctx context.Context, _ cloudtasks.TaskSpec) error {
				<-ctx.Done()
				return ctx.Err()
			},
		}
		d := newRefreshDispatcher(refreshDispatcherConfig{
			enqueuer:  enqueuer,
			baseCtx:   t.Context(),
			targetURL: "https://parlay.example.com/internal/refresh",
			token:     "refresh-secret",
			fallback:  func() { fallbacks++ },
			now:       func() time.Time { return baseTime },
			timeout:   30 * time.Millisecond,
			logger:    zerolog.Nop(),
		})

		start := time.Now()
		d.Dispatch()
		assert.Less(t, time.Since(start), time.Second)
		assert.Equal(t, 1, fallbacks)
	})
}

func TestKickOnPageOverlapsPageRenderAndWaitsBeforeReturning(t *testing.T) {
	t.Parallel()

	kickStarted := make(chan struct{})
	renderStarted := make(chan struct{})
	releaseKick := make(chan struct{})
	var kickFinished atomic.Bool

	handler := kickOnPage(func() {
		close(kickStarted)
		<-renderStarted
		<-releaseKick
		kickFinished.Store(true)
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(renderStarted)
		<-kickStarted
		close(releaseKick)
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, kickFinished.Load(), "kickOnPage must wait for dispatch to finish before returning")
}
