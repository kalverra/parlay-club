package reminders_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/refresh"
	"github.com/kalverra/parlay-club/internal/reminders"
	"github.com/kalverra/parlay-club/internal/slips"
)

type stubResultsSyncer struct {
	calls []time.Time
	fn    func(ctx context.Context, kickoff time.Time) error
}

func (s *stubResultsSyncer) SyncResults(ctx context.Context, kickoff time.Time) error {
	s.calls = append(s.calls, kickoff)
	if s.fn != nil {
		return s.fn(ctx, kickoff)
	}
	return nil
}

type resultsCountingScoreboard struct {
	calls atomic.Int32
	board espn.Scoreboard
}

func (s *resultsCountingScoreboard) Scoreboard(
	context.Context,
	espn.ScoreboardParams,
) (espn.Scoreboard, error) {
	s.calls.Add(1)
	return s.board, nil
}

func resultsBoard(games ...espn.Game) espn.Scoreboard {
	return espn.Scoreboard{
		Season: espn.Season{Year: 2026, Type: 2},
		Week:   espn.Week{Number: 9},
		Games:  games,
	}
}

func resultsESPNGame(
	id, home, away string,
	kickoff time.Time,
	status espn.Status,
	homeScore, awayScore int,
) espn.Game {
	hs, as := homeScore, awayScore
	return espn.Game{
		ID:      id,
		Kickoff: kickoff,
		Status:  status,
		Home: espn.Team{
			ID:           id + "H",
			Abbreviation: home,
			Name:         home + " Team",
			Score:        &hs,
		},
		Away: espn.Team{
			ID:           id + "A",
			Abbreviation: away,
			Name:         away + " Team",
			Score:        &as,
		},
	}
}

func seedResultsPendingLeg(t *testing.T, kickoff time.Time) (*db.Store, db.Leg) {
	t.Helper()

	store, slip, users := seedReminderSlip(t, []time.Time{kickoff})
	gameID := "game-0"
	buf := "BUF"
	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: users[0].ID, GameID: &gameID,
		MarketType: "ML", Selection: "BUF ML", Team: &buf,
	})
	require.NoError(t, err)
	return store, leg
}

func newResultsService(
	store *db.Store,
	scheduler reminders.Scheduler,
	syncer reminders.ResultsSyncer,
	now func() time.Time,
	logger zerolog.Logger,
) *reminders.Service {
	if now == nil {
		now = time.Now
	}
	return reminders.New(reminders.Deps{
		Store:     store,
		Sender:    &recordingSender{enabled: true},
		Scheduler: scheduler,
		Results:   syncer,
		Now:       now,
		Logger:    logger,
	})
}

func TestRunResultsSkipsSyncWhenNoPendingLegs(t *testing.T) {
	t.Parallel()

	store := newReminderStore(t)
	sb := &resultsCountingScoreboard{}
	now := time.Date(2026, 11, 8, 21, 30, 0, 0, time.UTC)
	svc := refresh.New(refresh.Deps{
		Store:      store,
		Scoreboard: sb,
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})
	scheduler := &recordingScheduler{}
	service := newResultsService(store, scheduler, svc, func() time.Time { return now }, zerolog.Nop())

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	report, err := service.RunResults(t.Context(), kickoff, 1)

	require.NoError(t, err)
	assert.Equal(t, reminders.ResultsReport{Attempt: 1}, report)
	assert.Zero(t, sb.calls.Load(), "no pending legs must not call ESPN")
	assert.Empty(t, scheduler.resultCalls)
}

