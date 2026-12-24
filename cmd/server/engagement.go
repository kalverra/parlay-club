package main

import (
	"context"
	"net/http"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

// trackPageViews logs one stateless "page view" line for each signed-in
// full-page GET that renders a named screen. Unlike the old in-memory visitor
// map, nothing is remembered between requests, so restarts and extra devices
// cannot inflate counts; readers count distinct user_id values.
func trackPageViews(
	logger zerolog.Logger,
	userFrom func(context.Context) (db.User, bool),
) func(http.Handler) http.Handler {
	if userFrom == nil {
		userFrom = auth.UserFrom
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := userFrom(r.Context())
			if !ok || !isFullPageGet(r) {
				next.ServeHTTP(w, r)
				return
			}

			timings := webui.PhaseTimingsFrom(r.Context())
			if timings == nil {
				var ctx context.Context
				ctx, timings = webui.WithPhaseTimings(r.Context())
				r = r.WithContext(ctx)
			}
			recorder := &pageViewResponseWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(recorder, r)

			if recorder.status < http.StatusOK || recorder.status >= http.StatusMultipleChoices {
				return
			}
			screen, ok := webui.ScreenName(timings.Route())
			if !ok {
				return
			}
			logger.Info().
				Int64("user_id", user.ID).
				Str("person", webui.PersonLabel(user)).
				Str("screen", screen).
				Msg("page view")
		})
	}
}

// pageViewResponseWriter remembers the status so redirects and error pages do
// not count as rendered screens.
type pageViewResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *pageViewResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *pageViewResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *pageViewResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
