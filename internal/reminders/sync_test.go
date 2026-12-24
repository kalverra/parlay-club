package reminders_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/reminders"
)

// newReminderStore opens a migrated database for a reminder test.
func newReminderStore(t *testing.T) *db.Store {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	return store
}

// seedReminderSlip builds one open full-week slip with two members and one
// game per kickoff.
func seedReminderSlip(t *testing.T, kickoffs []time.Time) (*db.Store, db.Slip, []db.User) {
	t.Helper()

	store := newReminderStore(t)
	owner, err := store.CreateUserWithIdentity(t.Context(), "Ada", "", "", "")
	require.NoError(t, err)
	friend, err := store.CreateUserWithIdentity(t.Context(), "Ben", "", "", "")
	require.NoError(t, err)

	group, err := store.Create(t.Context(), owner.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	for i, kickoff := range kickoffs {
		_, err := store.UpsertGame(t.Context(), db.Game{
			ID:        "game-" + strconv.Itoa(i),
			WeekID:    week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "MIA",
			HomeName:  "Buffalo Bills",
			AwayName:  "Miami Dolphins",
			Kickoff:   kickoff,
			Status:    db.GameScheduled,
			UpdatedAt: kickoff.Add(-24 * time.Hour),
		})
		require.NoError(t, err)
	}

	slip, err := store.CreateSlip(
		t.Context(), group.ID, week.ID, nil, "Sunday Slate",
		db.SlateScopeFullWeek, 2, []int64{owner.ID, friend.ID},
	)
	require.NoError(t, err)
	return store, slip, []db.User{owner, friend}
}

// scheduled is one enqueue call.
type scheduled struct {
	slipID      int64
	start       time.Time
	leadMinutes int
	at          time.Time
}

type scheduledResult struct {
	kickoff time.Time
	attempt int
	at      time.Time
}

// recordingScheduler records enqueues and returns prepared errors. It is
// durable unless a test says otherwise, to mirror Cloud Tasks.
type recordingScheduler struct {
	calls       []scheduled
	err         error
	resultCalls []scheduledResult
	resultErr   error
	notDurable  bool
}

func (s *recordingScheduler) Durable() bool { return !s.notDurable }

func (s *recordingScheduler) Enqueue(
	_ context.Context,
	slipID int64,
	start time.Time,
	leadMinutes int,
	at time.Time,
) error {
	s.calls = append(s.calls, scheduled{slipID: slipID, start: start, leadMinutes: leadMinutes, at: at})
	return s.err
}

func (s *recordingScheduler) EnqueueResults(
	_ context.Context,
	kickoff time.Time,
	attempt int,
	at time.Time,
) error {
	s.resultCalls = append(s.resultCalls, scheduledResult{kickoff: kickoff, attempt: attempt, at: at})
	return s.resultErr
}

func syncService(store *db.Store, scheduler reminders.Scheduler, now time.Time) *reminders.Service {
	return reminders.New(reminders.Deps{
		Store:     store,
		Sender:    &recordingSender{enabled: true},
		Scheduler: scheduler,
		Now:       func() time.Time { return now },
		Logger:    zerolog.Nop(),
	})
}

func TestSyncSchedulesANewSlipOnce(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	scheduler := &recordingScheduler{}
	service := syncService(store, scheduler, now)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.calls, len(reminders.Checkpoints))
	tasks, err := store.ReminderTasks(t.Context())
	require.NoError(t, err)
	for i, cp := range reminders.Checkpoints {
		assert.Equal(t, slip.ID, scheduler.calls[i].slipID)
		assert.Equal(t, cp.LeadMinutes, scheduler.calls[i].leadMinutes)
		assert.True(t, sundayKickoff.Equal(scheduler.calls[i].start))
		assert.True(t, sundayKickoff.Add(-cp.Lead).Equal(scheduler.calls[i].at))

		key := db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: cp.LeadMinutes}
		require.Contains(t, tasks, key)
		assert.True(t, sundayKickoff.Equal(tasks[key].Start))
	}

	require.NoError(t, service.Sync(t.Context(), now))
	assert.Len(t, scheduler.calls, len(reminders.Checkpoints), "the stored starts keep a second pass quiet")
}

func TestSyncRearmsANonDurableSchedulerAfterARestart(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	scheduler := &recordingScheduler{notDurable: true}

	// The first server process arms the timers and records the rows.
	before := syncService(store, scheduler, now)
	require.NoError(t, before.Sync(t.Context(), now))
	require.Len(t, scheduler.calls, len(reminders.Checkpoints))

	// A restart drops the timers. The rows still match the start, but the new
	// process must enqueue again or those reminders never fire.
	after := syncService(store, scheduler, now)
	require.NoError(t, after.Sync(t.Context(), now))
	require.Len(t, scheduler.calls, 2*len(reminders.Checkpoints), "a non-durable scheduler is re-armed on every pass")
	for i, cp := range reminders.Checkpoints {
		call := scheduler.calls[len(reminders.Checkpoints)+i]
		assert.Equal(t, slip.ID, call.slipID)
		assert.Equal(t, cp.LeadMinutes, call.leadMinutes)
		assert.True(t, sundayKickoff.Equal(call.start))
	}
}

