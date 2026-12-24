package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/kalverra/parlay-club/internal/db"
)

// screenNames maps each full-page signed-in route pattern to the short screen
// name written to engagement logs and metric labels. It is the only copy of
// the route list: the browser sends a raw pathname, the server resolves it
// through the router and this table, and the digest reads names from logs.
var screenNames = map[string]string{
	"/":                                   "Groups",
	"/groups":                             "Group settings",
	"/join/{token}":                       "Join group",
	"/groups/{id}/week":                   "This week",
	"/live":                               "Live",
	"/pickem":                             "Pick-Em",
	"/research":                           "Research",
	"/research/bet":                       "Bet research",
	"/players/{playerID}":                 "Player research",
	"/slips/{id}/pick/players/{playerID}": "Player lines",
	"/record":                             "Record Book",
	"/record/members/{id}":                "Member record",
	"/recap":                              "Weekly Recap",
	"/docs":                               "Docs",
	"/docs/glossary":                      "Glossary",
	"/docs/grading":                       "Grading & Rules",
	"/analyzer/guide":                     "Grading & Rules",
	"/docs/market-eval":                   "Market-Wide Eval",
	"/me":                                 "Profile",
	"/slips/new":                          "New slip",
	"/slips/{id}":                         "Slip",
	"/slips/{id}/manage":                  "Manage slip",
	"/slips/{id}/pick":                    "Pick board",
	"/dev/sandbox":                        "Sandbox",
}

// screenRouter resolves a browser pathname with Go's ServeMux precedence, so
// literal screens such as /slips/new win over patterns like /slips/{id}.
var screenRouter = newScreenRouter()

// newScreenRouter builds a method-aware mux from the screen table. Every
// handler is the not-found handler because only the matched pattern matters.
func newScreenRouter() *http.ServeMux {
	mux := http.NewServeMux()
	for pattern := range screenNames {
		route := pattern
		if route == "/" {
			route = "/{$}"
		}
		mux.Handle("GET "+route, http.NotFoundHandler())
	}
	return mux
}

// ScreenName returns the short name for a matched route pattern, accepting the
// method-prefixed pattern ServeMux records and the "/{$}" root form.
func ScreenName(pattern string) (string, bool) {
	pattern = routePatternPath(pattern)
	name, ok := screenNames[pattern]
	return name, ok
}

// ScreenNameForPath resolves a raw pathname through the screen router. Unknown
// paths and partial-only routes report false.
func ScreenNameForPath(rawPath string) (string, bool) {
	if rawPath == "" || !strings.HasPrefix(rawPath, "/") || strings.ContainsAny(rawPath, "?#") {
		return "", false
	}
	req := &http.Request{Method: http.MethodGet, URL: &url.URL{Path: rawPath}}
	_, pattern := screenRouter.Handler(req)
	if pattern == "" {
		return "", false
	}
	return ScreenName(pattern)
}

// routePatternPath strips a ServeMux method prefix and normalizes the exact
// root pattern to "/".
func routePatternPath(pattern string) string {
	if _, rest, ok := strings.Cut(pattern, " "); ok && strings.HasPrefix(rest, "/") {
		pattern = rest
	}
	if pattern == "/{$}" {
		return "/"
	}
	return pattern
}

// PersonLabel returns the short label used in engagement logs: the first name
// and last initial ("Adam H."), a one-word name unchanged, or "Member N" when
// the name is blank or looks like an email. The account number stays separate
// so two people with the same label never merge.
func PersonLabel(user db.User) string {
	name := strings.TrimSpace(user.Name)
	if name == "" || strings.Contains(name, "@") {
		return fmt.Sprintf("Member %d", user.ID)
	}
	parts := strings.Fields(name)
	if len(parts) == 1 {
		return parts[0]
	}
	last := []rune(parts[len(parts)-1])
	return parts[0] + " " + string(unicode.ToUpper(last[0])) + "."
}
