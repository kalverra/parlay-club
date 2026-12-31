package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/config"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/groups"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/ingest/retry"
	"github.com/kalverra/parlay-club/internal/ingest/weather"
	"github.com/kalverra/parlay-club/internal/lease"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/refresh"
	"github.com/kalverra/parlay-club/internal/replay"
	webui "github.com/kalverra/parlay-club/internal/web"
)

// passthrough stands in for the group scope in tests that do not need one.
func passthrough(next http.Handler) http.Handler { return next }

func TestKickOnPageRunsOnlyForFullPageGETs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		method  string
		path    string
		headers map[string]string
		want    int
	}{
		{name: "slip page", method: http.MethodGet, path: "/", want: 1},
		{name: "games page", method: http.MethodGet, path: "/games", want: 1},
		{
			name:   "htmx partial",
			method: http.MethodGet, path: "/slips/7/panel",
			headers: map[string]string{"HX-Request": "true"},
			want:    0,
		},
		{
			name:   "sse stream",
			method: http.MethodGet, path: "/slips/7/events",
			headers: map[string]string{"Accept": "text/event-stream"},
			want:    0,
		},
		{
			name:   "sse path without an accept header",
			method: http.MethodGet, path: "/slips/7/events",
			want: 0,
		},
		{name: "form post", method: http.MethodPost, path: "/groups", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calls := 0
			handler := kickOnPage(func() { calls++ })(http.HandlerFunc(
				func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusNoContent)
				}))

			request := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)
			for key, value := range tt.headers {
				request.Header.Set(key, value)
			}
			handler.ServeHTTP(httptest.NewRecorder(), request)

			assert.Equal(t, tt.want, calls)
		})
	}
}

func TestHealthz(t *testing.T) {
	t.Parallel()

	database, err := db.Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		newHealthzHandler(database, zerolog.Nop()),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	healthy := httptest.NewRecorder()
	mux.ServeHTTP(healthy, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))

	assert.Equal(t, http.StatusOK, healthy.Code)
	assert.Equal(t, "ok", healthy.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", healthy.Header().Get("Content-Type"))

	require.NoError(t, database.Close())

	unhealthy := httptest.NewRecorder()
	mux.ServeHTTP(
		unhealthy,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil),
	)

	assert.Equal(t, http.StatusServiceUnavailable, unhealthy.Code)
	assert.Equal(t, "unavailable", unhealthy.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", unhealthy.Header().Get("Content-Type"))
	assert.NotContains(t, unhealthy.Body.String(), "database is closed",
		"the probe must not leak the SQLite error")
}

func TestMuxProtectsShell(t *testing.T) {
	t.Parallel()

	shell := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux := newMux(
		shell,
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/games", nil))

	assert.Equal(t, http.StatusFound, recorder.Code)
	assert.Equal(t, "/login", recorder.Header().Get("Location"))
}

func TestMuxServesStaticWithoutAuth(t *testing.T) {
	t.Parallel()

	static := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux := newMux(
		http.NotFoundHandler(),
		static,
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/static/app.css",
		nil,
	))

	assert.Equal(t, http.StatusNoContent, recorder.Code, "static files load on the login page")
}

func TestMuxServesPWAWithoutAuth(t *testing.T) {
	t.Parallel()

	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	tests := []struct {
		path        string
		contentType string
	}{
		{path: "/manifest.webmanifest", contentType: "application/manifest+json; charset=utf-8"},
		{path: "/sw.js", contentType: "text/javascript; charset=utf-8"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, nil))

			assert.Equal(t, http.StatusOK, recorder.Code, "the browser fetches this before sign-in")
			assert.Equal(t, test.contentType, recorder.Header().Get("Content-Type"))
			assert.Equal(t, "no-cache", recorder.Header().Get("Cache-Control"))
			assert.Empty(t, recorder.Header().Get("Hx-Redirect"), "an expired session never redirects the worker fetch")
			assert.Empty(t, recorder.Header().Get("Set-Cookie"), "no session is needed or issued")
			assert.NotEmpty(t, recorder.Body.String())
		})
	}
}

func TestMuxServesScreenshotsWithoutAuth(t *testing.T) {
	t.Parallel()

	screenshots := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		screenshots,
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/screenshots/0123456789abcdef0123456789abcdef.jpg",
		nil,
	))

	assert.Equal(t, http.StatusNoContent, recorder.Code, "capability screenshot URLs are public")
}

// newTestHandlers builds auth handlers that need no database or templates.
func newTestHandlers() *auth.Handlers {
	cookies := auth.NewCookies("test-session-key-long-enough-for-anything", false)
	return auth.NewHandlers(zerolog.Nop(), nil, cookies, nil, nil, false)
}

func TestMuxScopesShellToActiveGroup(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(
		t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)

	cookies := auth.NewCookies("test-session-key-long-enough-for-anything", false)
	handlers := auth.NewHandlers(zerolog.Nop(), store, cookies, nil, nil, false)
	scope := groups.Scope(zerolog.Nop(), store, auth.UserFrom, cookies)

	var (
		got    groups.Group
		hasGot bool
	)
	shell := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, hasGot = groups.From(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	kicks := 0
	mux := newMux(
		shell,
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		handlers,
		nil,
		scope,
		nil,
		func() { kicks++ },
		nil,
	)

	signed := httptest.NewRecorder()
	cookies.SetSession(signed, user.ID)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/games", nil)
	request.AddCookie(responseCookie(t, signed, auth.SessionCookie))
	mux.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusNoContent, recorder.Code)
	assert.Equal(t, 1, kicks, "a signed-in full-page GET starts a refresh pass")
	assert.True(t, hasGot, "the shell runs after the group scope")
	assert.Equal(t, group, got)

	chosen := responseCookie(t, recorder, auth.GroupCookie)
	chosenRequest := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	chosenRequest.AddCookie(chosen)
	id, ok := cookies.GroupID(chosenRequest)
	require.True(t, ok)
	assert.Equal(t, group.ID, id, "the fallback group sticks in the cookie")
}

// responseCookie returns the named cookie a recorder set, failing the test when
// it is absent.
func responseCookie(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
	name string,
) *http.Cookie {
	t.Helper()

	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	require.FailNow(t, "response set no cookie", "cookie %q missing", name)
	return nil
}

func TestLoggerWritesJSONInProd(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	logger := newLogger(config.Config{AppEnv: config.EnvProd, LogLevel: zerolog.InfoLevel}, &out)
	logger.Info().Msg("hello")

	assert.True(t, json.Valid(out.Bytes()), "prod logs must be JSON: %q", out.String())
	assert.Contains(t, out.String(), `"message":"hello"`)
}

func TestLoggerWritesConsoleInDev(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	logger := newLogger(config.Config{AppEnv: config.EnvDev, LogLevel: zerolog.TraceLevel}, &out)
	for _, level := range []zerolog.Level{
		zerolog.TraceLevel,
		zerolog.DebugLevel,
		zerolog.InfoLevel,
		zerolog.WarnLevel,
		zerolog.ErrorLevel,
		zerolog.FatalLevel,
		zerolog.PanicLevel,
	} {
		logger.WithLevel(level).Msg("hello")
	}

	assert.Contains(t, out.String(), "hello")
	assert.NotContains(t, out.String(), "severity", "dev logs should not carry Cloud Logging severity")
	assert.False(t, json.Valid(out.Bytes()), "dev logs should be readable, not JSON: %q", out.String())
}

