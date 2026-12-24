package push_test

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/slips"
)

// recipientEnv is a fresh store with three subscribed members on one slip.
type recipientEnv struct {
	store     *db.Store
	service   *push.Service
	recorder  *pushRecorder
	serverURL string

	ada  db.User
	sam  db.User
	kim  db.User
	slip db.Slip
}

func newRecipientEnv(t *testing.T) *recipientEnv {
	t.Helper()

	store := newStore(t)
	recorder, handler := recordPushRequests(nil)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	env := &recipientEnv{
		store:     store,
		recorder:  recorder,
		serverURL: server.URL,
		ada:       newUser(t, store, "Ada"),
		sam:       newUser(t, store, "Sam"),
		kim:       newUser(t, store, "Kim"),
	}
	env.slip = newSlip(t, store, env.ada, env.sam, env.kim)
	storeSubscriptions(t, store, env.ada, server.URL+"/ada")
	storeSubscriptions(t, store, env.sam, server.URL+"/sam")
	storeSubscriptions(t, store, env.kim, server.URL+"/kim")
	env.service = serviceForServer(t, store, 0)
	return env
}

func setRecipientPref(t *testing.T, env *recipientEnv, user db.User, kind push.AlertKind, on bool) {
	t.Helper()

	alert, ok := push.AlertTypeFor(kind)
	require.True(t, ok)
	require.NoError(t, env.store.SetNotificationPref(
		t.Context(), user.ID, string(kind), on, alert.DefaultOn))
}

func sentPathCounts(recorder *pushRecorder) map[string]int {
	counts := make(map[string]int)
	for _, path := range sentPaths(recorder) {
		counts[path]++
	}
	return counts
}

func assertRecipients(t *testing.T, recorder *pushRecorder, want map[string]int) {
	t.Helper()

	got := sentPathCounts(recorder)
	if len(want) == 0 {
		assert.Empty(t, got)
		return
	}
	assert.Equal(t, want, got)
}

