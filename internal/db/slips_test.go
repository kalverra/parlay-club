package db_test

import (
	"encoding/hex"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// createTestGroup makes a group owned by owner.
func createTestGroup(t *testing.T, store *db.Store, owner db.User) db.Group {
	t.Helper()

	group, err := store.Create(t.Context(), owner.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	return group
}

// createTestWeek upserts one week.
func createTestWeek(t *testing.T, store *db.Store, weekNum int) db.Week {
	t.Helper()

	week, err := store.UpsertWeek(t.Context(), 2026, 2, weekNum)
	require.NoError(t, err)
	return week
}

// createTestSlip creates a slip whose members are the given users with default scope.
func createTestSlip(
	t *testing.T,
	store *db.Store,
	group db.Group,
	week db.Week,
	name string,
	legsPerMember int,
	members ...db.User,
) db.Slip {
	t.Helper()
	return createTestSlipWithScope(t, store, group, week, name, db.SlateScopeSundayMain, legsPerMember, members...)
}

// createTestSlipWithScope creates a slip with an explicit slate scope.
func createTestSlipWithScope(
	t *testing.T,
	store *db.Store,
	group db.Group,
	week db.Week,
	name string,
	scope db.SlateScope,
	legsPerMember int,
	members ...db.User,
) db.Slip {
	t.Helper()

	ids := make([]int64, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.ID)
	}
	slip, err := store.CreateSlip(t.Context(), group.ID, week.ID, nil, name, scope, legsPerMember, ids)
	require.NoError(t, err)
	return slip
}

func TestCreateSlipStoresTheSlipAndMembers(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)

	slip := createTestSlip(t, store, group, week, "  Week 9  ", 3, ada, bob)

	assert.Positive(t, slip.ID)
	assert.Equal(t, group.ID, slip.GroupID)
	assert.Equal(t, week.ID, slip.WeekID)
	assert.Equal(t, "Week 9", slip.Name, "the name is trimmed")
	assert.Equal(t, db.SlateScopeSundayMain, slip.SlateScope)
	assert.Equal(t, 3, slip.LegsPerMember)
	assert.Equal(t, db.SlipOpen, slip.Status)
	assert.Equal(t, parlay.Pending, slip.Result)
	assert.False(t, slip.CreatedAt.IsZero())

	stored, err := store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, slip, stored)

	members, err := store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Len(t, members, 2)
	assert.Equal(t, ada, members[0].User)
	assert.Nil(t, members[0].PlacedAt)
	assert.Equal(t, bob, members[1].User)
	assert.Nil(t, members[1].PlacedAt)

	ids, err := store.SlipMemberIDs(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, bob.ID}, ids)
}

func TestCreateSlipStoresExplicitSlateScope(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)

	thuSlip := createTestSlipWithScope(t, store, group, week, "Thursday Night", db.SlateScopeThursday, 2, ada)
	assert.Equal(t, db.SlateScopeThursday, thuSlip.SlateScope)

	weekendSlip := createTestSlipWithScope(t, store, group, week, "Weekend Slate", db.SlateScopeWeekend, 2, ada)
	assert.Equal(t, db.SlateScopeWeekend, weekendSlip.SlateScope)

	fullSlip := createTestSlipWithScope(t, store, group, week, "Full Week", db.SlateScopeFullWeek, 2, ada)
	assert.Equal(t, db.SlateScopeFullWeek, fullSlip.SlateScope)

	// Blank slate scope defaults to SlateScopeSundayMain.
	defaultSlip, err := store.CreateSlip(t.Context(), group.ID, week.ID, nil, "Default Slip", "", 2, []int64{ada.ID})
	require.NoError(t, err)
	assert.Equal(t, db.SlateScopeSundayMain, defaultSlip.SlateScope)
}

func TestCreateSlipValidatesItsInput(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)

	tests := map[string]struct {
		name          string
		scope         db.SlateScope
		legsPerMember int
		memberIDs     []int64
		want          error
	}{
		"blank name": {
			name:          "  ",
			scope:         db.SlateScopeSundayMain,
			legsPerMember: 2,
			memberIDs:     []int64{ada.ID},
			want:          db.ErrSlipNameRequired,
		},
		"invalid scope": {
			name:          "Week 9",
			scope:         "bogus",
			legsPerMember: 2,
			memberIDs:     []int64{ada.ID},
			want:          db.ErrSlateScopeInvalid,
		},
		"zero legs": {
			name:          "Week 9",
			scope:         db.SlateScopeSundayMain,
			legsPerMember: 0,
			memberIDs:     []int64{ada.ID},
			want:          db.ErrLegsPerMemberRange,
		},
		"too many legs": {
			name:          "Week 9",
			scope:         db.SlateScopeSundayMain,
			legsPerMember: 6,
			memberIDs:     []int64{ada.ID},
			want:          db.ErrLegsPerMemberRange,
		},
		"no members": {
			name:          "Week 9",
			scope:         db.SlateScopeSundayMain,
			legsPerMember: 2,
			memberIDs:     nil,
			want:          db.ErrSlipMembersRequired,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := store.CreateSlip(
				t.Context(), group.ID, week.ID, nil, test.name, test.scope, test.legsPerMember, test.memberIDs)
			require.ErrorIs(t, err, test.want)

			slips, err := store.SlipsForWeek(t.Context(), group.ID, week.ID)
			require.NoError(t, err)
			assert.Empty(t, slips, "a refused slip writes nothing")
		})
	}
}

func TestCreateSlipIgnoresDuplicateMembers(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)

	slip, err := store.CreateSlip(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Week 9",
		db.SlateScopeSundayMain,
		2,
		[]int64{ada.ID, ada.ID},
	)
	require.NoError(t, err)

	ids, err := store.SlipMemberIDs(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID}, ids)
}

func TestCreateSlipScheduleIDAndDuplicateName(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)

	sched, err := store.CreateGroupSlipSchedule(t.Context(), group.ID, "Sunday Sched", db.SlateScopeSundayMain, 2)
	require.NoError(t, err)

	slip, err := store.CreateSlip(
		t.Context(),
		group.ID,
		week.ID,
		&sched.ID,
		"Sunday Sched",
		db.SlateScopeSundayMain,
		2,
		[]int64{ada.ID},
	)
	require.NoError(t, err)
	require.NotNil(t, slip.ScheduleID)
	assert.Equal(t, sched.ID, *slip.ScheduleID)

	// Creating another slip with the same name in the same group and week must fail with ErrSlipNameTaken.
	_, err = store.CreateSlip(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Sunday Sched",
		db.SlateScopeSundayMain,
		2,
		[]int64{ada.ID},
	)
	assert.ErrorIs(t, err, db.ErrSlipNameTaken)
}

