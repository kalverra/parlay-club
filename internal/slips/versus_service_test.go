package slips_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/slips"
)

type versusServiceFixture struct {
	store    *db.Store
	svc      *slips.Service
	pub      *recordingPublisher
	notifier *recordingNotifier
	now      time.Time
	group    db.Group
	week     db.Week
	ada      db.User
	ben      db.User
	carol    db.User
	game     db.Game
	game2    db.Game
}

func newVersusServiceFixture(t *testing.T) *versusServiceFixture {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC) // before Sunday 1pm ET (18:00 UTC)
	f := &versusServiceFixture{
		store:    store,
		pub:      &recordingPublisher{},
		notifier: &recordingNotifier{},
		now:      now,
	}
	f.svc = slips.New(store, f.pub, func() time.Time { return f.now })
	f.svc.SetNotifier(f.notifier)

	f.ada = createUser(t, store, "Ada")
	f.ben = createUser(t, store, "Ben")
	f.carol = createUser(t, store, "Carol")
	f.group = createGroup(t, store, f.ada)
	_, err := store.JoinByToken(t.Context(), f.ben.ID, f.group.InviteToken)
	require.NoError(t, err)
	_, err = store.JoinByToken(t.Context(), f.carol.ID, f.group.InviteToken)
	require.NoError(t, err)

	f.week = createWeek(t, store, 9)

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	kickoff2 := time.Date(2026, 11, 8, 21, 25, 0, 0, time.UTC)
	f.game, err = store.UpsertGame(t.Context(), db.Game{
		ID:       "g-early",
		WeekID:   f.week.ID,
		HomeTeam: "KC",
		AwayTeam: "BUF",
		Kickoff:  kickoff,
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	f.game2, err = store.UpsertGame(t.Context(), db.Game{
		ID:       "g-late",
		WeekID:   f.week.ID,
		HomeTeam: "SF",
		AwayTeam: "DAL",
		Kickoff:  kickoff2,
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	return f
}

func (f *versusServiceFixture) createVersusSlip(
	t *testing.T,
	legsPerMember int,
	rules db.VersusRules,
	members ...db.User,
) db.Slip {
	t.Helper()
	memberIDs := make([]int64, len(members))
	for i, m := range members {
		memberIDs[i] = m.ID
	}
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(), f.group.ID, f.week.ID, nil, "Sunday Versus",
		db.SlateScopeFullWeek, legsPerMember, memberIDs,
		db.SlipCreateOptions{
			Mode:  db.SlipModeVersus,
			Rules: rules,
		},
	)
	require.NoError(t, err)
	return slip
}

func TestVersusAddLegValidationAndStoredPickHitPct(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	slip := f.createVersusSlip(t, 2, db.VersusRules{
		ChanceRule: db.ChanceRulePerLeg,
		MinPct:     new(40),
		MaxPct:     new(60),
	}, f.ada, f.ben)

	// Out-of-range favorite (-300 => ~75%) is rejected.
	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "MONEYLINE",
		Selection:  "KC ML",
		Odds:       -300,
	})
	require.ErrorIs(t, err, slips.ErrChanceOutOfRange)

	// Unpriced OTHER leg is rejected when a Hit chance rule is active.
	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "OTHER",
		Selection:  "Mystery prop",
		Odds:       0,
	})
	require.ErrorIs(t, err, slips.ErrVersusPricedPickRequired)

	// Legal leg (-110 => 52%) succeeds, stores pick_hit_pct, and suppresses EventLegsAdded.
	leg1, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Selection:  "KC -2.5",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NotNil(t, leg1.PickHitPct)
	assert.Equal(t, 52, *leg1.PickHitPct)
	assert.Empty(t, f.notifier.events, "Versus AddLeg must not emit EventLegsAdded")

	// Updating to an illegal odds value is rejected.
	_, err = f.svc.UpdateLeg(t.Context(), f.ada.ID, db.Leg{
		ID:         leg1.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Selection:  "KC -2.5",
		Odds:       -350,
	})
	require.ErrorIs(t, err, slips.ErrChanceOutOfRange)

	// Updating to another legal value updates PickHitPct.
	updated, err := f.svc.UpdateLeg(t.Context(), f.ada.ID, db.Leg{
		ID:         leg1.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF +2.5",
		Odds:       110,
	})
	require.NoError(t, err)
	require.NotNil(t, updated.PickHitPct)
	assert.Equal(t, 48, *updated.PickHitPct)
}

