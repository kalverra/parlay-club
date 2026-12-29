// Package reminders schedules and delivers the staged kickoff reminders
// (15m, 5m, 2m, 1m) each person gets per slip. It keys every reminder to the
// slip's fixed start, the earliest kickoff among the slip's scoped games, so a
// moved kickoff or a later kickoff wave cannot send a duplicate for the same
// checkpoint. It also schedules and runs the whole timed results check chain
// per kickoff on open and locked slips.
package reminders

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/slips"
)

// MaxHorizon is the furthest a scheduler may place a task. Cloud Tasks
// refuses anything beyond 30 days, so a later pass picks that slip up.
const MaxHorizon = 30 * 24 * time.Hour

// Checkpoint defines one staged kickoff reminder lead time, its contiguous
// delivery window before slip start, and its Web Push urgency.
type Checkpoint struct {
	LeadMinutes  int
	Lead         time.Duration
	WindowBefore time.Duration
	WindowAfter  time.Duration
	Urgency      string
}

// Checkpoints lists the staged kickoff reminder checkpoints in schedule order.
var Checkpoints = []Checkpoint{
	{
		LeadMinutes:  15,
		Lead:         15 * time.Minute,
		WindowBefore: 20 * time.Minute,
		WindowAfter:  10 * time.Minute,
		Urgency:      push.UrgencyNormal,
	},
	{
		LeadMinutes:  5,
		Lead:         5 * time.Minute,
		WindowBefore: 7 * time.Minute,
		WindowAfter:  3 * time.Minute,
		Urgency:      push.UrgencyHigh,
	},
	{
		LeadMinutes:  2,
		Lead:         2 * time.Minute,
		WindowBefore: 3 * time.Minute,
		WindowAfter:  90 * time.Second,
		Urgency:      push.UrgencyHigh,
	},
	{
		LeadMinutes:  1,
		Lead:         1 * time.Minute,
		WindowBefore: 90 * time.Second,
		WindowAfter:  0,
		Urgency:      push.UrgencyHigh,
	},
}

// CheckpointForLead returns the checkpoint for leadMinutes, if known.
func CheckpointForLead(leadMinutes int) (Checkpoint, bool) {
	for _, cp := range Checkpoints {
		if cp.LeadMinutes == leadMinutes {
			return cp, true
		}
	}
	return Checkpoint{}, false
}

// Reminder is one person the fire should reach.
type Reminder struct {
	UserID int64
	Step   slips.Step
	Need   int
}

// Sender delivers one reminder to one person's devices. *push.Service
// satisfies it.
type Sender interface {
	Enabled() bool
	SendToUsers(ctx context.Context, userIDs []int64, m push.Message)
}

// Report says what one fire did. A stale or no-op fire still answers 200, so a
// scheduler stops retrying it.
type Report struct {
	Sent    int    `json:"sent,omitempty"`
	Skipped string `json:"skipped,omitempty"`
}

// ResultsSyncer syncs scores and grades one kickoff. *refresh.Service
// satisfies it.
type ResultsSyncer interface {
	SyncResults(ctx context.Context, kickoff time.Time) error
}

// ResultsReport says what one results check attempt did.
type ResultsReport struct {
	Attempt     int  `json:"attempt"`
	Pending     bool `json:"pending"`
	NextAttempt int  `json:"next_attempt,omitempty"`
	GaveUp      bool `json:"gave_up,omitempty"`
}

// Deps are the services a reminder service works with.
type Deps struct {
	Store     *db.Store
	Sender    Sender
	Scheduler Scheduler
	Results   ResultsSyncer
	Now       func() time.Time
	Logger    zerolog.Logger
}

// Service schedules reminders and results checks and runs the ones a task
// fires.
type Service struct {
	store     *db.Store
	sender    Sender
	scheduler Scheduler
	results   ResultsSyncer
	now       func() time.Time
	logger    zerolog.Logger
}

// New builds a reminder service. A nil clock uses the wall clock, and a nil
// scheduler or sender makes scheduling a no-op.
func New(deps Deps) *Service {
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		store:     deps.Store,
		sender:    deps.Sender,
		scheduler: deps.Scheduler,
		results:   deps.Results,
		now:       now,
		logger:    deps.Logger,
	}
}

// SetScheduler installs the scheduler to enqueue with. A nil scheduler turns
// scheduling off, which is the sandbox and pre-Cloud-Tasks production case.
func (s *Service) SetScheduler(scheduler Scheduler) {
	s.scheduler = scheduler
}