func TestSlipsForWeekReturnsTheGroupsSlipsNewestFirst(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	other := createTestGroup(t, store, bob)
	week := createTestWeek(t, store, 9)
	older := createTestWeek(t, store, 8)

	first := createTestSlip(t, store, group, week, "Week 9", 2, ada)
	second := createTestSlip(t, store, group, week, "Week 9 #2", 2, ada)
	createTestSlip(t, store, other, week, "Their Week 9", 2, bob)
	createTestSlip(t, store, group, older, "Week 8", 2, ada)

	_, err := database.ExecContext(t.Context(),
		"UPDATE slips SET created_at = '2026-01-01T00:00:00Z' WHERE id = ?", first.ID)
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"UPDATE slips SET created_at = '2026-01-02T00:00:00Z' WHERE id = ?", second.ID)
	require.NoError(t, err)
	first.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	second.CreatedAt = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

	slips, err := store.SlipsForWeek(t.Context(), group.ID, week.ID)
	require.NoError(t, err)
	assert.Equal(t, []db.Slip{second, first}, slips)

	newest, err := store.NewestSlipForWeek(t.Context(), group.ID, week.ID)
	require.NoError(t, err)
	assert.Equal(t, second.ID, newest.ID)
}

func TestSlipIDsForWeekReturnsEveryGroupsSlips(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	other := createTestGroup(t, store, bob)
	week := createTestWeek(t, store, 9)
	older := createTestWeek(t, store, 8)

	first := createTestSlip(t, store, group, week, "Week 9", 2, ada)
	second := createTestSlip(t, store, other, week, "Their Week 9", 2, bob)
	createTestSlip(t, store, group, older, "Week 8", 2, ada)

	ids, err := store.SlipIDsForWeek(t.Context(), week.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []int64{first.ID, second.ID}, ids)
}

func TestSlipsWithLegsForWeekFiltersByGroupAndStatus(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	groupA := createTestGroup(t, store, ada)
	groupB := createTestGroup(t, store, bob)
	week9 := createTestWeek(t, store, 9)
	week8 := createTestWeek(t, store, 8)

	// Week 9, Group A: one GRADED with two legs, one OPEN with one leg.
	aGraded := createTestSlip(t, store, groupA, week9, "A Graded", 2, ada)
	aGradedLeg1, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: aGraded.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML", Odds: -140,
	})
	require.NoError(t, err)
	aGradedLeg2, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: aGraded.ID, UserID: ada.ID, MarketType: "TOTAL", Selection: "Over 47.5", Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(t.Context(), aGraded.ID, parlay.Won, db.SlipGraded))
	aGraded, err = store.SlipByID(t.Context(), aGraded.ID)
	require.NoError(t, err)

	aOpen := createTestSlip(t, store, groupA, week9, "A Open", 2, ada)
	aOpenLeg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: aOpen.ID, UserID: ada.ID, MarketType: "ML", Selection: "KC ML", Odds: -120,
	})
	require.NoError(t, err)

	// Week 9, Group B: one GRADED with zero legs, one LOCKED with one leg.
	bGraded := createTestSlip(t, store, groupB, week9, "B Graded Empty", 2, bob)
	require.NoError(t, store.SetSlipGrade(t.Context(), bGraded.ID, parlay.Lost, db.SlipGraded))
	bGraded, err = store.SlipByID(t.Context(), bGraded.ID)
	require.NoError(t, err)

	bLocked := createTestSlip(t, store, groupB, week9, "B Locked", 2, bob)
	bLockedLeg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: bLocked.ID, UserID: bob.ID, MarketType: "SPREAD", Selection: "MIA +3.5", Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetSlipStatus(t.Context(), bLocked.ID, db.SlipLocked))
	bLocked, err = store.SlipByID(t.Context(), bLocked.ID)
	require.NoError(t, err)

	// Week 8, Group A: must not leak into Week 9 queries.
	otherWeek := createTestSlip(t, store, groupA, week8, "Week 8 Graded", 2, ada)
	require.NoError(t, store.SetSlipGrade(t.Context(), otherWeek.ID, parlay.Won, db.SlipGraded))

	// Invalid status is rejected.
	_, err = store.SlipsWithLegsForWeek(t.Context(), week9.ID, 0, db.SlipStatus("BOGUS"))
	require.ErrorIs(t, err, db.ErrSlipStatusInvalid)

	// All groups, all statuses in week 9 (oldest slip ID first).
	all, err := store.SlipsWithLegsForWeek(t.Context(), week9.ID, 0, "")
	require.NoError(t, err)
	assert.Equal(t, []db.SlipWithLegs{
		{Slip: aGraded, Legs: []db.Leg{aGradedLeg1, aGradedLeg2}},
		{Slip: aOpen, Legs: []db.Leg{aOpenLeg}},
		{Slip: bGraded, Legs: []db.Leg{}},
		{Slip: bLocked, Legs: []db.Leg{bLockedLeg}},
	}, all)

	// All groups, GRADED only.
	graded, err := store.SlipsWithLegsForWeek(t.Context(), week9.ID, 0, db.SlipGraded)
	require.NoError(t, err)
	assert.Equal(t, []db.SlipWithLegs{
		{Slip: aGraded, Legs: []db.Leg{aGradedLeg1, aGradedLeg2}},
		{Slip: bGraded, Legs: []db.Leg{}},
	}, graded)

	// Group A, all statuses.
	groupAAll, err := store.SlipsWithLegsForWeek(t.Context(), week9.ID, groupA.ID, "")
	require.NoError(t, err)
	assert.Equal(t, []db.SlipWithLegs{
		{Slip: aGraded, Legs: []db.Leg{aGradedLeg1, aGradedLeg2}},
		{Slip: aOpen, Legs: []db.Leg{aOpenLeg}},
	}, groupAAll)

	// Group A, GRADED only.
	groupAGraded, err := store.SlipsWithLegsForWeek(t.Context(), week9.ID, groupA.ID, db.SlipGraded)
	require.NoError(t, err)
	assert.Equal(t, []db.SlipWithLegs{
		{Slip: aGraded, Legs: []db.Leg{aGradedLeg1, aGradedLeg2}},
	}, groupAGraded)

	// Week with no matching slips returns empty non-nil slice.
	none, err := store.SlipsWithLegsForWeek(t.Context(), week8.ID, groupB.ID, "")
	require.NoError(t, err)
	assert.Empty(t, none)
}

