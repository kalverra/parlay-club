package push_test

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/slips"
)

// newSlip makes one group, week, and slip with the given members.
func newSlip(t *testing.T, store *db.Store, members ...db.User) db.Slip {
	t.Helper()

	group, err := store.Create(t.Context(), members[0].ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	memberIDs := make([]int64, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.ID)
	}
	slip, err := store.CreateSlip(t.Context(), group.ID, week.ID, nil, "Sunday Slate",
		db.SlateScopeSundayMain, 2, memberIDs)
	require.NoError(t, err)
	return slip
}

// sentPaths returns the request paths in the order the stand-in service saw
// them.
func sentPaths(recorder *pushRecorder) []string {
	requests := recorder.snapshot()
	paths := make([]string, 0, len(requests))
	for _, request := range requests {
		paths = append(paths, request.Path)
	}
	return paths
}

func TestNotifyLegsAddedSkipsTheActorAndNonMembers(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	kim := newUser(t, store, "Kim")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	storeSubscriptions(t, store, kim, server.URL+"/kim")
	require.NoError(t, store.SetNotificationPref(
		t.Context(), sam.ID, string(push.AlertFriendPick), true, false))
	service := serviceForServer(t, store, 0)

	service.Notify(t.Context(), slips.Event{
		Kind:      slips.EventLegsAdded,
		SlipID:    slip.ID,
		ActorID:   ada.ID,
		Count:     1,
		Selection: "Bills -3.5",
	})

	assert.ElementsMatch(t, []string{"/sam"}, sentPaths(recorder),
		"the actor and anyone outside the slip hear nothing")
}

func TestNotifySlipLockedSkipsTheActor(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	service := serviceForServer(t, store, 0)

	service.Notify(t.Context(), slips.Event{
		Kind:    slips.EventSlipLocked,
		SlipID:  slip.ID,
		ActorID: sam.ID,
	})

	assert.ElementsMatch(t, []string{"/ada"}, sentPaths(recorder))
}

func TestNotifySlipGradedReachesEveryMemberOnce(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	kim := newUser(t, store, "Kim")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	storeSubscriptions(t, store, kim, server.URL+"/kim")
	require.NoError(t, store.SetSlipGrade(t.Context(), slip.ID, parlay.Won, db.SlipGraded))
	service := serviceForServer(t, store, 0)

	event := slips.Event{Kind: slips.EventSlipGraded, SlipID: slip.ID}
	service.Notify(t.Context(), event)
	service.Notify(t.Context(), event)

	assert.ElementsMatch(t, []string{"/ada", "/sam"}, sentPaths(recorder),
		"every member hears once; a later correction stays quiet")

	reserved, err := store.ReservePushLog(t.Context(), db.PushLogGraded, slip.ID, 0, "")
	require.NoError(t, err)
	assert.False(t, reserved, "the grade is already reserved")
}

func TestNotifySlipGradedSkipsInactiveMembers(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	require.NoError(t, store.SetSlipGrade(t.Context(), slip.ID, parlay.Lost, db.SlipGraded))
	_, err := store.SetUserActive(t.Context(), sam.ID, false)
	require.NoError(t, err)
	service := serviceForServer(t, store, 0)

	service.Notify(t.Context(), slips.Event{Kind: slips.EventSlipGraded, SlipID: slip.ID})

	assert.ElementsMatch(t, []string{"/ada"}, sentPaths(recorder),
		"an inactive person gets no pushes")
}

func TestNotifyDoesNothingOnADisabledService(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	slip := newSlip(t, store, ada)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	service := push.New(store, zerolog.Nop(), push.Keys{}, push.Options{})

	service.Notify(t.Context(), slips.Event{Kind: slips.EventLegsAdded, SlipID: slip.ID, ActorID: 999})

	assert.Empty(t, recorder.snapshot(), "no keys means no events")
}

func TestNotifySlipChangedAfterPlacedTargetsAffectedActiveMembers(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	kim := newUser(t, store, "Kim")
	lee := newUser(t, store, "Lee")
	slip := newSlip(t, store, ada, sam, kim, lee)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	storeSubscriptions(t, store, kim, server.URL+"/kim")
	storeSubscriptions(t, store, lee, server.URL+"/lee")
	_, err := store.SetUserActive(t.Context(), lee.ID, false)
	require.NoError(t, err)
	service := serviceForServer(t, store, 0)

	// Sam and Lee were placed; Ada is the actor; Kim was not placed.
	service.Notify(t.Context(), slips.Event{
		Kind:         slips.EventSlipChangedAfterPlaced,
		SlipID:       slip.ID,
		ActorID:      ada.ID,
		RecipientIDs: []int64{ada.ID, sam.ID, lee.ID},
	})

	requests := recorder.snapshot()
	require.Len(t, requests, 1)
	assert.Equal(t, "/sam", requests[0].Path, "only active placed members other than actor are notified")
	assert.Equal(t, fmt.Sprintf("slip-%d-changed", slip.ID), requests[0].Header.Get("Topic"))
}