func TestSyncEnqueuesAgainWhenTheStartMoves(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	scheduler := &recordingScheduler{}
	service := syncService(store, scheduler, now)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.calls, len(reminders.Checkpoints))

	moved := sundayKickoff.Add(3 * time.Hour)
	games, err := store.GamesForWeek(t.Context(), slip.WeekID)
	require.NoError(t, err)
	require.Len(t, games, 1)
	games[0].Kickoff = moved
	_, err = store.UpsertGame(t.Context(), games[0])
	require.NoError(t, err)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.calls, 2*len(reminders.Checkpoints))

	tasks, err := store.ReminderTasks(t.Context())
	require.NoError(t, err)
	for i, cp := range reminders.Checkpoints {
		call := scheduler.calls[len(reminders.Checkpoints)+i]
		assert.Equal(t, cp.LeadMinutes, call.leadMinutes)
		assert.True(t, moved.Equal(call.start))
		assert.True(t, moved.Add(-cp.Lead).Equal(call.at))
		key := db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: cp.LeadMinutes}
		assert.True(t, moved.Equal(tasks[key].Start), "the row follows the new start")
	}
}

func TestSyncSkipsStartsOutsideTheHorizonOrInsideTheLead(t *testing.T) {
	t.Parallel()

	t.Run("more than 30 days out", func(t *testing.T) {
		t.Parallel()

		now := sundayKickoff
		start := now.Add(31 * 24 * time.Hour)
		store, _, _ := seedReminderSlip(t, []time.Time{start})
		scheduler := &recordingScheduler{}
		service := syncService(store, scheduler, now)

		require.NoError(t, service.Sync(t.Context(), now))
		assert.Empty(t, scheduler.calls)

		tasks, err := store.ReminderTasks(t.Context())
		require.NoError(t, err)
		assert.Empty(t, tasks)
	})

	t.Run("10 minutes before kickoff skips 15m and schedules 5m, 2m, 1m", func(t *testing.T) {
		t.Parallel()

		now := sundayKickoff
		store, _, _ := seedReminderSlip(t, []time.Time{now.Add(10 * time.Minute)})
		scheduler := &recordingScheduler{}
		service := syncService(store, scheduler, now)

		require.NoError(t, service.Sync(t.Context(), now))
		require.Len(t, scheduler.calls, 3)
		assert.Equal(t, []int{5, 2, 1}, []int{
			scheduler.calls[0].leadMinutes,
			scheduler.calls[1].leadMinutes,
			scheduler.calls[2].leadMinutes,
		})
	})

	t.Run("inside 1 minute", func(t *testing.T) {
		t.Parallel()

		now := sundayKickoff
		store, _, _ := seedReminderSlip(t, []time.Time{now.Add(time.Minute)})
		scheduler := &recordingScheduler{}
		service := syncService(store, scheduler, now)

		require.NoError(t, service.Sync(t.Context(), now))
		assert.Empty(t, scheduler.calls, "no future checkpoint remains")
	})
}

func TestSyncTreatsAlreadyExistsAsSuccess(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	scheduler := &recordingScheduler{err: reminders.ErrAlreadyExists}
	service := syncService(store, scheduler, now)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.calls, len(reminders.Checkpoints))

	tasks, err := store.ReminderTasks(t.Context())
	require.NoError(t, err)
	for _, cp := range reminders.Checkpoints {
		assert.Contains(t, tasks, db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: cp.LeadMinutes})
	}

	require.NoError(t, service.Sync(t.Context(), now))
	assert.Len(t, scheduler.calls, len(reminders.Checkpoints))
}

func TestSyncRetriesAnEnqueueFailure(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	scheduler := &recordingScheduler{err: errors.New("queue is down")}
	service := syncService(store, scheduler, now)

	require.Error(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.calls, len(reminders.Checkpoints))

	tasks, err := store.ReminderTasks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, tasks, "a failed enqueue leaves no row")

	scheduler.err = nil
	require.NoError(t, service.Sync(t.Context(), now))
	assert.Len(t, scheduler.calls, 2*len(reminders.Checkpoints), "the next pass retries")

	tasks, err = store.ReminderTasks(t.Context())
	require.NoError(t, err)
	for _, cp := range reminders.Checkpoints {
		assert.Contains(t, tasks, db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: cp.LeadMinutes})
	}
}

