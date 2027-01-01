package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

// engagementFixture serves the engagement beacon with a switchable signed-in
// person and a log buffer the test can read.
type engagementFixture struct {
	handler  http.Handler
	logs     *bytes.Buffer
	signedIn bool
	user     db.User
}

func newEngagementEndpointFixture(t *testing.T) *engagementFixture {
	t.Helper()

	fixture := &engagementFixture{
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

func (f *engagementFixture) post(t *testing.T, body string, htmx bool) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/engagement",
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

func (f *engagementFixture) entries(t *testing.T) []map[string]any {
	t.Helper()

	text := strings.TrimSpace(f.logs.String())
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

func TestEngagementLogsScreenTimeAndButtonTaps(t *testing.T) {
	t.Parallel()

	fixture := newEngagementEndpointFixture(t)
	recorder := fixture.post(
		t,
		`{"v":1,"path":"/slips/99/pick","active_ms":90000,"taps":{"lock-slip":2,"add-leg":1}}`,
		false,
	)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	assert.Empty(t, recorder.Body.String(), "a valid beacon answers 204 with no body")

	entries := fixture.entries(t)
	require.Len(t, entries, 3)

	screen := entries[0]
	assert.Equal(t, "info", screen["level"])
	assert.Equal(t, "screen time", screen["message"])
	assert.InDelta(t, 4242.0, screen["user_id"], 0.001)
	assert.Equal(t, "Ada L.", screen["person"])
	assert.Equal(t, "Pick board", screen["screen"])
	assert.InDelta(t, 90.0, screen["active_s"], 0.001)
	for key := range screen {
		assert.Contains(t, []string{"level", "time", "message", "user_id", "person", "screen", "active_s"}, key,
			"no unexpected screen time field")
	}

	buttonTaps := entries[1:]
	require.Len(t, buttonTaps, 2)
	for _, entry := range buttonTaps {
		assert.Equal(t, "info", entry["level"])
		assert.Equal(t, "button tap", entry["message"])
		assert.InDelta(t, 4242.0, entry["user_id"], 0.001)
		assert.Equal(t, "Ada L.", entry["person"])
		assert.Equal(t, "Pick board", entry["screen"])
		for key := range entry {
			assert.Contains(
				t,
				[]string{"level", "time", "message", "user_id", "person", "screen", "action", "count"},
				key,
				"no unexpected button tap field",
			)
		}
	}
	assert.Equal(t, "add-leg", buttonTaps[0]["action"])
	assert.InDelta(t, 1.0, buttonTaps[0]["count"], 0.001)
	assert.Equal(t, "lock-slip", buttonTaps[1]["action"])
	assert.InDelta(t, 2.0, buttonTaps[1]["count"], 0.001)

	raw := fixture.logs.String()
	for _, secret := range []string{"Ada Lovelace", "ada@example.com", "Lovelace", "/slips/99", "/slips/", "99"} {
		assert.NotContains(t, raw, secret, "an engagement line carries no email, last name, or raw path")
	}
}

func TestEngagementRejectsMalformedBeacons(t *testing.T) {
	t.Parallel()

	tooManyTaps := []string{
		"add-all-legs", "add-bet", "add-leg", "add-quick-leg", "add-to-slip",
		"boost-preset", "book-preset", "boost-goal-apply", "add-to-draft", "cancel-pickem-slip",
		"chart-toggle-leg", "clear-wager", "close-bet-add-dialog", "close-dialog", "close-dock",
		"close-leg-sheet", "close-pickem-slip", "close-swap-sheet", "copy-invite", "copy-slip-text",
		"create-group", "create-pickem-slip", "create-slip", "cycle-theme", "delete-leg",
		"delete-schedule", "delete-slip", "docs-search", "edit-leg", "grade-leg",
		"highlight-legs", "highlight-risk", "join-group", "leave-group", "live-resume",
		"load-player-props", "load-props", "lock-slip", "logout", "mark-placed",
		"open-pickem-slip",
	}
	tapFields := make([]string, 0, len(tooManyTaps))
	for _, name := range tooManyTaps {
		tapFields = append(tapFields, fmt.Sprintf("%q:1", name))
	}
	tooManyTapsBody := fmt.Sprintf(
		`{"v":1,"path":"/live","active_ms":1000,"taps":{%s}}`,
		strings.Join(tapFields, ","),
	)
	manyCountsBody := `{"v":1,"path":"/live","active_ms":1000,"taps":{"lock-slip":201}}`

	tests := []struct {
		name        string
		body        string
		contentType string
	}{
		{name: "not JSON", body: "not json"},
		{name: "empty body"},
		{name: "HTML content type", body: `{"v":1,"path":"/live","active_ms":1}`, contentType: "text/plain"},
		{
			name: "extra field carrying a raw URL",
			body: `{"v":1,"path":"/live","active_ms":1000,"taps":{},"user_id":7,"url":"/slips/4242/pick?q=secret"}`,
		},
		{
			name: "wrong schema version",
			body: `{"v":2,"path":"/live","active_ms":1000,"taps":{}}`,
		},
		{
			name: "missing schema version",
			body: `{"path":"/live","active_ms":1000,"taps":{}}`,
		},
		{
			name: "missing active time",
			body: `{"v":1,"path":"/live","taps":{}}`,
		},
		{
			name: "negative active time",
			body: `{"v":1,"path":"/live","active_ms":-1,"taps":{}}`,
		},
		{
			name: "active time over the ceiling",
			body: `{"v":1,"path":"/live","active_ms":600001,"taps":{}}`,
		},
		{
			name: "unknown path",
			body: `{"v":1,"path":"/nope","active_ms":1000,"taps":{}}`,
		},
		{
			name: "partial-only path",
			body: `{"v":1,"path":"/slips/42/panel","active_ms":1000,"taps":{}}`,
		},
		{
			name: "path with query",
			body: `{"v":1,"path":"/live?tab=1","active_ms":1000,"taps":{}}`,
		},
		{
			name: "missing path",
			body: `{"v":1,"active_ms":1000,"taps":{}}`,
		},
		{
			name: "unknown tap name",
			body: `{"v":1,"path":"/live","active_ms":1000,"taps":{"delete-everything":1}}`,
		},
		{
			name: "tap count over the ceiling",
			body: manyCountsBody,
		},
		{
			name: "too many distinct taps",
			body: tooManyTapsBody,
		},
		{
			name: "trailing document",
			body: `{"v":1,"path":"/live","active_ms":1000,"taps":{}}{}`,
		},
		{name: "array instead of an object", body: `[{"v":1,"path":"/live","active_ms":1000}]`},
		{
			name: "oversized body",
			body: `{"v":1,"path":"/live","active_ms":1000,"taps":{},"pad":"` +
				strings.Repeat("x", 8<<10) + `"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := newEngagementEndpointFixture(t)
			contentType := test.contentType
			if contentType == "" {
				contentType = "application/json"
			}

			request := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost,
				"/engagement",
				strings.NewReader(test.body),
			)
			request.Header.Set("Content-Type", contentType)
			recorder := httptest.NewRecorder()
			fixture.handler.ServeHTTP(recorder, request)

			assert.Equal(t, http.StatusBadRequest, recorder.Code)
			assert.Empty(t, fixture.logs.String(), "a refused beacon logs nothing")
		})
	}
}

func TestEngagementRequiresASignedInPerson(t *testing.T) {
	t.Parallel()

	fixture := newEngagementEndpointFixture(t)
	fixture.signedIn = false

	recorder := fixture.post(t, `{"v":1,"path":"/live","active_ms":1000,"taps":{}}`, false)
	assert.Equal(t, http.StatusFound, recorder.Code)
	assert.Equal(t, "/login", recorder.Header().Get("Location"))
	assert.Empty(t, fixture.logs.String())

	recorder = fixture.post(t, `{"v":1,"path":"/live","active_ms":1000,"taps":{}}`, true)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "/login", recorder.Header().Get("Hx-Redirect"))
	assert.Empty(t, fixture.logs.String())
}

// TestEngagementFailsClosedWithoutAUserLookup covers the guard for a shell
// built without a user seam. A remount outside RequireUser must still refuse
// to log activity rather than treating every beacon as signed in.
func TestEngagementFailsClosedWithoutAUserLookup(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	handler := webui.NewWithDeps(webui.Dependencies{
		Logger: zerolog.New(&logs).Level(zerolog.DebugLevel),
	})

	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/engagement",
		strings.NewReader(`{"v":1,"path":"/live","active_ms":1000,"taps":{}}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusFound, recorder.Code)
	assert.Equal(t, "/login", recorder.Header().Get("Location"))
	assert.Empty(t, logs.String(), "a missing user seam logs nothing")
}
