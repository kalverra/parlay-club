package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

// clientTimingFixture serves the beacon with a switchable signed-in person and
// a log buffer the test can read.
type clientTimingFixture struct {
	handler  http.Handler
	logs     *bytes.Buffer
	signedIn bool
	user     db.User
}

func newClientTimingFixture(t *testing.T) *clientTimingFixture {
	t.Helper()

	fixture := &clientTimingFixture{
		logs:     &bytes.Buffer{},
		signedIn: true,
		user:     db.User{ID: 4242, Name: "Ada Lovelace", Email: "ada@example.com"},
	}
	fixture.handler = webui.NewWithDeps(webui.Dependencies{
		Logger: zerolog.New(fixture.logs).Level(zerolog.DebugLevel),
		UserFrom: func(context.Context) (db.User, bool) {
			if !fixture.signedIn {
				return db.User{}, false
			}
			return fixture.user, true
		},
	})
	return fixture
}

// post sends one beacon with the browser's own content type.
func (f *clientTimingFixture) post(t *testing.T, body string, htmx bool) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/client-timing",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	if htmx {
		request.Header.Set("Hx-Request", "true")
	}
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	return recorder
}

// logged decodes the single log line the fixture wrote.
func (f *clientTimingFixture) logged(t *testing.T) map[string]any {
	t.Helper()

	var entry map[string]any
	require.NoError(t, json.Unmarshal(bytes.TrimSpace(f.logs.Bytes()), &entry))
	return entry
}

func htmxTimingSample() string {
	return `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":240,"request_ms":180}`
}

func navigationTimingSample() string {
	return `{"v":1,"kind":"navigation","route":"/groups/{id}/week","basis":"fcp","duration_ms":900,` +
		`"response_start_ms":420,"response_download_ms":60,"dom_content_loaded_ms":800,"load_ms":1100,"fcp_ms":900}`
}

func TestClientTimingLogsOneSamplePerBeacon(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		body  string
		want  map[string]float64
		deny  []string
		extra map[string]string
	}{
		{
			name:  "htmx tap to swap paint",
			body:  htmxTimingSample(),
			want:  map[string]float64{"duration_ms": 240, "request_ms": 180},
			deny:  []string{"response_start_ms", "fcp_ms", "load_ms"},
			extra: map[string]string{"kind": "htmx", "route": "/slips/{id}/pick/results", "basis": "swap-paint"},
		},
		{
			name: "full page tap to first contentful paint",
			body: navigationTimingSample(),
			want: map[string]float64{
				"duration_ms":           900,
				"response_start_ms":     420,
				"response_download_ms":  60,
				"dom_content_loaded_ms": 800,
				"load_ms":               1100,
				"fcp_ms":                900,
			},
			extra: map[string]string{"kind": "navigation", "route": "/groups/{id}/week", "basis": "fcp"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := newClientTimingFixture(t)
			recorder := fixture.post(t, test.body, false)

			require.Equal(t, http.StatusNoContent, recorder.Code)
			assert.Empty(t, recorder.Body.String(), "a sample answers 204 with no body")

			entry := fixture.logged(t)
			assert.Equal(t, "info", entry["level"])
			assert.Equal(t, "client timing", entry["message"])
			for key, want := range test.extra {
				assert.Equal(t, want, entry[key], key)
			}
			for key, want := range test.want {
				assert.InDelta(t, want, entry[key], 0.001, key)
			}
			for _, key := range test.deny {
				assert.NotContains(t, entry, key, "an absent phase stays out of the log")
			}
			for key := range entry {
				assert.Contains(t, []string{
					"level", "time", "message", "kind", "route", "basis", "duration_ms",
					"request_ms", "response_start_ms", "response_download_ms",
					"dom_content_loaded_ms", "load_ms", "fcp_ms",
				}, key, "no unexpected log field")
			}
		})
	}
}