func TestSyncIsANoOpWithoutASchedulerOrPush(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})

	noScheduler := syncService(store, nil, now)
	require.NoError(t, noScheduler.Sync(t.Context(), now))

	scheduler := &recordingScheduler{}
	off := reminders.New(reminders.Deps{
		Store:     store,
		Sender:    &recordingSender{enabled: false},
		Scheduler: scheduler,
		Now:       func() time.Time { return now },
		Logger:    zerolog.Nop(),
	})
	require.NoError(t, off.Sync(t.Context(), now))
	assert.Empty(t, scheduler.calls)
	assert.Empty(t, scheduler.resultCalls)

	tasks, err := store.ReminderTasks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, tasks)
	checks, err := store.ResultChecks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, checks)
	assert.NotZero(t, slip.ID)
}

func TestSyncSchedulesOneResultsCheckPerDistinctKickoff(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	later := sundayKickoff.Add(3 * time.Hour)
	store, _, _ := seedReminderSlip(t, []time.Time{sundayKickoff, sundayKickoff, later})
	scheduler := &recordingScheduler{}
	service := syncService(store, scheduler, now)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 2, "games starting together share one check")
	assert.True(t, sundayKickoff.Equal(scheduler.resultCalls[0].kickoff))
	assert.Equal(t, 1, scheduler.resultCalls[0].attempt)
	assert.True(t, sundayKickoff.Add(reminders.ResultsFirstDelay).Equal(scheduler.resultCalls[0].at))
	assert.True(t, later.Equal(scheduler.resultCalls[1].kickoff))
	assert.Equal(t, 1, scheduler.resultCalls[1].attempt)
	assert.True(t, later.Add(reminders.ResultsFirstDelay).Equal(scheduler.resultCalls[1].at))

	checks, err := store.ResultChecks(t.Context())
	require.NoError(t, err)
	assert.Len(t, checks, 2)

	require.NoError(t, service.Sync(t.Context(), now))
	assert.Len(t, scheduler.resultCalls, 2, "the stored checks keep a second pass quiet")
}

func TestSyncSchedulesResultsChecksForOpenAndLockedEligibleGamesOnly(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store := newReminderStore(t)
	owner, err := store.CreateUserWithIdentity(t.Context(), "Ada", "", "", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), owner.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	sharedA := now.Add(24 * time.Hour)
	sharedB := sharedA
	openOnly := now.Add(30 * time.Hour)
	lockedOnly := now.Add(36 * time.Hour)
	gradedOnly := now.Add(40 * time.Hour)
	outsideCustom := now.Add(44 * time.Hour)
	tooFar := now.Add(8 * 24 * time.Hour)
	games := []struct {
		id      string
		kickoff time.Time
	}{
		{id: "shared-a", kickoff: sharedA},
		{id: "shared-b", kickoff: sharedB},
		{id: "open-only", kickoff: openOnly},
		{id: "locked-only", kickoff: lockedOnly},
		{id: "graded-only", kickoff: gradedOnly},
		{id: "outside-custom", kickoff: outsideCustom},
		{id: "too-far", kickoff: tooFar},
	}
	for _, game := range games {
		_, err := store.UpsertGame(t.Context(), db.Game{
			ID:        game.id,
			WeekID:    week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "MIA",
			HomeName:  "Buffalo Bills",
			AwayName:  "Miami Dolphins",
			Kickoff:   game.kickoff,
			Status:    db.GameScheduled,
			UpdatedAt: now,
		})
		require.NoError(t, err)
	}

	createSlip := func(name string, gameIDs ...string) db.Slip {
		t.Helper()
		slip, err := store.CreateSlipWithGames(
			t.Context(), group.ID, week.ID, nil, name,
			db.SlateScopeCustom, 1, []int64{owner.ID}, gameIDs,
		)
		require.NoError(t, err)
		return slip
	}
	open := createSlip("Open", "shared-a", "open-only", "too-far")
	locked := createSlip("Locked", "shared-b", "locked-only")
	graded := createSlip("Graded", "graded-only")
	require.NoError(t, store.SetSlipStatus(t.Context(), locked.ID, db.SlipLocked))
	require.NoError(t, store.SetSlipStatus(t.Context(), graded.ID, db.SlipGraded))

	scheduler := &recordingScheduler{}
	service := syncService(store, scheduler, now)
	require.NoError(t, service.Sync(t.Context(), now))

	require.Len(t, scheduler.resultCalls, 3)
	gotKickoffs := []time.Time{
		scheduler.resultCalls[0].kickoff,
		scheduler.resultCalls[1].kickoff,
		scheduler.resultCalls[2].kickoff,
	}
	assert.True(t, sharedA.Equal(gotKickoffs[0]), "shared kickoffs across slips collapse to one check")
	assert.True(t, openOnly.Equal(gotKickoffs[1]))
	assert.True(t, lockedOnly.Equal(gotKickoffs[2]), "a locked slip still schedules its games' results checks")
	for _, call := range scheduler.resultCalls {
		assert.Equal(t, 1, call.attempt)
		assert.True(t, call.kickoff.Add(reminders.ResultsFirstDelay).Equal(call.at))
	}

	assert.NotEmpty(t, scheduler.calls, "the open slip still schedules its reminders")
	for _, call := range scheduler.calls {
		assert.Equal(t, open.ID, call.slipID, "locked and graded slips never schedule reminders")
	}
}

