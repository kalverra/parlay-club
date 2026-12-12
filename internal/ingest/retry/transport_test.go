package retry_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/ingest/retry"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

type trackingReadCloser struct {
	io.Reader
	closed atomic.Bool
}

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func (r *trackingReadCloser) Close() error {
	r.closed.Store(true)
	return nil
}

func textResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestRetriesRetriableStatusesAndSucceeds(t *testing.T) {
	t.Parallel()

	statuses := []int{
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
	}

	for _, status := range statuses {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			var attempts atomic.Int32
			var sleeps []time.Duration
			tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				n := attempts.Add(1)
				if n <= 2 {
					return textResponse(status, "try again"), nil
				}
				return textResponse(http.StatusOK, "ok"), nil
			}), retry.Config{
				BaseBackoff: 10 * time.Millisecond,
				MaxBackoff:  100 * time.Millisecond,
				Sleep: func(_ context.Context, d time.Duration) error {
					sleeps = append(sleeps, d)
					return nil
				},
			})

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/data", nil)
			require.NoError(t, err)

			resp, err := tr.RoundTrip(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, "ok", string(body))
			assert.Equal(t, int32(3), attempts.Load())
			assert.Equal(t, []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}, sleeps)
		})
	}
}

func TestRetriesAttemptTimeoutAndNetworkError(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	var sleeps []time.Duration
	tr := retry.NewTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch attempts.Add(1) {
		case 1:
			<-req.Context().Done()
			return nil, req.Context().Err()
		case 2:
			return nil, errors.New("connection reset by peer")
		default:
			return textResponse(http.StatusOK, "recovered"), nil
		}
	}), retry.Config{
		AttemptTimeout: 15 * time.Millisecond,
		BaseBackoff:    5 * time.Millisecond,
		MaxBackoff:     50 * time.Millisecond,
		Sleep: func(_ context.Context, d time.Duration) error {
			sleeps = append(sleeps, d)
			return nil
		},
	})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/slow", nil)
	require.NoError(t, err)

	resp, err := tr.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "recovered", string(body))
	assert.Equal(t, int32(3), attempts.Load())
	assert.Equal(t, []time.Duration{5 * time.Millisecond, 10 * time.Millisecond}, sleeps)
}

func TestRetryAfterDeltaSecondsAndHTTPDateCappedAtMaxBackoff(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, time.December, 12, 12, 0, 0, 0, time.UTC)

	t.Run("delta seconds", func(t *testing.T) {
		t.Parallel()

		var attempts atomic.Int32
		var sleeps []time.Duration
		tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			switch attempts.Add(1) {
			case 1:
				resp := textResponse(http.StatusTooManyRequests, "slow down")
				resp.Header.Set("Retry-After", "2")
				return resp, nil
			case 2:
				resp := textResponse(http.StatusServiceUnavailable, "still busy")
				resp.Header.Set("Retry-After", "60")
				return resp, nil
			default:
				return textResponse(http.StatusOK, "done"), nil
			}
		}), retry.Config{
			BaseBackoff: 100 * time.Millisecond,
			MaxBackoff:  3 * time.Second,
			Sleep: func(_ context.Context, d time.Duration) error {
				sleeps = append(sleeps, d)
				return nil
			},
		})

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/rate", nil)
		require.NoError(t, err)

		resp, err := tr.RoundTrip(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, []time.Duration{2 * time.Second, 3 * time.Second}, sleeps)
	})

	t.Run("http date", func(t *testing.T) {
		t.Parallel()

		var attempts atomic.Int32
		var sleeps []time.Duration
		tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				resp := textResponse(http.StatusTooManyRequests, "wait")
				resp.Header.Set("Retry-After", fixedNow.Add(1500*time.Millisecond).Format(http.TimeFormat))
				return resp, nil
			}
			return textResponse(http.StatusOK, "done"), nil
		}), retry.Config{
			BaseBackoff: 100 * time.Millisecond,
			MaxBackoff:  3 * time.Second,
			Now:         func() time.Time { return fixedNow },
			Sleep: func(_ context.Context, d time.Duration) error {
				sleeps = append(sleeps, d)
				return nil
			},
		})

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/date", nil)
		require.NoError(t, err)

		resp, err := tr.RoundTrip(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, []time.Duration{time.Second}, sleeps)
	})
}

