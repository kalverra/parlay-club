package main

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

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/groups"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestTrackPageViewsLogsNamedScreen(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := zerolog.New(&logs).Level(zerolog.InfoLevel)
	user := db.User{ID: 7, Name: "Ada Lovelace", Email: "ada@example.com"}
	handler := trackPageViews(logger, func(context.Context) (db.User, bool) { return user, true })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			webui.RecordRoute(r.Context(), "GET /slips/{id}/pick")
			w.WriteHeader(http.StatusOK)
		}),
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/slips/4242/pick?q=secret",
		nil,
	)
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	entries := parsePageViewLogs(t, &logs)
	require.Len(t, entries, 1)
	entry := entries[0]
	assert.Equal(t, "info", entry["level"])
	assert.Equal(t, "page view", entry["message"])
	assert.InDelta(t, 7.0, entry["user_id"], 0.001)
	assert.Equal(t, "Ada L.", entry["person"])
	assert.Equal(t, "Pick board", entry["screen"])

	raw := logs.String()
	for _, secret := range []string{"Ada Lovelace", "ada@example.com", "Lovelace", "4242", "/slips/", "q=secret"} {
		assert.NotContains(t, raw, secret, "a page view carries no email, last name, or raw path")
	}
	for key := range entry {
		assert.Contains(t, []string{"level", "time", "message", "user_id", "person", "screen"}, key,
			"no unexpected log field")
	}
}

func TestTrackPageViewsSkipsNoiseAndUnnamedPaths(t *testing.T) {
	t.Parallel()

	user := db.User{ID: 7, Name: "Ada Lovelace"}
	signedIn := func(context.Context) (db.User, bool) { return user, true }
	signedOut := func(context.Context) (db.User, bool) { return db.User{}, false }
	next := func(route string, status int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if route != "" {
				webui.RecordRoute(r.Context(), route)
			}
			w.WriteHeader(status)
		})
	}

	tests := []struct {
		name      string
		userFrom  func(context.Context) (db.User, bool)
		method    string
		path      string
		header    map[string]string
		route     string
		status    int
		wantLines int
	}{
		{
			name:     "signed out",
			userFrom: signedOut, method: http.MethodGet, path: "/slips/1/pick",
			route: "GET /slips/{id}/pick", status: http.StatusOK,
		},
		{
			name:     "htmx partial",
			userFrom: signedIn, method: http.MethodGet, path: "/slips/1/pick",
			header: map[string]string{"Hx-Request": "true"},
			route:  "GET /slips/{id}/pick", status: http.StatusOK,
		},
		{
			name:     "stream by accept header",
			userFrom: signedIn, method: http.MethodGet, path: "/slips/1/events",
			header: map[string]string{"Accept": "text/event-stream"},
			route:  "GET /slips/{id}/events", status: http.StatusOK,
		},
		{
			name:     "stream by path suffix",
			userFrom: signedIn, method: http.MethodGet, path: "/live/events",
			route: "GET /live/events", status: http.StatusOK,
		},
		{
			name:     "form post",
			userFrom: signedIn, method: http.MethodPost, path: "/slips/1/pick",
			route: "POST /slips/{id}/pick", status: http.StatusOK,
		},
		{
			name:     "redirect",
			userFrom: signedIn, method: http.MethodGet, path: "/",
			route: "GET /{$}", status: http.StatusSeeOther,
		},
		{
			name:     "error page",
			userFrom: signedIn, method: http.MethodGet, path: "/slips/1/pick",
			route: "GET /slips/{id}/pick", status: http.StatusInternalServerError,
		},
		{
			name:     "unnamed partial route",
			userFrom: signedIn, method: http.MethodGet, path: "/slips/1/panel",
			route: "GET /slips/{id}/panel", status: http.StatusOK,
		},
		{
			name:     "unknown route",
			userFrom: signedIn, method: http.MethodGet, path: "/nope",
			route: "GET /nope", status: http.StatusOK,
		},
		{
			name:     "named screen",
			userFrom: signedIn, method: http.MethodGet, path: "/slips/1/pick",
			route: "GET /slips/{id}/pick", status: http.StatusOK,
			wantLines: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer
			logger := zerolog.New(&logs).Level(zerolog.InfoLevel)
			handler := trackPageViews(logger, test.userFrom)(next(test.route, test.status))

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), test.method, test.path, nil)
			for key, value := range test.header {
				req.Header.Set(key, value)
			}
			handler.ServeHTTP(rec, req)

			assert.Equal(t, test.status, rec.Code)
			assert.Len(t, parsePageViewLogs(t, &logs), test.wantLines)
		})
	}
}

