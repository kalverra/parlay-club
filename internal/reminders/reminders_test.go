package reminders_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/reminders"
	"github.com/kalverra/parlay-club/internal/slips"
)

// sundayKickoff is the start of a Sunday-main slip in the tests.
var sundayKickoff = time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)

// dueMember is one active or inactive member, locked when locked is true.
func dueMember(id int64, name string, active, locked bool) db.SlipMember {
	member := db.SlipMember{User: db.User{ID: id, Name: name, Active: active}}
	if locked {
		at := sundayKickoff.Add(-2 * time.Hour)
		member.LockedAt = &at
	}
	return member
}

// dueGame is one scheduled game.
func dueGame(id string, kickoff time.Time) db.Game {
	return db.Game{ID: id, Kickoff: kickoff, Status: db.GameScheduled}
}

// dueLeg is one pick owned by userID.
func dueLeg(userID int64) db.Leg {
	return db.Leg{UserID: userID, Selection: "BUF ML"}
}

func TestDueRemindsPeopleWhoStillHaveWork(t *testing.T) {
	t.Parallel()

	slip := db.Slip{
		ID:            7,
		Name:          "Sunday Slate",
		LegsPerMember: 2,
		Status:        db.SlipOpen,
		SlateScope:    db.SlateScopeSundayMain,
	}
	games := []db.Game{dueGame("sun", sundayKickoff)}
	members := []db.SlipMember{
		dueMember(1, "Ada", true, false),
		dueMember(2, "Ben", true, false),
		dueMember(3, "Cleo", true, true),
		dueMember(4, "Dex", false, false),
	}
	legs := []db.Leg{dueLeg(2), dueLeg(2)}

	got := reminders.Due(slip, members, legs, games, sundayKickoff, 15, sundayKickoff.Add(-15*time.Minute))

	assert.Equal(t, []reminders.Reminder{
		{UserID: 1, Step: slips.StepPick, Need: 2},
		{UserID: 2, Step: slips.StepLockIn},
	}, got, "a lock_in member hears, a locked member waits, and an inactive member is skipped")
}

func TestDueLeavesOutEveryoneElse(t *testing.T) {
	t.Parallel()

	slip := db.Slip{
		ID:            7,
		Name:          "Sunday Slate",
		LegsPerMember: 2,
		Status:        db.SlipOpen,
		SlateScope:    db.SlateScopeSundayMain,
	}
	games := []db.Game{dueGame("sun", sundayKickoff)}
	allLocked := []db.SlipMember{
		dueMember(1, "Ada", true, true),
		dueMember(2, "Ben", true, true),
	}
	legs := []db.Leg{dueLeg(1), dueLeg(1), dueLeg(2), dueLeg(2)}

	got := reminders.Due(slip, allLocked, legs, games, sundayKickoff, 15, sundayKickoff.Add(-15*time.Minute))
	assert.Empty(t, got, "export members have nothing left to do")

	locked := slip
	locked.Status = db.SlipLocked
	got = reminders.Due(locked, allLocked, legs, games, sundayKickoff, 15, sundayKickoff.Add(-15*time.Minute))
	assert.Empty(t, got, "a locked slip is stale")
}

func TestDueHonorsTheFireWindow(t *testing.T) {
	t.Parallel()

	slip := db.Slip{
		ID:            7,
		LegsPerMember: 2,
		Status:        db.SlipOpen,
		SlateScope:    db.SlateScopeSundayMain,
	}
	games := []db.Game{dueGame("sun", sundayKickoff)}
	members := []db.SlipMember{dueMember(1, "Ada", true, false)}

	windows := []struct {
		lead    int
		outside []time.Duration
		inside  []time.Duration
	}{
		{
			lead:    15,
			outside: []time.Duration{-21 * time.Minute, -9 * time.Minute},
			inside:  []time.Duration{-20 * time.Minute, -15 * time.Minute, -10 * time.Minute},
		},
		{
			lead:    5,
			outside: []time.Duration{-8 * time.Minute, -2 * time.Minute},
			inside:  []time.Duration{-7 * time.Minute, -5 * time.Minute, -3 * time.Minute},
		},
		{
			lead:    2,
			outside: []time.Duration{-4 * time.Minute, -89 * time.Second},
			inside:  []time.Duration{-3 * time.Minute, -2 * time.Minute, -90 * time.Second},
		},
		{
			lead:    1,
			outside: []time.Duration{-91 * time.Second, 0, time.Second},
			inside:  []time.Duration{-90 * time.Second, -1 * time.Minute, -time.Second},
		},
	}

	for _, w := range windows {
		for _, offset := range w.outside {
			assert.Empty(t, reminders.Due(slip, members, nil, games, sundayKickoff, w.lead, sundayKickoff.Add(offset)),
				"lead=%d offset=%v", w.lead, offset)
		}
		for _, offset := range w.inside {
			assert.Len(t, reminders.Due(slip, members, nil, games, sundayKickoff, w.lead, sundayKickoff.Add(offset)), 1,
				"lead=%d offset=%v", w.lead, offset)
		}
	}

	assert.Empty(t, reminders.Due(slip, members, nil, games, sundayKickoff, 20, sundayKickoff.Add(-20*time.Minute)),
		"unknown checkpoint is stale")
}

