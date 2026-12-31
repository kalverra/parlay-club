package main

import (
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/sandbox"
)

var (
	routeBackAnchorPattern = regexp.MustCompile(`(?s)<a\s+href="([^"]+)"\s+data-back\s`)
	registeredGETPattern   = regexp.MustCompile(`Handle(?:Func)?\("GET ([^"]+)"`)
)

// TestFullPageRoutesHaveOneHeaderNavigationControl renders every signed-in
// full-page route and checks that it has exactly one of the home button or the
// back arrow, with the arrow pointing at the screen's parent.
func TestFullPageRoutesHaveOneHeaderNavigationControl(t *testing.T) {
	t.Parallel()

	app := openSandboxApp(t)
	client := app.client(t)
	seed := app.signInAsAda(t, client)
	ada, ok := seed.Person(sandbox.PersonaAda)
	require.True(t, ok)

	// A second group keeps GET / on the group list instead of redirecting to
	// the only group's week page.
	_, err := app.store.Create(t.Context(), ada.User.ID, "Second Group")
	require.NoError(t, err)

	groupWeek := fmt.Sprintf("/groups/%d/week", seed.SharedGroup.ID)
	slipPath := fmt.Sprintf("/slips/%d", seed.Slip.ID)
	slipPick := fmt.Sprintf("/slips/%d/pick", seed.Slip.ID)
	memberPath := fmt.Sprintf("/record/members/%d", ada.User.ID)

	tests := []struct {
		name          string
		pattern       string
		path          string
		parent        string
		wantStatus    int
		wantTrailSkip bool
	}{
		{name: "home", pattern: "/{$}", path: "/", wantStatus: http.StatusOK},
		{
			name: "group week", pattern: "/groups/{id}/week", path: groupWeek,
			wantStatus: http.StatusOK,
		},
		{name: "live", pattern: "/live", path: "/live", wantStatus: http.StatusOK},
		{
			name: "pickem", pattern: "/pickem", path: "/pickem",
			parent: groupWeek, wantStatus: http.StatusOK,
		},
		{name: "build", pattern: "/build", path: "/build", wantStatus: http.StatusOK},
		{
			name: "record", pattern: "/record", path: "/record",
			parent: groupWeek, wantStatus: http.StatusOK,
		},
		{
			name: "join", pattern: "/join/{token}",
			path: "/join/" + seed.SharedGroup.InviteToken, wantStatus: http.StatusOK,
		},
		{
			name: "docs hub", pattern: "/docs", path: "/docs", parent: "/",
			wantStatus: http.StatusOK,
		},
		{
			name: "glossary", pattern: "/docs/glossary", path: "/docs/glossary",
			parent: "/docs", wantStatus: http.StatusOK,
		},
		{
			name: "grading guide", pattern: "/docs/grading", path: "/docs/grading",
			parent: "/docs", wantStatus: http.StatusOK,
		},
		{
			name: "market eval", pattern: "/docs/market-eval", path: "/docs/market-eval",
			parent: "/docs", wantStatus: http.StatusOK,
		},
		{
			name: "analyzer guide alias", pattern: "/analyzer/guide", path: "/analyzer/guide",
			parent: "/docs", wantStatus: http.StatusOK,
		},
		{
			name: "record member", pattern: "/record/members/{id}",
			path: memberPath + "?season=2026", parent: "/record?season=2026",
			wantStatus: http.StatusOK,
		},
		{
			name: "recap", pattern: "/recap", path: "/recap", parent: "/record",
			wantStatus: http.StatusOK,
		},
		{name: "profile", pattern: "/me", path: "/me", parent: "/", wantStatus: http.StatusOK},
		{name: "bankroll", pattern: "/bankroll", path: "/bankroll", parent: "/", wantStatus: http.StatusOK},
		{
			name: "groups", pattern: "/groups", path: "/groups", parent: "/",
			wantStatus: http.StatusOK,
		},
		{
			name: "new slip", pattern: "/slips/new", path: "/slips/new",
			parent: groupWeek, wantStatus: http.StatusOK, wantTrailSkip: true,
		},
		{
			name: "slip", pattern: "/slips/{id}", path: slipPath,
			parent: groupWeek, wantStatus: http.StatusOK,
		},
		{
			name: "manage slip", pattern: "/slips/{id}/manage", path: slipPath + "/manage",
			parent: slipPath, wantStatus: http.StatusOK,
		},
		{
			name: "pick board", pattern: "/slips/{id}/pick", path: slipPick,
			parent: slipPath, wantStatus: http.StatusOK,
		},
		{
			name: "signals", pattern: "/slips/{id}/pick/signals", path: slipPick + "/signals",
			parent: slipPick, wantStatus: http.StatusOK,
		},
		{
			name: "slip player", pattern: "/slips/{id}/pick/players/{playerID}",
			path:       slipPick + "/players/3915511",
			parent:     slipPick + "?game=" + sandbox.FeaturedGameID,
			wantStatus: http.StatusOK,
		},
		{
			name: "standalone player", pattern: "/players/{playerID}",
			path: "/players/3915511", parent: "/build", wantStatus: http.StatusOK,
		},
		{
			name: "bet research", pattern: "/build/bet", path: "/build/bet",
			parent: "/build", wantStatus: http.StatusNotFound,
		},
		{
			name: "sandbox", pattern: "/dev/sandbox", path: "/dev/sandbox",
			parent: "/", wantStatus: http.StatusOK,
		},
		{
			name: "docs outside from", pattern: "/docs",
			path: "/docs?from=https://evil.example/phish", parent: "/",
			wantStatus: http.StatusOK,
		},
		{
			name: "docs page outside from", pattern: "/docs/glossary",
			path: "/docs/glossary?from=//evil.example/phish", parent: "/docs",
			wantStatus: http.StatusOK,
		},
		{
			name: "bet outside from", pattern: "/build/bet",
			path: "/build/bet?from=https://evil.example/phish", parent: "/build",
			wantStatus: http.StatusNotFound,
		},
		{
			name: "player outside return", pattern: "/players/{playerID}",
			path: "/players/3915511?return=//evil.example/phish", parent: "/build",
			wantStatus: http.StatusOK,
		},
	}

	seenPatterns := make(map[string]bool, len(tests))
	for _, test := range tests {
		seenPatterns[test.pattern] = true
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			response := app.request(t, client, http.MethodGet, test.path, nil, false)
			require.Equal(t, test.wantStatus, response.status, response.body)
			assert.NotContains(t, response.body, "evil.example")

			body := response.body
			assert.Equal(t, 1, strings.Count(body, "data-app-header"), "signed-in full page renders one app header")
			if test.wantTrailSkip {
				assert.Equal(t, 1, strings.Count(body, "data-trail-skip"), "new slip form skips the trail")
			} else {
				assert.NotContains(t, body, "data-trail-skip", "only the new slip form skips the trail")
			}
			home := strings.Count(body, `aria-label="Home"`)
			back := strings.Count(body, "data-back")
			if test.parent == "" {
				assert.Equal(t, 1, home, "main screen renders the home button")
				assert.Equal(t, 0, back, "main screen has no back arrow")
				return
			}

			assert.Equal(t, 0, home, "inner screen replaces the home button")
			backLinks := routeBackAnchorPattern.FindAllStringSubmatch(body, -1)
			require.Len(t, backLinks, 1, "inner screen renders one back arrow")
			assert.Equal(t, test.parent, html.UnescapeString(backLinks[0][1]))
		})
	}

	registered := registeredGETPatterns(t)
	for pattern := range registered {
		if seenPatterns[pattern] || nonPageGETRoutes[pattern] {
			continue
		}
		t.Errorf("GET %s is missing from the full-page route table", pattern)
	}
	for pattern := range seenPatterns {
		assert.Truef(t, registered[pattern], "route table pattern %q is not registered", pattern)
	}
}

