package reminders

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalTimersArmOneTimerPerStartAndCheckpoint(t *testing.T) {
	t.Parallel()

	var (
		delays    []time.Duration
		callbacks []func()
	)
	timers := NewLocalTimers(func(context.Context, int64, time.Time, int) (Report, error) {
		return Report{Sent: 1}, nil
	}, nil, zerolog.Nop())
	timers.after = func(d time.Duration, fn func()) *time.Timer {
		delays = append(delays, d)
		callbacks = append(callbacks, fn)
		return nil
	}

	kickoff := time.Now().Add(24 * time.Hour)
	at15 := kickoff.Add(-15 * time.Minute)
	require.NoError(t, timers.Enqueue(t.Context(), 42, kickoff, 15, at15))
	require.NoError(t, timers.Enqueue(t.Context(), 42, kickoff, 15, at15), "a repeat pass re-arms nothing")
	require.Len(t, delays, 1)

	require.NoError(t, timers.Enqueue(t.Context(), 42, kickoff, 5, kickoff.Add(-5*time.Minute)))
	require.Len(t, delays, 2, "a different checkpoint is a new timer")

	moved := kickoff.Add(time.Hour)
	require.NoError(t, timers.Enqueue(t.Context(), 42, moved, 15, moved.Add(-15*time.Minute)))
	require.Len(t, delays, 3, "a moved start is a new timer")

	// Once a timer fires, a later Enqueue can arm that slip, start, and checkpoint again.
	require.NotNil(t, callbacks[0])
	callbacks[0]()
	require.NoError(t, timers.Enqueue(t.Context(), 42, kickoff, 15, at15))
	require.Len(t, delays, 4)
}

func TestLocalTimersArmOneResultsTimerPerKickoffAndAttempt(t *testing.T) {
	t.Parallel()

	var (
		delays     []time.Duration
		callbacks  []func()
		gotKickoff time.Time
		gotAttempt int
	)
	timers := NewLocalTimers(nil, func(_ context.Context, kickoff time.Time, attempt int) (ResultsReport, error) {
		gotKickoff = kickoff
		gotAttempt = attempt
		return ResultsReport{}, nil
	}, zerolog.Nop())
	timers.after = func(d time.Duration, fn func()) *time.Timer {
		delays = append(delays, d)
		callbacks = append(callbacks, fn)
		return nil
	}

	kickoff := time.Now().Add(24 * time.Hour)
	at := kickoff.Add(3*time.Hour + 15*time.Minute)
	require.NoError(t, timers.EnqueueResults(t.Context(), kickoff, 1, at))
	require.NoError(t, timers.EnqueueResults(t.Context(), kickoff, 1, at), "a repeat pass re-arms nothing")
	require.Len(t, delays, 1)

	require.NoError(t, timers.EnqueueResults(t.Context(), kickoff, 2, at.Add(15*time.Minute)))
	require.Len(t, delays, 2, "a different attempt is a new timer")

	require.NotNil(t, callbacks[0])
	callbacks[0]()
	assert.True(t, kickoff.Equal(gotKickoff))
	assert.Equal(t, 1, gotAttempt)

	require.NoError(t, timers.EnqueueResults(t.Context(), kickoff, 1, at))
	require.Len(t, delays, 3, "once fired, the same attempt can be armed again")

	require.ErrorIs(t, timers.EnqueueResults(t.Context(), kickoff, 9, at), ErrBadResultsTask)
}

func TestLocalTimersCallTheFireFunction(t *testing.T) {
	t.Parallel()

	var (
		delay       time.Duration
		callback    func()
		slipID      int64
		start       time.Time
		leadMinutes int
	)
	timers := NewLocalTimers(func(_ context.Context, gotSlip int64, gotStart time.Time, gotLead int) (Report, error) {
		slipID = gotSlip
		start = gotStart
		leadMinutes = gotLead
		return Report{Sent: 1}, nil
	}, nil, zerolog.Nop())
	timers.after = func(d time.Duration, fn func()) *time.Timer {
		delay = d
		callback = fn
		return nil
	}

	kickoff := time.Now().Add(24 * time.Hour)
	at := kickoff.Add(-5 * time.Minute)
	require.NoError(t, timers.Enqueue(t.Context(), 42, kickoff, 5, at))

	assert.Positive(t, delay)
	require.NotNil(t, callback)
	callback()
	assert.Equal(t, int64(42), slipID)
	assert.True(t, kickoff.Equal(start))
	assert.Equal(t, 5, leadMinutes)
}
