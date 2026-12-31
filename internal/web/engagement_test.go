package web

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestPersonLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		user db.User
		want string
	}{
		{name: "two names", user: db.User{ID: 7, Name: "Adam Hamrick"}, want: "Adam H."},
		{name: "middle name", user: db.User{ID: 7, Name: "Adam Henry Hamrick"}, want: "Adam H."},
		{name: "extra spaces", user: db.User{ID: 7, Name: "  Adam   Hamrick  "}, want: "Adam H."},
		{name: "one word", user: db.User{ID: 7, Name: "Cher"}, want: "Cher"},
		{name: "blank", user: db.User{ID: 12, Name: ""}, want: "Member 12"},
		{name: "whitespace", user: db.User{ID: 12, Name: "   "}, want: "Member 12"},
		{name: "email shaped", user: db.User{ID: 12, Name: "adam@example.com"}, want: "Member 12"},
		{name: "cyrillic", user: db.User{ID: 9, Name: "Иван Петров"}, want: "Иван П."},
		{name: "greek", user: db.User{ID: 9, Name: "νίκος παπαδόπουλος"}, want: "νίκος Π."},
		{name: "one non-latin word", user: db.User{ID: 9, Name: "李"}, want: "李"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, PersonLabel(test.user))
		})
	}
}

func TestScreenName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		pattern string
		want    string
		ok      bool
	}{
		{pattern: "GET /slips/{id}/pick", want: "Pick board", ok: true},
		{pattern: "GET /{$}", want: "Groups", ok: true},
		{pattern: "/slips/{id}/pick", want: "Pick board", ok: true},
		{pattern: "GET /slips/{id}/pick/results", ok: false},
		{pattern: "POST /engagement", ok: false},
		{pattern: "", ok: false},
	}

	for _, test := range tests {
		t.Run(test.pattern, func(t *testing.T) {
			t.Parallel()

			got, ok := ScreenName(test.pattern)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestScreenNameForPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path string
		want string
	}{
		{path: "/", want: "Groups"},
		{path: "/groups", want: "Group settings"},
		{path: "/join/abc123", want: "Join group"},
		{path: "/groups/7/week", want: "This week"},
		{path: "/live", want: "Live"},
		{path: "/pickem", want: "Pick-Em"},
		{path: "/build", want: "Build"},
		{path: "/build", want: "Build"},
		{path: "/build/bet", want: "Bet research"},
		{path: "/players/abc123", want: "Player research"},
		{path: "/slips/42/pick/players/abc123", want: "Player lines"},
		{path: "/record", want: "Record Book"},
		{path: "/record/members/3", want: "Member record"},
		{path: "/recap", want: "Weekly Recap"},
		{path: "/docs", want: "Docs"},
		{path: "/docs/glossary", want: "Glossary"},
		{path: "/docs/grading", want: "Grading & Rules"},
		{path: "/analyzer/guide", want: "Grading & Rules"},
		{path: "/docs/market-eval", want: "Market-Wide Eval"},
		{path: "/me", want: "Profile"},
		{path: "/bankroll", want: "Bankroll"},
		{path: "/slips/new", want: "New slip"},
		{path: "/slips/42", want: "Slip"},
		{path: "/slips/42/manage", want: "Manage slip"},
		{path: "/slips/42/pick", want: "Pick board"},
		{path: "/slips/42/pick/signals", want: "Signals"},
		{path: "/dev/sandbox", want: "Sandbox"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()

			got, ok := ScreenNameForPath(test.path)
			require.True(t, ok, "path %q should resolve", test.path)
			assert.Equal(t, test.want, got)
		})
	}

	for _, path := range []string{
		"/slips/new/games",
		"/slips/42/pick/results",
		"/slips/42/panel",
		"/slips/42/pick/players/abc123/body",
		"/groups/7/schedules",
		"/docs/evals",
		"/games",
		"/live/events",
		"/nope",
		"",
		"slips/42",
		"/slips/42?q=secret",
	} {
		t.Run("unknown "+path, func(t *testing.T) {
			t.Parallel()

			_, ok := ScreenNameForPath(path)
			assert.False(t, ok, "path %q is not a screen", path)
		})
	}
}

