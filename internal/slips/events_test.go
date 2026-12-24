package slips_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// recordingNotifier keeps the events the rules raise.
type recordingNotifier struct {
	events []slips.Event
}

func (n *recordingNotifier) Notify(_ context.Context, e slips.Event) {
	n.events = append(n.events, e)
}

func TestAddLegRaisesLegsAdded(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	_, err := f.service.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     f.slip.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
	})
	require.NoError(t, err)

	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.Event{
		Kind:      slips.EventLegsAdded,
		SlipID:    f.slip.ID,
		ActorID:   f.ada.ID,
		Count:     1,
		Selection: "BUF ML",
	}, notifier.events[0])
}

func TestAddLegsRaisesOneLegsAdded(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	created, err := f.service.AddLegs(t.Context(), f.ada.ID, f.slip.ID, []db.Leg{
		{GameID: &f.upcoming, MarketType: "ML", Selection: "BUF ML"},
		{GameID: &f.upcoming, MarketType: "TOTAL", Selection: "Over 45.5"},
	})
	require.NoError(t, err)
	require.Len(t, created, 2)

	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.EventLegsAdded, notifier.events[0].Kind)
	assert.Equal(t, 2, notifier.events[0].Count)
	assert.Empty(t, notifier.events[0].Selection, "a batch does not name one pick")
}

func TestAddLegsWithOnlyDuplicatesRaisesNothing(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	_, err := f.service.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     f.slip.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
	})
	require.NoError(t, err)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	created, err := f.service.AddLegs(t.Context(), f.ada.ID, f.slip.ID, []db.Leg{
		{GameID: &f.upcoming, MarketType: "ML", Selection: "BUF ML"},
	})
	require.NoError(t, err)
	assert.Empty(t, created)
	assert.Empty(t, notifier.events)
}

func TestFinalizeRaisesSlipLockedOnce(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)
	addTwoLegs(t, f, f.ada)
	addTwoLegs(t, f, f.sam)

	notifier.events = nil
	require.NoError(t, f.service.Finalize(t.Context(), f.sam.ID, f.slip.ID))
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.Event{
		Kind:    slips.EventSlipLocked,
		SlipID:  f.slip.ID,
		ActorID: f.sam.ID,
	}, notifier.events[0], "finalize raises slip_locked")

	// Finalizing a second time raises nothing.
	notifier.events = nil
	require.NoError(t, f.service.Finalize(t.Context(), f.ada.ID, f.slip.ID))
	assert.Empty(t, notifier.events, "duplicate finalize raises nothing")
}

func TestFinalizeThatFailsRaisesNothing(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	err := f.service.Finalize(t.Context(), f.ada.ID, f.slip.ID)
	require.ErrorIs(t, err, slips.ErrLegsNotReady)
	assert.Empty(t, notifier.events, "a rolled-back transaction raises nothing")
}

func TestSetLegResultRaisesLegGradedAndSlipGraded(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	legs := addFourLegs(t, f)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	for _, leg := range legs[:3] {
		_, err := f.service.SetLegResult(t.Context(), f.ada.ID, leg.ID, parlay.Won)
		require.NoError(t, err)
	}
	require.Len(t, notifier.events, 3, "each WON leg raises leg_graded without slip_graded")
	for i, leg := range legs[:3] {
		assert.Equal(t, slips.Event{
			Kind:    slips.EventLegGraded,
			SlipID:  f.slip.ID,
			ActorID: f.ada.ID,
			LegGrades: []slips.LegGradeEvent{{
				LegID:     leg.ID,
				UserID:    leg.UserID,
				Selection: leg.Selection,
				Result:    parlay.Won,
			}},
		}, notifier.events[i])
	}

	// Repeating the same grade raises nothing.
	notifier.events = nil
	_, err := f.service.SetLegResult(t.Context(), f.ada.ID, legs[0].ID, parlay.Won)
	require.NoError(t, err)
	assert.Empty(t, notifier.events)

	// Grading the final leg raises leg_graded with the slip's new result before slip_graded.
	notifier.events = nil
	_, err = f.service.SetLegResult(t.Context(), f.ada.ID, legs[3].ID, parlay.Won)
	require.NoError(t, err)
	require.Len(t, notifier.events, 2)
	assert.Equal(t, slips.EventLegGraded, notifier.events[0].Kind)
	assert.Equal(t, parlay.Won, notifier.events[0].SlipResult,
		"the settling leg event carries the slip's new result")
	assert.Equal(t, slips.Event{
		Kind:    slips.EventSlipGraded,
		SlipID:  f.slip.ID,
		ActorID: f.ada.ID,
	}, notifier.events[1])

	// Flipping a leg from WON to LOST after grading raises leg_graded again, not slip_graded.
	notifier.events = nil
	_, err = f.service.SetLegResult(t.Context(), f.ada.ID, legs[3].ID, parlay.Lost)
	require.NoError(t, err)
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.Event{
		Kind:    slips.EventLegGraded,
		SlipID:  f.slip.ID,
		ActorID: f.ada.ID,
		LegGrades: []slips.LegGradeEvent{{
			LegID:     legs[3].ID,
			UserID:    legs[3].UserID,
			Selection: legs[3].Selection,
			Result:    parlay.Lost,
		}},
	}, notifier.events[0], "a later flip does not claim to settle the slip again")
}

