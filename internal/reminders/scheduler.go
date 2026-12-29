package reminders

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// ErrAlreadyExists reports that the scheduler already holds the named task.
// Enqueuing the same slip and start twice is not an error, so Sync records the
// row and moves on.
var ErrAlreadyExists = errors.New("reminder task already exists")

// ErrBadResultsTask reports a zero kickoff or an attempt outside 1..ResultsMaxAttempts.
var ErrBadResultsTask = errors.New("reminders: bad results task")

// Results check timing. The first check runs 3h15m after kickoff, then retries
// every 15 minutes up to 8 attempts.
const (
	// ResultsFirstDelay is how long after kickoff the first results check runs.
	ResultsFirstDelay = 3*time.Hour + 15*time.Minute
	// ResultsRetryDelay is the wait between results check attempts.
	ResultsRetryDelay = 15 * time.Minute
	// ResultsMaxAttempts caps one results check chain.
	ResultsMaxAttempts = 8
	// ResultsMaxHorizon is the furthest kickoff ahead that Sync schedules a
	// results check for. A later pass picks up further games.
	ResultsMaxHorizon = 7 * 24 * time.Hour
)

// Scheduler places one timed wake-up for a slip checkpoint or a results check.
// The production implementation is the Cloud Tasks client; LocalTimers covers
// a long-running dev server.
type Scheduler interface {
	// Enqueue asks for one reminder fire for slipID at start and leadMinutes,
	// delivered at at.
	Enqueue(ctx context.Context, slipID int64, start time.Time, leadMinutes int, at time.Time) error
	// EnqueueResults asks for one results check for kickoff and attempt,
	// delivered at at.
	EnqueueResults(ctx context.Context, kickoff time.Time, attempt int, at time.Time) error
	// Durable reports whether enqueued tasks survive a process restart. Sync
	// trusts reminder_tasks and result_checks only for a durable scheduler, so
	// a dev server re-enqueues both kinds of timer after a restart.
	Durable() bool
}

// ResultsFireFunc runs one results check attempt. *Service.RunResults
// satisfies it.
type ResultsFireFunc func(ctx context.Context, kickoff time.Time, attempt int) (ResultsReport, error)

// FireFunc delivers one reminder checkpoint. *Service.Fire satisfies it.
type FireFunc func(ctx context.Context, slipID int64, start time.Time, leadMinutes int) (Report, error)

// LocalTimers schedules reminders with time.AfterFunc. It uses the wall clock,
// so it suits a dev server that stays up; sandbox mode wires no scheduler
// because its clock is frozen. The timers live only in this process, so a
// restart drops them and the next Sync arms them again.
type LocalTimers struct {
	fire        FireFunc
	resultsFire ResultsFireFunc
	logger      zerolog.Logger
	after       func(time.Duration, func()) *time.Timer

	mu    sync.Mutex
	armed map[string]struct{}
}

// NewLocalTimers returns an in-process scheduler that calls fire when a
// reminder timer elapses and resultsFire when a results check timer elapses.
func NewLocalTimers(fire FireFunc, resultsFire ResultsFireFunc, logger zerolog.Logger) *LocalTimers {
	return &LocalTimers{
		fire:        fire,
		resultsFire: resultsFire,
		logger:      logger,
		after:       time.AfterFunc,
		armed:       make(map[string]struct{}),
	}
}

// Durable reports false: a restart loses every timer.
func (l *LocalTimers) Durable() bool { return false }

// EnqueueResults starts one timer per kickoff and attempt. A repeat call for
// the same pair is a no-op.
func (l *LocalTimers) EnqueueResults(
	_ context.Context,
	kickoff time.Time,
	attempt int,
	at time.Time,
) error {
	if err := validateResultsTask(kickoff, attempt); err != nil {
		return err
	}
	if l.resultsFire == nil {
		return errors.New("reminders: local timers have no results fire function")
	}
	key := resultsTaskKey(kickoff, attempt)
	l.mu.Lock()
	if _, ok := l.armed[key]; ok {
		l.mu.Unlock()
		return nil
	}
	l.armed[key] = struct{}{}
	l.mu.Unlock()

	delay := max(time.Until(at), 0)
	l.after(delay, func() {
		l.mu.Lock()
		delete(l.armed, key)
		l.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if _, err := l.resultsFire(ctx, kickoff, attempt); err != nil {
			l.logger.Warn().
				Err(err).
				Time("kickoff", kickoff).
				Int("attempt", attempt).
				Msg("reminders: local results fire")
		}
	})
	return nil
}

// validateResultsTask checks the kickoff and attempt bounds shared by both
// schedulers and RunResults.
func validateResultsTask(kickoff time.Time, attempt int) error {
	if kickoff.IsZero() {
		return fmt.Errorf("%w: kickoff is required", ErrBadResultsTask)
	}
	if attempt < 1 || attempt > ResultsMaxAttempts {
		return fmt.Errorf("%w: results attempt %d is outside 1..%d", ErrBadResultsTask, attempt, ResultsMaxAttempts)
	}
	return nil
}

// resultsTaskKey names one results check attempt. Task names include the
// kickoff and attempt so a retry cannot fork a second chain.
func resultsTaskKey(kickoff time.Time, attempt int) string {
	return fmt.Sprintf("results-%d-%d", kickoff.UTC().Unix(), attempt)
}

// Enqueue starts one timer per slip, start, and checkpoint. A repeat call for
// the same triple is a no-op, so the Sync that runs after a restart can re-arm
// without making duplicate timers.
func (l *LocalTimers) Enqueue(_ context.Context, slipID int64, start time.Time, leadMinutes int, at time.Time) error {
	if l.fire == nil {
		return errors.New("reminders: local timers have no fire function")
	}
	key := fmt.Sprintf("%d-%d-%dm", slipID, start.Unix(), leadMinutes)
	l.mu.Lock()
	if _, ok := l.armed[key]; ok {
		l.mu.Unlock()
		return nil
	}
	l.armed[key] = struct{}{}
	l.mu.Unlock()

	delay := max(time.Until(at), 0)
	l.after(delay, func() {
		l.mu.Lock()
		delete(l.armed, key)
		l.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := l.fire(ctx, slipID, start, leadMinutes); err != nil {
			l.logger.Warn().Err(err).Int64("slip", slipID).Int("lead", leadMinutes).Msg("reminders: local fire")
		}
	})
	return nil
}
