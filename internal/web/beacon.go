package web

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

// decodeBeacon reads one browser beacon into target and answers 400 when it
// cannot. It requires the beacon's own Content-Type, because sendBeacon sends a
// Blob's type and a form post must not land here. The body must be one strict
// JSON object: unknown fields, trailing documents, and bodies over maxBytes are
// all refused.
func decodeBeacon(w http.ResponseWriter, r *http.Request, maxBytes int64, target any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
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

// beaconSignedOut answers a signed-out beacon the way RequireUser does, so the
// browser navigates to sign-in instead of swapping an empty body.
func beaconSignedOut(w http.ResponseWriter, r *http.Request) {
	if strings.EqualFold(r.Header.Get("Hx-Request"), "true") {
		w.Header().Set("Hx-Redirect", "/login")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}
