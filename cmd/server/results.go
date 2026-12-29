package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/reminders"
)

// resultsAttemptTimeout bounds one results attempt request. It leaves time
// after the refresh method's 60-second budget for the pending recheck and next
// enqueue.
const resultsAttemptTimeout = 75 * time.Second

// resultsRunner runs one results check attempt. *reminders.Service satisfies
// it.
type resultsRunner interface {
	RunResults(ctx context.Context, kickoff time.Time, attempt int) (reminders.ResultsReport, error)
	ResultsEnabled() bool
}

// newResultsHandler serves POST /internal/results?kickoff=&attempt= with the
// reminder handler's fail-closed bearer auth.
func newResultsHandler(
	stopCtx context.Context,
	token string,
	sandbox bool,
	runner resultsRunner,
	logger zerolog.Logger,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		if !validBearerToken(r.Header.Get("Authorization"), token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		if sandbox || runner == nil || !runner.ResultsEnabled() {
			http.Error(w, "results checks are disabled", http.StatusServiceUnavailable)
			return
		}

		kickoffUnix, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("kickoff")), 10, 64)
		if err != nil || kickoffUnix <= 0 {
			http.Error(w, "kickoff must be a unix timestamp", http.StatusBadRequest)
			return
		}
		attempt, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("attempt")))
		if err != nil {
			http.Error(
				w,
				fmt.Sprintf("attempt must be between 1 and %d", reminders.ResultsMaxAttempts),
				http.StatusBadRequest,
			)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), resultsAttemptTimeout)
		defer cancel()
		if stopCtx != nil {
			unregister := context.AfterFunc(stopCtx, cancel)
			defer unregister()
		}

		kickoff := time.Unix(kickoffUnix, 0).UTC()
		report, err := runner.RunResults(ctx, kickoff, attempt)
		if errors.Is(err, reminders.ErrBadResultsTask) {
			http.Error(
				w,
				fmt.Sprintf("attempt must be between 1 and %d", reminders.ResultsMaxAttempts),
				http.StatusBadRequest,
			)
			return
		}
		if err != nil {
			logger.Error().
				Err(err).
				Time("kickoff", kickoff).
				Int("attempt", attempt).
				Msg("results: run")
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, report)
	})
}