func TestLoggerWritesSeverityForEveryLevelInProd(t *testing.T) {
	t.Parallel()

	tests := []struct {
		level    zerolog.Level
		severity string
	}{
		{zerolog.TraceLevel, "DEBUG"},
		{zerolog.DebugLevel, "DEBUG"},
		{zerolog.InfoLevel, "INFO"},
		{zerolog.WarnLevel, "WARNING"},
		{zerolog.ErrorLevel, "ERROR"},
		{zerolog.FatalLevel, "CRITICAL"},
		{zerolog.PanicLevel, "CRITICAL"},
	}

	for _, tc := range tests {
		t.Run(tc.level.String(), func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			logger := newLogger(config.Config{AppEnv: config.EnvProd, LogLevel: zerolog.TraceLevel}, &out)
			logger.WithLevel(tc.level).Msg("hello")

			var entry map[string]any
			require.NoError(t, json.Unmarshal(out.Bytes(), &entry), "prod log: %q", out.String())
			assert.Equal(t, tc.severity, entry["severity"])
			assert.Equal(t, tc.level.String(), entry["level"], "zerolog's level stays beside severity")
			assert.Equal(t, "hello", entry["message"])
		})
	}
}

func TestServeDrainsInflightRequestOnShutdown(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusNoContent)
	})

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: time.Second}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, zerolog.Nop(), server, listener, shutdownHooks{}) }()

	url := fmt.Sprintf("http://%s/slow", listener.Addr())
	response := make(chan error, 1)
	go func() {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		if err != nil {
			response <- err
			return
		}
		resp, err := http.DefaultClient.Do(request)
		if err != nil {
			response <- err
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			response <- fmt.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
			return
		}
		response <- nil
	}()

	<-started
	cancel()

	select {
	case err := <-done:
		t.Fatalf("serve returned before the in-flight request finished: %v", err)
	case <-time.After(100 * time.Millisecond):
		// Shutdown is still waiting on the handler, as it should.
	}

	close(release)
	require.NoError(t, <-response)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the in-flight request finished")
	}
}

// TestServeDrainsOpenStreamAndInflightRequestsOnShutdown holds one SSE stream,
// one slow request, and one refresh sync open, then cancels the serve context.
// The streams drain first without a bye, the slow request holds the HTTP drain,
// and the refresh drain cancels the sync only after the HTTP drain finishes.
func TestServeDrainsOpenStreamAndInflightRequestsOnShutdown(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	sync := &blockingScoreboard{entered: make(chan struct{}), left: make(chan struct{})}
	refresher := refresh.New(refresh.Deps{
		Store:      store,
		Scoreboard: sync,
		Logger:     zerolog.Nop(),
	})
	refresher.KickContext(t.Context())
	<-sync.entered

	var hub live.Hub
	stream := live.NewStream(&hub, nil)

	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		stream.ServeSlip(w, r, 7, 2026209)
	})
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusNoContent)
	})

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: time.Second}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, zerolog.Nop(), server, listener, shutdownHooks{
			beforeHTTP: stream.Shutdown,
			afterHTTP:  refresher.Shutdown,
		})
	}()

	baseURL := fmt.Sprintf("http://%s", listener.Addr())

	streamRequest, err := http.NewRequestWithContext(t.Context(), http.MethodGet, baseURL+"/events", nil)
	require.NoError(t, err)
	streamResponse, err := http.DefaultClient.Do(streamRequest)
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := streamResponse.Body.Close(); err != nil {
			t.Logf("close stream body: %v", err)
		}
	})
	require.Equal(t, http.StatusOK, streamResponse.StatusCode)
	assert.Equal(t, "text/event-stream", streamResponse.Header.Get("Content-Type"))

	response := make(chan error, 1)
	go func() {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, baseURL+"/slow", nil)
		if err != nil {
			response <- err
			return
		}
		resp, err := http.DefaultClient.Do(request)
		if err != nil {
			response <- err
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			response <- fmt.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
			return
		}
		response <- nil
	}()

	<-started
	cancel()

	body, err := io.ReadAll(streamResponse.Body)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "event: bye", "shutdown must end the stream without a bye event")

	select {
	case err := <-done:
		t.Fatalf("serve returned before the slow request finished: %v", err)
	case <-time.After(100 * time.Millisecond):
		// The drain still waits on the slow handler, as it should.
	}
	select {
	case <-sync.left:
		t.Fatal("the refresh drain ran before the HTTP drain finished")
	default:
		// The sync is still running, as it should be.
	}

	close(release)
	require.NoError(t, <-response)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the slow request finished")
	}
	select {
	case <-sync.left:
	default:
		t.Fatal("serve returned before the refresh drain finished")
	}
}

// TestServeReportsTheRefreshDrainError checks that a drain which outlives its
// deadline fails the serve, so a sync still writing is never mistaken for a
// clean stop.
func TestServeReportsTheRefreshDrainError(t *testing.T) {
	t.Parallel()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Second}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, zerolog.Nop(), server, listener, shutdownHooks{
			afterHTTP: func(context.Context) error {
				return context.DeadlineExceeded
			},
		})
	}()

	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return")
	}
}

// blockingScoreboard holds its fetch until its context ends, so a test can see
// when the refresh drain cancels an in-flight sync.
type blockingScoreboard struct {
	entered chan struct{}
	left    chan struct{}
}

// Scoreboard signals that it started, waits for cancellation, and signals that
// it returned.
func (b *blockingScoreboard) Scoreboard(
	ctx context.Context,
	_ espn.ScoreboardParams,
) (espn.Scoreboard, error) {
	close(b.entered)
	<-ctx.Done()
	close(b.left)
	return espn.Scoreboard{}, ctx.Err()
}

// The fixed instant and kickoff the ingest wiring test works against: the
// Saturday before a Sunday game, inside both the weather and odds windows.
var (
	ingestKickoff = time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC)
	ingestNow     = time.Date(2026, time.November, 7, 16, 0, 0, 0, time.UTC)
)

// archiveTestAPIKey is the Odds API key the wiring test hands the client. It
// must never reach the archive.
const archiveTestAPIKey = "archive-test-key"