// Due returns the members who should get a reminder for a checkpoint fire at
// now. It is pure: the caller loads the rows and decides how to send. A fire is
// due only when leadMinutes is a known checkpoint, the slip is OPEN, start is
// still its first kickoff, now is inside the checkpoint's window before start,
// and the member still has picks left to make.
func Due(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	games []db.Game,
	start time.Time,
	leadMinutes int,
	now time.Time,
) []Reminder {
	reminders, _ := due(slip, members, legs, games, start, leadMinutes, now, true)
	return reminders
}

// due is Due with an optional window check and a skip reason. The sandbox
// button sends at a frozen scenario time, so it skips the window but keeps the
// stale-start and slip-status checks.
func due(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	games []db.Game,
	start time.Time,
	leadMinutes int,
	now time.Time,
	checkWindow bool,
) ([]Reminder, string) {
	cp, ok := CheckpointForLead(leadMinutes)
	if !ok {
		return nil, "stale"
	}
	if slip.Status != db.SlipOpen {
		return nil, "stale"
	}
	first, ok := slips.FirstKickoff(slip, games)
	if !ok || !first.Equal(start) {
		return nil, "stale"
	}
	if checkWindow && (now.Before(start.Add(-cp.WindowBefore)) || now.After(start.Add(-cp.WindowAfter))) {
		return nil, "stale"
	}

	reminders := make([]Reminder, 0, len(members))
	for _, member := range members {
		if !member.User.Active {
			continue
		}
		next := slips.NextStep(slip, members, legs, games, member.User.ID, now)
		if next.Step == slips.StepPick {
			reminders = append(reminders, Reminder{UserID: member.User.ID, Step: next.Step, Need: next.Need})
		}
	}
	if len(reminders) == 0 {
		return nil, "nobody"
	}
	return reminders, ""
}

// Fire delivers the checkpoint reminder for slipID's start, judging the fire
// window against the service clock.
func (s *Service) Fire(ctx context.Context, slipID int64, start time.Time, leadMinutes int) (Report, error) {
	return s.FireAt(ctx, slipID, start, leadMinutes, s.now(), true)
}

// FireAt delivers the checkpoint reminder for slipID's start against a
// supplied instant. It is Fire with a fixed clock, for tests and the sandbox.
func (s *Service) FireAt(
	ctx context.Context,
	slipID int64,
	start time.Time,
	leadMinutes int,
	now time.Time,
	checkWindow bool,
) (Report, error) {
	if s == nil || s.sender == nil || !s.sender.Enabled() {
		return Report{Skipped: "disabled"}, nil
	}
	cp, ok := CheckpointForLead(leadMinutes)
	if !ok {
		return Report{Skipped: "stale"}, nil
	}

	slip, err := s.store.SlipByID(ctx, slipID)
	if errors.Is(err, db.ErrSlipNotFound) {
		return Report{Skipped: "stale"}, nil
	}
	if err != nil {
		return Report{}, fmt.Errorf("load slip %d: %w", slipID, err)
	}
	members, err := s.store.SlipMembers(ctx, slipID)
	if err != nil {
		return Report{}, fmt.Errorf("load slip %d members: %w", slipID, err)
	}
	legs, err := s.store.LegsForSlip(ctx, slipID)
	if err != nil {
		return Report{}, fmt.Errorf("load slip %d legs: %w", slipID, err)
	}
	games, err := s.store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return Report{}, fmt.Errorf("load week %d games: %w", slip.WeekID, err)
	}

	pending, reason := due(slip, members, legs, games, start, leadMinutes, now, checkWindow)
	if len(pending) == 0 {
		return Report{Skipped: reason}, nil
	}

	key := fmt.Sprintf("%dm", cp.LeadMinutes)
	sent := 0
	for _, reminder := range pending {
		// Reserve before the send, so a retried task never doubles a reminder.
		reserved, err := s.store.ReservePushLog(ctx, db.PushLogReminder, slipID, reminder.UserID, key)
		if err != nil {
			return Report{Sent: sent}, err
		}
		if !reserved {
			continue
		}
		s.sender.SendToUsers(ctx, []int64{reminder.UserID}, reminderMessage(slip, reminder, cp))
		sent++
	}
	return Report{Sent: sent}, nil
}

// ResultsEnabled reports whether results checks can run: push is on, and the
// service has a scheduler and a results syncer.
func (s *Service) ResultsEnabled() bool {
	return s != nil &&
		s.sender != nil && s.sender.Enabled() &&
		s.scheduler != nil &&
		s.results != nil
}