func TestDueIgnoresAMovedStartAndLaterKickoffs(t *testing.T) {
	t.Parallel()

	later := sundayKickoff.Add(3 * time.Hour)
	slip := db.Slip{
		ID:            7,
		LegsPerMember: 2,
		Status:        db.SlipOpen,
		SlateScope:    db.SlateScopeSundayMain,
	}
	games := []db.Game{dueGame("early", sundayKickoff), dueGame("late", later)}
	members := []db.SlipMember{dueMember(1, "Ada", true, false)}

	assert.Empty(t, reminders.Due(
		slip, members, nil, games, later, 15, later.Add(-15*time.Minute),
	), "a later kickoff is not the slip start")

	past := sundayKickoff.Add(30 * time.Minute)
	assert.Empty(t, reminders.Due(
		slip, members, nil, games, sundayKickoff, 15, past,
	), "a start that already passed cannot send")
}

func TestDueUsesOnlyTheSlipsScopedGames(t *testing.T) {
	t.Parallel()

	thursday := time.Date(2026, 11, 6, 1, 20, 0, 0, time.UTC)
	games := []db.Game{dueGame("thu", thursday), dueGame("sun", sundayKickoff)}
	slip := db.Slip{
		ID:            7,
		LegsPerMember: 2,
		Status:        db.SlipOpen,
		SlateScope:    db.SlateScopeCustom,
		GameIDs:       []string{"sun"},
	}
	members := []db.SlipMember{dueMember(1, "Ada", true, false)}

	assert.Empty(t, reminders.Due(
		slip, members, nil, games, thursday, 15, thursday.Add(-15*time.Minute),
	), "Thursday is outside the custom slip")

	assert.Len(t, reminders.Due(
		slip, members, nil, games, sundayKickoff, 15, sundayKickoff.Add(-15*time.Minute),
	), 1)
}

// recordingSender records every send.
type recordingSender struct {
	enabled  bool
	calls    []int64
	messages []push.Message
}

func (s *recordingSender) Enabled() bool { return s.enabled }

func (s *recordingSender) SendToUsers(_ context.Context, userIDs []int64, m push.Message) {
	s.calls = append(s.calls, userIDs...)
	s.messages = append(s.messages, m)
}