func TestRunResultsRetriesLiveGame(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)
	store, leg := seedResultsPendingLeg(t, kickoff)
	sb := &resultsCountingScoreboard{
		board: resultsBoard(
			resultsESPNGame("game-0", "BUF", "MIA", kickoff, espn.Live, 14, 10),
		),
	}
	nowFn := func() time.Time { return now }
	svc := refresh.New(refresh.Deps{
		Store:      store,
		Scoreboard: sb,
		Slips:      slips.New(store, nil, nowFn),
		Now:        nowFn,
		Logger:     zerolog.Nop(),
	})
	scheduler := &recordingScheduler{}
	service := newResultsService(store, scheduler, svc, nowFn, zerolog.Nop())

	report, err := service.RunResults(t.Context(), kickoff, 1)

	require.NoError(t, err)
	assert.Equal(t, reminders.ResultsReport{Attempt: 1, Pending: true, NextAttempt: 2}, report)
	require.Len(t, scheduler.resultCalls, 1)
	assert.True(t, kickoff.Equal(scheduler.resultCalls[0].kickoff))
	assert.Equal(t, 2, scheduler.resultCalls[0].attempt)
	assert.Equal(t, now.Add(reminders.ResultsRetryDelay), scheduler.resultCalls[0].at)
	assert.Equal(t, int32(1), sb.calls.Load())

	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Pending, got.Result)
}

func TestRunResultsGradesFinalGameAndStopsRepeats(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)
	store, leg := seedResultsPendingLeg(t, kickoff)
	sb := &resultsCountingScoreboard{
		board: resultsBoard(
			resultsESPNGame("game-0", "BUF", "MIA", kickoff, espn.Final, 27, 20),
			resultsESPNGame("G2", "DAL", "PHI", kickoff.Add(4*time.Hour), espn.Scheduled, 0, 0),
		),
	}
	nowFn := func() time.Time { return now }
	svc := refresh.New(refresh.Deps{
		Store:      store,
		Scoreboard: sb,
		Slips:      slips.New(store, nil, nowFn),
		Now:        nowFn,
		Logger:     zerolog.Nop(),
	})
	scheduler := &recordingScheduler{}
	service := newResultsService(store, scheduler, svc, nowFn, zerolog.Nop())

	first, err := service.RunResults(t.Context(), kickoff, 1)
	require.NoError(t, err)
	assert.Equal(t, reminders.ResultsReport{Attempt: 1}, first)
	assert.Empty(t, scheduler.resultCalls)
	assert.Equal(t, int32(1), sb.calls.Load())

	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, got.Result)

	repeated, err := service.RunResults(t.Context(), kickoff, 1)
	require.NoError(t, err)
	assert.Equal(t, reminders.ResultsReport{Attempt: 1}, repeated)
	assert.Equal(t, int32(1), sb.calls.Load(), "a repeated task finds no pending legs and stops")
	assert.Empty(t, scheduler.resultCalls)
}

func TestRunResultsGivesUpAfterMaxAttempts(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(10 * time.Hour)
	store, _ := seedResultsPendingLeg(t, kickoff)
	var logs bytes.Buffer
	logger := zerolog.New(&logs)
	syncer := &stubResultsSyncer{}
	scheduler := &recordingScheduler{}
	service := newResultsService(store, scheduler, syncer, func() time.Time { return now }, logger)

	report, err := service.RunResults(t.Context(), kickoff, reminders.ResultsMaxAttempts)

	require.NoError(t, err)
	assert.Equal(t, reminders.ResultsReport{
		Attempt: reminders.ResultsMaxAttempts,
		Pending: true,
		GaveUp:  true,
	}, report)
	assert.Empty(t, scheduler.resultCalls, "the last attempt must not enqueue a ninth")
	assert.Len(t, syncer.calls, 1)
	assert.Equal(t, 1, strings.Count(logs.String(), "gave up"))
}

func TestRunResultsRejectsBadTask(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	service := reminders.New(reminders.Deps{Logger: zerolog.Nop()})
	tests := []struct {
		name    string
		kickoff time.Time
		attempt int
	}{
		{name: "attempt zero", kickoff: kickoff, attempt: 0},
		{name: "attempt too high", kickoff: kickoff, attempt: reminders.ResultsMaxAttempts + 1},
		{name: "zero kickoff", kickoff: time.Time{}, attempt: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := service.RunResults(t.Context(), tt.kickoff, tt.attempt)
			require.ErrorIs(t, err, reminders.ErrBadResultsTask)
		})
	}
}