// RunResults checks for pending legs on games at kickoff, refreshes and grades
// them while any remain, and queues the next attempt until none remain or the
// attempt limit is reached. No pending legs means no sync call at all.
func (s *Service) RunResults(
	ctx context.Context,
	kickoff time.Time,
	attempt int,
) (ResultsReport, error) {
	report := ResultsReport{Attempt: attempt}
	if err := validateResultsTask(kickoff, attempt); err != nil {
		return report, err
	}

	pending, err := s.store.HasPendingLegsForKickoff(ctx, kickoff)
	if err != nil {
		return report, fmt.Errorf("check pending legs: %w", err)
	}
	if !pending {
		return report, nil
	}
	report.Pending = true

	if s.results == nil {
		return report, errors.New("results refresh is not configured")
	}
	if err := s.results.SyncResults(ctx, kickoff); err != nil {
		// A sync failure still leaves pending legs worth retrying on the
		// chain; only database and enqueue failures return an error.
		s.logger.Warn().
			Err(err).
			Time("kickoff", kickoff).
			Int("attempt", attempt).
			Msg("results: refresh failed; rechecking pending legs")
	}

	pending, err = s.store.HasPendingLegsForKickoff(ctx, kickoff)
	if err != nil {
		return report, fmt.Errorf("recheck pending legs: %w", err)
	}
	report.Pending = pending
	if !pending {
		return report, nil
	}

	if attempt >= ResultsMaxAttempts {
		report.GaveUp = true
		s.logger.Warn().
			Time("kickoff", kickoff).
			Int("attempt", attempt).
			Msg("results: gave up with legs still pending")
		return report, nil
	}
	if s.scheduler == nil {
		return report, errors.New("results scheduler is not configured")
	}

	next := attempt + 1
	at := s.now().Add(ResultsRetryDelay)
	err = s.scheduler.EnqueueResults(ctx, kickoff, next, at)
	if err != nil && !errors.Is(err, ErrAlreadyExists) {
		return report, fmt.Errorf("enqueue results attempt %d: %w", next, err)
	}
	report.NextAttempt = next
	return report, nil
}

// SendNow sends the 15m reminder for slipID against the service clock,
// skipping the fire window. The sandbox button uses it because its clock is
// frozen.
func (s *Service) SendNow(ctx context.Context, slipID int64) (Report, error) {
	slip, err := s.store.SlipByID(ctx, slipID)
	if errors.Is(err, db.ErrSlipNotFound) {
		return Report{Skipped: "stale"}, nil
	}
	if err != nil {
		return Report{}, fmt.Errorf("load slip %d: %w", slipID, err)
	}
	games, err := s.store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return Report{}, fmt.Errorf("load week %d games: %w", slip.WeekID, err)
	}
	start, ok := slips.FirstKickoff(slip, games)
	if !ok {
		return Report{Skipped: "stale"}, nil
	}
	return s.FireAt(ctx, slipID, start, Checkpoints[0].LeadMinutes, s.now(), false)
}

