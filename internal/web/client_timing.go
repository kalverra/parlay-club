package web

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strings"
)

const (
	// maxClientTimingBodyBytes caps a beacon. The browser sends a dozen short
	// numbers and a canonical route label, so this leaves a wide margin and
	// nothing for a raw URL or element text.
	maxClientTimingBodyBytes = 4 << 10
	// maxClientTimingMillis is the browser's own ceiling. A tap that took
	// longer than two minutes is a page left open, not a slow request.
	maxClientTimingMillis = 120 * 1000
	// clientTimingVersion is the payload schema the browser writes.
	clientTimingVersion = 1
)

// clientTimingRoutes is the canonical route allowlist shared with
// web/static/app.js. The browser reduces a path to one of these labels before
// it sends anything, and the handler rejects anything else so neither a log nor
// a metric label can grow unbounded or carry a raw object ID.
var clientTimingRoutes = map[string]bool{
	"/":                             true,
	"/groups/{id}/week":             true,
	"/record":                       true,
	"/record/members/{id}":          true,
	"/research":                     true,
	"/games":                        true,
	"/games/{id}/props":             true,
	"/players/{id}":                 true,
	"/slips/new":                    true,
	"/slips/new/games":              true,
	"/slips/{id}":                   true,
	"/slips/{id}/pick":              true,
	"/slips/{id}/pick/results":      true,
	"/slips/{id}/pick/slate":        true,
	"/slips/{id}/pick/detail":       true,
	"/slips/{id}/pick/swap":         true,
	"/slips/{id}/pick/dock":         true,
	"/slips/{id}/pick/players/{id}": true,
	"/slips/{id}/tray":              true,
	"/slips/{id}/panel":             true,
	"/slips/{id}/highlights":        true,
	"/slips/{id}/export":            true,
	"/slips/{id}/activity":          true,
	"/slips/{id}/share-card":        true,
	"/slips/{id}/wagers/me":         true,
}

// clientTimingBases maps each interaction kind to the milestones it may name.
// An HTMX tap ends at the swap's paint; a full-page tap ends at FCP, or at DOM
// content loaded when the browser has no paint entry. Keeping the map paired
// with the kind stops a sample from claiming a milestone it never measured.
var clientTimingBases = map[string]map[string]bool{
	"htmx":       {"swap-paint": true},
	"navigation": {"fcp": true, "dcl": true},
}

// clientTimingSample is one browser tap as the beacon decodes it. Every
// measurement is a pointer so an absent phase is omitted from the log rather
// than written as a zero the digest would read as real.
type clientTimingSample struct {
	Version            *float64 `json:"v"`
	Kind               string   `json:"kind"`
	Route              string   `json:"route"`
	Basis              string   `json:"basis"`
	DurationMS         *float64 `json:"duration_ms"`
	RequestMS          *float64 `json:"request_ms"`
	ResponseStartMS    *float64 `json:"response_start_ms"`
	ResponseDownloadMS *float64 `json:"response_download_ms"`
	DOMContentLoadedMS *float64 `json:"dom_content_loaded_ms"`
	LoadMS             *float64 `json:"load_ms"`
	FCPMS              *float64 `json:"fcp_ms"`
}

// measurements pairs each optional phase with its log field name, in a fixed
// order so one sample always writes the same fields in the same shape.
func (s clientTimingSample) measurements() []struct {
	name  string
	value *float64
} {
	return []struct {
		name  string
		value *float64
	}{
		{"request_ms", s.RequestMS},
		{"response_start_ms", s.ResponseStartMS},
		{"response_download_ms", s.ResponseDownloadMS},
		{"dom_content_loaded_ms", s.DOMContentLoadedMS},
		{"load_ms", s.LoadMS},
		{"fcp_ms", s.FCPMS},
	}
}

// clientTimingHandlers serves the bounded browser beacon. The route is
// observability only: it never reads the store and never changes application
// state. It still sits behind RequireUser and Scope like every other app route,
// and rechecks the user itself so a future remount outside that chain fails
// closed.
type clientTimingHandlers struct {
	deps Dependencies
}

// Routes mounts the beacon.
func (h *clientTimingHandlers) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /client-timing", h.record)
}

// record validates one sample and writes it as a structured log line. A bad
// sample answers 400 and logs nothing; a valid one answers 204 without a body.
// Telemetry failures stay invisible to the person either way.
func (h *clientTimingHandlers) record(w http.ResponseWriter, r *http.Request) {
	if h.deps.UserFrom == nil {
		h.signIn(w, r)
		return
	}
	if _, ok := h.deps.UserFrom(r.Context()); !ok {
		h.signIn(w, r)
		return
	}

	if !clientTimingIsJSON(w, r) {
		return
	}
	var sample clientTimingSample
	if !decodeClientTiming(w, r, &sample) {
		return
	}
	if !sample.valid() {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	event := h.deps.Logger.Info().
		Str("kind", sample.Kind).
		Str("route", sample.Route).
		Str("basis", sample.Basis).
		Float64("duration_ms", *sample.DurationMS)
	for _, measurement := range sample.measurements() {
		if measurement.value != nil {
			event = event.Float64(measurement.name, *measurement.value)
		}
	}
	// The log names the canonical route, not the user, the tab, or the URL the
	// person happened to be on.
	event.Msg("client timing")

	w.WriteHeader(http.StatusNoContent)
}

// valid reports whether the sample is one this app could have produced. Absent
// optional phases are fine; an unknown or missing required field is not.
func (s clientTimingSample) valid() bool {
	if s.Version == nil || *s.Version != clientTimingVersion {
		return false
	}
	bases, knownKind := clientTimingBases[s.Kind]
	if !knownKind {
		return false
	}
	if !bases[s.Basis] {
		return false
	}
	if !clientTimingRoutes[s.Route] {
		return false
	}
	if s.DurationMS == nil || !validClientTimingMillis(*s.DurationMS) {
		return false
	}
	for _, measurement := range s.measurements() {
		if measurement.value != nil && !validClientTimingMillis(*measurement.value) {
			return false
		}
	}
	return true
}

// validClientTimingMillis bounds one measurement to a finite, nonnegative
// duration the browser could have observed.
func validClientTimingMillis(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= maxClientTimingMillis
}

// clientTimingIsJSON requires the beacon's own Content-Type. sendBeacon sends a
// Blob's type, so this stays cheap while refusing a form post that happened to
// land here.
func clientTimingIsJSON(w http.ResponseWriter, r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return false
	}
	return true
}

// decodeClientTiming reads one strict JSON object: unknown fields, trailing
// documents, and bodies over the cap are all refused.
func decodeClientTiming(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxClientTimingBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return false
	}
	return true
}

// signIn answers a signed-out beacon the way RequireUser does, so the browser
// navigates to sign-in instead of swapping an empty body.
func (h *clientTimingHandlers) signIn(w http.ResponseWriter, r *http.Request) {
	if strings.EqualFold(r.Header.Get("Hx-Request"), "true") {
		w.Header().Set("Hx-Redirect", "/login")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}