func TestRecipientTable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(t *testing.T, env *recipientEnv) []slips.Event
		want  map[string]int
	}{
		{
			name: "one hand-made slip skips its creator",
			setup: func(_ *testing.T, env *recipientEnv) []slips.Event {
				return []slips.Event{{
					Kind:        slips.EventSlipsOpened,
					GroupID:     env.slip.GroupID,
					ActorID:     env.ada.ID,
					OpenedSlips: []db.Slip{env.slip},
				}}
			},
			want: map[string]int{"/sam": 1, "/kim": 1},
		},
		{
			name: "one scheduled slip skips the visitor who opened it",
			setup: func(_ *testing.T, env *recipientEnv) []slips.Event {
				scheduled := env.slip
				scheduleID := int64(9)
				scheduled.ScheduleID = &scheduleID
				return []slips.Event{{
					Kind:        slips.EventSlipsOpened,
					GroupID:     env.slip.GroupID,
					ActorID:     env.sam.ID,
					OpenedSlips: []db.Slip{scheduled},
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
		{
			name: "several slips open at once send one alert per group",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				members := []int64{env.ada.ID, env.sam.ID, env.kim.ID}
				second, err := env.store.CreateSlip(t.Context(), env.slip.GroupID, env.slip.WeekID,
					nil, "Second Slip", db.SlateScopeFullWeek, 2, members)
				require.NoError(t, err)
				third, err := env.store.CreateSlip(t.Context(), env.slip.GroupID, env.slip.WeekID,
					nil, "Third Slip", db.SlateScopeFullWeek, 1, members)
				require.NoError(t, err)
				return []slips.Event{{
					Kind:        slips.EventSlipsOpened,
					GroupID:     env.slip.GroupID,
					ActorID:     env.sam.ID,
					OpenedSlips: []db.Slip{env.slip, second, third},
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
		{
			name: "new slips honored only for people who kept them on",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.kim, push.AlertNewSlip, false)
				return []slips.Event{{
					Kind:        slips.EventSlipsOpened,
					GroupID:     env.slip.GroupID,
					ActorID:     env.ada.ID,
					OpenedSlips: []db.Slip{env.slip},
				}}
			},
			want: map[string]int{"/sam": 1},
		},
		{
			name: "a pick before the last goes only to friends' picks opt-ins",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.kim, push.AlertFriendPick, true)
				return []slips.Event{{
					Kind:      slips.EventLegsAdded,
					SlipID:    env.slip.ID,
					ActorID:   env.ada.ID,
					Count:     1,
					Selection: "Bills -3.5",
				}}
			},
			want: map[string]int{"/kim": 1},
		},
		{
			name: "the last pick gives ready-on members only all picks in",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.sam, push.AlertFriendPick, true)
				setRecipientPref(t, env, env.kim, push.AlertFriendPick, true)
				return []slips.Event{{
					Kind:      slips.EventPicksComplete,
					SlipID:    env.slip.ID,
					ActorID:   env.ada.ID,
					Count:     1,
					Selection: "Bills -3.5",
				}}
			},
			want: map[string]int{"/sam": 1, "/kim": 1},
		},
		{
			name: "the last pick gives ready-off members the pick alert",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.sam, push.AlertReady, false)
				setRecipientPref(t, env, env.sam, push.AlertFriendPick, true)
				setRecipientPref(t, env, env.kim, push.AlertReady, false)
				setRecipientPref(t, env, env.kim, push.AlertFriendPick, false)
				return []slips.Event{{
					Kind:      slips.EventPicksComplete,
					SlipID:    env.slip.ID,
					ActorID:   env.ada.ID,
					Count:     1,
					Selection: "Bills -3.5",
				}}
			},
			want: map[string]int{"/sam": 1},
		},
		{
			name: "the last pick gives nothing to members with both switches off",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.sam, push.AlertReady, false)
				setRecipientPref(t, env, env.kim, push.AlertReady, false)
				return []slips.Event{{
					Kind:      slips.EventPicksComplete,
					SlipID:    env.slip.ID,
					ActorID:   env.ada.ID,
					Count:     1,
					Selection: "Bills -3.5",
				}}
			},
			want: map[string]int{},
		},
		{
			name: "all picks in sends once per slip",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				event := slips.Event{
					Kind:      slips.EventPicksComplete,
					SlipID:    env.slip.ID,
					ActorID:   env.ada.ID,
					Count:     1,
					Selection: "Bills -3.5",
				}
				return []slips.Event{event, event}
			},
			want: map[string]int{"/sam": 1, "/kim": 1},
		},
		{
			name: "versus slips skip all picks in",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.sam, push.AlertFriendPick, true)
				setRecipientPref(t, env, env.kim, push.AlertFriendPick, true)
				versus := newVersusSlip(t, env.store, env.ada, env.sam, env.kim)
				return []slips.Event{{
					Kind:      slips.EventPicksComplete,
					SlipID:    versus.ID,
					ActorID:   env.ada.ID,
					Count:     1,
					Selection: "Bills -3.5",
				}}
			},
			want: map[string]int{},
		},
		{
			name: "single-player slips skip all picks in",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				solo := newSlip(t, env.store, env.sam)
				return []slips.Event{{
					Kind:      slips.EventPicksComplete,
					SlipID:    solo.ID,
					ActorID:   env.ada.ID,
					Count:     1,
					Selection: "Bills -3.5",
				}}
			},
			want: map[string]int{},
		},
		{
			name: "slip finalized notifies members but the actor",
			setup: func(_ *testing.T, env *recipientEnv) []slips.Event {
				return []slips.Event{{
					Kind:    slips.EventSlipLocked,
					SlipID:  env.slip.ID,
					ActorID: env.sam.ID,
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
		{
			name: "pick changed after placing notifies affected members but the actor",
			setup: func(_ *testing.T, env *recipientEnv) []slips.Event {
				return []slips.Event{{
					Kind:         slips.EventSlipChangedAfterPlaced,
					SlipID:       env.slip.ID,
					ActorID:      env.ada.ID,
					RecipientIDs: []int64{env.ada.ID, env.sam.ID, env.kim.ID},
				}}
			},
			want: map[string]int{"/sam": 1, "/kim": 1},
		},
		{
			name: "a leg grade names the owner and friends' legs opt-ins",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.kim, push.AlertFriendLeg, true)
				return []slips.Event{{
					Kind:   slips.EventLegGraded,
					SlipID: env.slip.ID,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 101, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
					},
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
		{
			name: "several legs at once send one summary per person per kind",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				for _, user := range []db.User{env.ada, env.sam, env.kim} {
					setRecipientPref(t, env, user, push.AlertFriendLeg, true)
				}
				return []slips.Event{{
					Kind:   slips.EventLegGraded,
					SlipID: env.slip.ID,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 201, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
						{LegID: 202, UserID: env.ada.ID, Selection: "Over 45.5", Result: parlay.Won},
						{LegID: 203, UserID: env.sam.ID, Selection: "Chiefs ML", Result: parlay.Lost},
					},
				}}
			},
			want: map[string]int{"/ada": 2, "/sam": 2, "/kim": 1},
		},
		{
			name: "a manual grader gets no alert",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				for _, user := range []db.User{env.ada, env.sam, env.kim} {
					setRecipientPref(t, env, user, push.AlertFriendLeg, true)
				}
				return []slips.Event{{
					Kind:    slips.EventLegGraded,
					SlipID:  env.slip.ID,
					ActorID: env.sam.ID,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 301, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
					},
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
		{
			name: "the leg that settles the slip sends my_result members only the slip alert",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				for _, user := range []db.User{env.ada, env.sam, env.kim} {
					setRecipientPref(t, env, user, push.AlertFriendLeg, true)
				}
				return []slips.Event{{
					Kind:       slips.EventLegGraded,
					SlipID:     env.slip.ID,
					SlipResult: parlay.Won,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 401, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
					},
				}}
			},
			want: map[string]int{"/ada": 1, "/sam": 1, "/kim": 1},
		},
		{
			name: "a member who muted my_result still gets a friend leg when the slip settles",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.sam, push.AlertFriendLeg, true)
				setRecipientPref(t, env, env.kim, push.AlertMyResult, false)
				setRecipientPref(t, env, env.kim, push.AlertFriendLeg, true)
				return []slips.Event{{
					Kind:       slips.EventLegGraded,
					SlipID:     env.slip.ID,
					SlipResult: parlay.Won,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 501, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
					},
				}}
			},
			want: map[string]int{"/ada": 1, "/sam": 1, "/kim": 1},
		},
		{
			name: "a manual settling grade skips the grader but tells the rest once",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				for _, user := range []db.User{env.ada, env.sam, env.kim} {
					setRecipientPref(t, env, user, push.AlertFriendLeg, true)
				}
				return []slips.Event{{
					Kind:       slips.EventLegGraded,
					SlipID:     env.slip.ID,
					ActorID:    env.sam.ID,
					SlipResult: parlay.Lost,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 601, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Lost},
					},
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
		{
			name: "a settling leg followed by slip graded sends one alert per member",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				require.NoError(t, env.store.SetSlipGrade(t.Context(), env.slip.ID, parlay.Won, db.SlipGraded))
				return []slips.Event{
					{
						Kind:       slips.EventLegGraded,
						SlipID:     env.slip.ID,
						SlipResult: parlay.Won,
						LegGrades: []slips.LegGradeEvent{
							{LegID: 701, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
						},
					},
					{Kind: slips.EventSlipGraded, SlipID: env.slip.ID},
				}
			},
			want: map[string]int{"/ada": 1, "/sam": 1, "/kim": 1},
		},
		{
			name: "a later leg after a bust still notifies its owner",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				require.NoError(t, env.store.SetSlipGrade(t.Context(), env.slip.ID, parlay.Lost, db.SlipGraded))
				return []slips.Event{{
					Kind:   slips.EventLegGraded,
					SlipID: env.slip.ID,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 801, UserID: env.sam.ID, Selection: "Chiefs ML", Result: parlay.Won},
					},
				}}
			},
			want: map[string]int{"/sam": 1},
		},
		{
			name: "versus leg results send only to the owner and friends' legs opt-ins",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				setRecipientPref(t, env, env.kim, push.AlertFriendLeg, true)
				versus := newVersusSlip(t, env.store, env.ada, env.sam, env.kim)
				return []slips.Event{{
					Kind:   slips.EventLegGraded,
					SlipID: versus.ID,
					LegGrades: []slips.LegGradeEvent{
						{LegID: 901, UserID: env.ada.ID, Selection: "Bills -3.5", Result: parlay.Won},
					},
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
		{
			name: "slip graded reaches every member once",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				require.NoError(t, env.store.SetSlipGrade(t.Context(), env.slip.ID, parlay.Won, db.SlipGraded))
				return []slips.Event{{Kind: slips.EventSlipGraded, SlipID: env.slip.ID}}
			},
			want: map[string]int{"/ada": 1, "/sam": 1, "/kim": 1},
		},
		{
			name: "slip graded manually skips the grader",
			setup: func(t *testing.T, env *recipientEnv) []slips.Event {
				t.Helper()
				require.NoError(t, env.store.SetSlipGrade(t.Context(), env.slip.ID, parlay.Won, db.SlipGraded))
				return []slips.Event{{
					Kind:    slips.EventSlipGraded,
					SlipID:  env.slip.ID,
					ActorID: env.sam.ID,
				}}
			},
			want: map[string]int{"/ada": 1, "/kim": 1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := newRecipientEnv(t)
			for _, event := range tc.setup(t, env) {
				env.service.Notify(t.Context(), event)
			}
			assertRecipients(t, env.recorder, tc.want)
		})
	}
}

func TestRecipientTableSkipsInactiveMembersAndOutsiders(t *testing.T) {
	t.Parallel()

	env := newRecipientEnv(t)
	outsider := newUser(t, env.store, "Lee")
	storeSubscriptions(t, env.store, outsider, env.serverURL+"/lee")
	_, err := env.store.SetUserActive(t.Context(), env.kim.ID, false)
	require.NoError(t, err)
	require.NoError(t, env.store.SetSlipGrade(t.Context(), env.slip.ID, parlay.Won, db.SlipGraded))

	env.service.Notify(t.Context(), slips.Event{Kind: slips.EventSlipGraded, SlipID: env.slip.ID})

	assertRecipients(t, env.recorder, map[string]int{"/ada": 1, "/sam": 1})
}
