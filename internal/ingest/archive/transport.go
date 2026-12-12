// Package archive records the successful outside HTTP responses the app later
// replays or evaluates in its SQLite file. A Transport wraps the ingest
// *http.Client's transport, so a client cannot forget to save a call and the
// client itself still never touches the database. Sources whose parsed rows
// are the only consumer still log their timing, but their bodies are skipped.
package archive

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

const (
	// MaxBodySize is the largest uncompressed body the archive keeps. A bigger
	// body passes through unrecorded, because it is probably not market data.
	MaxBodySize = 8 << 20
	// redacted replaces the API key's value in a stored URL.
	redacted = "REDACTED"
)

// Source keys whose bodies replay and eval never read. The transport still logs
// their calls and passes the response through, but storing the body would only
// grow the archive: their parsed rows are what the app reads.
const (
	// scoreboardKey is the slate's sync_state and archive key.
	scoreboardKey = "espn:scoreboard"
	// gameLogKeyPrefix covers per-athlete game logs.
	gameLogKeyPrefix = "espn:gamelog:"
	// weatherKeyPrefix covers per-game forecasts.
	weatherKeyPrefix = "weather:"
)

// Record is one successful outside response, ready for the sink. Body holds the
// uncompressed bytes; the sink hashes and compresses them.
type Record struct {
	Source           string
	Key              string
	Method           string
	URL              string
	Status           int
	FetchedAt        time.Time
	Duration         time.Duration
	Body             []byte
	CreditsRemaining *int
	CreditsUsed      *int
}

// Sink stores one Record. *db.Store satisfies it.
type Sink interface {
	SaveAPIResponse(ctx context.Context, record Record) error
}

// Transport is an http.RoundTripper that archives successful responses. It must
// wrap the base transport, not sit beside it, so every client call goes
// through it.
type Transport struct {
	base      http.RoundTripper
	sink      Sink
	now       func() time.Time
	logger    zerolog.Logger
	hasLogger bool
}

// WithLogger sets the logger used for third-party request timing logs. When
// unset, Transport falls back to zerolog.Ctx(req.Context()).
func (t *Transport) WithLogger(logger zerolog.Logger) *Transport {
	t.logger = logger
	t.hasLogger = true
	return t
}

func (t *Transport) logFor(ctx context.Context) *zerolog.Logger {
	if t.hasLogger {
		return &t.logger
	}
	return zerolog.Ctx(ctx)
}

// NewTransport wraps base with an archive sink. A nil base means
// http.DefaultTransport, and a nil clock means time.Now. A nil sink is a
// wiring mistake: the transport exists to save responses, so reject it at
// construction rather than panicking on the first successful call.
func NewTransport(base http.RoundTripper, sink Sink, now func() time.Time) *Transport {
	if sink == nil {
		panic("archive: nil Sink")
	}
	if base == nil {
		base = http.DefaultTransport
	}
	if now == nil {
		now = time.Now
	}
	return &Transport{base: base, sink: sink, now: now}
}

