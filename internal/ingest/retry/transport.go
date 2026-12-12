// Package retry provides an http.RoundTripper that retries transient failures
// for idempotent GET requests against free/unmetered upstream sources.
package retry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultMaxRetries  = 2
	defaultBaseBackoff = 250 * time.Millisecond
	defaultMaxBackoff  = 3 * time.Second
	maxDrainBytes      = 64 << 10
)

// Config configures retry and timeout behavior on Transport.
type Config struct {
	// AttemptTimeout bounds each individual RoundTrip attempt when positive.
	AttemptTimeout time.Duration
	// MaxRetries is the number of retry attempts after the initial request.
	// Zero defaults to 2 (3 total attempts); negative values disable retries.
	MaxRetries int
	// BaseBackoff is the initial exponential backoff delay. Defaults to 250ms.
	BaseBackoff time.Duration
	// MaxBackoff caps both exponential backoff and Retry-After waits. Defaults to 3s.
	MaxBackoff time.Duration
	// Sleep waits for a retry delay. Defaults to a context-aware timer.
	Sleep func(context.Context, time.Duration) error
	// Now returns the current time for Retry-After HTTP-date and deadline math.
	// Defaults to time.Now.
	Now func() time.Time
}

// Transport is an http.RoundTripper that retries transient 429, 5xx, and
// transport errors for GET requests with empty bodies.
type Transport struct {
	base http.RoundTripper
	cfg  Config
}

type cancelOnCloseReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
	once   sync.Once
}

// NewTransport wraps base with retry logic configured by cfg. If base is nil,
// http.DefaultTransport is used.
func NewTransport(base http.RoundTripper, cfg Config) *Transport {
	if base == nil {
		base = http.DefaultTransport
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = defaultMaxRetries
	} else if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.BaseBackoff <= 0 {
		cfg.BaseBackoff = defaultBaseBackoff
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = defaultMaxBackoff
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleepWithContext
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Transport{
		base: base,
		cfg:  cfg,
	}
}

// RoundTrip executes req, retrying transient failures for eligible GET requests.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isRetryableRequest(req) {
		return t.base.RoundTrip(req)
	}

	maxAttempts := 1 + t.cfg.MaxRetries
	for attempt := range maxAttempts {
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return nil, ctxErr
		}

		attemptReq, cancel := t.prepareAttempt(req)
		resp, err := t.base.RoundTrip(attemptReq)
		if err != nil {
			cancel()
			if ctxErr := req.Context().Err(); ctxErr != nil {
				if errors.Is(err, ctxErr) {
					return nil, err
				}
				return nil, ctxErr
			}
			if attempt == maxAttempts-1 {
				return nil, err
			}
			delay := t.backoffDelay(attempt, nil)
			if t.exceedsParentDeadline(req.Context(), delay) {
				return nil, err
			}
			if sleepErr := t.cfg.Sleep(req.Context(), delay); sleepErr != nil {
				return nil, sleepErr
			}
			continue
		}

		if ctxErr := req.Context().Err(); ctxErr != nil {
			drainAndClose(resp.Body)
			cancel()
			return nil, ctxErr
		}

		if !isRetriableStatus(resp.StatusCode) || attempt == maxAttempts-1 {
			return wrapResponseBody(resp, cancel), nil
		}

		delay := t.backoffDelay(attempt, resp)
		if t.exceedsParentDeadline(req.Context(), delay) {
			return wrapResponseBody(resp, cancel), nil
		}

		drainAndClose(resp.Body)
		cancel()

		if sleepErr := t.cfg.Sleep(req.Context(), delay); sleepErr != nil {
			return nil, sleepErr
		}
	}

	return nil, req.Context().Err()
}

func (c *cancelOnCloseReadCloser) Close() error {
	err := c.ReadCloser.Close()
	c.once.Do(c.cancel)
	return err
}

func (t *Transport) prepareAttempt(req *http.Request) (*http.Request, context.CancelFunc) {
	if t.cfg.AttemptTimeout <= 0 {
		return req.Clone(req.Context()), func() {}
	}
	attemptCtx, cancel := context.WithTimeout(req.Context(), t.cfg.AttemptTimeout)
	return req.Clone(attemptCtx), cancel
}

func (t *Transport) backoffDelay(attempt int, resp *http.Response) time.Duration {
	if resp != nil &&
		(resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable) {
		if d, ok := t.parseRetryAfter(resp.Header.Get("Retry-After")); ok {
			return min(d, t.cfg.MaxBackoff)
		}
	}

	if attempt >= 30 {
		return t.cfg.MaxBackoff
	}
	d := t.cfg.BaseBackoff << attempt
	if d <= 0 || d > t.cfg.MaxBackoff {
		return t.cfg.MaxBackoff
	}
	return d
}

func (t *Transport) parseRetryAfter(header string) (time.Duration, bool) {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(header); err == nil {
		if secs <= 0 {
			return 0, false
		}
		return time.Duration(secs) * time.Second, true
	}
	if when, err := http.ParseTime(header); err == nil {
		d := when.Sub(t.cfg.Now())
		if d <= 0 {
			return 0, false
		}
		return d, true
	}
	return 0, false
}

func (t *Transport) exceedsParentDeadline(ctx context.Context, delay time.Duration) bool {
	deadline, ok := ctx.Deadline()
	if !ok {
		return false
	}
	remaining := deadline.Sub(t.cfg.Now())
	return remaining <= 0 || delay > remaining
}

func isRetryableRequest(req *http.Request) bool {
	return req != nil && req.Method == http.MethodGet && (req.Body == nil || req.Body == http.NoBody)
}

func isRetriableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func wrapResponseBody(resp *http.Response, cancel context.CancelFunc) *http.Response {
	if resp == nil {
		cancel()
		return nil
	}
	if resp.Body == nil {
		cancel()
		return resp
	}
	resp.Body = &cancelOnCloseReadCloser{
		ReadCloser: resp.Body,
		cancel:     cancel,
	}
	return resp
}

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.CopyN(io.Discard, body, maxDrainBytes)
	_ = body.Close()
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