func TestSetLegResultIgnoresNonWinLossForLegGraded(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	legs := addFourLegs(t, f)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	for _, res := range []parlay.Result{parlay.Push, parlay.Void, parlay.NeedsGrading, parlay.Pending} {
		_, err := f.service.SetLegResult(t.Context(), f.ada.ID, legs[0].ID, res)
		require.NoError(t, err)
	}
	assert.Empty(t, notifier.events, "non-WON/LOST grades do not emit leg_graded")
}

func TestAutoGradeLegsRaisesLegGradedAndSlipGradedOnce(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	legs := addFourLegs(t, f)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	grades := make([]slips.AutoGrade, 0, len(legs))
	for i, leg := range legs {
		res := parlay.Won
		if i == len(legs)-1 {
			res = parlay.Void
		}
		grades = append(grades, slips.AutoGrade{LegID: leg.ID, Result: res})
	}
	require.NoError(t, f.service.AutoGradeLegs(t.Context(), grades))

	require.Len(t, notifier.events, 2)
	assert.Equal(t, slips.EventLegGraded, notifier.events[0].Kind)
	assert.Zero(t, notifier.events[0].ActorID, "the auto grader has no actor")
	assert.Len(t, notifier.events[0].LegGrades, 3, "only WON/LOST legs are included")
	assert.Equal(t, parlay.Won, notifier.events[0].SlipResult,
		"the settling batch carries the slip's new result")
	assert.Equal(t, slips.Event{
		Kind:   slips.EventSlipGraded,
		SlipID: f.slip.ID,
	}, notifier.events[1], "the auto grader has no actor")

	notifier.events = nil
	require.NoError(t, f.service.AutoGradeLegs(t.Context(), grades))
	assert.Empty(t, notifier.events, "a second pass over graded legs raises nothing")
}

// addTwoLegs gives one member exactly the two legs the fixture slip expects.
func addTwoLegs(t *testing.T, f *fixture, member db.User) {
	t.Helper()

	for i := range 2 {
		_, err := f.service.AddLeg(t.Context(), member.ID, db.Leg{
			SlipID:     f.slip.ID,
			GameID:     &f.upcoming,
			MarketType: "ML",
			Selection:  fmt.Sprintf("%s leg %d", member.Name, i+1),
		})
		require.NoError(t, err)
	}
}

// addFourLegs writes two legs for each member straight to the store, so the
// grading tests start with picks and no events.
func addFourLegs(t *testing.T, f *fixture) []db.Leg {
	t.Helper()

	members := []db.User{f.ada, f.sam}
	var legs []db.Leg
	for _, member := range members {
		for i := range 2 {
			leg, err := f.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     f.slip.ID,
				UserID:     member.ID,
				GameID:     &f.upcoming,
				MarketType: "ML",
				Selection:  fmt.Sprintf("%s leg %d", member.Name, i+1),
			})
			require.NoError(t, err)
			legs = append(legs, leg)
		}
	}
	return legs
}