func TestFireSendsOncePerPersonPerCheckpoint(t *testing.T) {
	t.Parallel()

	store, slip, users := seedReminderSlip(t, []time.Time{sundayKickoff})
	sender := &recordingSender{enabled: true}
	now := sundayKickoff.Add(-15 * time.Minute)
	service := reminders.New(reminders.Deps{
		Store:  store,
		Sender: sender,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	base, err := store.GamesForWeek(t.Context(), slip.WeekID)
	require.NoError(t, err)
	start, ok := slips.FirstKickoff(slip, base)
	require.True(t, ok)

	report, err := service.Fire(t.Context(), slip.ID, start, 15)
	require.NoError(t, err)
	assert.Equal(t, len(users), report.Sent)
	assert.ElementsMatch(t, []int64{users[0].ID, users[1].ID}, sender.calls)

	report, err = service.Fire(t.Context(), slip.ID, start, 15)
	require.NoError(t, err)
	assert.Zero(t, report.Sent, "the push_log rows stop a retry for the same checkpoint")
	assert.Len(t, sender.calls, len(users), "no second send")

	require.NotEmpty(t, sender.messages)
	assert.Equal(t, slip.Name, sender.messages[0].Title)
	assert.Equal(t, "/slips/"+strconv.FormatInt(slip.ID, 10), sender.messages[0].URL)
	assert.Equal(t, "slip-"+strconv.FormatInt(slip.ID, 10)+"-reminder", sender.messages[0].Tag)
	assert.Equal(t, "Kickoff in 15 minutes. You still need 2 legs.", sender.messages[0].Body)
	assert.Equal(t, push.UrgencyNormal, sender.messages[0].Urgency)

	// Lock user 0 in before the 5m checkpoint; only user 1 should receive 5m, 2m, 1m.
	gameID := "game-0"
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: users[0].ID, GameID: &gameID,
		Selection: "BUF ML", Odds: -110,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: users[0].ID, GameID: &gameID,
		Selection: "MIA +3.5", Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetSlipMemberLock(t.Context(), slip.ID, users[0].ID, &now))

	checks := []struct {
		lead int
		body string
	}{
		{lead: 5, body: "Kickoff in 5 minutes. You still need 2 legs."},
		{lead: 2, body: "Kickoff in 2 minutes. You still need 2 legs."},
		{lead: 1, body: "Kickoff in 1 minute. You still need 2 legs."},
	}
	for _, c := range checks {
		before := len(sender.messages)
		now = sundayKickoff.Add(-time.Duration(c.lead) * time.Minute)
		report, err = service.Fire(t.Context(), slip.ID, start, c.lead)
		require.NoError(t, err)
		assert.Equal(t, 1, report.Sent, "lead=%d", c.lead)
		require.Len(t, sender.messages, before+1)
		msg := sender.messages[before]
		assert.Equal(t, c.body, msg.Body)
		assert.Equal(t, push.UrgencyHigh, msg.Urgency)
		assert.Equal(t, "slip-"+strconv.FormatInt(slip.ID, 10)+"-reminder", msg.Tag)
	}
}

func TestFireSkipsStaleAndUnconfiguredFires(t *testing.T) {
	t.Parallel()

	store, slip, _ := seedReminderSlip(t, []time.Time{sundayKickoff})
	now := sundayKickoff.Add(-15 * time.Minute)
	sender := &recordingSender{enabled: true}
	service := reminders.New(reminders.Deps{
		Store:  store,
		Sender: sender,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	report, err := service.Fire(t.Context(), slip.ID, sundayKickoff.Add(time.Hour), 15)
	require.NoError(t, err)
	assert.Equal(t, "stale", report.Skipped)

	report, err = service.Fire(t.Context(), slip.ID, sundayKickoff, 20)
	require.NoError(t, err)
	assert.Equal(t, "stale", report.Skipped)

	early := reminders.New(reminders.Deps{
		Store:  store,
		Sender: sender,
		Now:    func() time.Time { return sundayKickoff.Add(-25 * time.Minute) },
		Logger: zerolog.Nop(),
	})
	report, err = early.Fire(t.Context(), slip.ID, sundayKickoff, 15)
	require.NoError(t, err)
	assert.Equal(t, "stale", report.Skipped)

	off := reminders.New(reminders.Deps{
		Store:  store,
		Sender: &recordingSender{enabled: false},
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})
	report, err = off.Fire(t.Context(), slip.ID, sundayKickoff, 15)
	require.NoError(t, err)
	assert.Equal(t, "disabled", report.Skipped)
	assert.Empty(t, sender.calls)
}

func TestSendNowSkipsTheWindow(t *testing.T) {
	t.Parallel()

	store, slip, users := seedReminderSlip(t, []time.Time{sundayKickoff})
	sender := &recordingSender{enabled: true}
	service := reminders.New(reminders.Deps{
		Store:  store,
		Sender: sender,
		Now:    func() time.Time { return sundayKickoff.Add(-6 * time.Hour) },
		Logger: zerolog.Nop(),
	})

	report, err := service.SendNow(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, len(users), report.Sent)
	require.NotEmpty(t, sender.messages)
	assert.Equal(t, "Kickoff in 15 minutes. You still need 2 legs.", sender.messages[0].Body)
	assert.Equal(t, push.UrgencyNormal, sender.messages[0].Urgency)
}