func TestNewestSlipForWeekReportsAMissingWeek(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)

	_, err := store.NewestSlipForWeek(t.Context(), group.ID, week.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound)
}

func TestPreviousSlipCopiesFromTheSameWeekThenEarlierWeeks(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	other := createTestGroup(t, store, bob)
	week8 := createTestWeek(t, store, 8)
	week9 := createTestWeek(t, store, 9)
	week10 := createTestWeek(t, store, 10)

	_, err := store.PreviousSlip(t.Context(), group.ID, week10.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound, "a group with no slip has no previous one")

	first := createTestSlip(t, store, group, week9, "Week 9", 3, ada)
	createTestSlip(t, store, other, week9, "Their Week 9", 5, bob)
	_, err = database.ExecContext(t.Context(),
		"UPDATE slips SET created_at = '2026-01-01T00:00:00Z' WHERE id = ?", first.ID)
	require.NoError(t, err)

	previous, err := store.PreviousSlip(t.Context(), group.ID, week10.ID)
	require.NoError(t, err)
	assert.Equal(t, first.ID, previous.ID, "the latest earlier week is the previous slip")

	second := createTestSlip(t, store, group, week9, "Week 9 #2", 4, ada)
	_, err = database.ExecContext(t.Context(),
		"UPDATE slips SET created_at = '2026-12-01T00:00:00Z' WHERE id = ?", second.ID)
	require.NoError(t, err)

	previous, err = store.PreviousSlip(t.Context(), group.ID, week9.ID)
	require.NoError(t, err)
	assert.Equal(t, second.ID, previous.ID, "a second slip in the week copies that week's latest")

	previous, err = store.PreviousSlip(t.Context(), group.ID, week8.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound, "nothing before the first slip")
}

func TestSlipMembersReadsPlacedTimes(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, bob)

	placedAt := time.Date(2026, 11, 7, 17, 45, 0, 0, time.UTC)
	require.NoError(t, store.SetSlipMemberPlaced(t.Context(), slip.ID, ada.ID, &placedAt))

	members, err := store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Len(t, members, 2)
	require.NotNil(t, members[0].PlacedAt)
	assert.True(t, placedAt.Equal(*members[0].PlacedAt))
	assert.Nil(t, members[1].PlacedAt)

	require.NoError(t, store.SetSlipMemberPlaced(t.Context(), slip.ID, ada.ID, nil))
	members, err = store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Nil(t, members[0].PlacedAt, "a nil time clears placed_at")

	nonMember := createUser(t, store, "Sam")
	require.ErrorIs(t,
		store.SetSlipMemberPlaced(t.Context(), slip.ID, nonMember.ID, &placedAt), db.ErrSlipMemberNotFound)
}

func TestClearSlipPlaced(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	sam := createUser(t, store, "Sam")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, bob, sam)

	placedAt := time.Date(2026, 11, 7, 17, 45, 0, 0, time.UTC)
	require.NoError(t, store.SetSlipMemberPlaced(t.Context(), slip.ID, sam.ID, &placedAt))
	require.NoError(t, store.SetSlipMemberPlaced(t.Context(), slip.ID, ada.ID, &placedAt))

	cleared, err := store.ClearSlipPlaced(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, sam.ID}, cleared)

	members, err := store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	for _, member := range members {
		assert.Nil(t, member.PlacedAt, member.User.Name)
	}

	clearedAgain, err := store.ClearSlipPlaced(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Empty(t, clearedAgain)
}

func TestAddAndRemoveSlipMember(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	require.NoError(t, store.AddSlipMember(t.Context(), slip.ID, bob.ID))
	require.NoError(t, store.AddSlipMember(t.Context(), slip.ID, bob.ID), "adding twice changes nothing")

	ids, err := store.SlipMemberIDs(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, bob.ID}, ids)

	require.NoError(t, store.RemoveSlipMember(t.Context(), slip.ID, bob.ID))
	ids, err = store.SlipMemberIDs(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID}, ids)

	require.ErrorIs(t,
		store.RemoveSlipMember(t.Context(), slip.ID, bob.ID), db.ErrSlipMemberNotFound)
	require.ErrorIs(t,
		store.SetSlipMemberPlaced(t.Context(), slip.ID, bob.ID, nil), db.ErrSlipMemberNotFound)
}

func TestUpdateSlipChangesNameAndLegCount(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	updated, err := store.UpdateSlip(t.Context(), slip.ID, "  Sunday Six  ", 4)
	require.NoError(t, err)
	assert.Equal(t, "Sunday Six", updated.Name)
	assert.Equal(t, 4, updated.LegsPerMember)

	stored, err := store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, updated, stored)

	_, err = store.UpdateSlip(t.Context(), slip.ID, " ", 4)
	require.ErrorIs(t, err, db.ErrSlipNameRequired)
	_, err = store.UpdateSlip(t.Context(), slip.ID, "Sunday Six", 0)
	require.ErrorIs(t, err, db.ErrLegsPerMemberRange)
	_, err = store.UpdateSlip(t.Context(), 404, "Sunday Six", 2)
	require.ErrorIs(t, err, db.ErrSlipNotFound)
}

func TestSetSlipGrade(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	require.NoError(t,
		store.SetSlipGrade(t.Context(), slip.ID, parlay.Lost, db.SlipGraded))
	stored, err := store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Lost, stored.Result)
	assert.Equal(t, db.SlipGraded, stored.Status)

	require.ErrorIs(t,
		store.SetSlipGrade(t.Context(), slip.ID, parlay.NeedsGrading, db.SlipGraded),
		db.ErrSlipResultInvalid)
	require.ErrorIs(t,
		store.SetSlipGrade(t.Context(), slip.ID, parlay.Won, db.SlipStatus("nope")),
		db.ErrSlipStatusInvalid)
	require.ErrorIs(t,
		store.SetSlipGrade(t.Context(), 404, parlay.Won, db.SlipGraded), db.ErrSlipNotFound)
}