func TestRunResultsEnqueueOutcomes(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)

	t.Run("duplicate task is not an error", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		scheduler := &recordingScheduler{resultErr: reminders.ErrAlreadyExists}
		service := newResultsService(
			store,
			scheduler,
			&stubResultsSyncer{},
			func() time.Time { return now },
			zerolog.Nop(),
		)

		report, err := service.RunResults(t.Context(), kickoff, 1)

		require.NoError(t, err)
		assert.Equal(t, reminders.ResultsReport{Attempt: 1, Pending: true, NextAttempt: 2}, report)
	})

	t.Run("failed enqueue returns an error for a retry", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		scheduler := &recordingScheduler{resultErr: errors.New("queue is down")}
		service := newResultsService(
			store,
			scheduler,
			&stubResultsSyncer{},
			func() time.Time { return now },
			zerolog.Nop(),
		)

		report, err := service.RunResults(t.Context(), kickoff, 1)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "queue is down")
		assert.True(t, report.Pending)
		assert.Zero(t, report.NextAttempt)
	})
}

func TestRunResultsContinuesAfterSyncFailure(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(5 * time.Hour)

	t.Run("failing syncer", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		var logs bytes.Buffer
		logger := zerolog.New(&logs)
		syncer := &stubResultsSyncer{
			fn: func(context.Context, time.Time) error {
				return errors.New("espn is down")
			},
		}
		scheduler := &recordingScheduler{}
		service := newResultsService(store, scheduler, syncer, func() time.Time { return now }, logger)

		report, err := service.RunResults(t.Context(), kickoff, 1)

		require.NoError(t, err)
		assert.Equal(t, reminders.ResultsReport{Attempt: 1, Pending: true, NextAttempt: 2}, report)
		assert.Len(t, syncer.calls, 1)
		require.Len(t, scheduler.resultCalls, 1)
		assert.Equal(t, 2, scheduler.resultCalls[0].attempt)
		assert.Contains(t, logs.String(), "espn is down")
	})

	t.Run("sync timeout", func(t *testing.T) {
		t.Parallel()

		store, _ := seedResultsPendingLeg(t, kickoff)
		var syncTimedOut bool
		syncer := &stubResultsSyncer{
			fn: func(ctx context.Context, _ time.Time) error {
				child, cancel := context.WithTimeout(ctx, time.Millisecond)
				defer cancel()
				<-child.Done()
				syncTimedOut = errors.Is(child.Err(), context.DeadlineExceeded)
				return child.Err()
			},
		}
		scheduler := &recordingScheduler{}
		service := newResultsService(store, scheduler, syncer, func() time.Time { return now }, zerolog.Nop())

		report, err := service.RunResults(t.Context(), kickoff, 1)

		require.NoError(t, err)
		assert.Equal(t, reminders.ResultsReport{Attempt: 1, Pending: true, NextAttempt: 2}, report)
		assert.True(t, syncTimedOut)
		require.Len(t, scheduler.resultCalls, 1)
		assert.Equal(t, 2, scheduler.resultCalls[0].attempt)
	})
}