func TestClientTimingRejectsMalformedBeacons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		body        string
		contentType string
	}{
		{name: "not JSON", body: "not json"},
		{name: "empty body"},
		{name: "HTML content type", body: htmxTimingSample(), contentType: "text/plain"},
		{
			name: "unknown field carrying a raw URL",
			body: `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":10,"path":"/slips/4242/pick?q=secret"}`,
		},
		{
			name: "wrong schema version",
			body: `{"v":2,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":10}`,
		},
		{
			name: "missing schema version",
			body: `{"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":10}`,
		},
		{
			name: "unknown kind",
			body: `{"v":1,"kind":"click","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":10}`,
		},
		{
			name: "raw path instead of a canonical route",
			body: `{"v":1,"kind":"navigation","route":"/slips/4242/pick","basis":"fcp","duration_ms":10}`,
		},
		{
			name: "unknown route",
			body: `{"v":1,"kind":"navigation","route":"/admin","basis":"fcp","duration_ms":10}`,
		},
		{
			name: "basis does not belong to the kind",
			body: `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"fcp","duration_ms":10}`,
		},
		{
			name: "unknown basis",
			body: `{"v":1,"kind":"navigation","route":"/groups/{id}/week","basis":"load","duration_ms":10}`,
		},
		{
			name: "missing duration",
			body: `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint"}`,
		},
		{
			name: "negative duration",
			body: `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":-1}`,
		},
		{
			name: "duration over the ceiling",
			body: `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":120001}`,
		},
		{
			name: "negative optional phase",
			body: `{"v":1,"kind":"navigation","route":"/groups/{id}/week","basis":"fcp","duration_ms":10,"fcp_ms":-5}`,
		},
		{
			name: "trailing document",
			body: `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":10}{}`,
		},
		{name: "array instead of an object", body: `[{"v":1,"duration_ms":10}]`},
		{
			name: "oversized body",
			body: `{"v":1,"kind":"htmx","route":"/slips/{id}/pick/results","basis":"swap-paint","duration_ms":10,"load_ms":` +
				strings.Repeat(
					"1",
					8<<10,
				) + `}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := newClientTimingFixture(t)
			contentType := test.contentType
			if contentType == "" {
				contentType = "application/json"
			}

			request := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost,
				"/client-timing",
				strings.NewReader(test.body),
			)
			request.Header.Set("Content-Type", contentType)
			recorder := httptest.NewRecorder()
			fixture.handler.ServeHTTP(recorder, request)

			assert.Equal(t, http.StatusBadRequest, recorder.Code)
			assert.Empty(t, fixture.logs.String(), "a refused beacon writes no sample")
		})
	}
}

func TestClientTimingNeverLogsIdentity(t *testing.T) {
	t.Parallel()

	fixture := newClientTimingFixture(t)
	recorder := fixture.post(t, htmxTimingSample(), false)
	require.Equal(t, http.StatusNoContent, recorder.Code)

	sample := fixture.logs.String()
	for _, secret := range []string{"Ada", "ada@example.com", "4242", "/slips/4242", "q=secret"} {
		assert.NotContains(t, sample, secret, "a sample carries no user or raw path")
	}
}

func TestClientTimingRequiresASignedInPerson(t *testing.T) {
	t.Parallel()

	fixture := newClientTimingFixture(t)
	fixture.signedIn = false

	recorder := fixture.post(t, htmxTimingSample(), false)
	assert.Equal(t, http.StatusFound, recorder.Code)
	assert.Equal(t, "/login", recorder.Header().Get("Location"))
	assert.Empty(t, fixture.logs.String())

	recorder = fixture.post(t, htmxTimingSample(), true)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "/login", recorder.Header().Get("Hx-Redirect"))
	assert.Empty(t, fixture.logs.String())
}

// TestClientTimingFailsClosedWithoutAUserLookup covers the guard for a shell
// built without a user seam. The route normally rides behind RequireUser, but a
// future remount outside that chain must still refuse to log a sample rather
// than treating every beacon as signed in.
func TestClientTimingFailsClosedWithoutAUserLookup(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	handler := webui.NewWithDeps(webui.Dependencies{
		Logger: zerolog.New(&logs).Level(zerolog.DebugLevel),
	})

	for _, htmx := range []bool{false, true} {
		request := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/client-timing",
			strings.NewReader(htmxTimingSample()),
		)
		request.Header.Set("Content-Type", "application/json")
		if htmx {
			request.Header.Set("Hx-Request", "true")
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		if htmx {
			assert.Equal(t, http.StatusOK, recorder.Code)
			assert.Equal(t, "/login", recorder.Header().Get("Hx-Redirect"))
		} else {
			assert.Equal(t, http.StatusFound, recorder.Code)
			assert.Equal(t, "/login", recorder.Header().Get("Location"))
		}
		assert.Empty(t, logs.String(), "a missing user seam writes no sample")
	}
}