// registeredGETPatterns collects the GET patterns registered by the app
// handlers. Public and health routes sit outside these files.
func registeredGETPatterns(t *testing.T) map[string]bool {
	t.Helper()

	webFiles, err := filepath.Glob(filepath.Join("..", "..", "internal", "web", "*.go"))
	require.NoError(t, err)
	files := make([]string, 0, len(webFiles)+2)
	for _, path := range webFiles {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		files = append(files, path)
	}
	files = append(
		files,
		filepath.Join("..", "..", "internal", "groups", "handlers.go"),
		"sandbox.go",
	)

	patterns := make(map[string]bool)
	for _, path := range files {
		source, err := os.ReadFile(path) //nolint:gosec // paths are fixed test inputs.
		require.NoError(t, err)
		for _, match := range registeredGETPattern.FindAllStringSubmatch(string(source), -1) {
			patterns[match[1]] = true
		}
	}
	require.NotEmpty(t, patterns)
	return patterns
}

// nonPageGETRoutes are GET patterns that answer a redirect, partial, stream,
// JSON, asset, or form sheet rather than a signed-in full page.
var nonPageGETRoutes = map[string]bool{
	"/static/{path...}":                        true,
	"/analyzer/results":                        true,
	"/bankroll/badge":                          true,
	"/bets/add-sheet":                          true,
	"/dev/sandbox/drawer":                      true,
	"/dev/sandbox/info":                        true,
	"/dev/sandbox/phone":                       true,
	"/docs/evals":                              true,
	"/docs/terms.json":                         true,
	"/games":                                   true,
	"/games/{id}/props":                        true,
	"/groups/{id}/record":                      true,
	"/groups/{id}/schedules":                   true,
	"/legs/{id}/edit":                          true,
	"/legs/{id}/reasoning":                     true,
	"/live/events":                             true,
	"/live/panel":                              true,
	"/record/members/{id}/parts/{part}":        true,
	"/record/parts/{part}":                     true,
	"/search/results":                          true,
	"/build/bet/preview":                       true,
	"/build/games/{id}":                        true,
	"/build/legs/{id}/preview":                 true,
	"/build/players/{espnID}":                  true,
	"/slips/{id}/activity":                     true,
	"/slips/{id}/events":                       true,
	"/slips/{id}/export":                       true,
	"/slips/{id}/highlights":                   true,
	"/slips/{id}/panel":                        true,
	"/slips/{id}/pairs":                        true,
	"/slips/{id}/pick/detail":                  true,
	"/slips/{id}/pick/dock":                    true,
	"/slips/{id}/pick/players/{playerID}/body": true,
	"/slips/{id}/pick/results":                 true,
	"/slips/{id}/pick/shelf":                   true,
	"/slips/{id}/pick/signals/list":            true,
	"/slips/{id}/pick/slate":                   true,
	"/slips/{id}/pick/swap":                    true,
	"/slips/{id}/share-card":                   true,
	"/slips/{id}/tray":                         true,
	"/slips/{id}/wagers/me":                    true,
	"/slips/draft":                             true,
	"/slips/new/games":                         true,
}