// TestRefreshArchivesEveryIngestCall drives one refresh pass through real
// ingest clients over fake sources. It proves the cmd/server client archives
// each call under the refresh source key without changing the parsed rows or
// the sync state the app already wrote.
func TestRefreshArchivesEveryIngestCall(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)

	client := newIngestClient(store, zerolog.Nop())
	require.IsType(t, &archive.Transport{}, client.Transport, "the ingest client archives every call")
	assert.Equal(t, ingestTimeout, client.Timeout)

	freeClient := newFreeIngestClient(client)
	require.IsType(t, &retry.Transport{}, freeClient.Transport, "the free ingest client wraps archive with retry")
	assert.Zero(t, freeClient.Timeout, "retrying clients bound per-attempt timeout in retry.Transport")

	bulkClient := newBulkClient(zerolog.Nop())
	require.IsType(t, &retry.Transport{}, bulkClient.Transport, "the bulk client retries transient errors")
	_, bulkArchived := bulkClient.Transport.(*archive.Transport)
	assert.False(t, bulkArchived, "the bulk client does not archive")
	assert.Zero(t, bulkClient.Timeout, "retrying clients bound per-attempt timeout in retry.Transport")

	service := refresh.New(refresh.Deps{
		Store:       store,
		Scoreboard:  espn.NewClient(fakeESPN(t).URL, freeClient),
		Forecast:    weather.NewClient(fakeWeather(t).URL, freeClient),
		PrimaryOdds: odds.NewClient(fakeOdds(t).URL, archiveTestAPIKey, client),
		NFLverse:    nflverse.NewClient(fakeNFLverse(t).URL, bulkClient),
		Now:         func() time.Time { return ingestNow },
		Logger:      zerolog.Nop(),
	})
	require.NoError(t, service.RunOnce(t.Context()))

	weatherKey := refresh.WeatherSource("401")
	summaryKey := refresh.SummarySource("401")
	homeRosterKey := refresh.RosterSource("2")
	awayRosterKey := refresh.RosterSource("15")
	nflverseKey := refresh.NFLverseSource(2026)
	waitForSyncStates(t, store,
		refresh.ScoreboardSource,
		weatherKey,
		summaryKey,
		homeRosterKey,
		awayRosterKey,
		refresh.OddsLinesSource,
		nflverseKey,
	)

	rows, err := store.ListAPIResponses(t.Context(), db.APIResponseFilter{})
	require.NoError(t, err)
	require.Len(t, rows, 5, "one row per archived call: summary, two rosters, and two odds calls")

	keyCounts := make(map[string]int, 4)
	var eventsRow, linesRow db.APIResponse
	for _, row := range rows {
		keyCounts[row.Key]++
		assert.Equal(t, http.MethodGet, row.Method)
		assert.Equal(t, http.StatusOK, row.Status)
		assert.WithinDuration(t, time.Now(), row.FetchedAt, time.Minute, "the archive stamps real time")
		assert.NotContains(t, row.URL, archiveTestAPIKey, "the Odds API key never reaches the archive")

		body, err := store.APIResponseBody(t.Context(), row.BodySHA256)
		require.NoError(t, err)
		assert.NotEmpty(t, body)

		switch row.Key {
		case summaryKey, homeRosterKey, awayRosterKey:
			assert.Equal(t, archive.SourceESPN, row.Source)
			assert.Nil(t, row.CreditsRemaining)
			assert.Nil(t, row.CreditsUsed)
		case refresh.OddsLinesSource:
			assert.Equal(t, archive.SourceOdds, row.Source)
			assert.Contains(t, row.URL, "apiKey=REDACTED")
			if strings.Contains(row.URL, "/events") {
				eventsRow = row
			} else {
				linesRow = row
			}
		}
	}
	assert.Equal(t, map[string]int{
		summaryKey:              1,
		homeRosterKey:           1,
		awayRosterKey:           1,
		refresh.OddsLinesSource: 2,
	}, keyCounts, "summary and rosters once each, and the Odds API's free event list plus paid lines; scoreboard and weather bodies are read but not stored")
	assert.NotContains(t, keyCounts, refresh.ScoreboardSource, "the scoreboard's parsed rows replace its body")
	assert.NotContains(t, keyCounts, weatherKey, "the forecast's parsed rows replace its body")

	require.NotEmpty(t, eventsRow.BodySHA256, "the free event list is archived")
	require.NotNil(t, eventsRow.CreditsRemaining)
	assert.Equal(t, 490, *eventsRow.CreditsRemaining)
	require.NotNil(t, eventsRow.CreditsUsed)
	assert.Equal(t, 0, *eventsRow.CreditsUsed)

	require.NotEmpty(t, linesRow.BodySHA256, "the paid lines call is archived")
	require.NotNil(t, linesRow.CreditsRemaining)
	assert.Equal(t, 489, *linesRow.CreditsRemaining)
	require.NotNil(t, linesRow.CreditsUsed)
	assert.Equal(t, 1, *linesRow.CreditsUsed)

	game, err := store.GameByID(t.Context(), "401")
	require.NoError(t, err)
	assert.Equal(t, "BUF", game.HomeTeam)
	assert.Equal(t, "MIA", game.AwayTeam)
	require.NotNil(t, game.TempF)
	assert.InDelta(t, 41.6, *game.TempF, 1e-9)
	require.NotNil(t, game.OddsEventID)
	assert.Equal(t, "evt-1", *game.OddsEventID)

	parsedOdds, err := store.OddsForGame(t.Context(), "401")
	require.NoError(t, err)
	assert.Len(t, parsedOdds, 2, "the archive does not duplicate or drop parsed odds rows")

	for _, key := range []string{
		refresh.ScoreboardSource,
		weatherKey,
		refresh.OddsLinesSource,
		nflverseKey,
	} {
		state, err := store.SyncState(t.Context(), key)
		require.NoError(t, err)
		assert.Equal(t, ingestNow, state.FetchedAt, "the archive leaves %s's sync state alone", key)
	}
	teamWeeks, err := store.NFLverseTeamWeeksForSeason(t.Context(), 2026, nflverse.SeasonTypeRegular)
	require.NoError(t, err)
	assert.Len(t, teamWeeks, 1, "nflverse still populates its parsed table without archiving")
	oddsState, err := store.SyncState(t.Context(), refresh.OddsLinesSource)
	require.NoError(t, err)
	require.NotNil(t, oddsState.OddsCreditsRemaining)
	assert.Equal(t, 489, *oddsState.OddsCreditsRemaining)
}