type engagementFixture struct {
	store    *db.Store
	user     db.User
	group    db.Group
	cookies  *auth.Cookies
	renderer *webui.Renderer
	logs     *bytes.Buffer
	logger   zerolog.Logger
}

func newEngagementFixture(t *testing.T) *engagementFixture {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Adam Hamrick", "adam@example.com", "google-adam", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	renderer, err := sharedServerRenderer()
	require.NoError(t, err)

	logs := &bytes.Buffer{}
	logger := zerolog.New(logs).Level(zerolog.InfoLevel)
	return &engagementFixture{
		store:    store,
		user:     user,
		group:    group,
		cookies:  auth.NewCookies("test-session-key-long-enough-for-anything", false),
		renderer: renderer,
		logs:     logs,
		logger:   logger,
	}
}

func (f *engagementFixture) server(t *testing.T) http.Handler {
	t.Helper()

	handlers := auth.NewHandlers(zerolog.Nop(), f.store, f.cookies, f.renderer, nil, false)
	groupHandlers := groups.NewHandlers(zerolog.Nop(), f.store, auth.UserFrom, f.cookies, f.renderer, "")
	scope := groups.Scope(zerolog.Nop(), f.store, auth.UserFrom, f.cookies)
	shell := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return newMux(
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
		groupHandlers,
		scope,
		trackPageViews(f.logger, auth.UserFrom),
		nil,
		nil,
	)
}

func (f *engagementFixture) session(t *testing.T) *http.Cookie {
	t.Helper()

	rec := httptest.NewRecorder()
	f.cookies.SetSession(rec, f.user.ID)
	return responseCookie(t, rec, auth.SessionCookie)
}

func TestTrackPageViewsGroupsPageLogsOneLine(t *testing.T) {
	t.Parallel()

	fixture := newEngagementFixture(t)
	server := fixture.server(t)
	session := fixture.session(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/groups", nil)
	req.AddCookie(session)
	server.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Groups")
	entries := parsePageViewLogs(t, fixture.logs)
	require.Len(t, entries, 1)
	assert.InDelta(t, float64(fixture.user.ID), entries[0]["user_id"], 0.001)
	assert.Equal(t, "Adam H.", entries[0]["person"])
	assert.Equal(t, "Group settings", entries[0]["screen"])
	assert.NotContains(t, fixture.logs.String(), "Adam Hamrick")
	assert.NotContains(t, fixture.logs.String(), "adam@example.com")
}

func TestTrackPageViewsSignedOutHTMXAndStreamLogNothing(t *testing.T) {
	t.Parallel()

	t.Run("signed out", func(t *testing.T) {
		t.Parallel()

		fixture := newEngagementFixture(t)
		server := fixture.server(t)
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/groups", nil))
		assert.Equal(t, http.StatusFound, rec.Code)
		assert.Empty(t, fixture.logs.String())
	})

	t.Run("htmx", func(t *testing.T) {
		t.Parallel()

		fixture := newEngagementFixture(t)
		server := fixture.server(t)
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/groups", nil)
		req.Header.Set("Hx-Request", "true")
		req.AddCookie(fixture.session(t))
		server.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, fixture.logs.String())
	})

	t.Run("stream", func(t *testing.T) {
		t.Parallel()

		fixture := newEngagementFixture(t)
		server := fixture.server(t)
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/live/events", nil)
		req.Header.Set("Accept", "text/event-stream")
		req.AddCookie(fixture.session(t))
		server.ServeHTTP(rec, req)
		assert.Empty(t, fixture.logs.String())
	})
}

func TestTrackPageViewsStatelessAcrossServersAndDevices(t *testing.T) {
	t.Parallel()

	fixture := newEngagementFixture(t)
	first := fixture.server(t)
	second := fixture.server(t)
	phone := fixture.session(t)
	laptop := fixture.session(t)

	for _, server := range []http.Handler{first, second} {
		for _, cookie := range []*http.Cookie{phone, laptop} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/groups", nil)
			req.AddCookie(cookie)
			server.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
		}
	}

	entries := parsePageViewLogs(t, fixture.logs)
	require.Len(t, entries, 4, "every page view logs, even across fresh servers and devices")
	accounts := make(map[float64]bool)
	for _, entry := range entries {
		accounts[entry["user_id"].(float64)] = true
		assert.Equal(t, "Adam H.", entry["person"])
		assert.Equal(t, "Group settings", entry["screen"])
	}
	assert.Len(t, accounts, 1, "two fresh servers and two devices count as one distinct account")
}

func parsePageViewLogs(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()

	text := strings.TrimSpace(logs.String())
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	entries := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		var entry map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &entry))
		entries = append(entries, entry)
	}
	return entries
}
