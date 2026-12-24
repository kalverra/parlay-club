package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

// webRecordingNotifier keeps the slip events a handler raises.
type webRecordingNotifier struct {
	mu     sync.Mutex
	events []slips.Event
}

func (n *webRecordingNotifier) Notify(_ context.Context, e slips.Event) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, e)
}

func (n *webRecordingNotifier) snapshot() []slips.Event {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]slips.Event(nil), n.events...)
}

func notifiedSlipHandler(
	t *testing.T,
	store *db.Store,
	user db.User,
	group db.Group,
	now time.Time,
	notifier slips.Notifier,
) http.Handler {
	t.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	hub := &live.Hub{}
	service := slips.New(store, hub, func() time.Time { return now })
	service.SetNotifier(notifier)
	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		Store:  store,
		Slips:  service,
		Stream: live.NewStream(hub, func(int64) bool { return false }),
		Now:    func() time.Time { return now },
	})
}

func newWeekGame(
	t *testing.T,
	store *db.Store,
	week db.Week,
	id string,
	kickoff, now time.Time,
) db.Game {
	t.Helper()

	game, err := store.UpsertGame(t.Context(), db.Game{
		ID:         id,
		WeekID:     week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "KC",
		HomeName:   "Buffalo Bills",
		AwayName:   "Kansas City Chiefs",
		HomeESPNID: "2",
		AwayESPNID: "12",
		Kickoff:    kickoff,
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)
	return game
}

func TestCreateSlipsRouteRaisesSlipsOpenedAndFailedCreateSendsNothing(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "ada-sub", "")
	require.NoError(t, err)
	sam, err := store.CreateUserWithIdentity(t.Context(), "Sam", "sam@example.com", "sam-sub", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(t.Context(), sam.ID, group.InviteToken)
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game := newWeekGame(t, store, week, "g-sun", now.Add(5*24*time.Hour), now)

	notifier := &webRecordingNotifier{}
	handler := notifiedSlipHandler(t, store, user, group, now, notifier)

	form := url.Values{
		"mode":            {"one_off"},
		"week_id":         {strconv.FormatInt(week.ID, 10)},
		"name":            {"Friends Slip"},
		"legs_per_member": {"2"},
		"member_id":       {strconv.FormatInt(user.ID, 10), strconv.FormatInt(sam.ID, 10)},
		"game_id":         {game.ID},
	}
	rec := postForm(t, handler, "/slips", form)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	location := rec.Header().Get("Hx-Redirect")
	require.True(t, strings.HasPrefix(location, "/slips/"), location)
	slipID, err := strconv.ParseInt(strings.TrimPrefix(location, "/slips/"), 10, 64)
	require.NoError(t, err)

	events := notifier.snapshot()
	require.Len(t, events, 1)
	event := events[0]
	assert.Equal(t, slips.EventSlipsOpened, event.Kind)
	assert.Equal(t, group.ID, event.GroupID)
	assert.Equal(t, user.ID, event.ActorID)
	require.Len(t, event.OpenedSlips, 1)
	assert.Equal(t, slipID, event.OpenedSlips[0].ID)
	assert.Equal(t, "Friends Slip", event.OpenedSlips[0].Name)
	assert.Nil(t, event.OpenedSlips[0].ScheduleID)

	// A refused create rolls back and raises nothing additional.
	bad := url.Values{
		"mode":            {"one_off"},
		"week_id":         {strconv.FormatInt(week.ID, 10)},
		"name":            {"Broken Slip"},
		"legs_per_member": {"2"},
		"member_id":       {strconv.FormatInt(user.ID, 10)},
		"game_id":         {"missing-game"},
	}
	rec = postForm(t, handler, "/slips", bad)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Len(t, notifier.snapshot(), 1)
}

func TestPickEmToSlipRaisesSlipsOpened(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "ada-sub", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game := newWeekGame(t, store, week, "g-priced", now.Add(2*time.Hour), now)
	_, err = store.UpsertPickEmPick(
		t.Context(), group.ID, week.ID, game.ID, user.ID, "BUF", now,
	)
	require.NoError(t, err)

	notifier := &webRecordingNotifier{}
	handler := notifiedSlipHandler(t, store, user, group, now, notifier)

	rec := postForm(t, handler, "/pickem/to-slip", url.Values{
		"week_id": {strconv.FormatInt(week.ID, 10)},
		"game_id": {game.ID},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	location := rec.Header().Get("Hx-Redirect")
	require.True(t, strings.HasPrefix(location, "/slips/"), location)
	slipID, err := strconv.ParseInt(strings.TrimPrefix(location, "/slips/"), 10, 64)
	require.NoError(t, err)

	var opened []slips.Event
	for _, event := range notifier.snapshot() {
		if event.Kind == slips.EventSlipsOpened {
			opened = append(opened, event)
		}
	}
	require.Len(t, opened, 1)
	assert.Equal(t, group.ID, opened[0].GroupID)
	assert.Equal(t, user.ID, opened[0].ActorID)
	require.Len(t, opened[0].OpenedSlips, 1)
	assert.Equal(t, slipID, opened[0].OpenedSlips[0].ID)
	assert.Equal(t, "Week 9 Pick-Em", opened[0].OpenedSlips[0].Name)
}

func TestGroupWeekCreatesScheduledSlipsAndRaisesSlipsOpenedOnce(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "ada-sub", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	newWeekGame(t, store, week, "g-sun", time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC), now)

	notifier := &webRecordingNotifier{}
	handler := notifiedSlipHandler(t, store, user, group, now, notifier)

	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/groups/"+strconv.FormatInt(group.ID, 10)+"/week", nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := get()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	events := notifier.snapshot()
	require.Len(t, events, 1)
	event := events[0]
	assert.Equal(t, slips.EventSlipsOpened, event.Kind)
	assert.Equal(t, group.ID, event.GroupID)
	assert.Equal(t, user.ID, event.ActorID)
	require.Len(t, event.OpenedSlips, 1)
	assert.Equal(t, "Main Sunday Slip", event.OpenedSlips[0].Name)
	require.NotNil(t, event.OpenedSlips[0].ScheduleID)

	// A second visit finds the slip already there and announces nothing.
	rec = get()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Len(t, notifier.snapshot(), 1)
}

func TestCreateRecurringSlipRouteRaisesSlipsOpened(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "ada-sub", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	newWeekGame(t, store, week, "g-sun", time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC), now)

	notifier := &webRecordingNotifier{}
	handler := notifiedSlipHandler(t, store, user, group, now, notifier)

	rec := postForm(t, handler, "/slips", url.Values{
		"mode":            {"recurring"},
		"name":            {"Weekly Main"},
		"slate_scope":     {"sunday_main"},
		"legs_per_member": {"2"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	events := notifier.snapshot()
	require.Len(t, events, 1)
	assert.Equal(t, slips.EventSlipsOpened, events[0].Kind)
	assert.Equal(t, group.ID, events[0].GroupID)
	assert.Equal(t, user.ID, events[0].ActorID)
	var names []string
	for _, slip := range events[0].OpenedSlips {
		names = append(names, slip.Name)
	}
	assert.Contains(t, names, "Weekly Main", "the schedule's new slip is announced with the others")
}