func TestSyncSchedulesANewResultsCheckWhenKickoffMoves(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	scheduler := &recordingScheduler{}
	service := syncService(store, scheduler, now)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 1)

	moved := sundayKickoff.Add(3 * time.Hour)
	games, err := store.GamesForWeek(t.Context(), slip.WeekID)
	require.NoError(t, err)
	require.Len(t, games, 1)
	games[0].Kickoff = moved
	_, err = store.UpsertGame(t.Context(), games[0])
	require.NoError(t, err)

	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 2)
	assert.True(t, moved.Equal(scheduler.resultCalls[1].kickoff))
	assert.True(t, moved.Add(reminders.ResultsFirstDelay).Equal(scheduler.resultCalls[1].at))

	checks, err := store.ResultChecks(t.Context())
	require.NoError(t, err)
	assert.Len(t, checks, 2, "a moved kickoff adds a row and keeps the old one for its stale task")
	assert.Contains(t, checks, sundayKickoff.Unix())
	assert.Contains(t, checks, moved.Unix())
}

func TestSyncSkipsResultsChecksOutsideTheHorizonOrPastTheFirstCheck(t *testing.T) {
	t.Parallel()

	t.Run("kickoff more than 7 days out", func(t *testing.T) {
		t.Parallel()

		now := sundayKickoff
		tooFar := now.Add(reminders.ResultsMaxHorizon + time.Hour)
		store, _, _ := seedReminderSlip(t, []time.Time{tooFar})
		scheduler := &recordingScheduler{}
		service := syncService(store, scheduler, now)

		require.NoError(t, service.Sync(t.Context(), now))
		assert.Empty(t, scheduler.resultCalls)

		checks, err := store.ResultChecks(t.Context())
		require.NoError(t, err)
		assert.Empty(t, checks)
	})

	t.Run("first check already past", func(t *testing.T) {
		t.Parallel()

		now := sundayKickoff
		pastCheck := now.Add(-reminders.ResultsFirstDelay - time.Minute)
		stillAhead := now.Add(-2 * time.Hour)
		store, _, _ := seedReminderSlip(t, []time.Time{pastCheck, stillAhead})
		scheduler := &recordingScheduler{}
		service := syncService(store, scheduler, now)

		require.NoError(t, service.Sync(t.Context(), now))
		require.Len(t, scheduler.resultCalls, 1)
		assert.True(t, stillAhead.Equal(scheduler.resultCalls[0].kickoff))
	})
}

func TestSyncRecordsAcceptedResultsChecksAndRetriesFailures(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	kickoff := sundayKickoff
	store, _, _ := seedReminderSlip(t, []time.Time{kickoff})
	scheduler := &recordingScheduler{resultErr: errors.New("queue is down")}
	service := syncService(store, scheduler, now)

	require.Error(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 1)
	checks, err := store.ResultChecks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, checks, "a failed enqueue leaves no result check row")

	scheduler.resultErr = reminders.ErrAlreadyExists
	require.NoError(t, service.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 2)
	checks, err = store.ResultChecks(t.Context())
	require.NoError(t, err)
	assert.Len(t, checks, 1, "an already-exists answer records the accepted task")

	scheduler.resultErr = nil
	require.NoError(t, service.Sync(t.Context(), now))
	assert.Len(t, scheduler.resultCalls, 2, "the stored check keeps a repeat pass quiet")
}

func TestSyncRearmsNonDurableResultsTimers(t *testing.T) {
	t.Parallel()

	now := sundayKickoff.Add(-24 * time.Hour)
	store, _, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	scheduler := &recordingScheduler{notDurable: true}

	before := syncService(store, scheduler, now)
	require.NoError(t, before.Sync(t.Context(), now))
	require.Len(t, scheduler.resultCalls, 1)

	after := syncService(store, scheduler, now)
	require.NoError(t, after.Sync(t.Context(), now))
	assert.Len(t, scheduler.resultCalls, 2, "a non-durable scheduler re-arms on every pass")

	checks, err := store.ResultChecks(t.Context())
	require.NoError(t, err)
	assert.Len(t, checks, 1)
}