// TestGoogleSignInLeavesTheArchiveEmpty guards the invariant that Google
// sign-in keeps its own HTTP client. The ingest client proves the archive is
// live first, so an OAuth request reaching it would show up as a second row.
func TestGoogleSignInLeavesTheArchiveEmpty(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)

	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"events":[]}`))
	}))
	t.Cleanup(source.Close)

	client := newIngestClient(store, zerolog.Nop())
	// The odds lines key is one archive still stores, so it proves the client's
	// sink is live before the OAuth call can be checked against it.
	archiveKey := refresh.OddsLinesSource
	request, err := http.NewRequestWithContext(
		archive.WithKey(t.Context(), archiveKey),
		http.MethodGet,
		source.URL+"/odds",
		nil,
	)
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	_, err = io.Copy(io.Discard, response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())

	rows, err := store.ListAPIResponses(t.Context(), db.APIResponseFilter{})
	require.NoError(t, err)
	require.Len(t, rows, 1, "the ingest client's archive is live")
	require.Equal(t, archiveKey, rows[0].Key)

	server := fakeOIDC(t)
	provider, err := newProviderForIssuer(t.Context(), config.Config{
		GoogleClientID:     "client-id",
		GoogleClientSecret: "secret",
		BaseURL:            "http://localhost:8080",
	}, server.URL)
	require.NoError(t, err)

	_, err = provider.Exchange(t.Context(), "code-1", "verifier-1", "nonce-1")
	require.Error(t, err, "the fake issuer returns an invalid ID token")

	rows, err = store.ListAPIResponses(t.Context(), db.APIResponseFilter{})
	require.NoError(t, err)
	require.Len(t, rows, 1, "OAuth traffic must never reach the archive")
	assert.Equal(t, archiveKey, rows[0].Key)
}

// fakeOIDC serves the discovery document, an empty key set, and a token
// response whose ID token cannot verify. The calls still cross the network,
// which is what the archive guard needs.
func fakeOIDC(t *testing.T) *httptest.Server {
	t.Helper()

	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                server.URL,
			"authorization_endpoint":                server.URL + "/auth",
			"token_endpoint":                        server.URL + "/token",
			"jwks_uri":                              server.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     "not-a-signed-token",
		})
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

// waitForSyncStates blocks until every source has recorded a fetch. Refresh
// runs in the background, so the test waits for the pass before reading.
func waitForSyncStates(t *testing.T, store *db.Store, keys ...string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for {
		missing := false
		for _, key := range keys {
			_, err := store.SyncState(t.Context(), key)
			if errors.Is(err, db.ErrSyncStateNotFound) {
				missing = true
				break
			}
			require.NoError(t, err)
		}
		if !missing {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("refresh did not record every source: %v", keys)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// fakeESPN serves one scheduled Sunday game at Highmark Stadium, along with
// its summary and team rosters.
func fakeESPN(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/scoreboard":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"season": map[string]any{"year": 2026, "type": 2},
				"week":   map[string]any{"number": 9},
				"events": []any{map[string]any{
					"id":     "401",
					"date":   ingestKickoff.Format(time.RFC3339),
					"status": map[string]any{"type": map[string]any{"state": "pre"}},
					"competitions": []any{map[string]any{
						"competitors": []any{
							map[string]any{
								"homeAway": "home",
								"team": map[string]any{
									"id": "2", "abbreviation": "BUF", "displayName": "Buffalo Bills",
								},
							},
							map[string]any{
								"homeAway": "away",
								"team": map[string]any{
									"id": "15", "abbreviation": "MIA", "displayName": "Miami Dolphins",
								},
							},
						},
						"venue": map[string]any{
							"id": "11938", "fullName": "Highmark Stadium", "indoor": false,
						},
					}},
				}},
			})
		case r.URL.Path == "/summary":
			_ = json.NewEncoder(w).Encode(map[string]any{"injuries": []any{}})
		case strings.HasPrefix(r.URL.Path, "/teams/") && strings.HasSuffix(r.URL.Path, "/roster"):
			_ = json.NewEncoder(w).Encode(map[string]any{"athletes": []any{}})
		default:
			t.Errorf("unexpected ESPN path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// fakeWeather serves the three-hour kickoff window Open-Meteo would return for
// Highmark Stadium.
func fakeWeather(t *testing.T) *httptest.Server {
	t.Helper()

	start := ingestKickoff.UTC().Truncate(time.Hour)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/forecast", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"hourly": map[string]any{
				"time": []string{
					start.Format("2006-01-02T15:04"),
					start.Add(time.Hour).Format("2006-01-02T15:04"),
					start.Add(2 * time.Hour).Format("2006-01-02T15:04"),
				},
				"temperature_2m": []float64{41.6, 42.0, 42.7},
				"precipitation":  []float64{0, 0, 0},
				"wind_speed_10m": []float64{6.3, 5.0, 4.0},
				"wind_gusts_10m": []float64{18.3, 15.0, 12.0},
			},
		})
	}))
	t.Cleanup(server.Close)
	return server
}

// fakeOdds serves the free event list and the paid game lines, with the credit
// headers each call would carry.
func fakeOdds(t *testing.T) *httptest.Server {
	t.Helper()

	event := map[string]any{
		"id":            "evt-1",
		"commence_time": ingestKickoff.Format(time.RFC3339),
		"home_team":     "Buffalo Bills",
		"away_team":     "Miami Dolphins",
	}
	lines := map[string]any{
		"id":            "evt-1",
		"commence_time": ingestKickoff.Format(time.RFC3339),
		"home_team":     "Buffalo Bills",
		"away_team":     "Miami Dolphins",
		"bookmakers": []any{map[string]any{
			"key": "draftkings",
			"markets": []any{map[string]any{
				"key": "h2h",
				"outcomes": []any{
					map[string]any{"name": "Buffalo Bills", "price": -155},
					map[string]any{"name": "Miami Dolphins", "price": 135},
				},
			}},
		}},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, archiveTestAPIKey, r.URL.Query().Get("apiKey"))
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/events":
			w.Header().Set("X-Requests-Remaining", "490")
			w.Header().Set("X-Requests-Last", "0")
			_ = json.NewEncoder(w).Encode([]any{event})
		case "/odds":
			w.Header().Set("X-Requests-Remaining", "489")
			w.Header().Set("X-Requests-Last", "1")
			_ = json.NewEncoder(w).Encode([]any{lines})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// fakeNFLverse serves minimal nflverse CSVs for the 2026 season and checks User-Agent.
func fakeNFLverse(t *testing.T) *httptest.Server {
	t.Helper()

	const (
		playersCSV     = "gsis_id,pfr_id,espn_id,display_name,latest_team,position\n"
		teamStatsCSV   = "season,week,season_type,team,opponent_team,passing_epa,rushing_epa,attempts,carries,passing_yards,rushing_yards\n2026,9,REG,BUF,MIA,0.2,0.1,30,25,260,110\n"
		playerStatsCSV = "player_id,player_name,player_display_name,position,team,opponent_team,season,week,season_type,target_share,air_yards_share,wopr,passing_epa,rushing_epa,receiving_epa,targets,carries,attempts,receptions,receiving_yards,rushing_yards,passing_yards,passing_tds,rushing_tds,receiving_tds,fg_made,pat_made\n"
		snapCountsCSV  = "pfr_player_id,player,team,season,game_type,week,offense_snaps,offense_pct\n"
		opportunityCSV = "season,posteam,week,player_id,full_name,position,receptions_exp,pass_yards_gained_exp,rec_yards_gained_exp,rush_yards_gained_exp,pass_touchdown_exp,rec_touchdown_exp,rush_touchdown_exp\n"
		ngsCSV         = "season,season_type,week,player_gsis_id\n"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "parlay-club", r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "text/csv")
		switch r.URL.Path {
		case "/players/players.csv":
			_, _ = io.WriteString(w, playersCSV)
		case "/stats_team/stats_team_week_2026.csv":
			_, _ = io.WriteString(w, teamStatsCSV)
		case "/stats_player/stats_player_week_2026.csv":
			_, _ = io.WriteString(w, playerStatsCSV)
		case "/snap_counts/snap_counts_2026.csv":
			_, _ = io.WriteString(w, snapCountsCSV)
		case "/ff_opportunity/ep_weekly_2026.csv":
			_, _ = io.WriteString(w, opportunityCSV)
		case "/nextgen_stats/ngs_passing.csv",
			"/nextgen_stats/ngs_rushing.csv",
			"/nextgen_stats/ngs_receiving.csv":
			_, _ = io.WriteString(w, ngsCSV)
		default:
			t.Errorf("unexpected nflverse path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestMuxProtectsBugReports(t *testing.T) {
	t.Parallel()

	shell := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux := newMux(
		shell,
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	t.Run("rejects non-HTMX POST", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/bug-reports", nil)
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("redirects unauthenticated HTMX POST to login", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/bug-reports", nil)
		req.Header.Set("Hx-Request", "true")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "/login", rec.Header().Get("Hx-Redirect"))
	})
}

// TestMuxProtectsClientTiming proves the beacon sits inside auth while staying
// outside the HTMX header check: sendBeacon cannot set HX-Request, so an
// unauthenticated beacon must reach RequireUser instead of a 403.
func TestMuxProtectsClientTiming(t *testing.T) {
	t.Parallel()

	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	t.Run("signed-out beacon reaches the sign-in redirect", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/client-timing",
			strings.NewReader(`{"v":1}`),
		)
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusFound, rec.Code)
		assert.Equal(t, "/login", rec.Header().Get("Location"))
	})

	t.Run("a trailing slash still fails CSRF", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/client-timing/",
			strings.NewReader(`{"v":1}`),
		)
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
	})
}

// TestMuxProtectsEngagement proves the engagement beacon also sits inside auth
// while staying outside the HTMX header check, like the client timing beacon.
func TestMuxProtectsEngagement(t *testing.T) {
	t.Parallel()

	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	t.Run("signed-out beacon reaches the sign-in redirect", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/engagement",
			strings.NewReader(`{"v":1}`),
		)
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusFound, rec.Code)
		assert.Equal(t, "/login", rec.Header().Get("Location"))
	})

	t.Run("a trailing slash still fails CSRF", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/engagement/",
			strings.NewReader(`{"v":1}`),
		)
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusForbidden, rec.Code)
	})
}

type stubPrefillRunner struct {
	run func(ctx context.Context) (refresh.PrefillReport, error)
}

func (s stubPrefillRunner) RunPrefill(ctx context.Context) (refresh.PrefillReport, error) {
	return s.run(ctx)
}

func TestPrefillEndpoint(t *testing.T) {
	t.Parallel()

	newTestMux := func(stopCtx context.Context, token string, sandbox bool, runner prefillRunner) http.Handler {
		prefill := newPrefillHandler(stopCtx, token, sandbox, runner, zerolog.Nop())
		return newMux(
			http.NotFoundHandler(),
			http.NotFoundHandler(),
			http.NotFoundHandler(),
			nil,
			http.NotFoundHandler(),
			prefill,
			nil,
			nil,
			nil,
			newTestHandlers(),
			nil,
			passthrough,
			nil,
			nil,
			nil,
		)
	}

	t.Run("404 when PREFILL_TOKEN is empty", func(t *testing.T) {
		t.Parallel()

		called := false
		mux := newTestMux(t.Context(), "", false, stubPrefillRunner{
			run: func(_ context.Context) (refresh.PrefillReport, error) {
				called = true
				return refresh.PrefillReport{}, nil
			},
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/prefill", nil)
		req.Header.Set("Authorization", "Bearer anything")
		mux.ServeHTTP(rec, req)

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

				called := false
				mux := newTestMux(t.Context(), "super-secret", false, stubPrefillRunner{
					run: func(_ context.Context) (refresh.PrefillReport, error) {
						called = true
						return refresh.PrefillReport{}, nil
					},
				})

				rec := httptest.NewRecorder()
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/prefill", nil)
				if tc.auth != "" {
					req.Header.Set("Authorization", tc.auth)
				}
				mux.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
				assert.False(t, called)
			})
		}
	})

	t.Run("503 in sandbox mode", func(t *testing.T) {
		t.Parallel()

		called := false
		mux := newTestMux(t.Context(), "super-secret", true, stubPrefillRunner{
			run: func(_ context.Context) (refresh.PrefillReport, error) {
				called = true
				return refresh.PrefillReport{}, nil
			},
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/prefill", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.False(t, called)
	})

	t.Run("200 JSON summary on valid bearer token without cookies or CSRF header", func(t *testing.T) {
		t.Parallel()

		remaining := 420
		finished := false
		mux := newTestMux(t.Context(), "super-secret", false, stubPrefillRunner{
			run: func(ctx context.Context) (refresh.PrefillReport, error) {
				deadline, ok := ctx.Deadline()
				assert.True(t, ok, "prefill context should have a deadline")
				assert.LessOrEqual(t, time.Until(deadline), prefillTimeout)
				finished = true
				return refresh.PrefillReport{
					WeekID:          11,
					UpcomingGames:   13,
					LinesSynced:     true,
					PropsSynced:     12,
					PropsSkipped:    1,
					FreeSourcesRun:  30,
					ParlayRemaining: &remaining,
				}, nil
			},
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/prefill", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		mux.ServeHTTP(rec, req)

		assert.True(t, finished, "handler must run synchronously before returning")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")

		var got refresh.PrefillReport
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, int64(11), got.WeekID)
		assert.Equal(t, 13, got.UpcomingGames)
		assert.True(t, got.LinesSynced)
		assert.Equal(t, 12, got.PropsSynced)
		assert.Equal(t, 1, got.PropsSkipped)
		assert.Equal(t, 30, got.FreeSourcesRun)
		require.NotNil(t, got.ParlayRemaining)
		assert.Equal(t, 420, *got.ParlayRemaining)
	})

	t.Run("500 JSON when RunPrefill fails", func(t *testing.T) {
		t.Parallel()

		mux := newTestMux(t.Context(), "super-secret", false, stubPrefillRunner{
			run: func(_ context.Context) (refresh.PrefillReport, error) {
				return refresh.PrefillReport{WeekID: 11, PropsFailed: 2}, errors.New("boom")
			},
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/prefill", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
		assert.Contains(t, rec.Body.String(), `"boom"`)
	})

	t.Run("stopCtx cancellation cancels RunPrefill context", func(t *testing.T) {
		t.Parallel()

		stopCtx, stop := context.WithCancel(t.Context())
		mux := newTestMux(stopCtx, "super-secret", false, stubPrefillRunner{
			run: func(ctx context.Context) (refresh.PrefillReport, error) {
				stop()
				<-ctx.Done()
				return refresh.PrefillReport{}, ctx.Err()
			},
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/prefill", nil)
		req.Header.Set("Authorization", "Bearer super-secret")
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestMuxKickBoundary(t *testing.T) {
	t.Parallel()

	store, database := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(
		t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	_, err = store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)

	cookies := auth.NewCookies("test-session-key-long-enough-for-anything", false)
	renderer, err := sharedServerRenderer()
	require.NoError(t, err)

	handlers := auth.NewHandlers(zerolog.Nop(), store, cookies, renderer, nil, false)
	scope := groups.Scope(zerolog.Nop(), store, auth.UserFrom, cookies)
	healthz := newHealthzHandler(database, zerolog.Nop())
	shell := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	kicks := 0
	mux := newMux(
		shell,
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		healthz,
		nil,
		nil,
		nil,
		nil,
		handlers,
		nil,
		scope,
		nil,
		func() { kicks++ },
		nil,
	)

	signed := httptest.NewRecorder()
	cookies.SetSession(signed, user.ID)
	sessionCookie := responseCookie(t, signed, auth.SessionCookie)

	tests := []struct {
		name       string
		path       string
		auth       bool
		headers    map[string]string
		wantStatus int
		wantKicks  int
	}{
		{
			name:       "unauthenticated GET /",
			path:       "/",
			wantStatus: http.StatusFound,
			wantKicks:  0,
		},
		{
			name:       "unauthenticated GET /games",
			path:       "/games",
			wantStatus: http.StatusFound,
			wantKicks:  0,
		},
		{
			name:       "GET /healthz",
			path:       "/healthz",
			wantStatus: http.StatusOK,
			wantKicks:  0,
		},
		{
			name:       "GET /readyz",
			path:       "/readyz",
			wantStatus: http.StatusOK,
			wantKicks:  0,
		},
		{
			name:       "unauthenticated GET /login",
			path:       "/login",
			wantStatus: http.StatusOK,
			wantKicks:  0,
		},
		{
			name:       "authenticated GET /login",
			path:       "/login",
			auth:       true,
			wantStatus: http.StatusOK,
			wantKicks:  0,
		},
		{
			name:       "authenticated HTMX partial GET /",
			path:       "/",
			auth:       true,
			headers:    map[string]string{"HX-Request": "true"},
			wantStatus: http.StatusNoContent,
			wantKicks:  0,
		},
		{
			name:       "authenticated HTMX partial GET /slips/7/panel",
			path:       "/slips/7/panel",
			auth:       true,
			headers:    map[string]string{"HX-Request": "true"},
			wantStatus: http.StatusNoContent,
			wantKicks:  0,
		},
		{
			name:       "authenticated SSE stream GET /events",
			path:       "/events",
			auth:       true,
			headers:    map[string]string{"Accept": "text/event-stream"},
			wantStatus: http.StatusNoContent,
			wantKicks:  0,
		},
		{
			name:       "authenticated SSE stream GET /slips/7/events",
			path:       "/slips/7/events",
			auth:       true,
			wantStatus: http.StatusNoContent,
			wantKicks:  0,
		},
		{
			name:       "authenticated full-page GET /",
			path:       "/",
			auth:       true,
			wantStatus: http.StatusNoContent,
			wantKicks:  1,
		},
		{
			name:       "second authenticated full-page GET /",
			path:       "/",
			auth:       true,
			wantStatus: http.StatusNoContent,
			wantKicks:  1,
		},
	}

	for _, tt := range tests {
		kicks = 0
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)
		if tt.auth {
			req.AddCookie(sessionCookie)
		}
		for key, value := range tt.headers {
			req.Header.Set(key, value)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		assert.Equal(t, tt.wantStatus, rec.Code, tt.name)
		assert.Equal(t, tt.wantKicks, kicks, tt.name)
	}
}

func TestRequestTimingMiddleware(t *testing.T) {
	t.Parallel()

	type logEntry struct {
		Level      string  `json:"level"`
		Message    string  `json:"message"`
		Method     string  `json:"method"`
		Path       string  `json:"path"`
		Route      string  `json:"route"`
		Status     int     `json:"status"`
		DurationMS float64 `json:"duration_ms"`
		DBMS       float64 `json:"db_ms"`
		BoardMS    float64 `json:"board_ms"`
		RenderMS   float64 `json:"render_ms"`
		FullPage   bool    `json:"full_page"`
	}

	t.Run("slow request logs phase timings and emits Server-Timing in non-prod", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := zerolog.New(&logs).Level(zerolog.InfoLevel)

		handler := withRequestTimingThreshold(logger, true, 5*time.Millisecond)(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				webui.AddDBTiming(r.Context(), 12*time.Millisecond)
				webui.AddBoardTiming(r.Context(), 7*time.Millisecond)
				webui.AddRenderTiming(r.Context(), 3*time.Millisecond)
				time.Sleep(10 * time.Millisecond)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("ok"))
			},
		))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/2/pick", nil)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		serverTiming := rec.Header().Get("Server-Timing")
		assert.Contains(t, serverTiming, "db;dur=12.00")
		assert.Contains(t, serverTiming, "board;dur=7.00")
		assert.Contains(t, serverTiming, "render;dur=3.00")
		assert.Contains(t, serverTiming, "total;dur=")

		var entry logEntry
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &entry))
		assert.Equal(t, "warn", entry.Level)
		assert.Equal(t, "http request", entry.Message)
		assert.Equal(t, http.MethodGet, entry.Method)
		assert.Equal(t, "/slips/2/pick", entry.Path)
		assert.Equal(t, http.StatusOK, entry.Status)
		assert.GreaterOrEqual(t, entry.DurationMS, 5.0)
		assert.InDelta(t, 12.0, entry.DBMS, 0.01)
		assert.InDelta(t, 7.0, entry.BoardMS, 0.01)
		assert.InDelta(t, 3.0, entry.RenderMS, 0.01)
	})

	t.Run("prod omits Server-Timing and logs app routes at info, noise routes at debug", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := zerolog.New(&logs).Level(zerolog.DebugLevel)

		mux := http.NewServeMux()
		mux.HandleFunc("GET /slips/{id}", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		handler := withRequestTimingThreshold(logger, false, 500*time.Millisecond)(mux)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/2", nil)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Empty(t, rec.Header().Get("Server-Timing"))

		var entry logEntry
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &entry))
		assert.Equal(t, "info", entry.Level)
		assert.Equal(t, "/slips/{id}", entry.Route)
		assert.True(t, entry.FullPage)
		assert.Equal(t, http.StatusNoContent, entry.Status)

		logs.Reset()
		healthRec := httptest.NewRecorder()
		healthReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
		handler.ServeHTTP(healthRec, healthReq)
		require.Equal(t, http.StatusOK, healthRec.Code)

		var healthEntry logEntry
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &healthEntry))
		assert.Equal(t, "debug", healthEntry.Level)
		assert.Equal(t, "/healthz", healthEntry.Route)
	})

	t.Run("skips SSE streams", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := zerolog.New(&logs).Level(zerolog.DebugLevel)

		handler := withRequestTimingThreshold(logger, true, 0)(http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
		))

		for _, path := range []string{"/slips/2/events", "/events"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			if path == "/events" {
				req.Header.Set("Accept", "text/event-stream")
			}
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Empty(t, rec.Header().Get("Server-Timing"))
		}
		assert.Empty(t, logs.String())
	})

	t.Run("preserves inner route pattern across nested ServeMux and WithContext middleware", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := zerolog.New(&logs).Level(zerolog.DebugLevel)

		inner := http.NewServeMux()
		inner.HandleFunc("GET /slips/{id}/panel", func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "29", r.PathValue("id"))
			w.WriteHeader(http.StatusOK)
		})

		outer := http.NewServeMux()
		type ctxKey struct{}
		outer.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Simulate auth/scope middleware cloning the request via r.WithContext.
			webui.RecordMuxRoute(inner).ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, "u1")))
		}))

		handler := withRequestTimingThreshold(logger, false, 500*time.Millisecond)(webui.RecordMuxRoute(outer))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/29/panel", nil)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)

		var entry logEntry
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &entry))
		assert.Equal(t, "/slips/{id}/panel", entry.Route)
	})

	t.Run("serves favicon and apple-touch-icon as debug noise routes", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := zerolog.New(&logs).Level(zerolog.DebugLevel)

		mux := http.NewServeMux()
		favicon := webui.FaviconHandler()
		mux.Handle("GET /favicon.ico", favicon)
		mux.Handle("GET /apple-touch-icon.png", favicon)
		mux.Handle("GET /apple-touch-icon-precomposed.png", favicon)
		handler := withRequestTimingThreshold(logger, false, 500*time.Millisecond)(webui.RecordMuxRoute(mux))

		for _, p := range []string{"/favicon.ico", "/apple-touch-icon.png", "/apple-touch-icon-precomposed.png"} {
			logs.Reset()
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, p, nil)
			handler.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
			assert.NotEmpty(t, rec.Body.Bytes())

			var entry logEntry
			require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &entry))
			assert.Equal(t, "debug", entry.Level)
			assert.Equal(t, p, entry.Route)
		}
	})

	t.Run("logs the client timing beacon request as debug noise", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := zerolog.New(&logs).Level(zerolog.DebugLevel)

		mux := http.NewServeMux()
		mux.HandleFunc("POST /client-timing", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		handler := withRequestTimingThreshold(logger, false, 500*time.Millisecond)(webui.RecordMuxRoute(mux))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/client-timing", nil)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)

		var entry logEntry
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &entry))
		assert.Equal(t, "debug", entry.Level, "the beacon's own HTTP request stays out of the info stream")
		assert.Equal(t, "/client-timing", entry.Route)
		assert.Equal(t, http.StatusNoContent, entry.Status)
	})

	t.Run("logs the engagement beacon request as debug noise", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer
		logger := zerolog.New(&logs).Level(zerolog.DebugLevel)

		mux := http.NewServeMux()
		mux.HandleFunc("POST /engagement", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		handler := withRequestTimingThreshold(logger, false, 500*time.Millisecond)(webui.RecordMuxRoute(mux))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/engagement", nil)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)

		var entry logEntry
		require.NoError(t, json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &entry))
		assert.Equal(t, "debug", entry.Level, "the beacon's own HTTP request stays out of the info stream")
		assert.Equal(t, "/engagement", entry.Route)
		assert.Equal(t, http.StatusNoContent, entry.Status)
	})
}

func TestPprofRoutes(t *testing.T) {
	t.Parallel()

	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	t.Run("enabled in non-prod", func(t *testing.T) {
		t.Parallel()

		handler := withPprof(fallback, false)

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/debug/pprof/", nil))
		assert.Equal(t, http.StatusOK, rec.Code)

		cmdline := httptest.NewRecorder()
		handler.ServeHTTP(
			cmdline,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/debug/pprof/cmdline", nil),
		)
		assert.Equal(t, http.StatusOK, cmdline.Code)
	})

	t.Run("returns 404 in prod", func(t *testing.T) {
		t.Parallel()

		handler := withPprof(fallback, true)

		for _, path := range []string{"/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/cmdline"} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
			assert.Equal(t, http.StatusNotFound, rec.Code, path)
		}
	})
}

type offlineRoundTripper struct{}

func (offlineRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusNotFound,
		Body:       http.NoBody,
	}, nil
}

func TestProdServicesShareSlipsInstanceAndInvalidateReplayCache(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full prod services replay integration test in -short mode")
	}
	t.Parallel()

	store, _ := dbtest.OpenStore(t)

	replayCache := replay.NewCache()
	ingestClient := &http.Client{Transport: offlineRoundTripper{}}
	refresher, slipService := newProdServices(
		config.Config{},
		store,
		&live.Hub{},
		replayCache,
		ingestClient,
		zerolog.Nop(),
	)
	require.NotNil(t, slipService)
	require.NotNil(t, refresher)
	t.Cleanup(func() { assert.NoError(t, refresher.Shutdown(context.Background())) })

	ctx := t.Context()
	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google", "google-ada")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	slip, err := store.CreateSlip(ctx, group.ID, week.ID, nil, "Week 9", db.SlateScopeFullWeek, 4, []int64{user.ID})
	require.NoError(t, err)

	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "prod-grade-test",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Kickoff:   time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)

	reportBefore, err := replayCache.GetOrCompute(ctx, store, group.ID, week.Season)
	require.NoError(t, err)
	assert.Empty(t, reportBefore.SlipSummaries)

	_ = refresher.RunOnce(ctx)

	gotLeg, err := store.LegByID(ctx, leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, gotLeg.Result)

	reportAfter, err := replayCache.GetOrCompute(ctx, store, group.ID, week.Season)
	require.NoError(t, err)
	assert.Len(t, reportAfter.SlipSummaries, 1)
}

func TestMuxServesShareWithoutAuthOrKick(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)

	ctx := t.Context()
	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google", "google-ada")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Sunday 6-Pack",
		db.SlateScopeFullWeek,
		1,
		[]int64{user.ID},
	)
	require.NoError(t, err)
	token, err := store.EnsureSlipShareToken(ctx, slip.ID)
	require.NoError(t, err)

	renderer, err := sharedServerRenderer()
	require.NoError(t, err)

	shareHandler := webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		Store:    store,
	})

	cookies := auth.NewCookies("test-session-key-long-enough-for-anything", false)
	authHandlers := auth.NewHandlers(zerolog.Nop(), store, cookies, nil, nil, false)
	scope := groups.Scope(zerolog.Nop(), store, auth.UserFrom, cookies)

	var kicks atomic.Int32
	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		shareHandler,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		authHandlers,
		nil,
		scope,
		nil,
		func() { kicks.Add(1) },
		nil,
	)

	t.Run("serves valid share token without cookies or kick", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/s/"+token, nil)
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Empty(t, rec.Header().Get("Location"))
		assert.Zero(t, kicks.Load())
		assert.Contains(t, rec.Body.String(), "Sunday 6-Pack")
		assert.Contains(t, rec.Body.String(), "Ada")
	})

	t.Run("returns 404 for unknown share token without redirect", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/s/unknown-token", nil)
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Empty(t, rec.Header().Get("Location"))
		assert.Zero(t, kicks.Load())
	})
}

func TestMuxServesRobotsWithoutAuth(t *testing.T) {
	t.Parallel()

	mux := newMux(
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		http.NotFoundHandler(),
		nil,
		http.NotFoundHandler(),
		nil,
		nil,
		nil,
		nil,
		newTestHandlers(),
		nil,
		passthrough,
		nil,
		nil,
		nil,
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/robots.txt", nil)
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=86400", rec.Header().Get("Cache-Control"))
	assert.Empty(t, rec.Header().Get("Hx-Redirect"))
	assert.Empty(t, rec.Header().Get("Set-Cookie"))
	assert.Equal(t, "User-agent: *\nDisallow: /\n", rec.Body.String())
}

func TestGzipMiddleware(t *testing.T) {
	t.Parallel()

	largeHTML := "<!doctype html><html><body>" + strings.Repeat("<p>parlay club</p>", 120) + "</body></html>"

	t.Run("compresses HTML responses at or above 1 KB when client accepts gzip", func(t *testing.T) {
		t.Parallel()

		handler := withGzip(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Length", strconv.Itoa(len(largeHTML)))
			_, _ = io.WriteString(w, largeHTML)
		}))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/2", nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate")
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))
		assert.Contains(t, rec.Header().Values("Vary"), "Accept-Encoding")
		assert.Empty(t, rec.Header().Get("Content-Length"))

		zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
		require.NoError(t, err)
		defer func() { _ = zr.Close() }()
		decompressed, err := io.ReadAll(zr)
		require.NoError(t, err)
		assert.Equal(t, largeHTML, string(decompressed))
	})

	t.Run("skips small responses under 1 KB", func(t *testing.T) {
		t.Parallel()

		const smallBody = "<p>short</p>"
		handler := withGzip(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, smallBody)
		}))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/2/panel", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get("Content-Encoding"))
		assert.Equal(t, smallBody, rec.Body.String())
	})

	t.Run("skips when Accept-Encoding omits gzip", func(t *testing.T) {
		t.Parallel()

		handler := withGzip(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, largeHTML)
		}))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/2", nil)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get("Content-Encoding"))
		assert.Equal(t, largeHTML, rec.Body.String())
	})

	t.Run("bypasses SSE streams and preserves Flusher", func(t *testing.T) {
		t.Parallel()

		var flushed bool
		handler := withGzip(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: live-state\ndata: {\"live\":false}\n\n")
			_, _ = io.WriteString(w, strings.Repeat(": ping\n", 200))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
				flushed = true
			}
		}))

		for _, path := range []string{"/slips/2/events", "/stream"} {
			flushed = false
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			if path == "/stream" {
				req.Header.Set("Accept", "text/event-stream")
			}
			handler.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			assert.True(t, flushed, "SSE stream must preserve http.Flusher")
			assert.True(t, rec.Flushed)
			assert.Empty(t, rec.Header().Get("Content-Encoding"))
			assert.Contains(t, rec.Body.String(), "event: live-state")
		}
	})

	t.Run("bypasses static assets, already-encoded responses, and 204", func(t *testing.T) {
		t.Parallel()

		handler := withGzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/static/app.css":
				_, _ = io.WriteString(w, largeHTML)
			case "/preencoded":
				w.Header().Set("Content-Encoding", "br")
				_, _ = io.WriteString(w, largeHTML)
			case "/empty":
				w.WriteHeader(http.StatusNoContent)
			}
		}))

		for _, path := range []string{"/static/app.css", "/preencoded", "/empty"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			handler.ServeHTTP(rec, req)

			if path == "/preencoded" {
				assert.Equal(t, "br", rec.Header().Get("Content-Encoding"))
			} else {
				assert.Empty(t, rec.Header().Get("Content-Encoding"))
			}
		}
	})
}

func TestIngestClientRetryIsolationAndTimeouts(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 10*time.Second, ingestTimeout)
	assert.Equal(t, 45*time.Second, bulkIngestTimeout)

	store, _ := dbtest.OpenStore(t)
	ingestClient := newIngestClient(store, zerolog.Nop())
	freeClient := newFreeIngestClient(ingestClient)
	bulkClient := newBulkClient(zerolog.Nop())

	assert.Equal(t, ingestTimeout, ingestClient.Timeout)
	assert.Zero(t, freeClient.Timeout)
	assert.Zero(t, bulkClient.Timeout)

	t.Run("espn retries 500 and archives only final 200", func(t *testing.T) {
		t.Parallel()
		espnStore, _ := dbtest.OpenStore(t)
		espnFreeClient := newFreeIngestClient(newIngestClient(espnStore, zerolog.Nop()))
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("upstream error"))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"events":[]}`))
		}))
		t.Cleanup(srv.Close)

		ctx := archive.WithKey(t.Context(), refresh.SummarySource("401"))
		board, err := espn.NewClient(srv.URL, espnFreeClient).Scoreboard(ctx, espn.ScoreboardParams{})
		require.NoError(t, err)
		assert.Empty(t, board.Games)
		assert.Equal(t, int32(2), attempts.Load())

		rows, err := espnStore.ListAPIResponses(t.Context(), db.APIResponseFilter{})
		require.NoError(t, err)
		require.Len(t, rows, 1, "archive.Transport must record only the final 200 response")
		assert.Equal(t, refresh.SummarySource("401"), rows[0].Key)
		assert.Equal(t, http.StatusOK, rows[0].Status)
	})

	t.Run("weather retries 429 with Retry-After", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if attempts.Add(1) == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(
				[]byte(
					`{"hourly":{"time":["2026-10-18T17:00","2026-10-18T18:00","2026-10-18T19:00"],"temperature_2m":[55.0,56.0,57.0],"precipitation":[0.0,0.0,0.0],"wind_speed_10m":[8.0,9.0,10.0],"wind_gusts_10m":[12.0,13.0,14.0]}}`,
				),
			)
		}))
		t.Cleanup(srv.Close)

		venue := weather.Venue{Latitude: 42.7738, Longitude: -78.7870}
		kickoff := time.Date(2026, 10, 18, 17, 0, 0, 0, time.UTC)
		forecast, err := weather.NewClient(srv.URL, freeClient).Forecast(t.Context(), venue, kickoff)
		require.NoError(t, err)
		assert.InDelta(t, 55.0, forecast.TempF, 1e-9)
		assert.Equal(t, int32(2), attempts.Load())
	})

	t.Run("nflverse bulk client retries 503", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write(
				[]byte(
					"season,week,season_type,team,opponent_team,completions,attempts,passing_yards,passing_tds,passing_interceptions,sacks_suffered,sack_yards_lost,passing_air_yards,passing_yards_after_catch,passing_first_downs,passing_epa,carries,rushing_yards,rushing_tds,rushing_fumbles,rushing_fumbles_lost,rushing_first_downs,rushing_epa,receptions,targets,receiving_yards,receiving_tds,receiving_fumbles,receiving_fumbles_lost,receiving_air_yards,receiving_yards_after_catch,receiving_first_downs,receiving_epa,def_sacks,def_interceptions,def_fumbles_forced,penalties,penalty_yards,fg_made,fg_att\n",
				),
			)
		}))
		t.Cleanup(srv.Close)

		rows, err := nflverse.NewClient(srv.URL, bulkClient).TeamStats(t.Context(), 2026)
		require.NoError(t, err)
		assert.Empty(t, rows)
		assert.Equal(t, int32(2), attempts.Load())
	})

	t.Run("metered odds clients never retry 429 or 500", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError} {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				attempts.Add(1)
				w.WriteHeader(status)
			}))

			_, _, err := odds.NewClient(srv.URL, archiveTestAPIKey, ingestClient).Lines(t.Context())
			srv.Close()
			require.Error(t, err)
			assert.Equal(t, int32(1), attempts.Load(), "metered Parlay API client must not retry status %d", status)
		}

		var fallbackAttempts atomic.Int32
		fallbackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fallbackAttempts.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(fallbackSrv.Close)

		_, _, err := odds.NewClient(fallbackSrv.URL, archiveTestAPIKey, ingestClient).Lines(t.Context())
		require.Error(t, err)
		assert.Equal(t, int32(1), fallbackAttempts.Load(), "metered fallback odds client must not retry")
	})
}