func TestSetSlipStatus(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	require.NoError(t, store.SetSlipStatus(t.Context(), slip.ID, db.SlipLocked))
	stored, err := store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, stored.Status)

	require.NoError(t, store.SetSlipStatus(t.Context(), slip.ID, db.SlipGraded))
	stored, err = store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipGraded, stored.Status)

	require.ErrorIs(t,
		store.SetSlipStatus(t.Context(), slip.ID, db.SlipStatus("nope")), db.ErrSlipStatusInvalid)
	require.ErrorIs(t,
		store.SetSlipStatus(t.Context(), 404, db.SlipOpen), db.ErrSlipNotFound)
}

func TestSlateScopeLabel(t *testing.T) {
	t.Parallel()

	assert.True(t, db.SlateScopeSundayMain.Valid())
	assert.True(t, db.SlateScopeThursday.Valid())
	assert.True(t, db.SlateScopeWeekend.Valid())
	assert.True(t, db.SlateScopeFullWeek.Valid())
	assert.False(t, db.SlateScope("unknown").Valid())
	assert.False(t, db.SlateScope("").Valid())

	assert.Equal(t, "Sunday Slate", db.SlateScopeSundayMain.Label())
	assert.Equal(t, "Thursday Slate", db.SlateScopeThursday.Label())
	assert.Equal(t, "Weekend Slate", db.SlateScopeWeekend.Label())
	assert.Equal(t, "Full Week", db.SlateScopeFullWeek.Label())
	assert.Equal(t, "Sunday Slate", db.SlateScope("unknown").Label())
	assert.Equal(t, "Sunday Slate", db.SlateScope("").Label())
}

func TestSlateScopeMatches(t *testing.T) {
	t.Parallel()

	// 2026-11-05 is Thursday, 2026-11-06 is Friday, 2026-11-07 is Saturday,
	// 2026-11-08 is Sunday, 2026-11-09 is Monday, 2026-11-10 is Tuesday.
	loc, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	thuAfternoon := time.Date(2026, 11, 5, 13, 0, 0, 0, loc)
	thuNight := time.Date(2026, 11, 5, 20, 15, 0, 0, loc)
	fri := time.Date(2026, 11, 6, 15, 0, 0, 0, loc)
	friNight := time.Date(2026, 11, 6, 20, 15, 0, 0, loc)
	sat := time.Date(2026, 11, 7, 16, 30, 0, 0, loc)
	satNight := time.Date(2026, 11, 7, 20, 15, 0, 0, loc)
	sunLondon := time.Date(2026, 11, 8, 9, 30, 0, 0, loc)
	sunAfternoon := time.Date(2026, 11, 8, 13, 0, 0, 0, loc)
	sunNight := time.Date(2026, 11, 8, 20, 20, 0, 0, loc)
	monNight := time.Date(2026, 11, 9, 20, 15, 0, 0, loc)
	tue := time.Date(2026, 11, 10, 19, 0, 0, 0, loc)

	// SlateScopeThursday matches only Thursday kickoffs in Eastern time.
	assert.True(t, db.SlateScopeThursday.Matches(thuAfternoon))
	assert.True(t, db.SlateScopeThursday.Matches(thuNight))
	assert.True(t, db.SlateScopeThursday.Matches(thuNight.UTC())) // Friday in UTC
	assert.False(t, db.SlateScopeThursday.Matches(fri))
	assert.False(t, db.SlateScopeThursday.Matches(sat))
	assert.False(t, db.SlateScopeThursday.Matches(sunLondon))
	assert.False(t, db.SlateScopeThursday.Matches(sunAfternoon))
	assert.False(t, db.SlateScopeThursday.Matches(sunNight))
	assert.False(t, db.SlateScopeThursday.Matches(monNight))
	assert.False(t, db.SlateScopeThursday.Matches(tue))

	// SlateScopeSundayMain matches Sunday and Monday kickoffs in Eastern time.
	assert.False(t, db.SlateScopeSundayMain.Matches(thuAfternoon))
	assert.False(t, db.SlateScopeSundayMain.Matches(thuNight))
	assert.False(t, db.SlateScopeSundayMain.Matches(fri))
	assert.False(t, db.SlateScopeSundayMain.Matches(sat))
	assert.True(t, db.SlateScopeSundayMain.Matches(sunLondon))
	assert.True(t, db.SlateScopeSundayMain.Matches(sunAfternoon))
	assert.True(t, db.SlateScopeSundayMain.Matches(sunNight))
	assert.True(t, db.SlateScopeSundayMain.Matches(sunNight.UTC())) // Monday in UTC
	assert.True(t, db.SlateScopeSundayMain.Matches(monNight))
	assert.True(t, db.SlateScopeSundayMain.Matches(monNight.UTC())) // Tuesday in UTC
	assert.False(t, db.SlateScopeSundayMain.Matches(tue))

	// SlateScopeWeekend matches Saturday, Sunday, and Monday kickoffs in Eastern time.
	assert.False(t, db.SlateScopeWeekend.Matches(thuAfternoon))
	assert.False(t, db.SlateScopeWeekend.Matches(thuNight))
	assert.False(t, db.SlateScopeWeekend.Matches(fri))
	assert.False(t, db.SlateScopeWeekend.Matches(friNight.UTC())) // Saturday in UTC, Friday in ET
	assert.True(t, db.SlateScopeWeekend.Matches(sat))
	assert.True(t, db.SlateScopeWeekend.Matches(satNight))
	assert.True(t, db.SlateScopeWeekend.Matches(satNight.UTC())) // Sunday in UTC
	assert.True(t, db.SlateScopeWeekend.Matches(sunLondon))
	assert.True(t, db.SlateScopeWeekend.Matches(sunAfternoon))
	assert.True(t, db.SlateScopeWeekend.Matches(sunNight))
	assert.True(t, db.SlateScopeWeekend.Matches(sunNight.UTC())) // Monday in UTC
	assert.True(t, db.SlateScopeWeekend.Matches(monNight))
	assert.True(t, db.SlateScopeWeekend.Matches(monNight.UTC())) // Tuesday in UTC
	assert.False(t, db.SlateScopeWeekend.Matches(tue))

	// Blank / default scope behaves like Sunday Main.
	var defaultScope db.SlateScope
	assert.False(t, defaultScope.Matches(thuNight))
	assert.True(t, defaultScope.Matches(sunAfternoon))
	assert.True(t, defaultScope.Matches(monNight))

	// SlateScopeFullWeek matches any day of the week.
	for _, kickoff := range []time.Time{
		thuAfternoon, thuNight, fri, friNight, sat, satNight, sunLondon, sunAfternoon, sunNight, monNight, tue,
	} {
		assert.True(t, db.SlateScopeFullWeek.Matches(kickoff))
	}
}