func TestResultsChainSchedulesRetriesAndGrades(t *testing.T) {
	t.Parallel()

	kickoff := sundayKickoff
	now := kickoff.Add(-24 * time.Hour)
	store, leg := seedResultsPendingLeg(t, kickoff)
	syncer := &stubResultsSyncer{}
	syncer.fn = func(ctx context.Context, got time.Time) error {
		assert.True(t, got.Equal(kickoff))
		if len(syncer.calls) < 3 {
			return nil
		}
		_, err := store.SetLegResultIfPending(ctx, leg.ID, parlay.Won, "auto")
		return err
	}
	scheduler := &recordingScheduler{}
	service := newResultsService(store, scheduler, syncer, func() time.Time { return now }, zerolog.Nop())

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 1)
	assert.Equal(t, 1, scheduler.resultCalls[0].attempt)
	assert.True(t, kickoff.Equal(scheduler.resultCalls[0].kickoff))
	assert.True(t, kickoff.Add(reminders.ResultsFirstDelay).Equal(scheduler.resultCalls[0].at))

	task := scheduler.resultCalls[0]
	var (
		attempts []int
		reports  []reminders.ResultsReport
	)
	for {
		now = task.at
		report, err := service.RunResults(t.Context(), task.kickoff, task.attempt)
		require.NoError(t, err)
		attempts = append(attempts, task.attempt)
		reports = append(reports, report)
		if report.NextAttempt == 0 {
			break
		}
		require.Len(t, scheduler.resultCalls, len(attempts)+1)
		task = scheduler.resultCalls[len(scheduler.resultCalls)-1]
	}

	assert.Equal(t, []int{1, 2, 3}, attempts)
	require.Len(t, reports, 3)
	assert.True(t, reports[0].Pending)
	assert.Equal(t, 2, reports[0].NextAttempt)
	assert.True(t, reports[1].Pending)
	assert.Equal(t, 3, reports[1].NextAttempt)
	assert.False(t, reports[2].Pending)
	assert.Zero(t, reports[2].NextAttempt)
	assert.False(t, reports[2].GaveUp)
	assert.Len(t, syncer.calls, 3, "two live checks stay pending, then the third grades")
	assert.Len(t, scheduler.resultCalls, 3, "the grading attempt does not enqueue a fourth")
	for i, call := range scheduler.resultCalls {
		assert.Equal(t, i+1, call.attempt)
		assert.True(t, kickoff.Equal(call.kickoff))
	}
	assert.Equal(t, scheduler.resultCalls[0].at.Add(reminders.ResultsRetryDelay), scheduler.resultCalls[1].at)
	assert.Equal(t, scheduler.resultCalls[1].at.Add(reminders.ResultsRetryDelay), scheduler.resultCalls[2].at)

	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, got.Result)
}

func TestResultsChainGivesUpAfterAttemptEight(t *testing.T) {
	t.Parallel()

	kickoff := sundayKickoff
	now := kickoff.Add(-24 * time.Hour)
	store, _ := seedResultsPendingLeg(t, kickoff)
	var logs bytes.Buffer
	logger := zerolog.New(&logs)
	syncer := &stubResultsSyncer{}
	scheduler := &recordingScheduler{}
	service := newResultsService(store, scheduler, syncer, func() time.Time { return now }, logger)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 1)
	assert.Equal(t, 1, scheduler.resultCalls[0].attempt)
	assert.True(t, kickoff.Add(reminders.ResultsFirstDelay).Equal(scheduler.resultCalls[0].at))

	task := scheduler.resultCalls[0]
	var (
		attempts []int
		final    reminders.ResultsReport
	)
	for {
		now = task.at
		report, err := service.RunResults(t.Context(), task.kickoff, task.attempt)
		require.NoError(t, err)
		attempts = append(attempts, task.attempt)
		final = report
		if report.NextAttempt == 0 {
			break
		}
		task = scheduler.resultCalls[len(scheduler.resultCalls)-1]
	}

	assert.Equal(t, []int{1, 2, 3, 4, 5, 6, 7, 8}, attempts)
	assert.True(t, final.Pending)
	assert.Equal(t, reminders.ResultsMaxAttempts, final.Attempt)
	assert.True(t, final.GaveUp)
	assert.Zero(t, final.NextAttempt)
	assert.Len(t, syncer.calls, reminders.ResultsMaxAttempts)
	assert.Len(t, scheduler.resultCalls, reminders.ResultsMaxAttempts, "attempt 8 does not enqueue a ninth")
	assert.Equal(t, 1, strings.Count(logs.String(), "gave up"))
}