func TestLegChangesRaiseSlipChangedAfterPlaced(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	// Mark both Ada and Sam placed, then Ada adds a leg -> only Sam is in RecipientIDs.
	placedAt := testNow
	require.NoError(t, f.store.SetSlipMemberPlaced(t.Context(), f.slip.ID, f.ada.ID, &placedAt))
	require.NoError(t, f.store.SetSlipMemberPlaced(t.Context(), f.slip.ID, f.sam.ID, &placedAt))

	leg, err := f.service.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID: f.slip.ID, GameID: &f.upcoming, MarketType: "ML", Team: new("BUF"), Selection: "BUF ML",
	})
	require.NoError(t, err)
	require.Len(t, notifier.events, 2)
	assert.Equal(t, slips.EventLegsAdded, notifier.events[0].Kind)
	assert.Equal(t, slips.Event{
		Kind:         slips.EventSlipChangedAfterPlaced,
		SlipID:       f.slip.ID,
		ActorID:      f.ada.ID,
		RecipientIDs: []int64{f.sam.ID},
	}, notifier.events[1])

	// Odds-only UpdateLeg when Sam is placed does not raise EventSlipChangedAfterPlaced.
	require.NoError(t, f.store.SetSlipMemberPlaced(t.Context(), f.slip.ID, f.sam.ID, &placedAt))
	notifier.events = nil
	_, err = f.service.UpdateLeg(t.Context(), f.ada.ID, db.Leg{
		ID: leg.ID, GameID: &f.upcoming, MarketType: "ML", Team: new("BUF"), Selection: "BUF ML", Odds: -115,
	})
	require.NoError(t, err)
	assert.Empty(t, notifier.events)

	// Canonical UpdateLeg raises EventSlipChangedAfterPlaced for Sam.
	_, err = f.service.UpdateLeg(t.Context(), f.ada.ID, db.Leg{
		ID: leg.ID, GameID: &f.upcoming, MarketType: "ML", Team: new("MIA"), Selection: "MIA ML",
	})
	require.NoError(t, err)
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.EventSlipChangedAfterPlaced, notifier.events[0].Kind)
	assert.Equal(t, []int64{f.sam.ID}, notifier.events[0].RecipientIDs)

	// DeleteLeg raises EventSlipChangedAfterPlaced for Sam.
	require.NoError(t, f.store.SetSlipMemberPlaced(t.Context(), f.slip.ID, f.sam.ID, &placedAt))
	notifier.events = nil
	require.NoError(t, f.service.DeleteLeg(t.Context(), f.ada.ID, leg.ID))
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.EventSlipChangedAfterPlaced, notifier.events[0].Kind)
	assert.Equal(t, []int64{f.sam.ID}, notifier.events[0].RecipientIDs)

	// AddLegs raises EventSlipChangedAfterPlaced for Sam.
	require.NoError(t, f.store.SetSlipMemberPlaced(t.Context(), f.slip.ID, f.sam.ID, &placedAt))
	notifier.events = nil
	_, err = f.service.AddLegs(t.Context(), f.ada.ID, f.slip.ID, []db.Leg{
		{GameID: &f.upcoming, MarketType: "ML", Selection: "KC ML"},
	})
	require.NoError(t, err)
	require.Len(t, notifier.events, 2)
	assert.Equal(t, slips.EventSlipChangedAfterPlaced, notifier.events[1].Kind)
	assert.Equal(t, []int64{f.sam.ID}, notifier.events[1].RecipientIDs)
}

func TestNotifySlipsOpenedRaisesOneEventPerGroup(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	opened := []db.Slip{
		{ID: 101, GroupID: f.group.ID, Name: "Main Sunday Slip", LegsPerMember: 2},
		{ID: 102, GroupID: f.group.ID, Name: "Thursday Night", LegsPerMember: 3},
	}
	otherGroup := db.Slip{ID: 103, GroupID: f.group.ID + 1, Name: "Other Group Slip", LegsPerMember: 1}
	f.service.NotifySlipsOpened(t.Context(), f.sam.ID, append(opened, otherGroup))

	require.Len(t, notifier.events, 2)
	assert.Equal(t, slips.Event{
		Kind:        slips.EventSlipsOpened,
		GroupID:     f.group.ID,
		ActorID:     f.sam.ID,
		OpenedSlips: opened,
	}, notifier.events[0])
	assert.Equal(t, slips.Event{
		Kind:        slips.EventSlipsOpened,
		GroupID:     f.group.ID + 1,
		ActorID:     f.sam.ID,
		OpenedSlips: []db.Slip{otherGroup},
	}, notifier.events[1])

	notifier.events = nil
	f.service.NotifySlipsOpened(t.Context(), f.sam.ID, nil)
	assert.Empty(t, notifier.events, "no created slips raises nothing")
}

