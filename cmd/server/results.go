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

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/reminders"
)

// resultsAttemptTimeout bounds one results attempt request. It leaves time
// after the refresh method's 60-second budget for the pending recheck and next
// enqueue.
const resultsAttemptTimeout = 75 * time.Second

// resultsRefresher syncs scores and grades one kickoff. *refresh.Service
// satisfies it.
type resultsRefresher interface {
	SyncResults(ctx context.Context, kickoff time.Time) error
}

type resultsAttemptConfig struct {
	store     *db.Store
	refresher resultsRefresher
	scheduler reminders.ResultsScheduler
	now       func() time.Time
	logger    zerolog.Logger
}

// resultsAttemptRunner runs one results check attempt and queues the next one
// while legs are still pending.
type resultsAttemptRunner struct {
	store     *db.Store
	refresher resultsRefresher
	scheduler reminders.ResultsScheduler
	now       func() time.Time
	logger    zerolog.Logger
}

func newResultsAttemptRunner(cfg resultsAttemptConfig) *resultsAttemptRunner {
	now := cfg.now
	if now == nil {
		now = time.Now
	}
	return &resultsAttemptRunner{
		store:     cfg.store,
		refresher: cfg.refresher,
		scheduler: cfg.scheduler,
		now:       now,
		logger:    cfg.logger,
	}
}

// resultsAttemptReport says what one attempt did.
type resultsAttemptReport struct {
	Attempt     int  `json:"attempt"`
	Pending     bool `json:"pending"`
	NextAttempt int  `json:"next_attempt,omitempty"`
	GaveUp      bool `json:"gave_up,omitempty"`
}

// Run checks for pending legs on games at kickoff, refreshes and grades them
// while any remain, and queues the next attempt until none remain or the
// attempt limit is reached. No pending legs means no refresh call at all.
func (r *resultsAttemptRunner) Run(
	ctx context.Context,
	kickoff time.Time,
	attempt int,
) (resultsAttemptReport, error) {
	report := resultsAttemptReport{Attempt: attempt}
	if attempt < 1 || attempt > reminders.ResultsMaxAttempts {
		return report, fmt.Errorf("attempt %d is outside 1..%d", attempt, reminders.ResultsMaxAttempts)
	}

	pending, err := r.store.HasPendingLegsForKickoff(ctx, kickoff)
	if err != nil {
		return report, fmt.Errorf("check pending legs: %w", err)
	}
	if !pending {
		return report, nil
	}
	report.Pending = true

	if r.refresher == nil {
		return report, errors.New("results refresh is not configured")
	}
	if err := r.refresher.SyncResults(ctx, kickoff); err != nil {
		// A refresh failure still leaves pending legs worth retrying on the
		// chain; only database and enqueue failures return 500.
		r.logger.Warn().
			Err(err).
			Time("kickoff", kickoff).
			Int("attempt", attempt).
			Msg("results: refresh failed; rechecking pending legs")
	}

	pending, err = r.store.HasPendingLegsForKickoff(ctx, kickoff)
	if err != nil {
		return report, fmt.Errorf("recheck pending legs: %w", err)
	}
	report.Pending = pending
	if !pending {
		return report, nil
	}

	if attempt >= reminders.ResultsMaxAttempts {
		report.GaveUp = true
		r.logger.Warn().
			Time("kickoff", kickoff).
			Int("attempt", attempt).
			Msg("results: gave up with legs still pending")
		return report, nil
	}
	if r.scheduler == nil {
		return report, errors.New("results scheduler is not configured")
	}

	next := attempt + 1
	at := r.now().Add(reminders.ResultsRetryDelay)
	err = r.scheduler.EnqueueResults(ctx, kickoff, next, at)
	if err != nil && !errors.Is(err, reminders.ErrAlreadyExists) {
		return report, fmt.Errorf("enqueue results attempt %d: %w", next, err)
	}
	report.NextAttempt = next
	return report, nil
}

// resultsRunner runs one results check attempt. *resultsAttemptRunner
// satisfies it.
type resultsRunner interface {
	Run(ctx context.Context, kickoff time.Time, attempt int) (resultsAttemptReport, error)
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
		if sandbox || runner == nil {
			http.Error(w, "results checks are disabled", http.StatusServiceUnavailable)
			return
		}

		kickoffUnix, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("kickoff")), 10, 64)
		if err != nil || kickoffUnix <= 0 {
			http.Error(w, "kickoff must be a unix timestamp", http.StatusBadRequest)
			return
		}
		attempt, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("attempt")))
		if err != nil || attempt < 1 || attempt > reminders.ResultsMaxAttempts {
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
		report, err := runner.Run(ctx, kickoff, attempt)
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
