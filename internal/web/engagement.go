package web

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"github.com/kalverra/parlay-club/internal/db"
)

const (
	// engagementVersion is the payload schema the browser writes.
	engagementVersion = 1
	// maxEngagementBodyBytes caps one engagement beacon. The browser sends a
	// pathname, one duration, and a short list of named taps.
	maxEngagementBodyBytes = 4 << 10
	// maxEngagementActiveMS bounds the active time one beacon may claim. The
	// browser flushes every five active minutes, so ten leaves room for a slow
	// timer without letting a stale tab invent hours.
	maxEngagementActiveMS = 10 * 60 * 1000
	// maxEngagementDistinctTaps is the number of named controls one beacon may
	// carry.
	maxEngagementDistinctTaps = 40
	// maxEngagementTapCount bounds each control's count in one beacon.
	maxEngagementTapCount = 200
)

// engagementTapNames is the fixed allowlist of button and control names a
// template may mark with data-track. Names use lowercase words and hyphens and
// never carry page data, so metric labels stay bounded and cannot leak a
// person's leg, game, or slip.
var engagementTapNames = map[string]bool{
	"add-all-legs":               true,
	"add-bet":                    true,
	"add-leg":                    true,
	"add-quick-leg":              true,
	"add-to-draft":               true,
	"add-to-slip":                true,
	"bankroll-add-entry":         true,
	"bankroll-base-unit-preset":  true,
	"bankroll-delete-entry":      true,
	"bankroll-save-settings":     true,
	"bankroll-set-balance":       true,
	"bankroll-update-entry":      true,
	"bankroll-use-suggested":     true,
	"boost-goal-apply":           true,
	"boost-goal-clear":           true,
	"boost-goal-preset":          true,
	"boost-goal-toggle":          true,
	"boost-preset":               true,
	"book-preset":                true,
	"cancel-pickem-slip":         true,
	"chart-toggle-leg":           true,
	"clear-reasoning":            true,
	"clear-wager":                true,
	"close-bet-add-dialog":       true,
	"close-dialog":               true,
	"close-dock":                 true,
	"close-leg-sheet":            true,
	"close-pickem-slip":          true,
	"close-search":               true,
	"close-share-sheet":          true,
	"close-swap-sheet":           true,
	"close-tag-explain":          true,
	"commit-draft-lock":          true,
	"copy-invite":                true,
	"copy-slip-text":             true,
	"create-group":               true,
	"create-pickem-slip":         true,
	"create-slip":                true,
	"cycle-theme":                true,
	"delete-leg":                 true,
	"delete-schedule":            true,
	"delete-slip":                true,
	"dev-sign-in":                true,
	"discard-draft":              true,
	"dock-toggle":                true,
	"docs-search":                true,
	"edit-leg":                   true,
	"grade-leg":                  true,
	"highlight-legs":             true,
	"highlight-risk":             true,
	"join-group":                 true,
	"join-slip":                  true,
	"leave-group":                true,
	"live-filter-alive":          true,
	"live-leg-research":          true,
	"live-resume":                true,
	"load-player-props":          true,
	"load-props":                 true,
	"lock-slip":                  true,
	"logout":                     true,
	"mark-placed":                true,
	"open-pickem-slip":           true,
	"open-sandbox":               true,
	"open-search":                true,
	"open-tag-explain":           true,
	"open-tray":                  true,
	"open-wager":                 true,
	"pick-option":                true,
	"pickem-away":                true,
	"pickem-home":                true,
	"play-marker":                true,
	"preview-stake":              true,
	"profile-push-off":           true,
	"profile-push-on":            true,
	"profile-push-test":          true,
	"push-prompt-dismiss":        true,
	"push-prompt-on":             true,
	"record-retry":               true,
	"record-season-go":           true,
	"recap-week-go":              true,
	"refresh-live":               true,
	"refresh-odds":               true,
	"reasoning-open":             true,
	"research-bar-inspect":       true,
	"research-books-toggle":      true,
	"research-epa-view-toggle":   true,
	"research-overlay-toggle":    true,
	"research-team-chart-toggle": true,
	"research-window-toggle":     true,
	"remove-pick":                true,
	"reopen-slip":                true,
	"reset-invite":               true,
	"reset-sandbox":              true,
	"sandbox-persona":            true,
	"sandbox-phone-scale":        true,
	"sandbox-reminders":          true,
	"sandbox-stage":              true,
	"reasoning-step":             true,
	"save-match":                 true,
	"save-profile":               true,
	"save-reasoning":             true,
	"save-schedule":              true,
	"save-slip-name":             true,
	"save-slip-pitch":            true,
	"save-slip-settings":         true,
	"save-wager":                 true,
	"search-add-leg":             true,
	"share-copy-link":            true,
	"share-nudge":                true,
	"share-open":                 true,
	"share-recap":                true,
	"share-screenshot":           true,
	"slate-shortcut":             true,
	"slip-mode-coop":             true,
	"slip-mode-once":             true,
	"slip-mode-recurring":        true,
	"slip-mode-versus":           true,
	"quick-pick-add":             true,
	"swap-out":                   true,
	"swap-pick":                  true,
	"switch-group":               true,
	"sync-line":                  true,
	"term-back":                  true,
	"term-close":                 true,
	"toggle-member-active":       true,
	"toggle-notification":        true,
	"toggle-ready":               true,
	"toggle-research":            true,
	"toggle-schedule":            true,
	"versus-preset":              true,
	"vote-down":                  true,
	"vote-up":                    true,
}