// Sync makes sure every open slip whose start is ahead has a task for each
// future checkpoint within MaxHorizon. It also schedules one first results
// check per distinct kickoff across the eligible games of OPEN and LOCKED slips
// whose first check is still ahead and within ResultsMaxHorizon. It never
// deletes a task: a stale one fires and skips. For a durable scheduler,
// reminder_tasks and result_checks rows keep a normal pass down to reads with no
// scheduler calls.
func (s *Service) Sync(ctx context.Context, now time.Time) error {
	if s == nil || s.scheduler == nil || s.sender == nil || !s.sender.Enabled() {
		return nil
	}

	active, err := s.store.OpenAndLockedSlips(ctx)
	if err != nil {
		return err
	}
	if len(active) == 0 {
		return nil
	}
	tasks, err := s.store.ReminderTasks(ctx)
	if err != nil {
		return err
	}

	gamesByWeek := make(map[int64][]db.Game)
	loadGames := func(weekID int64) ([]db.Game, error) {
		if games, ok := gamesByWeek[weekID]; ok {
			return games, nil
		}
		games, err := s.store.GamesForWeek(ctx, weekID)
		if err != nil {
			return nil, fmt.Errorf("week %d games: %w", weekID, err)
		}
		gamesByWeek[weekID] = games
		return games, nil
	}

	var errs []error
	resultKickoffs := make(map[int64]time.Time)
	for _, slip := range active {
		games, err := loadGames(slip.WeekID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if slip.Status == db.SlipOpen {
			errs = append(errs, s.syncReminders(ctx, now, slip, games, tasks)...)
		}
		for _, game := range slips.FilterGamesForSlip(games, slip) {
			at := game.Kickoff.Add(ResultsFirstDelay)
			if !at.After(now) || game.Kickoff.Sub(now) > ResultsMaxHorizon {
				continue
			}
			resultKickoffs[game.Kickoff.UTC().Unix()] = game.Kickoff.UTC()
		}
	}
	if len(resultKickoffs) > 0 {
		errs = append(errs, s.syncResults(ctx, resultKickoffs)...)
	}
	return errors.Join(errs...)
}

// syncReminders enqueues future checkpoints for one open slip. The caller has
// loaded its week games and reminder_tasks.
func (s *Service) syncReminders(
	ctx context.Context,
	now time.Time,
	slip db.Slip,
	games []db.Game,
	tasks map[db.ReminderTaskKey]db.ReminderTask,
) []error {
	start, ok := slips.FirstKickoff(slip, games)
	if !ok {
		return nil
	}
	var errs []error
	for _, cp := range Checkpoints {
		at := start.Add(-cp.Lead)
		if !at.After(now) || at.Sub(now) > MaxHorizon {
			continue
		}
		// A durable scheduler keeps its tasks across restarts, so the row alone
		// says the wake-up exists. A non-durable one loses them with the
		// process, so re-enqueue and let the scheduler collapse a repeat.
		key := db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: cp.LeadMinutes}
		if s.scheduler.Durable() {
			if task, ok := tasks[key]; ok && task.Start.Equal(start) {
				continue
			}
		}

		err := s.scheduler.Enqueue(ctx, slip.ID, start, cp.LeadMinutes, at)
		if err != nil && !errors.Is(err, ErrAlreadyExists) {
			s.logger.Warn().
				Err(err).
				Int64("slip", slip.ID).
				Int("lead", cp.LeadMinutes).
				Time("start", start).
				Msg("reminders: enqueue")
			errs = append(errs, err)
			continue
		}
		if err := s.store.UpsertReminderTask(ctx, db.ReminderTask{
			SlipID:      slip.ID,
			LeadMinutes: cp.LeadMinutes,
			Start:       start,
			ScheduledAt: at,
		}); err != nil {
			errs = append(errs, err)
			continue
		}
		s.logger.Info().
			Int64("slip", slip.ID).
			Int("lead", cp.LeadMinutes).
			Time("start", start).
			Time("at", at).
			Msg("reminders: scheduled")
	}
	return errs
}

// syncResults enqueues one first results check per distinct kickoff. A durable
// scheduler trusts result_checks, so a normal pass makes no call; a non-durable
// one re-arms and lets the scheduler collapse repeats.
func (s *Service) syncResults(
	ctx context.Context,
	kickoffs map[int64]time.Time,
) []error {
	checks, err := s.store.ResultChecks(ctx)
	if err != nil {
		return []error{err}
	}
	ordered := make([]time.Time, 0, len(kickoffs))
	for _, kickoff := range kickoffs {
		ordered = append(ordered, kickoff)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Before(ordered[j]) })

	var errs []error
	for _, kickoff := range ordered {
		key := kickoff.UTC().Unix()
		if s.scheduler.Durable() {
			if _, ok := checks[key]; ok {
				continue
			}
		}
		at := kickoff.Add(ResultsFirstDelay)
		if err := s.scheduler.EnqueueResults(
			ctx,
			kickoff,
			1,
			at,
		); err != nil && !errors.Is(err, ErrAlreadyExists) {
			s.logger.Warn().
				Err(err).
				Time("kickoff", kickoff).
				Time("at", at).
				Msg("results: enqueue")
			errs = append(errs, err)
			continue
		}
		if err := s.store.UpsertResultCheck(ctx, db.ResultCheck{Kickoff: kickoff, ScheduledAt: at}); err != nil {
			errs = append(errs, err)
			continue
		}
		s.logger.Info().
			Time("kickoff", kickoff).
			Time("at", at).
			Msg("results: scheduled")
	}
	return errs
}

// SyncNow runs Sync against the service clock.
func (s *Service) SyncNow(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return s.Sync(ctx, s.now())
}

// reminderMessage builds the notification for one person. The tag replaces an
// earlier reminder for the same slip on the device.
func reminderMessage(slip db.Slip, reminder Reminder, cp Checkpoint) push.Message {
	unit := "minutes"
	if cp.LeadMinutes == 1 {
		unit = "minute"
	}
	legs := "legs"
	if reminder.Need == 1 {
		legs = "leg"
	}
	return push.Message{
		Kind:    push.AlertReminder,
		Title:   slip.Name,
		Body:    fmt.Sprintf("Kickoff in %d %s. You still need %d %s.", cp.LeadMinutes, unit, reminder.Need, legs),
		URL:     fmt.Sprintf("/slips/%d", slip.ID),
		Tag:     fmt.Sprintf("slip-%d-reminder", slip.ID),
		Urgency: cp.Urgency,
	}
}