func TestCreateSlipWithGamesCustomScope(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 10)
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

	for _, id := range []string{"g-2", "g-1", "g-3"} {
		_, err := store.UpsertGame(t.Context(), db.Game{
			ID:         id,
			WeekID:     week.ID,
			HomeTeam:   "BUF",
			AwayTeam:   "KC",
			HomeName:   "Buffalo Bills",
			AwayName:   "Kansas City Chiefs",
			HomeESPNID: "2",
			AwayESPNID: "12",
			Kickoff:    now.Add(48 * time.Hour),
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
	}

	slip, err := store.CreateSlipWithGames(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Custom Two",
		db.SlateScopeCustom,
		2,
		[]int64{ada.ID},
		[]string{"g-2", "g-1", "g-2", "  "},
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlateScopeCustom, slip.SlateScope)
	assert.Equal(t, []string{"g-1", "g-2"}, slip.GameIDs)

	byID, err := store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"g-1", "g-2"}, byID.GameIDs)

	forWeek, err := store.SlipsForWeek(t.Context(), group.ID, week.ID)
	require.NoError(t, err)
	require.Len(t, forWeek, 1)
	assert.Equal(t, []string{"g-1", "g-2"}, forWeek[0].GameIDs)

	withLegs, err := store.SlipsWithLegsForWeek(t.Context(), week.ID, group.ID, "")
	require.NoError(t, err)
	require.Len(t, withLegs, 1)
	assert.Equal(t, []string{"g-1", "g-2"}, withLegs[0].Slip.GameIDs)

	newest, err := store.NewestSlipForWeek(t.Context(), group.ID, week.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"g-1", "g-2"}, newest.GameIDs)

	prev, err := store.PreviousSlip(t.Context(), group.ID, week.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"g-1", "g-2"}, prev.GameIDs)
}