func TestNewHolderID(t *testing.T) {
	t.Run("prefers K_REVISION over hostname", func(t *testing.T) {
		t.Setenv("K_REVISION", "parlay-club-00042-abc")
		got := newHolderID()
		prefix := fmt.Sprintf("parlay-club-00042-abc-%d-", os.Getpid())
		assert.True(t, strings.HasPrefix(got, prefix), "got %q, want prefix %q", got, prefix)
		assert.Len(t, strings.TrimPrefix(got, prefix), 12)
	})

	t.Run("falls back to hostname when K_REVISION is empty", func(t *testing.T) {
		t.Setenv("K_REVISION", "   ")
		host, _ := os.Hostname()
		wantHost := strings.TrimSpace(host)
		if wantHost == "" {
			wantHost = "unknown"
		}
		got := newHolderID()
		prefix := fmt.Sprintf("%s-%d-", wantHost, os.Getpid())
		assert.True(t, strings.HasPrefix(got, prefix), "got %q, want prefix %q", got, prefix)
		assert.Len(t, strings.TrimPrefix(got, prefix), 12)
	})
}

func TestNewLeaseManagerEnvGuard(t *testing.T) {
	t.Run("disabled when no gs replica configured", func(t *testing.T) {
		t.Setenv("LITESTREAM_REPLICA_URL", "")
		t.Setenv("LITESTREAM_BUCKET", "")
		t.Setenv("APP_ENV", "dev")
		t.Setenv("ALLOW_GCS_LEASE", "")

		mgr, enabled, err := newLeaseManager(t.Context(), "holder-1")
		require.NoError(t, err)
		assert.False(t, enabled)
		assert.Nil(t, mgr)
	})

	t.Run("rejects gs replica when APP_ENV is dev without override", func(t *testing.T) {
		t.Setenv("LITESTREAM_REPLICA_URL", "gs://my-bucket/parlay.db")
		t.Setenv("LITESTREAM_BUCKET", "")
		t.Setenv("APP_ENV", "dev")
		t.Setenv("ALLOW_GCS_LEASE", "")

		mgr, enabled, err := newLeaseManager(t.Context(), "holder-1")
		require.Error(t, err)
		assert.False(t, enabled)
		assert.Nil(t, mgr)
		assert.Contains(t, err.Error(), "ALLOW_GCS_LEASE=1")
	})

	t.Run("rejects bucket-derived gs replica when APP_ENV is unset", func(t *testing.T) {
		t.Setenv("LITESTREAM_REPLICA_URL", "")
		t.Setenv("LITESTREAM_BUCKET", "my-bucket")
		t.Setenv("APP_ENV", "")
		t.Setenv("ALLOW_GCS_LEASE", "")

		mgr, enabled, err := newLeaseManager(t.Context(), "holder-1")
		require.Error(t, err)
		assert.False(t, enabled)
		assert.Nil(t, mgr)
	})

	t.Run("allows gs replica when APP_ENV is prod", func(t *testing.T) {
		t.Setenv("LITESTREAM_REPLICA_URL", "gs://my-bucket/parlay.db")
		t.Setenv("LITESTREAM_BUCKET", "")
		t.Setenv("APP_ENV", "prod")
		t.Setenv("ALLOW_GCS_LEASE", "")

		mgr, enabled, err := newLeaseManager(t.Context(), "holder-1")
		require.NoError(t, err)
		assert.True(t, enabled)
		assert.NotNil(t, mgr)
	})

	t.Run("allows gs replica in non-prod when ALLOW_GCS_LEASE=1", func(t *testing.T) {
		t.Setenv("LITESTREAM_REPLICA_URL", "gs://my-bucket/parlay.db")
		t.Setenv("LITESTREAM_BUCKET", "")
		t.Setenv("APP_ENV", "dev")
		t.Setenv("ALLOW_GCS_LEASE", "1")

		mgr, enabled, err := newLeaseManager(t.Context(), "holder-1")
		require.NoError(t, err)
		assert.True(t, enabled)
		assert.NotNil(t, mgr)
	})
}