func TestAddLegThatCompletesTheSlipRaisesPicksComplete(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)
	addTwoLegs(t, f, f.ada)
	notifier.events = nil

	_, err := f.service.AddLeg(t.Context(), f.sam.ID, db.Leg{
		SlipID:     f.slip.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "Sam first",
	})
	require.NoError(t, err)
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.EventLegsAdded, notifier.events[0].Kind,
		"the slip is not complete while Sam still owes a leg")

	notifier.events = nil
	_, err = f.service.AddLeg(t.Context(), f.sam.ID, db.Leg{
		SlipID:     f.slip.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "Sam last",
	})
	require.NoError(t, err)
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.Event{
		Kind:      slips.EventPicksComplete,
		SlipID:    f.slip.ID,
		ActorID:   f.sam.ID,
		Count:     1,
		Selection: "Sam last",
	}, notifier.events[0])
}

func TestAddLegsThatCompletesTheSlipRaisesOnePicksComplete(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)
	addTwoLegs(t, f, f.ada)
	notifier.events = nil

	created, err := f.service.AddLegs(t.Context(), f.sam.ID, f.slip.ID, []db.Leg{
		{GameID: &f.upcoming, MarketType: "ML", Selection: "BUF ML"},
		{GameID: &f.upcoming, MarketType: "TOTAL", Selection: "Over 45.5"},
	})
	require.NoError(t, err)
	require.Len(t, created, 2)
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.Event{
		Kind:    slips.EventPicksComplete,
		SlipID:  f.slip.ID,
		ActorID: f.sam.ID,
		Count:   2,
	}, notifier.events[0])
}

func TestLegCountAndMemberChangesDoNotRaisePicksComplete(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)
	for i, member := range []db.User{f.ada, f.sam} {
		_, err := f.service.AddLeg(t.Context(), member.ID, db.Leg{
			SlipID:     f.slip.ID,
			GameID:     &f.upcoming,
			MarketType: "ML",
			Selection:  fmt.Sprintf("%s leg %d", member.Name, i),
		})
		require.NoError(t, err)
	}

	// Lowering the quota to the legs already held leaves every member full.
	notifier.events = nil
	_, err := f.service.UpdateSlip(t.Context(), f.ada.ID, f.slip.ID, f.slip.Name, 1)
	require.NoError(t, err)
	assert.Empty(t, notifier.events, "a leg count change never announces picks complete")

	// Removing a member without legs can also leave everyone remaining full.
	f2 := newFixture(t)
	addTwoLegs(t, f2, f2.ada)
	notifier2 := &recordingNotifier{}
	f2.service.SetNotifier(notifier2)
	require.NoError(t, f2.service.RemoveMember(t.Context(), f2.ada.ID, f2.slip.ID, f2.sam.ID))
	assert.Empty(t, notifier2.events, "a member leaving never announces picks complete")
}

func TestLegGradeEventCarriesSlipResultOnlyWhenItSettles(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	legs := addFourLegs(t, f)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)

	// One loss busts a Co-Op slip immediately.
	_, err := f.service.SetLegResult(t.Context(), f.ada.ID, legs[0].ID, parlay.Lost)
	require.NoError(t, err)
	require.Len(t, notifier.events, 2)
	assert.Equal(t, parlay.Lost, notifier.events[0].SlipResult)
	assert.Equal(t, slips.EventSlipGraded, notifier.events[1].Kind)

	// A later winning leg still raises leg_graded, without settling the slip.
	notifier.events = nil
	_, err = f.service.SetLegResult(t.Context(), f.ada.ID, legs[1].ID, parlay.Won)
	require.NoError(t, err)
	require.Len(t, notifier.events, 1)
	assert.Equal(t, slips.EventLegGraded, notifier.events[0].Kind)
	assert.Empty(t, notifier.events[0].SlipResult)
}