func TestCreateSlipWithGamesRejectsEmptyOrInvalidGames(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week10 := createTestWeek(t, store, 10)
	week11 := createTestWeek(t, store, 11)
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

	_, err := store.UpsertGame(t.Context(), db.Game{
		ID:         "g-wk11",
		WeekID:     week11.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "KC",
		HomeName:   "Buffalo Bills",
		AwayName:   "Kansas City Chiefs",
		HomeESPNID: "2",
		AwayESPNID: "12",
		Kickoff:    now.Add(7 * 24 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	_, err = store.CreateSlipWithGames(
		t.Context(), group.ID, week10.ID, nil, "Empty Custom",
		db.SlateScopeCustom, 2, []int64{ada.ID}, nil,
	)
	require.ErrorIs(t, err, db.ErrSlipGamesRequired)

	_, err = store.CreateSlipWithGames(
		t.Context(), group.ID, week10.ID, nil, "Missing Game",
		db.SlateScopeCustom, 2, []int64{ada.ID}, []string{"does-not-exist"},
	)
	require.ErrorIs(t, err, db.ErrGameNotFound)

	_, err = store.CreateSlipWithGames(
		t.Context(), group.ID, week10.ID, nil, "Wrong Week",
		db.SlateScopeCustom, 2, []int64{ada.ID}, []string{"g-wk11"},
	)
	require.ErrorIs(t, err, db.ErrGameNotFound)
}

func TestRecentSlipsForGroupOrdersByWeekAndIDAndHonorsLimit(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	groupA := createTestGroup(t, store, ada)
	groupB, err := store.Create(t.Context(), bob.ID, "Other Group")
	require.NoError(t, err)

	week8 := createTestWeek(t, store, 8)
	week10 := createTestWeek(t, store, 10)
	week9 := createTestWeek(t, store, 9)

	empty, err := store.RecentSlipsForGroup(t.Context(), groupA.ID, 5)
	require.NoError(t, err)
	assert.Empty(t, empty)

	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID:         "g-wk10",
		WeekID:     week10.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "KC",
		HomeName:   "Buffalo Bills",
		AwayName:   "Kansas City Chiefs",
		HomeESPNID: "2",
		AwayESPNID: "12",
		Kickoff:    now.Add(24 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	s1 := createTestSlip(t, store, groupA, week8, "Week 8 Slip", 2, ada)
	s2 := createTestSlip(t, store, groupA, week9, "Week 9 First", 2, ada)
	s3 := createTestSlip(t, store, groupA, week9, "Week 9 Second", 2, ada)
	s4, err := store.CreateSlipWithGames(
		t.Context(), groupA.ID, week10.ID, nil, "Week 10 Custom",
		db.SlateScopeCustom, 2, []int64{ada.ID}, []string{"g-wk10"},
	)
	require.NoError(t, err)
	_ = createTestSlip(t, store, groupB, week10, "Other Group Slip", 2, bob)

	nonPositive, err := store.RecentSlipsForGroup(t.Context(), groupA.ID, 0)
	require.NoError(t, err)
	assert.Empty(t, nonPositive)

	recent, err := store.RecentSlipsForGroup(t.Context(), groupA.ID, 3)
	require.NoError(t, err)
	require.Len(t, recent, 3)

	assert.Equal(t, s4.ID, recent[0].Slip.ID)
	assert.Equal(t, week10, recent[0].Week)
	assert.Equal(t, []string{"g-wk10"}, recent[0].Slip.GameIDs)

	assert.Equal(t, s3.ID, recent[1].Slip.ID)
	assert.Equal(t, week9, recent[1].Week)

	assert.Equal(t, s2.ID, recent[2].Slip.ID)
	assert.Equal(t, week9, recent[2].Week)

	all, err := store.RecentSlipsForGroup(t.Context(), groupA.ID, 10)
	require.NoError(t, err)
	require.Len(t, all, 4)
	assert.Equal(t, s1.ID, all[3].Slip.ID)
	assert.Equal(t, week8, all[3].Week)
}

func TestEnsureSlipShareTokenIdempotentAndConcurrent(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 11)
	slipA := createTestSlip(t, store, group, week, "Slip A", 2, ada)
	slipB := createTestSlip(t, store, group, week, "Slip B", 2, ada)

	// Missing slip returns ErrSlipNotFound.
	_, err := store.EnsureSlipShareToken(t.Context(), 999999)
	require.ErrorIs(t, err, db.ErrSlipNotFound)

	// Concurrent calls all converge on the same 32-char hex token.
	const workers = 8
	tokens := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			tokens[idx], errs[idx] = store.EnsureSlipShareToken(t.Context(), slipA.ID)
		}(i)
	}
	wg.Wait()

	for i := range workers {
		require.NoError(t, errs[i])
		assert.Equal(t, tokens[0], tokens[i])
	}
	assert.Len(t, tokens[0], 32)
	_, err = hex.DecodeString(tokens[0])
	require.NoError(t, err)

	// Sequential call returns the same token.
	again, err := store.EnsureSlipShareToken(t.Context(), slipA.ID)
	require.NoError(t, err)
	assert.Equal(t, tokens[0], again)

	// Distinct slip gets a distinct token.
	otherToken, err := store.EnsureSlipShareToken(t.Context(), slipB.ID)
	require.NoError(t, err)
	assert.NotEqual(t, tokens[0], otherToken)
}

func TestSlipByShareToken(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 12)

	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	_, err := store.UpsertGame(t.Context(), db.Game{
		ID:         "g-wk12",
		WeekID:     week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "KC",
		HomeName:   "Buffalo Bills",
		AwayName:   "Kansas City Chiefs",
		HomeESPNID: "2",
		AwayESPNID: "12",
		Kickoff:    now.Add(24 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	slip, err := store.CreateSlipWithGames(
		t.Context(), group.ID, week.ID, nil, "Custom Share Slip",
		db.SlateScopeCustom, 2, []int64{ada.ID}, []string{"g-wk12"},
	)
	require.NoError(t, err)

	// Empty and unknown tokens return ErrSlipNotFound.
	_, err = store.SlipByShareToken(t.Context(), "")
	require.ErrorIs(t, err, db.ErrSlipNotFound)
	_, err = store.SlipByShareToken(t.Context(), "nonexistent-token")
	require.ErrorIs(t, err, db.ErrSlipNotFound)

	token, err := store.EnsureSlipShareToken(t.Context(), slip.ID)
	require.NoError(t, err)

	found, err := store.SlipByShareToken(t.Context(), token)
	require.NoError(t, err)
	assert.Equal(t, slip, found)
	assert.Equal(t, []string{"g-wk12"}, found.GameIDs)
}

func TestUpdateSlipDuplicateNameReturnsErrSlipNameTaken(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	_ = createTestSlip(t, store, group, week, "First Slip", 2, ada)
	second := createTestSlip(t, store, group, week, "Second Slip", 2, ada)

	_, err := store.UpdateSlip(t.Context(), second.ID, "First Slip", 3)
	require.ErrorIs(t, err, db.ErrSlipNameTaken)
}

func TestUpdateSlipName(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	first := createTestSlip(t, store, group, week, "First Slip", 2, ada)
	second := createTestSlip(t, store, group, week, "Second Slip", 2, ada)

	updated, err := store.UpdateSlipName(t.Context(), first.ID, "  Renamed Slip  ")
	require.NoError(t, err)
	assert.Equal(t, "Renamed Slip", updated.Name)

	stored, err := store.SlipByID(t.Context(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, "Renamed Slip", stored.Name)

	_, err = store.UpdateSlipName(t.Context(), first.ID, "   ")
	require.ErrorIs(t, err, db.ErrSlipNameRequired)
	_, err = store.UpdateSlipName(t.Context(), first.ID, second.Name)
	require.ErrorIs(t, err, db.ErrSlipNameTaken)
	_, err = store.UpdateSlipName(t.Context(), 404, "Anything")
	require.ErrorIs(t, err, db.ErrSlipNotFound)
}

func TestUpdateSlipScope(t *testing.T) {
	t.Parallel()

	store, sqlDB := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 13)
	otherWeek := createTestWeek(t, store, 14)

	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for _, g := range []struct {
		id     string
		weekID int64
	}{
		{"g-wk13-a", week.ID},
		{"g-wk13-b", week.ID},
		{"g-wk14-a", otherWeek.ID},
	} {
		_, err := store.UpsertGame(t.Context(), db.Game{
			ID:         g.id,
			WeekID:     g.weekID,
			HomeTeam:   "BUF",
			AwayTeam:   "KC",
			HomeName:   "Buffalo Bills",
			AwayName:   "Kansas City Chiefs",
			HomeESPNID: "2",
			AwayESPNID: "12",
			Kickoff:    now.Add(24 * time.Hour),
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
	}

	slip := createTestSlip(t, store, group, week, "Scope Slip", 2, ada)

	// Switch to custom with duplicate game IDs; dedupes and persists slip_games.
	updated, err := store.UpdateSlipScope(
		t.Context(), slip.ID, db.SlateScopeCustom, []string{"g-wk13-a", "g-wk13-b", "g-wk13-a"},
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlateScopeCustom, updated.SlateScope)
	assert.Equal(t, []string{"g-wk13-a", "g-wk13-b"}, updated.GameIDs)

	// Switch back to full_week; clears slip_games.
	updated, err = store.UpdateSlipScope(t.Context(), slip.ID, db.SlateScopeFullWeek, nil)
	require.NoError(t, err)
	assert.Equal(t, db.SlateScopeFullWeek, updated.SlateScope)
	assert.Empty(t, updated.GameIDs)

	var gameCount int
	require.NoError(t, sqlDB.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM slip_games WHERE slip_id = ?`, slip.ID).Scan(&gameCount))
	assert.Equal(t, 0, gameCount)

	// Validation errors.
	_, err = store.UpdateSlipScope(t.Context(), slip.ID, db.SlateScope("bogus"), nil)
	require.ErrorIs(t, err, db.ErrSlateScopeInvalid)
	_, err = store.UpdateSlipScope(t.Context(), slip.ID, db.SlateScopeCustom, nil)
	require.ErrorIs(t, err, db.ErrSlipGamesRequired)
	_, err = store.UpdateSlipScope(t.Context(), slip.ID, db.SlateScopeCustom, []string{"g-wk14-a"})
	require.ErrorIs(t, err, db.ErrGameNotFound)
	_, err = store.UpdateSlipScope(t.Context(), 404, db.SlateScopeFullWeek, nil)
	require.ErrorIs(t, err, db.ErrSlipNotFound)
}

func TestDeleteSlipCascadesAndRecordsScheduleSkip(t *testing.T) {
	t.Parallel()

	store, sqlDB := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 15)
	otherWeek := createTestWeek(t, store, 16)

	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	_, err := store.UpsertGame(t.Context(), db.Game{
		ID:         "g-wk15",
		WeekID:     week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "KC",
		HomeName:   "Buffalo Bills",
		AwayName:   "Kansas City Chiefs",
		HomeESPNID: "2",
		AwayESPNID: "12",
		Kickoff:    now.Add(24 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	sched, err := store.CreateGroupSlipSchedule(
		t.Context(), group.ID, "Thursday Night", db.SlateScopeThursday, 2,
	)
	require.NoError(t, err)

	slip, err := store.CreateSlipWithGames(
		t.Context(), group.ID, week.ID, &sched.ID, "Thursday Night",
		db.SlateScopeCustom, 2, []int64{ada.ID}, []string{"g-wk15"},
	)
	require.NoError(t, err)

	// Populate every child table referencing slips (or legs).
	gameID := "g-wk15"
	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &gameID,
		MarketType: "MONEYLINE",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	_, err = sqlDB.ExecContext(t.Context(),
		`INSERT INTO leg_votes (leg_id, user_id, value, updated_at) VALUES (?, ?, 1, '2026-12-01T12:00:00Z')`,
		leg.ID, ada.ID)
	require.NoError(t, err)

	_, err = sqlDB.ExecContext(t.Context(),
		`INSERT INTO wagers (slip_id, user_id, book, stake, odds, boost_pct) VALUES (?, ?, 'draftkings', 25, 250, 0)`,
		slip.ID, ada.ID)
	require.NoError(t, err)

	_, err = sqlDB.ExecContext(t.Context(),
		`INSERT INTO activity (slip_id, user_id, message) VALUES (?, ?, 'test activity')`,
		slip.ID, ada.ID)
	require.NoError(t, err)

	_, err = sqlDB.ExecContext(
		t.Context(),
		`INSERT INTO reminder_tasks (slip_id, lead_minutes, start_utc, scheduled_at) VALUES (?, 15, '2026-12-03T01:15:00Z', '2026-12-03T01:00:00Z')`,
		slip.ID,
	)
	require.NoError(t, err)

	_, err = sqlDB.ExecContext(
		t.Context(),
		`INSERT INTO slip_risk_votes (slip_id, user_id, risk_mode, updated_at) VALUES (?, ?, 'balanced', '2026-12-01T12:00:00Z')`,
		slip.ID,
		ada.ID,
	)
	require.NoError(t, err)

	_, err = sqlDB.ExecContext(t.Context(),
		`INSERT INTO push_log (kind, slip_id, user_id, "key") VALUES ('reminder', ?, 0, '15m')`,
		slip.ID)
	require.NoError(t, err)

	require.NoError(t, store.DeleteSlip(t.Context(), slip.ID))

	_, err = store.SlipByID(t.Context(), slip.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound)

	for _, tc := range []struct {
		query string
		arg   int64
	}{
		{`SELECT COUNT(*) FROM slip_members WHERE slip_id = ?`, slip.ID},
		{`SELECT COUNT(*) FROM legs WHERE slip_id = ?`, slip.ID},
		{`SELECT COUNT(*) FROM leg_votes WHERE leg_id = ?`, leg.ID},
		{`SELECT COUNT(*) FROM wagers WHERE slip_id = ?`, slip.ID},
		{`SELECT COUNT(*) FROM activity WHERE slip_id = ?`, slip.ID},
		{`SELECT COUNT(*) FROM slip_games WHERE slip_id = ?`, slip.ID},
		{`SELECT COUNT(*) FROM reminder_tasks WHERE slip_id = ?`, slip.ID},
		{`SELECT COUNT(*) FROM slip_risk_votes WHERE slip_id = ?`, slip.ID},
		{`SELECT COUNT(*) FROM push_log WHERE slip_id = ?`, slip.ID},
	} {
		var count int
		require.NoError(t, sqlDB.QueryRowContext(t.Context(), tc.query, tc.arg).Scan(&count), tc.query)
		assert.Equal(t, 0, count, tc.query)
	}

	skipped, err := store.SkippedScheduleIDsForWeek(t.Context(), group.ID, week.ID)
	require.NoError(t, err)
	assert.True(t, skipped[sched.ID])

	otherSkipped, err := store.SkippedScheduleIDsForWeek(t.Context(), group.ID, otherWeek.ID)
	require.NoError(t, err)
	assert.Empty(t, otherSkipped)

	// Deleting a one-off slip succeeds and records no schedule skip.
	oneOff := createTestSlip(t, store, group, otherWeek, "One-off", 2, ada)
	require.NoError(t, store.DeleteSlip(t.Context(), oneOff.ID))
	otherSkipped, err = store.SkippedScheduleIDsForWeek(t.Context(), group.ID, otherWeek.ID)
	require.NoError(t, err)
	assert.Empty(t, otherSkipped)

	// Missing slip returns ErrSlipNotFound.
	require.ErrorIs(t, store.DeleteSlip(t.Context(), slip.ID), db.ErrSlipNotFound)
}

func TestActiveSlipsForUserIsolationAndEligibility(t *testing.T) {
	t.Parallel()

	store, sqlDB := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	sam := createUser(t, store, "Sam")

	// Ada belongs to soloGroup (1 member) and clubGroup (2 members).
	// Sam owns otherGroup (1 member), which Ada is NOT in.
	soloGroup, err := store.Create(t.Context(), ada.ID, "Solo Lab")
	require.NoError(t, err)
	clubGroup, err := store.Create(t.Context(), ada.ID, "Sunday Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(t.Context(), bob.ID, clubGroup.InviteToken)
	require.NoError(t, err)
	otherGroup, err := store.Create(t.Context(), sam.ID, "Secret Club")
	require.NoError(t, err)

	week9 := createTestWeek(t, store, 9)
	week10 := createTestWeek(t, store, 10)
	now := time.Date(2026, 11, 15, 18, 0, 0, 0, time.UTC)

	addGame := func(id string, weekID int64, status db.GameStatus) {
		_, err := store.UpsertGame(t.Context(), db.Game{
			ID:         id,
			WeekID:     weekID,
			HomeTeam:   "BUF",
			AwayTeam:   "KC",
			HomeName:   "Buffalo Bills",
			AwayName:   "Kansas City Chiefs",
			HomeESPNID: "2",
			AwayESPNID: "12",
			Kickoff:    now.Add(2 * time.Hour),
			Status:     status,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
	}
	addGame("g-final", week9.ID, db.GameFinal)
	addGame("g-live", week9.ID, db.GameLive)
	addGame("g-sched", week9.ID, db.GameScheduled)
	addGame("g-w10-custom", week10.ID, db.GameScheduled)

	addLeg := func(slipID, userID int64, gameID string) {
		_, err := store.CreateLeg(t.Context(), db.Leg{
			SlipID:     slipID,
			UserID:     userID,
			GameID:     &gameID,
			MarketType: "ML",
			Selection:  "BUF ML",
			Odds:       -110,
		})
		require.NoError(t, err)
	}

	// Included: OPEN custom slip in week 10 (newest week, hydrated GameIDs).
	soloOpen, err := store.CreateSlipWithGames(
		t.Context(), soloGroup.ID, week10.ID, nil, "Solo Custom",
		db.SlateScopeCustom, 2, []int64{ada.ID}, []string{"g-w10-custom"},
	)
	require.NoError(t, err)

	// Included: LOCKED slip in clubGroup week 9.
	clubLocked := createTestSlip(t, store, clubGroup, week9, "Club Locked", 2, ada, bob)
	require.NoError(t, store.SetSlipStatus(t.Context(), clubLocked.ID, db.SlipLocked))

	// Included: GRADED early-bust slip with a LIVE game still on it.
	clubEarlyLive := createTestSlip(t, store, clubGroup, week9, "Club Early Live", 2, ada, bob)
	addLeg(clubEarlyLive.ID, ada.ID, "g-final")
	addLeg(clubEarlyLive.ID, bob.ID, "g-live")
	require.NoError(t, store.SetSlipGrade(t.Context(), clubEarlyLive.ID, parlay.Lost, db.SlipGraded))

	// Included: GRADED early-bust slip with a SCHEDULED game still on it.
	soloEarlySched := createTestSlip(t, store, soloGroup, week9, "Solo Early Sched", 2, ada)
	addLeg(soloEarlySched.ID, ada.ID, "g-final")
	addLeg(soloEarlySched.ID, ada.ID, "g-sched")
	require.NoError(t, store.SetSlipGrade(t.Context(), soloEarlySched.ID, parlay.Lost, db.SlipGraded))

	// Excluded: GRADED slip whose games are all FINAL.
	clubSettled := createTestSlip(t, store, clubGroup, week9, "Club Settled", 2, ada, bob)
	addLeg(clubSettled.ID, ada.ID, "g-final")
	require.NoError(t, store.SetSlipGrade(t.Context(), clubSettled.ID, parlay.Won, db.SlipGraded))

	// Excluded: GRADED slip with no legs at all.
	soloSettledEmpty := createTestSlip(t, store, soloGroup, week9, "Solo Empty Graded", 2, ada)
	require.NoError(t, store.SetSlipGrade(t.Context(), soloSettledEmpty.ID, parlay.Push, db.SlipGraded))

	// Excluded: OPEN slip in a group Ada does not belong to.
	_ = createTestSlip(t, store, otherGroup, week10, "Secret Open", 2, sam)

	// Normalize created_at so ordering within week 9 is deterministic.
	for _, tc := range []struct {
		id int64
		ts string
	}{
		{clubLocked.ID, "2026-11-15T12:00:00Z"},
		{clubEarlyLive.ID, "2026-11-15T13:00:00Z"},
		{soloEarlySched.ID, "2026-11-15T14:00:00Z"},
	} {
		_, err := sqlDB.ExecContext(t.Context(), `UPDATE slips SET created_at = ? WHERE id = ?`, tc.ts, tc.id)
		require.NoError(t, err)
	}

	got, err := store.ActiveSlipsForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	require.Len(t, got, 4)

	assert.Equal(t, soloOpen.ID, got[0].Slip.ID)
	assert.Equal(t, "Solo Lab", got[0].GroupName)
	assert.Equal(t, 1, got[0].GroupMemberCount)
	assert.Equal(t, []string{"g-w10-custom"}, got[0].Slip.GameIDs)

	assert.Equal(t, soloEarlySched.ID, got[1].Slip.ID)
	assert.Equal(t, "Solo Lab", got[1].GroupName)
	assert.Equal(t, 1, got[1].GroupMemberCount)

	assert.Equal(t, clubEarlyLive.ID, got[2].Slip.ID)
	assert.Equal(t, "Sunday Club", got[2].GroupName)
	assert.Equal(t, 2, got[2].GroupMemberCount)

	assert.Equal(t, clubLocked.ID, got[3].Slip.ID)
	assert.Equal(t, "Sunday Club", got[3].GroupName)
	assert.Equal(t, 2, got[3].GroupMemberCount)

	// Bob only belongs to Sunday Club, so he sees only clubGroup's active slips.
	bobGot, err := store.ActiveSlipsForUser(t.Context(), bob.ID)
	require.NoError(t, err)
	require.Len(t, bobGot, 2)
	assert.Equal(t, clubEarlyLive.ID, bobGot[0].Slip.ID)
	assert.Equal(t, clubLocked.ID, bobGot[1].Slip.ID)

	// User with no groups gets an empty non-nil slice.
	loner := createUser(t, store, "Loner")
	lonerGot, err := store.ActiveSlipsForUser(t.Context(), loner.ID)
	require.NoError(t, err)
	assert.Empty(t, lonerGot)
	assert.NotNil(t, lonerGot)
}