func TestDoesNotRetryNonRetriableStatusesOrRequests(t *testing.T) {
	t.Parallel()

	for _, status := range []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			var attempts atomic.Int32
			tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				attempts.Add(1)
				return textResponse(status, "client error"), nil
			}), retry.Config{
				Sleep: func(_ context.Context, _ time.Duration) error {
					t.Fatal("unexpected sleep")
					return nil
				},
			})

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/err", nil)
			require.NoError(t, err)

			resp, err := tr.RoundTrip(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()

			assert.Equal(t, status, resp.StatusCode)
			assert.Equal(t, int32(1), attempts.Load())
		})
	}

	t.Run("non-GET method", func(t *testing.T) {
		t.Parallel()

		var attempts atomic.Int32
		tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return textResponse(http.StatusInternalServerError, "boom"), nil
		}), retry.Config{})

		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://example.com/post", nil)
		require.NoError(t, err)

		resp, err := tr.RoundTrip(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
		assert.Equal(t, int32(1), attempts.Load())
	})

	t.Run("GET with body", func(t *testing.T) {
		t.Parallel()

		var attempts atomic.Int32
		tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return textResponse(http.StatusServiceUnavailable, "busy"), nil
		}), retry.Config{})

		req, err := http.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"https://example.com/get-body",
			strings.NewReader("payload"),
		)
		require.NoError(t, err)

		resp, err := tr.RoundTrip(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()

		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		assert.Equal(t, int32(1), attempts.Load())
	})
}

func TestExhaustsRetriesAndReturnsLastResponse(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		attempts.Add(1)
		return textResponse(http.StatusBadGateway, "bad gateway"), nil
	}), retry.Config{
		MaxRetries:  2,
		BaseBackoff: time.Millisecond,
		MaxBackoff:  10 * time.Millisecond,
		Sleep:       func(_ context.Context, _ time.Duration) error { return nil },
	})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/down", nil)
	require.NoError(t, err)

	resp, err := tr.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
	assert.Equal(t, "bad gateway", string(body))
	assert.Equal(t, int32(3), attempts.Load())
}

func TestStopsImmediatelyOnParentCancellation(t *testing.T) {
	t.Parallel()

	t.Run("canceled before sleep completes", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		var attempts atomic.Int32
		tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return textResponse(http.StatusServiceUnavailable, "busy"), nil
		}), retry.Config{
			BaseBackoff: 5 * time.Second,
			MaxBackoff:  5 * time.Second,
		})

		go func() {
			time.Sleep(15 * time.Millisecond)
			cancel()
		}()

		start := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/cancel", nil)
		require.NoError(t, err)

		resp, err := tr.RoundTrip(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		elapsed := time.Since(start)

		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, int32(1), attempts.Load())
		assert.Less(t, elapsed, time.Second)
	})

	t.Run("canceled during attempt", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		var attempts atomic.Int32
		tr := retry.NewTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			attempts.Add(1)
			cancel()
			return nil, req.Context().Err()
		}), retry.Config{
			Sleep: func(_ context.Context, _ time.Duration) error {
				t.Fatal("should not sleep when parent context is canceled")
				return nil
			},
		})

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/cancel-attempt", nil)
		require.NoError(t, err)

		resp, err := tr.RoundTrip(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, int32(1), attempts.Load())
	})
}

func TestSkipsSleepWhenRetryAfterExceedsParentDeadline(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	var attempts atomic.Int32
	tr := retry.NewTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		attempts.Add(1)
		resp := textResponse(http.StatusTooManyRequests, "rate limited")
		resp.Header.Set("Retry-After", "2")
		return resp, nil
	}), retry.Config{
		BaseBackoff: 100 * time.Millisecond,
		MaxBackoff:  3 * time.Second,
		Sleep: func(_ context.Context, _ time.Duration) error {
			t.Fatal("should not sleep past parent deadline")
			return nil
		},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/deadline", nil)
	require.NoError(t, err)

	resp, err := tr.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
	assert.Equal(t, "rate limited", string(body))
	assert.Equal(t, int32(1), attempts.Load())
}

func TestStreamingBodyKeepsAttemptContextAliveUntilClose(t *testing.T) {
	t.Parallel()

	var attemptDone <-chan struct{}
	var attemptCtxErr func() error
	rawBody := &trackingReadCloser{Reader: strings.NewReader("streaming-csv-data")}
	tr := retry.NewTransport(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		ctx := req.Context()
		attemptDone = ctx.Done()
		attemptCtxErr = ctx.Err
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       rawBody,
		}, nil
	}), retry.Config{
		AttemptTimeout: time.Second,
	})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/stream", nil)
	require.NoError(t, err)

	resp, err := tr.RoundTrip(req)
	require.NoError(t, err)

	// Attempt context must still be active before reading and closing the body.
	require.NoError(t, attemptCtxErr())
	assert.False(t, rawBody.closed.Load())

	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "streaming-csv-data", string(data))
	require.NoError(t, attemptCtxErr())

	require.NoError(t, resp.Body.Close())
	assert.True(t, rawBody.closed.Load())
	<-attemptDone
	require.ErrorIs(t, attemptCtxErr(), context.Canceled)

	// Double close remains safe.
	require.NoError(t, resp.Body.Close())
}