func TestNotifySlipChangedAfterPlacedSkipsWhenOnlyActorOrEmpty(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	service := serviceForServer(t, store, 0)

	service.Notify(t.Context(), slips.Event{
		Kind:         slips.EventSlipChangedAfterPlaced,
		SlipID:       slip.ID,
		ActorID:      ada.ID,
		RecipientIDs: []int64{ada.ID},
	})
	service.Notify(t.Context(), slips.Event{
		Kind:    slips.EventSlipChangedAfterPlaced,
		SlipID:  slip.ID,
		ActorID: ada.ID,
	})

	assert.Empty(t, recorder.snapshot())
}

func TestNotifyLegGradedManualExcludesActorDedupesAndAllowsFlip(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	service := serviceForServer(t, store, 0)

	wonEvent := slips.Event{
		Kind:    slips.EventLegGraded,
		SlipID:  slip.ID,
		ActorID: ada.ID,
		LegGrades: []slips.LegGradeEvent{
			{LegID: 101, UserID: sam.ID, Selection: "Bills -3.5", Result: parlay.Won},
		},
	}
	service.Notify(t.Context(), wonEvent)
	// Repeated identical grade is deduped by push_log.
	service.Notify(t.Context(), wonEvent)
	assert.ElementsMatch(t, []string{"/sam"}, sentPaths(recorder))

	// Flipping the same leg from WON to LOST notifies once.
	service.Notify(t.Context(), slips.Event{
		Kind:    slips.EventLegGraded,
		SlipID:  slip.ID,
		ActorID: ada.ID,
		LegGrades: []slips.LegGradeEvent{
			{LegID: 101, UserID: sam.ID, Selection: "Bills -3.5", Result: parlay.Lost},
		},
	})
	assert.ElementsMatch(t, []string{"/sam", "/sam"}, sentPaths(recorder))
}