func TestVersusAddLegsTicketRuleAndStoredPct(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	slip := f.createVersusSlip(t, 2, db.VersusRules{
		ChanceRule: db.ChanceRuleTicket,
		MinPct:     new(5),
		MaxPct:     new(25),
	}, f.ada, f.ben)

	// Batch that brings ticket to ~27% (52% * 52%) is rejected.
	_, err := f.svc.AddLegs(t.Context(), f.ada.ID, slip.ID, []db.Leg{
		{GameID: new(f.game.ID), MarketType: "SPREAD", Selection: "KC -2.5", Odds: -110},
		{GameID: new(f.game2.ID), MarketType: "SPREAD", Selection: "SF -3.5", Odds: -110},
	})
	require.ErrorIs(t, err, slips.ErrTicketChanceOutOfRange)

	// Intermediate single leg is allowed regardless of its individual chance.
	leg1, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "MONEYLINE",
		Selection:  "KC ML",
		Odds:       -200, // 67%
	})
	require.NoError(t, err)
	require.NotNil(t, leg1.PickHitPct)
	assert.Equal(t, 67, *leg1.PickHitPct)

	// Completing leg 2 with +300 (25%) gives 67% * 25% = 17%, inside 5-25%.
	leg2, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game2.ID),
		MarketType: "MONEYLINE",
		Selection:  "DAL ML",
		Odds:       300, // 25%
	})
	require.NoError(t, err)
	require.NotNil(t, leg2.PickHitPct)
	assert.Equal(t, 25, *leg2.PickHitPct)
	assert.Empty(t, f.notifier.events)
}

func TestVersusRejectsVoteFinalizeReopen(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	slip := f.createVersusSlip(t, 1, db.VersusRules{ChanceRule: db.ChanceRuleNone}, f.ada, f.ben)

	leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Selection:  "KC -2.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	require.ErrorIs(t, f.svc.Vote(t.Context(), f.ben.ID, leg.ID, 1), slips.ErrVersusNoVotes)
	require.ErrorIs(t, f.svc.Finalize(t.Context(), f.ada.ID, slip.ID), slips.ErrVersusNoManualLock)
	require.ErrorIs(t, f.svc.Reopen(t.Context(), f.ada.ID, slip.ID), slips.ErrVersusNoManualLock)
}