// nonScreenRoutes lists signed-in GET routes that are not named screens:
// redirects, HTMX partials (some with a plain-visit full page), JSON, SSE
// streams, and static assets.
var nonScreenRoutes = map[string]string{
	"/docs/evals":                              "redirect to /docs/grading",
	"/docs/terms.json":                         "static term registry JSON",
	"/analyzer/results":                        "redirect to /docs/grading",
	"/games":                                   "redirect to the active group's week",
	"/groups/{id}/record":                      "redirect to /record",
	"/groups/{id}/schedules":                   "JSON schedule list",
	"/slips/draft":                             "redirect to solo draft pick board",
	"/slips/new/games":                         "HTMX partial",
	"/slips/{id}/pick/results":                 "HTMX partial",
	"/slips/{id}/pick/slate":                   "HTMX partial",
	"/slips/{id}/pick/detail":                  "HTMX partial",
	"/slips/{id}/pick/signals/list":            "HTMX partial",
	"/slips/{id}/pick/swap":                    "HTMX partial",
	"/slips/{id}/pick/dock":                    "HTMX partial",
	"/slips/{id}/pick/shelf":                   "HTMX partial",
	"/search/results":                          "HTMX partial",
	"/slips/{id}/tray":                         "HTMX partial",
	"/slips/{id}/panel":                        "HTMX partial",
	"/slips/{id}/pairs":                        "HTMX partial",
	"/slips/{id}/highlights":                   "HTMX partial",
	"/slips/{id}/share-card":                   "HTMX partial",
	"/slips/{id}/export":                       "HTMX partial",
	"/slips/{id}/wagers/me":                    "HTMX partial",
	"/slips/{id}/activity":                     "HTMX partial",
	"/slips/{id}/pick/players/{playerID}/body": "HTMX partial",
	"/legs/{id}/edit":                          "HTMX partial",
	"/legs/{id}/reasoning":                     "HTMX partial",
	"/slips/{id}/events":                       "SSE stream",
	"/games/{id}/props":                        "HTMX partial",
	"/build/bet/preview":                       "HTMX partial",
	"/build/legs/{id}/preview":                 "HTMX partial",
	"/build/games/{id}":                        "HTMX partial; plain GET renders the full game research page",
	"/build/players/{espnID}":                  "HTMX partial; plain GET renders the full player research page",
	"/bets/add-sheet":                          "HTMX partial",
	"/bankroll/badge":                          "HTMX partial",
	"/live/panel":                              "HTMX partial",
	"/live/events":                             "SSE stream",
	"/record/parts/{part}":                     "HTMX partial",
	"/record/members/{id}/parts/{part}":        "HTMX partial",
	"/dev/sandbox/drawer":                      "HTMX partial",
	"/dev/sandbox/info":                        "JSON sandbox state for the phone review tooling",
	"/dev/sandbox/phone":                       "bare phone preview shell around the app iframe",
	"/static/{path...}":                        "static asset handler",
}

// TestScreenTableCoversEverySignedInGETRoute scans the signed-in route
// registrations instead of keeping a second list. A new GET route fails until
// it is named as a screen or added to the non-screen list with a reason.
func TestScreenTableCoversEverySignedInGETRoute(t *testing.T) {
	t.Parallel()

	routes := scanSignedInGETRoutes(t)

	for route, location := range routes {
		if _, ok := screenNames[route]; ok {
			continue
		}
		if _, ok := nonScreenRoutes[route]; ok {
			continue
		}
		t.Errorf("GET %s (%s) is neither a named screen nor on the non-screen list", route, location)
	}
	for route := range screenNames {
		if _, ok := routes[route]; !ok {
			t.Errorf("screen route %q has no registered GET handler", route)
		}
	}
	for route := range nonScreenRoutes {
		if _, ok := routes[route]; !ok {
			t.Errorf("non-screen route %q has no registered GET handler", route)
		}
	}
	for route, reason := range nonScreenRoutes {
		assert.NotEmpty(t, reason, "non-screen route %q needs a reason", route)
	}
}

func scanSignedInGETRoutes(t *testing.T) map[string]string {
	t.Helper()

	files := make([]string, 0)
	addDir := func(dir string, skip map[string]bool) {
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			if skip[name] {
				continue
			}
			files = append(files, filepath.Join(dir, name))
		}
	}
	addDir(".", nil)
	addDir(filepath.Join("..", "groups"), nil)
	addDir(filepath.Join("..", "..", "cmd", "server"), map[string]bool{"main.go": true})

	routes := make(map[string]string)
	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, 0)
		require.NoError(t, err)

		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (selector.Sel.Name != "HandleFunc" && selector.Sel.Name != "Handle") {
				return true
			}
			if len(call.Args) == 0 {
				return true
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			raw, err := strconv.Unquote(literal.Value)
			if err != nil {
				return true
			}
			method, pattern, ok := strings.Cut(raw, " ")
			if !ok || method != http.MethodGet {
				return true
			}
			if pattern == "/{$}" {
				pattern = "/"
			}
			position := fset.Position(call.Pos())
			routes[pattern] = fmt.Sprintf("%s:%d", position.Filename, position.Line)
			return true
		})
	}
	require.NotEmpty(t, routes)
	return routes
}