func TestEvalReportBucket(t *testing.T) {
	t.Parallel()

	envFrom := func(values map[string]string) config.Env {
		return func(key string) string { return values[key] }
	}
	tests := []struct {
		name    string
		env     map[string]string
		want    string
		wantErr bool
	}{
		{
			name: "replica url wins",
			env: map[string]string{
				"LITESTREAM_REPLICA_URL": "gs://replica-bucket/parlay.db",
				"LITESTREAM_BUCKET":      "fallback-bucket",
			},
			want: "replica-bucket",
		},
		{
			name: "bucket fallback",
			env:  map[string]string{"LITESTREAM_BUCKET": " bucket-name "},
			want: "bucket-name",
		},
		{
			name: "non gs replica disables the report bucket",
			env: map[string]string{
				"LITESTREAM_REPLICA_URL": "file:///tmp/parlay.db",
				"LITESTREAM_BUCKET":      "fallback-bucket",
			},
		},
		{
			name:    "malformed gs replica errors",
			env:     map[string]string{"LITESTREAM_REPLICA_URL": "gs://"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := evalReportBucket(envFrom(tt.env))
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewEvalReportCacheReadsLocalFile(t *testing.T) {
	t.Parallel()

	computedAt := time.Date(2026, 12, 28, 3, 17, 0, 0, time.UTC)
	payload, err := json.Marshal(eval.SnapshotPayload{
		Version:    eval.SnapshotVersion,
		ComputedAt: computedAt,
		Report:     eval.Report{},
	})
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "market-eval.json")
	require.NoError(t, os.WriteFile(path, payload, 0o600))

	cache := newEvalReportCache(config.Config{EvalReportFile: path}, zerolog.Nop())
	snap, ok, err := cache.Get(t.Context())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, eval.SnapshotVersion, snap.Version)
	assert.Equal(t, computedAt, snap.ComputedAt)
}

func TestNewLeaseWaitLogger(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	fn := newLeaseWaitLogger(&buf)
	ts := time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)
	fn(lease.Record{
		Holder:    "parlay-club-00041-xyz-10-abcdef123456",
		ExpiresAt: ts,
	})
	assert.Equal(t,
		"parlay-club: lease held by parlay-club-00041-xyz-10-abcdef123456 until 2026-12-14T17:00:00Z; waiting\n",
		buf.String(),
	)
}