// engagementPayload is one browser active-time and tap report. Pointers mark
// required numeric fields so a missing field is refused rather than read as
// zero.
type engagementPayload struct {
	Version  *float64       `json:"v"`
	Path     string         `json:"path"`
	ActiveMS *float64       `json:"active_ms"`
	Taps     map[string]int `json:"taps"`
}

// engagementHandlers serves the signed-in engagement beacon. Like the client
// timing beacon it only writes structured logs, reads no store, and changes no
// application state. It rechecks the signed-in user itself so a remount outside
// RequireUser still fails closed.
type engagementHandlers struct {
	deps Dependencies
}

// Routes mounts the engagement beacon.
func (h *engagementHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /engagement", h.record)
}

// record validates one beacon and writes its screen time and tap log lines. A
// bad beacon answers 400 and logs nothing; a valid one answers 204 without a
// body.
func (h *engagementHandlers) record(w http.ResponseWriter, r *http.Request) {
	if h.deps.UserFrom == nil {
		beaconSignedOut(w, r)
		return
	}
	user, ok := h.deps.UserFrom(r.Context())
	if !ok {
		beaconSignedOut(w, r)
		return
	}

	var payload engagementPayload
	if !decodeBeacon(w, r, maxEngagementBodyBytes, &payload) {
		return
	}
	if !payload.valid() {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	screen, ok := ScreenNameForPath(payload.Path)
	if !ok {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	person := PersonLabel(user)
	if payload.ActiveMS != nil && *payload.ActiveMS > 0 {
		h.deps.Logger.Info().
			Int64("user_id", user.ID).
			Str("person", person).
			Str("screen", screen).
			Float64("active_s", *payload.ActiveMS/1000).
			Msg("screen time")
	}
	for _, action := range sortedTapNames(payload.Taps) {
		h.deps.Logger.Info().
			Int64("user_id", user.ID).
			Str("person", person).
			Str("screen", screen).
			Str("action", action).
			Int("count", payload.Taps[action]).
			Msg("button tap")
	}

	w.WriteHeader(http.StatusNoContent)
}

// valid reports whether the payload fits the fixed shape and bounds.
func (p engagementPayload) valid() bool {
	if p.Version == nil || *p.Version != engagementVersion {
		return false
	}
	if p.ActiveMS == nil || !validEngagementActiveMS(*p.ActiveMS) {
		return false
	}
	if len(p.Taps) > maxEngagementDistinctTaps {
		return false
	}
	for name, count := range p.Taps {
		if !engagementTapNames[name] || count < 1 || count > maxEngagementTapCount {
			return false
		}
	}
	return true
}

// validEngagementActiveMS bounds active time to a finite, nonnegative duration
// one beacon may claim.
func validEngagementActiveMS(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) &&
		value >= 0 && value <= maxEngagementActiveMS
}

// sortedTapNames returns the payload's actions in a stable order so one beacon
// always writes the same log lines in the same order.
func sortedTapNames(taps map[string]int) []string {
	names := make([]string, 0, len(taps))
	for name := range taps {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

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
	"/build":                              "Build",
	"/build/bet":                          "Bet research",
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
	"/bankroll":                           "Bankroll",
	"/slips/new":                          "New slip",
	"/slips/{id}":                         "Slip",
	"/slips/{id}/manage":                  "Manage slip",
	"/slips/{id}/pick":                    "Pick board",
	"/slips/{id}/pick/signals":            "Signals",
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