func TestVersusSetReadyAndPerMemberPlacedIsolation(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	slip := f.createVersusSlip(t, 1, db.VersusRules{ChanceRule: db.ChanceRuleNone}, f.ada, f.ben)

	// SetReady fails on Co-Op slips.
	coopSlip, err := f.store.CreateSlip(
		t.Context(), f.group.ID, f.week.ID, nil, "Co-Op",
		db.SlateScopeFullWeek, 1, []int64{f.ada.ID, f.ben.ID},
	)
	require.NoError(t, err)
	require.ErrorIs(t, f.svc.SetReady(t.Context(), f.ada.ID, coopSlip.ID, true), slips.ErrVersusOnly)

	// Incomplete player cannot mark Ready or Placed.
	require.ErrorIs(t, f.svc.SetReady(t.Context(), f.ada.ID, slip.ID, true), slips.ErrVersusNotReady)
	require.ErrorIs(t, f.svc.SetPlaced(t.Context(), f.ada.ID, slip.ID, true), slips.ErrVersusNotReady)

	adaLeg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Selection:  "KC -2.5",
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = f.svc.AddLeg(t.Context(), f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Selection:  "SF -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	// Both players can mark Ready and Placed pre-kickoff.
	require.NoError(t, f.svc.SetReady(t.Context(), f.ada.ID, slip.ID, true))
	require.NoError(t, f.svc.SetPlaced(t.Context(), f.ada.ID, slip.ID, true))
	require.NoError(t, f.svc.SetPlaced(t.Context(), f.ben.ID, slip.ID, true))

	// Ada deleting her leg clears only Ada's ReadyAt and PlacedAt; Ben stays Placed, no event emitted.
	require.NoError(t, f.svc.DeleteLeg(t.Context(), f.ada.ID, adaLeg.ID))
	assert.Empty(t, f.notifier.events)

	members, err := f.store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	for _, m := range members {
		switch m.User.ID {
		case f.ada.ID:
			assert.Nil(t, m.ReadyAt, "deleting a leg should clear Ada's ReadyAt")
			assert.Nil(t, m.PlacedAt, "deleting a leg should clear Ada's PlacedAt")
		case f.ben.ID:
			assert.NotNil(t, m.PlacedAt, "Ada's edit must not clear Ben's PlacedAt")
		}
	}
}

func TestVersusAutoLockAndRevealTimeGuards(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	slip := f.createVersusSlip(t, 1, db.VersusRules{ChanceRule: db.ChanceRuleNone}, f.ada, f.ben)

	// Ada completes her entry; Ben does not.
	adaLeg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Selection:  "SF -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	// Before first kickoff, AutoLockVersusIfDue is a no-op.
	require.NoError(t, f.svc.AutoLockVersusIfDue(t.Context(), slip.ID))
	got, err := f.store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipOpen, got.Status)

	// Advance clock to first kickoff (g-early).
	f.now = f.game.Kickoff

	// All mutations reject with ErrVersusLocked even before AutoLockVersusIfDue runs.
	_, err = f.svc.AddLeg(t.Context(), f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Selection:  "DAL +3.5",
		Odds:       -110,
	})
	require.ErrorIs(t, err, slips.ErrVersusLocked)
	_, err = f.svc.AddLegs(t.Context(), f.ben.ID, slip.ID, []db.Leg{{
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Selection:  "DAL +3.5",
		Odds:       -110,
	}})
	require.ErrorIs(t, err, slips.ErrVersusLocked)
	_, err = f.svc.UpdateLeg(t.Context(), f.ada.ID, db.Leg{
		ID:         adaLeg.ID,
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Selection:  "SF -4.5",
		Odds:       -110,
	})
	require.ErrorIs(t, err, slips.ErrVersusLocked)
	require.ErrorIs(t, f.svc.DeleteLeg(t.Context(), f.ada.ID, adaLeg.ID), slips.ErrVersusLocked)
	require.ErrorIs(t, f.svc.SetReady(t.Context(), f.ada.ID, slip.ID, true), slips.ErrVersusLocked)
	require.ErrorIs(t, f.svc.AddMember(t.Context(), f.ada.ID, slip.ID, f.carol.ID), slips.ErrVersusLocked)
	require.ErrorIs(t, f.svc.RemoveMember(t.Context(), f.ada.ID, slip.ID, f.ben.ID), slips.ErrVersusLocked)
	_, err = f.svc.UpdateSlip(t.Context(), f.ada.ID, slip.ID, "Renamed", 1)
	require.ErrorIs(t, err, slips.ErrVersusLocked)

	// AutoLockVersusIfDue transitions the slip to LOCKED, sets ReadyAt on valid entry, and writes one activity line.
	require.NoError(t, f.svc.AutoLockVersusIfDue(t.Context(), slip.ID))
	got, err = f.store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, got.Status)

	members, err := f.store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	for _, m := range members {
		if m.User.ID == f.ada.ID {
			assert.NotNil(t, m.ReadyAt)
		} else {
			assert.Nil(t, m.ReadyAt)
		}
	}

	activity, err := f.store.ActivityForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	var found bool
	for _, entry := range activity {
		if entry.Message == "Kickoff reveal: 1 player locked in" {
			found = true
		}
	}
	assert.True(t, found, "expected kickoff reveal system activity entry")

	// Calling AutoLockVersusIfDue again is idempotent.
	beforeCount := len(activity)
	require.NoError(t, f.svc.AutoLockVersusIfDue(t.Context(), slip.ID))
	activity, err = f.store.ActivityForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Len(t, activity, beforeCount)
}

func TestVersusAutoLockLeavesZeroValidEntriesOpen(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	slip := f.createVersusSlip(t, 2, db.VersusRules{ChanceRule: db.ChanceRuleNone}, f.ada, f.ben)

	// Ada picks only 1 of 2 legs.
	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Selection:  "SF -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	f.now = f.game.Kickoff
	require.NoError(t, f.svc.AutoLockVersusIfDue(t.Context(), slip.ID))

	got, err := f.store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipOpen, got.Status, "zero-entry Versus slip stays OPEN for StepClosed")
}

func TestVersusUpdateSlipIncreasingLegsClearsReady(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	slip := f.createVersusSlip(t, 1, db.VersusRules{ChanceRule: db.ChanceRuleNone}, f.ada, f.ben)

	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Selection:  "KC -2.5",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, f.svc.SetReady(t.Context(), f.ada.ID, slip.ID, true))

	// Same legs_per_member keeps ReadyAt intact.
	_, err = f.svc.UpdateSlip(t.Context(), f.ada.ID, slip.ID, "Renamed Duel", 1)
	require.NoError(t, err)
	members, err := f.store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	for _, m := range members {
		if m.User.ID == f.ada.ID {
			assert.NotNil(t, m.ReadyAt, "renaming without increasing legs_per_member must keep ReadyAt")
		}
	}

	// Increasing legs_per_member invalidates completeness and clears ReadyAt.
	_, err = f.svc.UpdateSlip(t.Context(), f.ada.ID, slip.ID, "Renamed Duel", 2)
	require.NoError(t, err)
	members, err = f.store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	for _, m := range members {
		if m.User.ID == f.ada.ID {
			assert.Nil(t, m.ReadyAt, "increasing legs_per_member must clear ReadyAt")
		}
	}
}