func TestNotifyLegGradedSplitsOwnerAndFriendKinds(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	require.NoError(t, store.SetNotificationPref(
		t.Context(), ada.ID, string(push.AlertFriendLeg), true, false))
	require.NoError(t, store.SetNotificationPref(
		t.Context(), sam.ID, string(push.AlertFriendLeg), true, false))
	service := serviceForServer(t, store, 0)

	// Both members own legs that settle in one event. Each gets their own
	// result alert and a friends' legs alert for the other member.
	service.Notify(t.Context(), slips.Event{
		Kind:   slips.EventLegGraded,
		SlipID: slip.ID,
		LegGrades: []slips.LegGradeEvent{
			{LegID: 201, UserID: ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
			{LegID: 202, UserID: sam.ID, Selection: "Over 45.5", Result: parlay.Lost},
		},
	})

	assert.ElementsMatch(t, []string{"/ada", "/ada", "/sam", "/sam"}, sentPaths(recorder))
}

func TestNotifyLegGradedSendsOneFriendsSummaryForSeveralOwners(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	kim := newUser(t, store, "Kim")
	slip := newSlip(t, store, ada, sam, kim)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	storeSubscriptions(t, store, kim, server.URL+"/kim")
	require.NoError(t, store.SetNotificationPref(
		t.Context(), kim.ID, string(push.AlertFriendLeg), true, false))
	service := serviceForServer(t, store, 0)

	// Two owners hold two settled legs each; Kim hears one friends' summary.
	service.Notify(t.Context(), slips.Event{
		Kind:   slips.EventLegGraded,
		SlipID: slip.ID,
		LegGrades: []slips.LegGradeEvent{
			{LegID: 301, UserID: ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
			{LegID: 302, UserID: ada.ID, Selection: "Over 45.5", Result: parlay.Lost},
			{LegID: 303, UserID: sam.ID, Selection: "Chiefs ML", Result: parlay.Won},
			{LegID: 304, UserID: sam.ID, Selection: "Under 41.5", Result: parlay.Lost},
		},
	})

	var kimRequests []recordedRequest
	for _, request := range recorder.snapshot() {
		if request.Path == "/kim" {
			kimRequests = append(kimRequests, request)
		}
	}
	require.Len(t, kimRequests, 1, "one request summarizes every friend's leg")
	assert.Equal(t, fmt.Sprintf("slip-%d-friends-legs", slip.ID), kimRequests[0].Header.Get("Topic"))
	assert.ElementsMatch(t, []string{"/ada", "/sam", "/kim"}, sentPaths(recorder))
}

func TestNotifyLegGradedSkipsOwnerWhenOwnerIsManualGrader(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	require.NoError(t, store.SetNotificationPref(
		t.Context(), sam.ID, string(push.AlertFriendLeg), true, false))
	service := serviceForServer(t, store, 0)

	// Ada grades her own leg: she gets nothing, Sam gets the friends' legs alert.
	service.Notify(t.Context(), slips.Event{
		Kind:    slips.EventLegGraded,
		SlipID:  slip.ID,
		ActorID: ada.ID,
		LegGrades: []slips.LegGradeEvent{
			{LegID: 203, UserID: ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
		},
	})

	assert.ElementsMatch(t, []string{"/sam"}, sentPaths(recorder),
		"the manual grader gets no alert")
}

func TestNotifyLegGradedAutoNotifiesAllAndUsesDistinctTags(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	require.NoError(t, store.SetSlipGrade(t.Context(), slip.ID, parlay.Won, db.SlipGraded))
	require.NoError(t, store.SetNotificationPref(
		t.Context(), sam.ID, string(push.AlertFriendLeg), true, false))
	service := serviceForServer(t, store, 0)

	// Batch of two legs from auto-grader notifies each owner and friend with
	// distinct tags; the slip grade uses slip-{id}-graded.
	service.Notify(t.Context(), slips.Event{
		Kind:   slips.EventLegGraded,
		SlipID: slip.ID,
		LegGrades: []slips.LegGradeEvent{
			{LegID: 201, UserID: ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
			{LegID: 202, UserID: ada.ID, Selection: "Over 45.5", Result: parlay.Won},
		},
	})
	// Slip grade uses slip-{id}-graded, distinct from leg tags.
	service.Notify(t.Context(), slips.Event{Kind: slips.EventSlipGraded, SlipID: slip.ID})

	requests := recorder.snapshot()
	require.Len(t, requests, 4)
	topics := make(map[string]int)
	for _, req := range requests {
		topics[req.Header.Get("Topic")]++
	}
	assert.Equal(t, 1, topics[fmt.Sprintf("slip-%d-legs", slip.ID)])
	assert.Equal(t, 1, topics[fmt.Sprintf("slip-%d-friends-legs", slip.ID)])
	assert.Equal(t, 2, topics[fmt.Sprintf("slip-%d-graded", slip.ID)])
}

func newVersusSlip(t *testing.T, store *db.Store, members ...db.User) db.Slip {
	t.Helper()

	group, err := store.Create(t.Context(), members[0].ID, "Sunday Versus Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 10)
	require.NoError(t, err)

	memberIDs := make([]int64, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.ID)
	}
	slip, err := store.CreateSlipWithOptions(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Versus Duel",
		db.SlateScopeSundayMain,
		2,
		memberIDs,
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	return slip
}

func TestNotifyVersusSuppressesPickAndChangeEvents(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newVersusSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	service := serviceForServer(t, store, 0)

	service.Notify(t.Context(), slips.Event{
		Kind:      slips.EventLegsAdded,
		SlipID:    slip.ID,
		ActorID:   ada.ID,
		Count:     1,
		Selection: "Bills -3.5",
	})
	service.Notify(t.Context(), slips.Event{
		Kind:         slips.EventSlipChangedAfterPlaced,
		SlipID:       slip.ID,
		ActorID:      ada.ID,
		RecipientIDs: []int64{sam.ID},
	})

	assert.Empty(t, recorder.snapshot(), "Versus slips must suppress pick-add and cross-member change pushes")

	require.NoError(t, store.SetSlipGrade(t.Context(), slip.ID, parlay.Won, db.SlipGraded))
	service.Notify(t.Context(), slips.Event{Kind: slips.EventSlipGraded, SlipID: slip.ID})

	requests := recorder.snapshot()
	require.Len(t, requests, 2)
	assert.ElementsMatch(t, []string{"/ada", "/sam"}, sentPaths(recorder))
	for _, req := range requests {
		assert.Equal(t, fmt.Sprintf("slip-%d-graded", slip.ID), req.Header.Get("Topic"))
	}
}

func TestNotifySlipsOpenedHandSlipSkipsCreatorAndNonMembers(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	kim := newUser(t, store, "Kim")
	slip := newSlip(t, store, ada, sam)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	storeSubscriptions(t, store, kim, server.URL+"/kim")
	service := serviceForServer(t, store, 0)

	event := slips.Event{
		Kind:        slips.EventSlipsOpened,
		GroupID:     slip.GroupID,
		ActorID:     ada.ID,
		OpenedSlips: []db.Slip{slip},
	}
	service.Notify(t.Context(), event)

	requests := recorder.snapshot()
	require.Len(t, requests, 1)
	assert.Equal(t, "/sam", requests[0].Path, "the creator and a group member left off the custom slip hear nothing")
	assert.Equal(t, fmt.Sprintf("slip-%d", slip.ID), requests[0].Header.Get("Topic"))

	// A repeated event is deduped by the slip's push_log row.
	service.Notify(t.Context(), event)
	assert.Len(t, recorder.snapshot(), 1)
}

func TestNotifySlipsOpenedScheduledSlipSkipsTheOpener(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	slip := newSlip(t, store, ada, sam)
	scheduleID := int64(9)
	scheduled := slip
	scheduled.ScheduleID = &scheduleID
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	service := serviceForServer(t, store, 0)

	service.Notify(t.Context(), slips.Event{
		Kind:        slips.EventSlipsOpened,
		GroupID:     slip.GroupID,
		ActorID:     sam.ID,
		OpenedSlips: []db.Slip{scheduled},
	})

	requests := recorder.snapshot()
	require.Len(t, requests, 1)
	assert.Equal(t, "/ada", requests[0].Path, "whoever's visit opened the scheduled slip hears nothing")
	assert.Equal(t, fmt.Sprintf("slip-%d", slip.ID), requests[0].Header.Get("Topic"))
}

func TestNotifySlipsOpenedSeveralCollapseToOneAlertPerGroup(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	kim := newUser(t, store, "Kim")
	lee := newUser(t, store, "Lee")
	group, err := store.Create(t.Context(), ada.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	members := []int64{ada.ID, sam.ID, kim.ID}
	var opened []db.Slip
	for i, legs := range []int{2, 2, 1} {
		slip, err := store.CreateSlip(
			t.Context(), group.ID, week.ID, nil, fmt.Sprintf("Slip %d", i+1),
			db.SlateScopeFullWeek, legs, members,
		)
		require.NoError(t, err)
		opened = append(opened, slip)
	}
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	storeSubscriptions(t, store, kim, server.URL+"/kim")
	storeSubscriptions(t, store, lee, server.URL+"/lee")
	service := serviceForServer(t, store, 0)

	event := slips.Event{
		Kind:        slips.EventSlipsOpened,
		GroupID:     group.ID,
		ActorID:     sam.ID,
		OpenedSlips: opened,
	}
	service.Notify(t.Context(), event)

	requests := recorder.snapshot()
	require.Len(t, requests, 2, "each other member gets one grouped alert, not one per slip")
	assert.ElementsMatch(t, []string{"/ada", "/kim"}, sentPaths(recorder))
	for _, request := range requests {
		assert.Equal(t, fmt.Sprintf("group-%d-week", group.ID), request.Header.Get("Topic"))
	}

	// Repeating the event sends nothing because every slip was reserved.
	service.Notify(t.Context(), event)
	assert.Len(t, recorder.snapshot(), 2)
}

func TestNotifySlipsOpenedHonorsTheNewSlipSwitch(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ada := newUser(t, store, "Ada")
	sam := newUser(t, store, "Sam")
	kim := newUser(t, store, "Kim")
	slip := newSlip(t, store, ada, sam, kim)
	storeSubscriptions(t, store, ada, server.URL+"/ada")
	storeSubscriptions(t, store, sam, server.URL+"/sam")
	storeSubscriptions(t, store, kim, server.URL+"/kim")
	require.NoError(t, store.SetNotificationPref(
		t.Context(), kim.ID, string(push.AlertNewSlip), false, true))
	service := serviceForServer(t, store, 0)

	service.Notify(t.Context(), slips.Event{
		Kind:        slips.EventSlipsOpened,
		GroupID:     slip.GroupID,
		ActorID:     ada.ID,
		OpenedSlips: []db.Slip{slip},
	})

	assert.ElementsMatch(t, []string{"/sam"}, sentPaths(recorder),
		"someone who turned new slips off gets nothing")
}