// RoundTrip sends the request, records a 2xx response, and returns the response
// unchanged. A failed save is logged and dropped, so the archive never changes
// what the client sees. Non-2xx responses and transport errors pass through
// unrecorded. Sources nothing replays still log their timing, but their bodies
// are not stored.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	started := t.now()

	key, ok := KeyFrom(req.Context())
	if !ok {
		key = req.URL.Host + req.URL.Path
	}
	host := req.URL.Hostname()
	source := sourceForKey(key, host)
	provider := providerForHost(key, host)

	resp, err := t.base.RoundTrip(req)
	if err != nil {
		t.logFor(req.Context()).Warn().
			Str("provider", provider).
			Str("source", source).
			Float64("duration_ms", durationMS(t.now().Sub(started))).
			Err(err).
			Msg("third party request")
		return resp, err
	}
	if resp.Body == nil || resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		level := zerolog.InfoLevel
		if resp.StatusCode >= http.StatusBadRequest {
			level = zerolog.WarnLevel
		}
		t.logFor(req.Context()).WithLevel(level).
			Str("provider", provider).
			Str("source", source).
			Int("status", resp.StatusCode).
			Float64("duration_ms", durationMS(t.now().Sub(started))).
			Msg("third party request")
		return resp, nil
	}

	if unarchivedKey(key) {
		t.logResponse(req.Context(), provider, source, resp.StatusCode, t.now().Sub(started), nil, nil)
		return resp, nil
	}

	body, over, readErr := readCapped(resp.Body, MaxBodySize)
	if readErr != nil {
		// Keep the bytes already read in front of the untouched remainder so the
		// client still gets as much of the body as the source sent.
		resp.Body = &multiReadCloser{
			Reader: io.MultiReader(bytes.NewReader(body), resp.Body),
			Closer: resp.Body,
		}
		zerolog.Ctx(req.Context()).Warn().
			Err(readErr).
			Msg("read API response body")
		return resp, nil
	}
	if over {
		// The extra byte that proved the body is too big is already read; put it
		// back in front of the rest.
		resp.Body = &multiReadCloser{
			Reader: io.MultiReader(bytes.NewReader(body), resp.Body),
			Closer: resp.Body,
		}
		zerolog.Ctx(req.Context()).Warn().
			Int("max", MaxBodySize).
			Msg("API response over archive cap")
		return resp, nil
	}

	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))

	record := Record{
		Source:    source,
		Key:       key,
		Method:    req.Method,
		URL:       redactURL(req.URL),
		Status:    resp.StatusCode,
		FetchedAt: t.now(),
		Body:      body,
	}
	record.Duration = record.FetchedAt.Sub(started)
	if record.Source == SourceOdds {
		record.CreditsRemaining = headerInt(resp.Header, "X-Requests-Remaining")
		record.CreditsUsed = headerInt(resp.Header, "X-Requests-Last")
	}

	t.logResponse(req.Context(), provider, source, resp.StatusCode, record.Duration,
		record.CreditsRemaining, record.CreditsUsed)

	// A failed save must not change what the client sees, so log and drop it.
	sinkStarted := t.now()
	if err := t.sink.SaveAPIResponse(req.Context(), record); err != nil {
		zerolog.Ctx(req.Context()).Warn().
			Err(err).
			Str("key", record.Key).
			Str("url", record.URL).
			Msg("save archived API response")
	}
	zerolog.Ctx(req.Context()).Debug().
		Dur("duration", t.now().Sub(sinkStarted)).
		Str("key", record.Key).
		Msg("archived API response")
	return resp, nil
}

// unarchivedKey reports whether replay and eval never read this source key.
// The transport still logs the call, but skips storing a body nothing reads.
func unarchivedKey(key string) bool {
	return key == scoreboardKey ||
		strings.HasPrefix(key, gameLogKeyPrefix) ||
		strings.HasPrefix(key, weatherKeyPrefix)
}

// logResponse emits the third-party request timing line for one response. The
// skipped and archived paths share it, so every call still logs its status and
// duration even when its body is not stored.
func (t *Transport) logResponse(
	ctx context.Context,
	provider, source string,
	status int,
	elapsed time.Duration,
	creditsRemaining, creditsUsed *int,
) {
	ev := t.logFor(ctx).Info().
		Str("provider", provider).
		Str("source", source).
		Int("status", status).
		Float64("duration_ms", durationMS(elapsed))
	if creditsRemaining != nil {
		ev = ev.Int("credits_remaining", *creditsRemaining)
	}
	if creditsUsed != nil {
		ev = ev.Int("credits_used", *creditsUsed)
	}
	ev.Msg("third party request")
}

// readCapped reads at most limit+1 bytes and reports whether the body was
// larger than limit. It reads the extra byte only to tell "exactly limit" from
// "over", leaving the rest of the body untouched.
func readCapped(body io.Reader, limit int) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(body, int64(limit)+1))
	if err != nil {
		return data, false, err
	}
	return data, len(data) > limit, nil
}

// multiReadCloser presents already-read bytes followed by the original body,
// and still closes the original.
type multiReadCloser struct {
	io.Reader
	io.Closer
}

func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// headerInt reads an integer header, returning nil when it is missing or not a
// number. A nil leaves the database column NULL.
func headerInt(header http.Header, key string) *int {
	raw := header.Get(key)
	if raw == "" {
		return nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return nil
	}
	return &value
}
