package web_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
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

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

// slipFixture wires the slip handlers the way the server does, with stubs for
// the signed-in person and the active group.
type slipFixture struct {
	handler     http.Handler
	store       *db.Store
	board       *board.Loader
	hub         *live.Hub
	user        db.User
	group       db.Group
	week        db.Week
	slip        db.Slip
	reminders   *recordingReminderScheduler
	replayCache *replay.Cache
	deps        webui.Dependencies
	as          func(db.User)
}

// recordingReminderScheduler counts the reconcile passes a handler starts.
type recordingReminderScheduler struct {
	calls int
	err   error
}

func (s *recordingReminderScheduler) SyncNow(context.Context) error {
	s.calls++
	return s.err
}

func newSlipFixture(t *testing.T, legsPerMember int) *slipFixture {
	t.Helper()

	return newSlipFixtureAt(t, legsPerMember, nil)
}

// newSlipFixtureWithStream is newSlipFixture with extra stream options, so a
// test can drive the live tick from a fake clock.
func newSlipFixtureWithStream(
	t *testing.T,
	legsPerMember int,
	streamOpts ...live.StreamOption,
) *slipFixture {
	t.Helper()

	return newSlipFixtureAtWithStream(t, legsPerMember, nil, streamOpts...)
}

// newSlipFixtureAt is newSlipFixture with an injected app clock.
func newSlipFixtureAt(t *testing.T, legsPerMember int, now func() time.Time) *slipFixture {
	t.Helper()

	return newSlipFixtureAtWithStream(t, legsPerMember, now)
}

var sharedTestRenderer = sync.OnceValues(func() (*webui.Renderer, error) {
	return webui.NewRenderer(assets.Templates, false)
})

func newSlipFixtureAtWithStream(
	t *testing.T,
	legsPerMember int,
	now func() time.Time,
	streamOpts ...live.StreamOption,
) *slipFixture {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Week 9",
		db.SlateScopeFullWeek,
		legsPerMember,
		[]int64{user.ID},
	)
	require.NoError(t, err)

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	service := slips.New(store, hub, now)
	stream := live.NewStream(hub, func(int64) bool { return false }, streamOpts...)
	reminders := &recordingReminderScheduler{}
	replayCache := replay.NewCache()
	boardLoader := board.NewLoader(store)

	signedIn := user
	deps := webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return signedIn, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		Store:       store,
		Board:       boardLoader,
		Slips:       service,
		Stream:      stream,
		Reminders:   reminders,
		ReplayCache: replayCache,
		Now:         now,
	}
	handler := webui.NewWithDeps(deps)

	return &slipFixture{
		handler:     handler,
		store:       store,
		board:       boardLoader,
		hub:         hub,
		user:        user,
		group:       group,
		week:        week,
		slip:        slip,
		reminders:   reminders,
		replayCache: replayCache,
		deps:        deps,
		as:          func(u db.User) { signedIn = u },
	}
}

// warmRecordGrades fills the fixture's replay cache for the given seasons so a
// subsequent Record Book page sees grades without triggering replay itself.
func (f *slipFixture) warmRecordGrades(t *testing.T, seasons ...int) {
	t.Helper()
	for _, season := range seasons {
		_, err := f.replayCache.GetOrCompute(t.Context(), f.store, f.group.ID, season)
		require.NoError(t, err)
	}
}

func TestTwoSubscribersHearAnAddedLeg(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	server := httptest.NewServer(fixture.handler)
	t.Cleanup(server.Close)

	eventsURL := fmt.Sprintf("%s/slips/%d/events", server.URL, fixture.slip.ID)
	streams := make([]*http.Response, 2)
	for i := range streams {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, eventsURL, nil)
		require.NoError(t, err)
		response, err := server.Client().Do(request)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, response.StatusCode)

		streams[i] = response
		t.Cleanup(func() { assert.NoError(t, response.Body.Close()) })
	}

	form := url.Values{
		"market_type": {"ML"},
		"selection":   {"BUF ML"},
		"team":        {"BUF"},
		"odds":        {"-110"},
	}
	request, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("%s/slips/%d/legs", server.URL, fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")

	response, err := server.Client().Do(request)
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, http.StatusOK, response.StatusCode, "add leg response: %s", string(body))

	for i, stream := range streams {
		assert.Equal(t, "slip-updated", waitForEvent(t, stream.Body), "subscriber %d", i+1)
	}
}

func TestAddLegPastTheLimitAnswers422(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)

	first := addLeg(t, fixture.handler, fixture.slip.ID, "BUF ML")
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())

	second := addLeg(t, fixture.handler, fixture.slip.ID, "MIA ML")
	assert.Equal(t, http.StatusUnprocessableEntity, second.Code)
	assert.Contains(t, second.Body.String(), "you've already added all your legs")
}

func TestProfilePageRendersTheHomeBookForm(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/me", nil)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.Contains(t, body, `<h1 class="ui-page-title">Profile</h1>`)
	assert.Contains(t, body, `type="radio"`)
	assert.Contains(t, body, `name="home_book"`)
	assert.Contains(t, body, `value="draftkings"`)
	assert.Contains(t, body, `value="fanduel"`)
	assert.Contains(t, body, `value=""`)
	assert.Contains(t, body, "DraftKings")
	assert.Contains(t, body, "FanDuel")
	assert.Contains(t, body, "No preference")
	assert.NotContains(t, body, `type="text"`)
	assert.Contains(t, body, fixture.user.Name)
	assert.Contains(t, body, ">1 person</span>")
}

func TestUpdateProfileValidatesHomeBookAndNormalizesLegacyKeys(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	// Legacy unknown key in DB falls back to "No preference" checked on GET /me.
	legacyUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("betmgm"))
	require.NoError(t, err)
	fixture.as(legacyUser)
	getLegacy := httptest.NewRecorder()
	fixture.handler.ServeHTTP(getLegacy, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/me", nil))
	require.Equal(t, http.StatusOK, getLegacy.Code)
	assert.Contains(t, getLegacy.Body.String(), `value=""`+"\nchecked")

	// Reject unknown bookmaker keys on POST /me.
	bad := postForm(t, fixture.handler, "/me", url.Values{"home_book": {"betmgm"}})
	assert.Equal(t, http.StatusUnprocessableEntity, bad.Code)
	assert.Contains(t, bad.Body.String(), "DraftKings, FanDuel, or No preference")

	// Accept draftkings, fanduel, and empty string ("No preference").
	for _, tc := range []struct {
		input string
		want  *string
	}{
		{input: "draftkings", want: new("draftkings")},
		{input: "FanDuel", want: new("fanduel")},
		{input: "", want: nil},
	} {
		resp := postForm(t, fixture.handler, "/me", url.Values{"home_book": {tc.input}})
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		assert.Equal(t, "/me", resp.Header().Get("Hx-Redirect"))

		user, err := fixture.store.UserByID(t.Context(), fixture.user.ID)
		require.NoError(t, err)
		if tc.want == nil {
			assert.Nil(t, user.HomeBook)
		} else {
			require.NotNil(t, user.HomeBook)
			assert.Equal(t, *tc.want, *user.HomeBook)
		}
	}
}

func TestSlipPageAdvertisesTheLiveStream(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), fmt.Sprintf(`data-live-url="/slips/%d/events"`, fixture.slip.ID))
}

func TestSlipPageOmitsLiveStreamWhenGradedAndKeepsItWhenLocked(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	lockedRecorder := httptest.NewRecorder()
	lockedReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(lockedRecorder, lockedReq)
	require.Equal(t, http.StatusOK, lockedRecorder.Code)
	assert.Contains(t, lockedRecorder.Body.String(), fmt.Sprintf(`data-live-url="/slips/%d/events"`, fixture.slip.ID))
	assert.Contains(t, lockedRecorder.Body.String(), `id="slip-shell"`)
	assert.NotContains(t, lockedRecorder.Body.String(), `data-next-kickoff`)

	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))

	gradedRecorder := httptest.NewRecorder()
	gradedReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(gradedRecorder, gradedReq)
	require.Equal(t, http.StatusOK, gradedRecorder.Code)
	assert.NotContains(t, gradedRecorder.Body.String(), "data-live-url")
	assert.NotContains(t, gradedRecorder.Body.String(), "data-next-kickoff")
}

func TestSlipEventsSaysByeWhenGraded(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/events", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
	assert.Equal(t, "event: bye\ndata: {}\n\n", recorder.Body.String())
}

func TestSlipPageShowsTheSlip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	response := addLeg(t, fixture.handler, fixture.slip.ID, "BUF ML")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.Contains(t, body, "1/2 picks")
	assert.Contains(t, body, "BUF ML")
	assert.Contains(t, body, "-110")
	assert.NotContains(t, body, ">PENDING<")
	assert.Contains(t, body, "-110 combined")
	assert.Contains(t, body, `data-slip-hit-chance`)
	assert.Contains(t, body, `data-next-strip`)
	assert.Contains(t, body, `data-slip-overflow`)
	assert.NotContains(t, body, "ui-next-card")
	assert.NotContains(t, body, `data-wager-trigger`)
	assert.NotContains(t, body, `id="slip-payout"`)
	assert.NotContains(t, body, fmt.Sprintf(`hx-get="/slips/%d/legs/new"`, fixture.slip.ID))
	assert.Contains(t, body, `id="leg-sheet"`)
	assert.Contains(t, body, `id="wager-dialog"`)
	assert.NotContains(t, body, `id="slip-wager"`)
	assert.Contains(t, body, `<details`)
	assert.Contains(t, body, "Activity")
}

func TestProfileKeepsInactiveMembersVisible(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	other, err := fixture.store.CreateUserWithIdentity(t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), other.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	_, err = fixture.store.SetUserActive(t.Context(), other.ID, false)
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/me", nil)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.Contains(t, body, "Sam")
	assert.Contains(t, body, "Inactive")
	assert.Contains(t, body, ">2 people</span>")
	assert.Contains(t, body, `name="active" value="1"`, "an inactive person can be turned back on")
}

func TestAddLegForAKickedOffGameAnswers422(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	addGame(t, fixture, gameKickoff())
	started, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401772003",
		WeekID:     fixture.week.ID,
		HomeTeam:   "NYJ",
		AwayTeam:   "NE",
		HomeName:   "New York Jets",
		AwayName:   "New England Patriots",
		HomeESPNID: "20",
		AwayESPNID: "17",
		Kickoff:    time.Now().UTC().Add(-time.Hour).Truncate(time.Second),
		Status:     db.GameScheduled,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)

	response := postForm(t,
		fixture.handler,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		url.Values{
			"game_id":     {started.ID},
			"market_type": {"ML"},
			"team":        {"NE"},
			"side":        {"TEAM"},
			"odds":        {"-110"},
		},
	)

	assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
	assert.Contains(t, response.Body.String(), "that game already kicked off")
}

// TestLegResultMenuGradesALeg covers the chip menu on a leg and the PUT behind
// it.
func TestLegResultMenuGradesALeg(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	response := addLeg(t, fixture.handler, fixture.slip.ID, "BUF ML")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	// Ungraded OPEN legs hide the PENDING pill and its grading menu, matching LOCKED.
	assert.NotContains(t, body, ">PENDING<")
	assert.NotContains(t, body, fmt.Sprintf(`hx-put="/legs/%d/result"`, legs[0].ID))

	graded := putForm(t,
		fixture.handler,
		fmt.Sprintf("/legs/%d/result", legs[0].ID),
		url.Values{"result": {"WON"}},
	)

	require.Equal(t, http.StatusOK, graded.Code, graded.Body.String())
	assert.Contains(t, graded.Body.String(), "Cashed")
	assert.Contains(t, graded.Body.String(), `data-live-state="CASHED"`)
	stored, err := fixture.store.LegByID(t.Context(), legs[0].ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, stored.Result)
	require.NotNil(t, stored.GradedBy)
	assert.Equal(t, fixture.user.Name, *stored.GradedBy)

	slip, err := fixture.store.SlipByID(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, slip.Result)
	assert.Equal(t, db.SlipGraded, slip.Status)
}

// TestLegResultRefusesAnUnknownResult answers 422 with the short message.
func TestLegResultRefusesAnUnknownResult(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	require.Equal(t, http.StatusOK, addLeg(t, fixture.handler, fixture.slip.ID, "BUF ML").Code)
	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	response := putForm(t,
		fixture.handler,
		fmt.Sprintf("/legs/%d/result", legs[0].ID),
		url.Values{"result": {"MAYBE"}},
	)

	assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
	assert.Contains(t, response.Body.String(), "that result isn't valid")
}

// TestCreateFormListsOnlyUpcomingWeeks checks /slips/new excludes past and
// completed weeks and omits the legacy past-week form.
func TestCreateFormListsOnlyUpcomingWeeks(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	wk10, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 10)
	require.NoError(t, err)
	wk11, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 11)
	require.NoError(t, err)
	wk12, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 12)
	require.NoError(t, err)

	addGame := func(id string, weekID int64, kickoff time.Time, status db.GameStatus) {
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID: id, WeekID: weekID, HomeTeam: "BUF", AwayTeam: "KC",
			HomeName: "Buffalo Bills", AwayName: "Kansas City Chiefs",
			HomeESPNID: "2", AwayESPNID: "12", Kickoff: kickoff, Status: status, UpdatedAt: now,
		})
		require.NoError(t, err)
	}
	addGame("g-10", wk10.ID, now.Add(-10*24*time.Hour), db.GameFinal)
	addGame("g-11", wk11.ID, now.Add(-1*time.Hour), db.GameLive)
	addGame("g-12", wk12.ID, now.Add(4*24*time.Hour), db.GameScheduled)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.NotContains(t, body, fmt.Sprintf(`<option value="%d"`, wk10.ID))
	assert.NotContains(t, body, fmt.Sprintf(`<option value="%d"`, wk11.ID))
	assert.Contains(t, body, fmt.Sprintf(`<option value="%d"`, wk12.ID))
	assert.NotContains(t, body, "Or add a past week")
}

// TestCreateSlipRejectsPastAndCompletedWeeks verifies POST /slips refuses
// completed weeks, legacy season/week fields, and empty game selections with 422.
func TestCreateSlipRejectsPastAndCompletedWeeks(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	wk11, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 11)
	require.NoError(t, err)
	wk12, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 12)
	require.NoError(t, err)

	_, err = fixture.store.UpsertGame(t.Context(), db.Game{
		ID: "g-11", WeekID: wk11.ID, HomeTeam: "BUF", AwayTeam: "KC",
		HomeName: "Buffalo Bills", AwayName: "Kansas City Chiefs",
		HomeESPNID: "2", AwayESPNID: "12", Kickoff: now.Add(-2 * time.Hour), Status: db.GameFinal, UpdatedAt: now,
	})
	require.NoError(t, err)
	_, err = fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "g-12",
		WeekID:     wk12.ID,
		HomeTeam:   "DET",
		AwayTeam:   "GB",
		HomeName:   "Detroit Lions",
		AwayName:   "Green Bay Packers",
		HomeESPNID: "8",
		AwayESPNID: "9",
		Kickoff:    now.Add(4 * 24 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	// Completed Week 11 rejected with 422.
	recPast := postForm(t, fixture.handler, "/slips", url.Values{
		"mode":            {"one_off"},
		"week_id":         {strconv.FormatInt(wk11.ID, 10)},
		"name":            {"Week 11"},
		"legs_per_member": {"2"},
		"member_id":       {strconv.FormatInt(fixture.user.ID, 10)},
		"game_id":         {"g-11"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recPast.Code)

	// Legacy season/week fields rejected with 422.
	recLegacy := postForm(t, fixture.handler, "/slips", url.Values{
		"week_id":         {strconv.FormatInt(wk12.ID, 10)},
		"season":          {"2025"},
		"season_type":     {"2"},
		"week":            {"7"},
		"name":            {"Week 7"},
		"legs_per_member": {"1"},
		"member_id":       {strconv.FormatInt(fixture.user.ID, 10)},
		"game_id":         {"g-12"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recLegacy.Code)

	// Zero games selected returns 422 (ErrSlipGamesRequired).
	recEmpty := postForm(t, fixture.handler, "/slips", url.Values{
		"mode":            {"one_off"},
		"week_id":         {strconv.FormatInt(wk12.ID, 10)},
		"name":            {"Week 12 Empty"},
		"legs_per_member": {"2"},
		"member_id":       {strconv.FormatInt(fixture.user.ID, 10)},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recEmpty.Code)
	assert.Contains(t, recEmpty.Body.String(), db.ErrSlipGamesRequired.Error())
}

// TestCreateFormStates verifies existing-slip copy, empty-week copy, and zero-upcoming state.
func TestCreateFormStates(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	// With zero upcoming games, /slips/new shows empty state and hides the form.
	recNone := httptest.NewRecorder()
	reqNone := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
	fixture.handler.ServeHTTP(recNone, reqNone)
	require.Equal(t, http.StatusOK, recNone.Code)
	assert.Contains(t, recNone.Body.String(), "No upcoming games are loaded yet.")
	assert.Contains(t, recNone.Body.String(), "data-trail-skip")
	assert.NotContains(t, recNone.Body.String(), "data-slip-create-form")

	// Add upcoming games to Week 9 (has existing slip) and Week 10 (no slip yet).
	wk10, err := fixture.store.UpsertWeek(t.Context(), 2026, 2, 10)
	require.NoError(t, err)
	for _, tc := range []struct {
		id     string
		weekID int64
		kick   time.Time
	}{
		{"g-9", fixture.week.ID, now.Add(72 * time.Hour)},
		{"g-10", wk10.ID, now.Add(10 * 24 * time.Hour)},
	} {
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID: tc.id, WeekID: tc.weekID, HomeTeam: "BUF", AwayTeam: "KC",
			HomeName: "Buffalo Bills", AwayName: "Kansas City Chiefs",
			HomeESPNID: "2", AwayESPNID: "12", Kickoff: tc.kick, Status: db.GameScheduled, UpdatedAt: now,
		})
		require.NoError(t, err)
	}

	recExisting := httptest.NewRecorder()
	reqExisting := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
	fixture.handler.ServeHTTP(recExisting, reqExisting)
	require.Equal(t, http.StatusOK, recExisting.Code)
	bodyExisting := html.UnescapeString(recExisting.Body.String())
	assert.Contains(t, bodyExisting, "Add a slip for Week 9")
	assert.Contains(t, bodyExisting, "data-trail-skip")
	assert.NotContains(t, bodyExisting, "No slip for Week 9 yet")
	assert.NotContains(t, bodyExisting, "data-past-week")

	recEmpty := httptest.NewRecorder()
	reqEmpty := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/new?week=%d", wk10.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recEmpty, reqEmpty)
	require.Equal(t, http.StatusOK, recEmpty.Code)
	bodyEmpty := html.UnescapeString(recEmpty.Body.String())
	assert.Contains(t, bodyEmpty, "Start Week 10’s slip")
	assert.Contains(t, bodyEmpty, "No slip for Week 10 yet.")
}

func TestCreateSlipFormGroupsFieldsIntoSections(t *testing.T) {
	t.Parallel()

	f := newModeWebFixture(t, true)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	basicsAt := strings.Index(body, `data-slip-section="basics"`)
	modeAt := strings.Index(body, `data-slip-section="mode"`)
	slateAt := strings.Index(body, `data-slip-section="slate"`)
	require.Greater(t, basicsAt, -1)
	require.Greater(t, modeAt, basicsAt)
	require.Greater(t, slateAt, modeAt)
	formEnd := strings.Index(body[slateAt:], "</form>")
	require.NotEqual(t, -1, formEnd)

	basics := body[basicsAt:modeAt]
	mode := body[modeAt:slateAt]
	slate := body[slateAt : slateAt+formEnd]

	assert.Contains(t, basics, ">Basics</legend>")
	assert.Contains(t, basics, `name="name"`)
	assert.Contains(t, basics, `data-slip-mode-btn="one_off"`)
	assert.Contains(t, basics, `data-slip-mode-btn="recurring"`)

	assert.Contains(t, mode, ">Mode & rules</legend>")
	assert.Contains(t, mode, `data-slip-play-mode-btn="coop"`)
	assert.Contains(t, mode, `data-slip-versus-panel`)
	assert.Contains(t, mode, `name="legs_per_member"`)

	assert.Contains(t, slate, ">Slate & members</legend>")
	assert.Contains(t, slate, `name="week_id"`)
	assert.Contains(t, slate, `name="slate_scope"`)
	assert.Contains(t, slate, `id="slip-create-games"`)

	// Solo groups hide the mode tiles but keep the legs-per-member rule in the
	// same section and the slate fields below.
	solo := newModeWebFixture(t, false)
	soloReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
	soloRec := httptest.NewRecorder()
	solo.handler.ServeHTTP(soloRec, soloReq)
	require.Equal(t, http.StatusOK, soloRec.Code)
	soloBody := html.UnescapeString(soloRec.Body.String())
	soloModeAt := strings.Index(soloBody, `data-slip-section="mode"`)
	soloSlateAt := strings.Index(soloBody, `data-slip-section="slate"`)
	require.Greater(t, soloModeAt, -1)
	require.Greater(t, soloSlateAt, soloModeAt)
	soloMode := soloBody[soloModeAt:soloSlateAt]
	assert.Contains(t, soloMode, `name="legs_per_member"`)
	assert.NotContains(t, soloMode, `data-slip-play-mode-btn`)
	assert.Contains(t, soloBody[soloSlateAt:], `name="week_id"`)
}

// postForm sends one already-encoded form as the browser's HTMX layer would.
func postForm(t *testing.T, handler http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()

	return sendForm(t, handler, http.MethodPost, path, form)
}

// putForm sends one already-encoded form as HTMX sends a grade.
func putForm(t *testing.T, handler http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()

	return sendForm(t, handler, http.MethodPut, path, form)
}

// sendForm sends one form with the HTMX headers the CSRF layer wants.
func sendForm(
	t *testing.T,
	handler http.Handler,
	method, path string,
	form url.Values,
) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(
		t.Context(),
		method,
		path,
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// addLeg posts one ML leg through the regular handler.
func addLeg(t *testing.T, handler http.Handler, slipID int64, selection string) *httptest.ResponseRecorder {
	t.Helper()

	form := url.Values{
		"market_type": {"ML"},
		"selection":   {selection},
		"team":        {strings.Split(selection, " ")[0]},
		"odds":        {"-110"},
	}
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", slipID),
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// waitForEvent reads one Server-Sent Event name from body.
func waitForEvent(t *testing.T, body io.Reader) string {
	t.Helper()

	type result struct {
		event string
		err   error
	}
	done := make(chan result, 1)
	go func() {
		scanner := bufio.NewScanner(body)
		for scanner.Scan() {
			line := scanner.Text()
			if event, ok := strings.CutPrefix(line, "event: "); ok {
				if event == "live-state" {
					continue // the handshake frame opens every stream
				}
				done <- result{event: event}
				return
			}
		}
		if err := scanner.Err(); err != nil {
			done <- result{err: err}
			return
		}
		done <- result{err: errors.New("stream ended before an event")}
	}()

	select {
	case got := <-done:
		require.NoError(t, got.err)
		return got.event
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for an SSE event")
		return ""
	}
}

func TestLegFormPlayerAutocompleteDatalist(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	now := time.Now().UTC()
	game := addGame(t, fixture, gameKickoff())

	// Add roster players
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "3918298",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Josh Allen",
			Position:   "QB",
			UpdatedAt:  now,
		},
		{
			AthleteID:  "4429013",
			Team:       "MIA",
			ESPNTeamID: "15",
			FullName:   "De'Von Achane",
			Position:   "RB",
			UpdatedAt:  now,
		},
	}))

	// Add prop odds player
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Dalton Kincaid",
			Side:       "OVER",
			Line:       new(45.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// Create a leg to test edit
	leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 265.5 Pass Yds",
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(265.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// GET /legs/{id}/edit
	reqEdit := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/legs/%d/edit", leg.ID),
		nil,
	)
	recEdit := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recEdit, reqEdit)
	assert.Equal(t, http.StatusOK, recEdit.Code)
	bodyEdit := html.UnescapeString(recEdit.Body.String())

	assert.Contains(t, bodyEdit, `list="player-names"`)
	assert.Contains(t, bodyEdit, `<datalist id="player-names">`)
	assert.Contains(t, bodyEdit, `<option value="Dalton Kincaid"></option>`)
	assert.Contains(t, bodyEdit, `<option value="De'Von Achane"></option>`)
	assert.Contains(t, bodyEdit, `<option value="Josh Allen"></option>`)
	assert.Contains(t, bodyEdit, `<option value="RUSH_REC_YDS">RUSH_REC_YDS</option>`,
		"the manual leg form offers the combined scrimmage-yards market")
}

func TestManualLegAcceptsRushRecYds(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())

	form := url.Values{
		"game_id":     {game.ID},
		"market_type": {"RUSH_REC_YDS"},
		"team":        {"BUF"},
		"player_name": {"James Cook"},
		"side":        {"OVER"},
		"line":        {"84.5"},
		"odds":        {"-110"},
	}
	response := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), form)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	assert.Equal(t, "RUSH_REC_YDS", legs[0].MarketType)
	assert.Equal(t, "James Cook Over 84.5 Rush + Rec Yds", legs[0].Selection)
}

func TestAutomaticPlayerResolutionOnSave(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	now := time.Now().UTC()
	game := addGame(t, fixture, gameKickoff())

	// Add roster players: Josh Allen on BUF
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:  "3918298",
			Team:       "BUF",
			ESPNTeamID: "2",
			FullName:   "Josh Allen",
			Position:   "QB",
			UpdatedAt:  now,
		},
	}))

	// 1. Post a new leg without player_id or team
	form := url.Values{
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"265.5"},
		"odds":        {"-110"},
	}
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	assert.Equal(t, "3918298", *legs[0].PlayerID)
	assert.Equal(t, "BUF", *legs[0].Team)

	// 2. Post a leg where team is explicitly provided
	form2 := url.Values{
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"player_name": {"Josh Allen"},
		"team":        {"MIA"}, // override team
		"side":        {"OVER"},
		"line":        {"265.5"},
		"odds":        {"-110"},
	}
	req2 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(form2.Encode()),
	)
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Hx-Request", "true")
	rec2 := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusOK, rec2.Code)

	legs, err = fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 2)
	assert.Equal(t, "MIA", *legs[1].Team)
	assert.Equal(t, "3918298", *legs[1].PlayerID)

	// 3. Update an existing leg via PUT
	updateForm := url.Values{
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"player_name": {"Josh Allen"},
		"side":        {"UNDER"},
		"line":        {"270.5"},
		"odds":        {"-105"},
	}
	reqUpdate := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", legs[0].ID),
		strings.NewReader(updateForm.Encode()),
	)
	reqUpdate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqUpdate.Header.Set("Hx-Request", "true")
	recUpdate := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recUpdate, reqUpdate)
	assert.Equal(t, http.StatusOK, recUpdate.Code)

	updatedLeg, err := fixture.store.LegByID(t.Context(), legs[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "3918298", *updatedLeg.PlayerID)
	assert.Equal(t, "BUF", *updatedLeg.Team)
	assert.Equal(t, "UNDER", *updatedLeg.Side)

	// 4. Post an unmatched player leaves player_id nil
	formUnknown := url.Values{
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"player_name": {"Unknown Quarterback"},
		"side":        {"OVER"},
		"line":        {"200.5"},
		"odds":        {"-110"},
	}
	reqUnknown := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(formUnknown.Encode()),
	)
	reqUnknown.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqUnknown.Header.Set("Hx-Request", "true")
	recUnknown := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recUnknown, reqUnknown)
	assert.Equal(t, http.StatusOK, recUnknown.Code)

	legs3, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs3, 3)
	assert.Nil(t, legs3[2].PlayerID)
}

func TestSiblingSlipSwitcher(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	// 1. Single slip in week: no sibling switcher rendered, scope badge and + New slip shown.
	reqSingle := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	recSingle := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recSingle, reqSingle)
	assert.Equal(t, http.StatusOK, recSingle.Code)
	bodySingle := recSingle.Body.String()
	assert.NotContains(t, bodySingle, "data-sibling-switcher")
	assert.NotContains(t, bodySingle, `id="slip-switcher"`)
	assert.Contains(t, bodySingle, "Full Week")
	assert.Contains(t, bodySingle, fmt.Sprintf(`href="/slips/new?week=%d"`, fixture.week.ID))
	assert.Contains(t, bodySingle, "+ New slip")

	// 2. Add a second slip for Thursday Night in the same week.
	thuSlip, err := fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Thursday Night",
		db.SlateScopeThursday,
		1,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)

	// Lock the Thursday night slip.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), thuSlip.ID, db.SlipLocked))

	// Add 1 leg to the main Sunday slip (legsPerMember = 2) for Ada.
	game := addGame(t, fixture, gameKickoff())
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 250.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	// 3. View Thursday slip: shows sibling switcher with Thursday (Locked) and Sunday Main (1/2 Picks).
	reqThu := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", thuSlip.ID),
		nil,
	)
	recThu := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recThu, reqThu)
	assert.Equal(t, http.StatusOK, recThu.Code)
	bodyThu := recThu.Body.String()
	assert.NotContains(t, bodyThu, `id="slip-switcher"`)
	assert.Contains(t, bodyThu, "data-sibling-switcher")
	assert.Contains(t, bodyThu, "Thursday Slate")
	assert.Contains(t, bodyThu, "Thursday Night")
	assert.Contains(t, bodyThu, "(Locked)")
	assert.Contains(t, bodyThu, fixture.slip.Name)
	assert.Contains(t, bodyThu, "(1/2 Picks)")
	assert.Contains(t, bodyThu, fmt.Sprintf(`href="/slips/%d"`, fixture.slip.ID))
	assert.Contains(t, bodyThu, fmt.Sprintf(`href="/slips/%d"`, thuSlip.ID))
	assert.Contains(t, bodyThu, fmt.Sprintf(`href="/slips/new?week=%d"`, fixture.week.ID))
	assert.Contains(t, bodyThu, "+ New slip")
	// Thursday is current on reqThu, Sunday is not.
	assert.Contains(t, bodyThu, `aria-current="page"`)

	// 4. View Sunday slip: shows Thursday as sibling and Sunday as current.
	reqSun := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	recSun := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recSun, reqSun)
	assert.Equal(t, http.StatusOK, recSun.Code)
	bodySun := recSun.Body.String()
	assert.NotContains(t, bodySun, `id="slip-switcher"`)
	assert.Contains(t, bodySun, "data-sibling-switcher")
	assert.Contains(t, bodySun, "Full Week")
	assert.Contains(t, bodySun, "(Locked)")
	assert.Contains(t, bodySun, "(1/2 Picks)")
	assert.Contains(t, bodySun, fmt.Sprintf(`href="/slips/new?week=%d"`, fixture.week.ID))
	assert.Contains(t, bodySun, `aria-current="page"`)

	// 5. Check HTMX panel refresh also contains sibling switcher.
	reqPanel := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	reqPanel.Header.Set("Hx-Request", "true")
	recPanel := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recPanel, reqPanel)
	assert.Equal(t, http.StatusOK, recPanel.Code)
	assert.Contains(t, recPanel.Body.String(), "data-sibling-switcher")

	// 6. When Sunday Main is finalized, switcher updates to (Locked).
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	recLocked := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recLocked, reqSun)
	assert.Equal(t, http.StatusOK, recLocked.Code)
	bodyLocked := recLocked.Body.String()
	// Both slips should now show (Locked)
	assert.Equal(t, 2, strings.Count(bodyLocked, "(Locked)"))

	// 7. When slip is graded, switcher reflects the result (e.g. Won).
	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), thuSlip.ID, parlay.Won, db.SlipGraded))
	recGraded := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recGraded, reqSun)
	assert.Equal(t, http.StatusOK, recGraded.Code)
	assert.Contains(t, recGraded.Body.String(), "(Won)")
}

func TestCreateSlipFormSlateScopeSelection(t *testing.T) {
	t.Parallel()

	// Thanksgiving week: Thu, Fri, Sun, Mon upcoming games.
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	for _, tc := range []struct {
		id   string
		kick time.Time
	}{
		{"g-thu", time.Date(2026, 11, 26, 17, 30, 0, 0, time.UTC)},
		{"g-fri", time.Date(2026, 11, 27, 20, 0, 0, 0, time.UTC)},
		{"g-sun", time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)},
		{"g-mon", time.Date(2026, 12, 1, 1, 15, 0, 0, time.UTC)},
	} {
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID: tc.id, WeekID: fixture.week.ID, HomeTeam: "BUF", AwayTeam: "KC",
			HomeName: "Buffalo Bills", AwayName: "Kansas City Chiefs",
			HomeESPNID: "2", AwayESPNID: "12", Kickoff: tc.kick, Status: db.GameScheduled, UpdatedAt: now,
		})
		require.NoError(t, err)
	}

	// Default one-off mode renders dynamic weekday shortcuts and pre-selects Sunday games.
	reqDefault := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/new", nil)
	recDefault := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recDefault, reqDefault)
	require.Equal(t, http.StatusOK, recDefault.Code)
	bodyDefault := recDefault.Body.String()
	assert.Contains(t, bodyDefault, `data-slate-shortcut="thursday"`)
	assert.Contains(t, bodyDefault, `data-slate-shortcut="friday"`)
	assert.Contains(t, bodyDefault, `data-slate-shortcut="sunday"`)
	assert.Contains(t, bodyDefault, `data-slate-shortcut="monday"`)
	assert.NotContains(t, bodyDefault, `data-slate-shortcut="saturday"`)
	assert.Contains(t, bodyDefault, `data-slate-shortcut="all"`)
	assert.Contains(t, bodyDefault, `data-slate-shortcut="clear"`)
	assert.Contains(t, bodyDefault, "1 game selected")

	// ?mode=recurring&scope=thursday pre-selects recurring mode and Thursday Slate.
	reqThu := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/slips/new?mode=recurring&scope=thursday", nil,
	)
	recThu := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recThu, reqThu)
	require.Equal(t, http.StatusOK, recThu.Code)
	bodyThu := recThu.Body.String()
	assert.Contains(t, bodyThu, `value="recurring" data-slip-mode-input`)
	assert.Contains(t, bodyThu, `<option value="thursday" selected>Thursday Slate</option>`)

	// GET /slips/new/games returns partial for the selected week.
	reqGames := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/new/games?week_id=%d", fixture.week.ID), nil,
	)
	recGames := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recGames, reqGames)
	require.Equal(t, http.StatusOK, recGames.Code)
	assert.Contains(t, recGames.Body.String(), "All Thursday")
	assert.Contains(t, recGames.Body.String(), "g-thu")
}

func TestCreateSlipSchedulesItsReminder(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	_, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID: "g-sun", WeekID: fixture.week.ID, HomeTeam: "BUF", AwayTeam: "KC",
		HomeName: "Buffalo Bills", AwayName: "Kansas City Chiefs",
		HomeESPNID: "2", AwayESPNID: "12",
		Kickoff: now.Add(5 * 24 * time.Hour), Status: db.GameScheduled, UpdatedAt: now,
	})
	require.NoError(t, err)

	rec := postForm(t, fixture.handler, "/slips", url.Values{
		"mode":            {"one_off"},
		"week_id":         {strconv.FormatInt(fixture.week.ID, 10)},
		"name":            {"One Game"},
		"legs_per_member": {"1"},
		"member_id":       {strconv.FormatInt(fixture.user.ID, 10)},
		"game_id":         {"g-sun"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, 1, fixture.reminders.calls, "the create route schedules before the redirect")
}

func TestCreateSlipWithSlateScope(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	for _, tc := range []struct {
		id, away, home string
		kick           time.Time
	}{
		{"g-sun-1", "KC", "BUF", time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)},
		{"g-sun-2", "GB", "DET", time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)},
		{"g-sun-3", "PHI", "DAL", time.Date(2026, 11, 29, 21, 25, 0, 0, time.UTC)},
	} {
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID: tc.id, WeekID: fixture.week.ID, HomeTeam: tc.home, AwayTeam: tc.away,
			HomeName: tc.home, AwayName: tc.away,
			HomeESPNID: "1", AwayESPNID: "2", Kickoff: tc.kick, Status: db.GameScheduled, UpdatedAt: now,
		})
		require.NoError(t, err)
	}

	// 1. One-off slip with 2 selected Sunday games creates SlateScopeCustom.
	resOneOff := postForm(t, fixture.handler, "/slips", url.Values{
		"mode":            {"one_off"},
		"week_id":         {strconv.FormatInt(fixture.week.ID, 10)},
		"name":            {"Two Sunday Games"},
		"legs_per_member": {"2"},
		"member_id":       {strconv.FormatInt(fixture.user.ID, 10)},
		"game_id":         {"g-sun-1", "g-sun-2"},
	})
	require.Equal(t, http.StatusOK, resOneOff.Code, resOneOff.Body.String())
	locOneOff := resOneOff.Header().Get("Hx-Redirect")
	require.NotEmpty(t, locOneOff)
	idOneOff, err := strconv.ParseInt(strings.TrimPrefix(locOneOff, "/slips/"), 10, 64)
	require.NoError(t, err)
	customSlip, err := fixture.store.SlipByID(t.Context(), idOneOff)
	require.NoError(t, err)
	assert.Equal(t, db.SlateScopeCustom, customSlip.SlateScope)
	assert.Equal(t, []string{"g-sun-1", "g-sun-2"}, customSlip.GameIDs)

	// Pick board shows only the 2 selected games, and leg for 3rd game is rejected (422).
	recPick := httptest.NewRecorder()
	reqPick := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", idOneOff), nil)
	fixture.handler.ServeHTTP(recPick, reqPick)
	require.Equal(t, http.StatusOK, recPick.Code)
	assert.Contains(t, recPick.Body.String(), "KC @ BUF")
	assert.Contains(t, recPick.Body.String(), "GB @ DET")
	assert.NotContains(t, recPick.Body.String(), "PHI @ DAL")

	recOutside := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", idOneOff), url.Values{
		"game_id":     {"g-sun-3"},
		"market_type": {"ML"},
		"selection":   {"DAL ML"},
		"odds":        {"-110"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recOutside.Code)

	// 2. Recurring mode creates GroupSlipSchedule and redirects to /groups/{id}/week
	// when no matching Thursday game is upcoming.
	resRec := postForm(t, fixture.handler, "/slips", url.Values{
		"mode":            {"recurring"},
		"name":            {"Thursday Night"},
		"slate_scope":     {"thursday"},
		"legs_per_member": {"2"},
	})
	require.Equal(t, http.StatusOK, resRec.Code, resRec.Body.String())
	assert.Equal(t, fmt.Sprintf("/groups/%d/week", fixture.group.ID), resRec.Header().Get("Hx-Redirect"))

	// 3. Invalid slate_scope in recurring mode triggers 422.
	resInvalid := postForm(t, fixture.handler, "/slips", url.Values{
		"mode":            {"recurring"},
		"name":            {"Invalid Scope Slip"},
		"slate_scope":     {"bogus_scope"},
		"legs_per_member": {"2"},
	})
	require.Equal(t, http.StatusUnprocessableEntity, resInvalid.Code)
	assert.Contains(t, resInvalid.Body.String(), db.ErrSlateScopeInvalid.Error())
}

func TestSlipPanelRendersLegLogosAndPortraits(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	_, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401772001",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		HomeLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"),
		AwayLogo:   new("https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"),
		Kickoff:    time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
		Status:     db.GameScheduled,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)

	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			AthleteID:   "3918298",
			Team:        "BUF",
			ESPNTeamID:  "2",
			FullName:    "Josh Allen",
			Position:    "QB",
			Jersey:      "17",
			HeadshotURL: "https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png",
			UpdatedAt:   time.Now().UTC(),
		},
		{
			AthleteID:   "4241479",
			Team:        "MIA",
			ESPNTeamID:  "15",
			FullName:    "Tua Tagovailoa",
			Position:    "QB",
			Jersey:      "1",
			HeadshotURL: "",
			UpdatedAt:   time.Now().UTC(),
		},
		{
			AthleteID:   "9999999",
			Team:        "KC",
			ESPNTeamID:  "12",
			FullName:    "Rookie Player",
			Position:    "WR",
			HeadshotURL: "",
			UpdatedAt:   time.Now().UTC(),
		},
	}))

	// 1. Matched player leg with headshot.
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new("401772001"),
		MarketType: "PASS_YARDS",
		Selection:  "Josh Allen Over 255.5 Passing Yards",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		PlayerID:   new("3918298"),
		Side:       new("OVER"),
		Line:       new(255.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// 2. Matched player leg without headshot, falls back to team logo.
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new("401772001"),
		MarketType: "PASS_YARDS",
		Selection:  "Tua Tagovailoa Over 245.5 Passing Yards",
		Team:       new("MIA"),
		PlayerName: new("Tua Tagovailoa"),
		PlayerID:   new("4241479"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// 3. Matched player leg without headshot or team logo, falls back to initials.
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		MarketType: "REC_YARDS",
		Selection:  "Rookie Player Over 45.5 Receiving Yards",
		Team:       new("KC"),
		PlayerName: new("Rookie Player"),
		PlayerID:   new("9999999"),
		Side:       new("OVER"),
		Line:       new(45.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// 4. Team-scoped spread leg.
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new("401772001"),
		MarketType: "SPREAD",
		Selection:  "Bills -3.5",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)

	// 5. Game TOTAL leg (GameID set, Team empty).
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new("401772001"),
		MarketType: "TOTAL",
		Selection:  "MIA @ BUF Over 47.5",
		Side:       new("OVER"),
		Line:       new(47.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// 6. Custom/unlinked leg without game, team, or player.
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		MarketType: "OTHER",
		Selection:  "Custom Backyard Prop",
		Odds:       150,
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, `src="https://a.espncdn.com/i/headshots/nfl/players/full/3918298.png"`)
	assert.Contains(t, body, `>JA</span>`)
	assert.Contains(t, body, `data-player-jersey>17</span>`)
	assert.Contains(t, body, `src="https://a.espncdn.com/i/teamlogos/nfl/500/mia.png"`)
	assert.Contains(t, body, `data-player-jersey>1</span>`)
	assert.Contains(t, body, `src="https://a.espncdn.com/i/teamlogos/nfl/500/buf.png"`)
	assert.Contains(t, body, `>RP</span>`)
	assert.Contains(t, body, "Custom Backyard Prop")
	// Rookie Player has empty jersey and must not render a jersey badge.
	rookieIdx := strings.Index(body, "Rookie Player")
	require.Positive(t, rookieIdx)
	rookieLiStart := strings.LastIndex(body[:rookieIdx], "<li ")
	require.Positive(t, rookieLiStart)
	assert.NotContains(t, body[rookieLiStart:rookieIdx], "data-player-jersey")
	// Custom leg must not render a data-media placeholder next to its selection.
	customIdx := strings.Index(body, "Custom Backyard Prop")
	require.Positive(t, customIdx)
	liStart := strings.LastIndex(body[:customIdx], "<li ")
	require.Positive(t, liStart)
	assert.NotContains(t, body[liStart:customIdx], "data-media")
}

// TestSlipPanelRendersGradedByAndNeedsGradingAmberChip checks that the slip
// panel surfaces Auto vs manual grader names on graded legs, styles
// NEEDS_GRADING legs in amber with "Needs grading", and keeps the five
// override options in the menu.
func TestSlipPanelRendersGradedByAndNeedsGradingAmberChip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)

	autoLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetLegResult(t.Context(), autoLeg.ID, parlay.Won, slips.AutoGraderName))

	manualLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		MarketType: "SPREAD",
		Selection:  "KC -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetLegResult(t.Context(), manualLeg.ID, parlay.Lost, fixture.user.Name))

	needsLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		MarketType: "OTHER",
		Selection:  "Gatorade Color Orange",
		Odds:       250,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetLegResult(t.Context(), needsLeg.ID, parlay.NeedsGrading, slips.AutoGraderName))

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, "Won · Auto")
	assert.Contains(t, body, `data-leg-result="WON"`)
	assert.Contains(t, body, `data-leg-result="LOST"`)
	assert.Contains(t, body, `ui-settled-row`)
	assert.Contains(t, body, "Lost · "+fixture.user.Name)
	assert.Contains(t, body, "badge-push")
	assert.Contains(t, body, "Needs grading")
	for _, result := range []string{"PENDING", "WON", "LOST", "PUSH", "VOID"} {
		assert.Contains(t, body, fmt.Sprintf(`name="result" value="%s"`, result))
	}
	assert.NotContains(t, body, `name="result" value="NEEDS_GRADING"`)

	// Overriding a NEEDS_GRADING leg manually updates both chip and attribution.
	override := putForm(t,
		fixture.handler,
		fmt.Sprintf("/legs/%d/result", needsLeg.ID),
		url.Values{"result": {"WON"}},
	)
	require.Equal(t, http.StatusOK, override.Code, override.Body.String())
	overrideBody := override.Body.String()
	assert.Contains(t, overrideBody, "Won · "+fixture.user.Name)
	assert.NotContains(t, overrideBody, "Needs grading")
	assert.NotContains(t, overrideBody, "badge-push")
}

func TestAddLegsBatchInsertsAtomicallyAndPublishesSlipUpdated(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	server := httptest.NewServer(fixture.handler)
	t.Cleanup(server.Close)

	eventsURL := fmt.Sprintf("%s/slips/%d/events", server.URL, fixture.slip.ID)
	streamReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, eventsURL, nil)
	require.NoError(t, err)
	streamResp, err := server.Client().Do(streamReq)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, streamResp.StatusCode)
	t.Cleanup(func() { assert.NoError(t, streamResp.Body.Close()) })

	form := url.Values{
		"legs[0][game_id]":     {game.ID},
		"legs[0][market_type]": {"PASS_YDS"},
		"legs[0][team]":        {"BUF"},
		"legs[0][player_name]": {"Josh Allen"},
		"legs[0][side]":        {"OVER"},
		"legs[0][line]":        {"245.5"},
		"legs[0][odds]":        {"-110"},
		"legs[1][game_id]":     {game.ID},
		"legs[1][market_type]": {"TOTAL"},
		"legs[1][side]":        {"OVER"},
		"legs[1][line]":        {"47.5"},
		"legs[1][odds]":        {"-105"},
	}
	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("%s/slips/%d/legs/batch", server.URL, fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")

	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusOK, resp.StatusCode, string(body))

	assert.Equal(t, "slip-updated", resp.Header.Get("Hx-Trigger"))
	assert.Contains(t, string(body), "Josh Allen")
	assert.Contains(t, string(body), "Over 47.5")

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 2)

	assert.Equal(t, "slip-updated", waitForEvent(t, streamResp.Body))
}

func TestAddLegsBatchSkipsDuplicatesAndChecksCapacity(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())

	// Seed 1 existing leg on the viewer's slip (1 of 2 slots used).
	first := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())

	// Over-capacity: 2 new legs when only 1 slot remains -> 422, 0 legs added.
	overCap := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID), url.Values{
		"legs[0][game_id]":     {game.ID},
		"legs[0][market_type]": {"SPREAD"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][line]":        {"-3.5"},
		"legs[0][odds]":        {"-110"},
		"legs[1][game_id]":     {game.ID},
		"legs[1][market_type]": {"TOTAL"},
		"legs[1][side]":        {"OVER"},
		"legs[1][line]":        {"47.5"},
		"legs[1][odds]":        {"-110"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, overCap.Code)
	assert.Contains(t, overCap.Body.String(), "you've already added all your legs")

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1, "atomic failure must not insert partial legs")

	// Duplicate + 1 new leg: duplicate BUF ML is skipped, so 1 new leg fits in remaining slot.
	withDup := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID), url.Values{
		"legs[0][game_id]":     {game.ID},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"-120"},
		"legs[1][game_id]":     {game.ID},
		"legs[1][market_type]": {"TOTAL"},
		"legs[1][side]":        {"OVER"},
		"legs[1][line]":        {"47.5"},
		"legs[1][odds]":        {"-110"},
	})
	require.Equal(t, http.StatusOK, withDup.Code, withDup.Body.String())

	legs, err = fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 2)
}

func TestAddLegsBatchAtomicRollbackOnKickoffAndValidation(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	upcoming := addGame(t, fixture, gameKickoff())
	started, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "started-batch-game",
		WeekID:     fixture.week.ID,
		HomeTeam:   "NE",
		AwayTeam:   "NYJ",
		HomeESPNID: "17",
		AwayESPNID: "20",
		Kickoff:    time.Now().UTC().Add(-time.Hour).Truncate(time.Second),
		Status:     db.GameScheduled,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)

	// One valid upcoming leg + one kicked-off leg -> 422, neither inserted.
	resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID), url.Values{
		"legs[0][game_id]":     {upcoming.ID},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"-110"},
		"legs[1][game_id]":     {started.ID},
		"legs[1][market_type]": {"ML"},
		"legs[1][team]":        {"NE"},
		"legs[1][side]":        {"TEAM"},
		"legs[1][odds]":        {"-110"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, resp.Code)
	assert.Contains(t, resp.Body.String(), "that game already kicked off")

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, legs)

	// Empty batch -> 422.
	empty := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID), url.Values{})
	assert.Equal(t, http.StatusUnprocessableEntity, empty.Code)
}

func TestAddLegsBatchRefusesLockedMemberAndSupportsBoardPartial(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())

	// Board partial mode returns #pick-body and triggers tray-updated, slip-updated.
	boardResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID), url.Values{
		"from":                 {"board"},
		"legs[0][game_id]":     {game.ID},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"-110"},
		"legs[1][game_id]":     {game.ID},
		"legs[1][market_type]": {"TOTAL"},
		"legs[1][side]":        {"OVER"},
		"legs[1][line]":        {"47.5"},
		"legs[1][odds]":        {"-110"},
	})
	require.Equal(t, http.StatusOK, boardResp.Code, boardResp.Body.String())
	assert.Equal(t, "tray-updated, slip-updated", boardResp.Header().Get("Hx-Trigger"))
	assert.Contains(t, boardResp.Body.String(), `id="pick-body"`)

	// Finalize the slip; subsequent batch add is refused with 422.
	lockResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/finalize", fixture.slip.ID), url.Values{})
	require.Equal(t, http.StatusOK, lockResp.Code, lockResp.Body.String())

	lockedResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID), url.Values{
		"legs[0][game_id]":     {game.ID},
		"legs[0][market_type]": {"SPREAD"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][line]":        {"-3.5"},
		"legs[0][odds]":        {"-110"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, lockedResp.Code)
	assert.Contains(t, lockedResp.Body.String(), "the slip is locked")
}

func seedAGradeBoardForHubTest(t *testing.T, fixture *slipFixture, game db.Game) {
	t.Helper()

	now := time.Now().UTC()
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "p-allen", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
		{AthleteID: "p-cook", FullName: "James Cook", Team: "BUF", Position: "RB"},
	}))
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "p-allen",
		GamesPlayed: 5,
		StatsJSON:   `{"PASS_YDS":[280.0, 290.0, 300.0, 295.0, 310.0]}`,
		UpdatedAt:   now,
	}))
	require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
		AthleteID:   "p-cook",
		GamesPlayed: 5,
		StatsJSON:   `{"RUSH_YDS":[85.0, 90.0, 95.0, 100.0, 88.0]}`,
		UpdatedAt:   now,
	}))
	require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", now, nil))
	var nflRows []db.NFLversePlayerWeek
	for w := 1; w <= 5; w++ {
		nflRows = append(nflRows,
			db.NFLversePlayerWeek{
				ESPNID: "p-allen", Season: 2026, SeasonType: 2, WeekNum: w,
				Team: "BUF", Opponent: "MIA", PlayerName: "Josh Allen", Position: "QB",
				PassAtt: 34, PassYds: 295, PassTDs: 2, ExpPassYds: 285, OffensePct: 0.98, TotalEPA: 9.0,
				UpdatedAt: now,
			},
			db.NFLversePlayerWeek{
				ESPNID: "p-cook", Season: 2026, SeasonType: 2, WeekNum: w,
				Team: "BUF", Opponent: "MIA", PlayerName: "James Cook", Position: "RB",
				Carries: 18, RushYds: 92, RushTDs: 1, CarryShare: 0.68, ExpRushYds: 86, OffensePct: 0.72, TotalEPA: 3.5,
				UpdatedAt: now,
			},
		)
	}
	_, err := fixture.store.UpsertNFLversePlayerWeeks(t.Context(), nflRows)
	require.NoError(t, err)

	existingOdds, err := fixture.store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	hasGameLines := false
	for _, row := range existingOdds {
		if !db.IsPropRow(row) {
			hasGameLines = true
			break
		}
	}

	var oddsRows []db.Odds
	if !hasGameLines {
		oddsRows = append(oddsRows,
			db.Odds{
				GameID:     game.ID,
				Book:       "pinnacle",
				MarketType: "SPREAD",
				Team:       "BUF",
				Side:       "TEAM",
				Line:       new(-4.5),
				Price:      -110,
				FetchedAt:  now,
			},
			db.Odds{
				GameID:     game.ID,
				Book:       "pinnacle",
				MarketType: "SPREAD",
				Team:       "MIA",
				Side:       "TEAM",
				Line:       new(4.5),
				Price:      -110,
				FetchedAt:  now,
			},
			db.Odds{
				GameID:     game.ID,
				Book:       "pinnacle",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(49.5),
				Price:      -110,
				FetchedAt:  now,
			},
			db.Odds{
				GameID:     game.ID,
				Book:       "pinnacle",
				MarketType: "TOTAL",
				Side:       "UNDER",
				Line:       new(49.5),
				Price:      -110,
				FetchedAt:  now,
			},
		)
	}
	oddsRows = append(oddsRows, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -200,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(245.5),
			Price:      165,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "OVER",
			Line:       new(65.5),
			Price:      -200,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "UNDER",
			Line:       new(65.5),
			Price:      165,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(245.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(245.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "OVER",
			Line:       new(65.5),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "OVER",
			Line:       new(65.5),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "UNDER",
			Line:       new(65.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RUSH_YDS",
			Team:       "BUF",
			PlayerName: "James Cook",
			Side:       "UNDER",
			Line:       new(65.5),
			Price:      -115,
			FetchedAt:  now,
		},
	}...)
	_, err = fixture.store.UpsertOdds(t.Context(), oddsRows)
	require.NoError(t, err)
}

func TestSlipHubRendersTopAGradeIdeasDuringPickStep(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}

	highlightsPath := fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID)

	// Before any odds are cached, the lazy-loaded strip stays hidden.
	emptyPage := get(highlightsPath)
	require.Equal(t, http.StatusOK, emptyPage.Code)
	assert.NotContains(t, emptyPage.Body.String(), "Cleanest builds on the board")

	seedAGradeBoardForHubTest(t, fixture, game)

	// Full page and panel emit the lazy loader instead of blocking on highlights.
	pageResp := get(fmt.Sprintf("/slips/%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, pageResp.Code)
	assert.Contains(t, pageResp.Body.String(), fmt.Sprintf(`hx-get="%s"`, highlightsPath))
	assert.NotContains(t, pageResp.Body.String(), "Cleanest builds on the board")

	panelResp := get(fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panelResp.Code)
	assert.Contains(t, panelResp.Body.String(), fmt.Sprintf(`hx-get="%s"`, highlightsPath))
	assert.NotContains(t, panelResp.Body.String(), "Cleanest builds on the board")

	// The empty slip highlights endpoint renders the Quick Picks shelf.
	highlightsResp := get(highlightsPath)
	require.Equal(t, http.StatusOK, highlightsResp.Code)
	body := highlightsResp.Body.String()
	assert.Contains(t, body, "Quick Picks")
	assert.Contains(t, body, "data-quick-picks")
	assert.Contains(t, body, "data-quick-pick")
	assert.Contains(t, body, "data-quick-pick-leg")
	assert.Contains(t, body, "data-book-cut-short")
	assert.Contains(t, body, "Cut ")
	assert.NotContains(t, body, "data-parlay-grade")
	assert.NotContains(t, body, "data-book-cut-receipt")
	assert.Contains(t, body, "data-price-chance")
	assert.Contains(t, body, "$10 profits $")
	assert.Contains(t, body, "+ Add")
	assert.Contains(t, body, `data-track="quick-pick-add"`)
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs/batch"`, fixture.slip.ID))
	assert.Contains(t, body, "Josh Allen")
	assert.Contains(t, body, "James Cook")
	assert.NotContains(t, body, "data-legs-toggle")
	assert.NotContains(t, body, `data-risk-active`)
}

func TestSlipHubHighlightsHideWhenSlotsFullOrLocked(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	game2 := addSecondGameAt(
		t, fixture, "401772098", "MIA", "BUF", "Miami Dolphins", "Buffalo Bills", gameKickoff().Add(24*time.Hour),
	)
	seedAGradeBoardForHubTest(t, fixture, game)
	seedAGradeBoardForHubTest(t, fixture, game2)

	highlightsPath := fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID)
	getHighlights := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, highlightsPath, nil)
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}

	// Fill 1 of 2 slots with a gradable leg, so the panel keeps the lazy
	// highlights loader and the highlights endpoint switches to best fits.
	addOne := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"player_id":   {"p-allen"},
		"side":        {"OVER"},
		"line":        {"245.5"},
		"odds":        {"-105"},
	})
	require.Equal(t, http.StatusOK, addOne.Code, addOne.Body.String())
	assert.Contains(t, addOne.Body.String(), fmt.Sprintf(`hx-get="%s"`, highlightsPath))

	hlOne := getHighlights()
	require.Equal(t, http.StatusOK, hlOne.Code)
	assert.Contains(t, hlOne.Body.String(), "Best fits for this slip")
	assert.Contains(t, hlOne.Body.String(), "data-highlight-leg")

	// Fill the 2nd slot -> StepFinalize -> lazy loader and highlights strip disappear.
	addTwo := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"47.5"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, addTwo.Code, addTwo.Body.String())
	assert.NotContains(t, addTwo.Body.String(), `id="slip-highlights"`)
	assert.NotContains(t, addTwo.Body.String(), "Best fits for this slip")
	hlTwo := getHighlights()
	require.Equal(t, http.StatusOK, hlTwo.Code)
	assert.NotContains(t, hlTwo.Body.String(), "data-highlight-leg")

	// Finalize -> StepExport -> highlights strip stays hidden.
	lockResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/finalize", fixture.slip.ID), url.Values{})
	require.Equal(t, http.StatusOK, lockResp.Code, lockResp.Body.String())
	assert.NotContains(t, lockResp.Body.String(), `id="slip-highlights"`)
	assert.NotContains(t, lockResp.Body.String(), "Best fits for this slip")
	hlLocked := getHighlights()
	require.Equal(t, http.StatusOK, hlLocked.Code)
	assert.NotContains(t, hlLocked.Body.String(), "data-highlight-leg")
}

func TestDeleteLegPanelUsesLazyHighlightsAndPendingIndicator(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)

	addResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, addResp.Code, addResp.Body.String())
	assert.Contains(t, addResp.Body.String(), `hx-disabled-elt="find button"`)
	assert.Contains(t, addResp.Body.String(), `hx-indicator="closest li"`)

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	delRec := httptest.NewRecorder()
	delReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodDelete, fmt.Sprintf("/legs/%d", legs[0].ID), nil,
	)
	fixture.handler.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code, delRec.Body.String())

	// Deleting the leg returns the panel immediately with a lazy highlights
	// placeholder rather than synchronously rendering the highlights strip.
	highlightsPath := fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID)
	assert.Contains(t, delRec.Body.String(), fmt.Sprintf(`hx-get="%s"`, highlightsPath))
	assert.NotContains(t, delRec.Body.String(), "Cleanest builds on the board")
}

func TestSlipHubRendersImpliedChancesAndOmitsEmptyOrVoided(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	_, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		return rec
	}

	// Payout route is retired and the slip page never embeds id="slip-payout".
	retiredPayout := get(fmt.Sprintf("/slips/%d/payout", fixture.slip.ID))
	require.Equal(t, http.StatusNotFound, retiredPayout.Code)

	// Empty slip omits combined odds and implied chances.
	emptyHub := get(fmt.Sprintf("/slips/%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, emptyHub.Code)
	assert.NotContains(t, emptyHub.Body.String(), `id="slip-payout"`)
	assert.NotContains(t, emptyHub.Body.String(), `data-slip-combined-odds`)

	// Add two legs: -110 (52%) and +150 (40%).
	resp1 := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, resp1.Code, resp1.Body.String())

	resp2 := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"47.5"},
		"odds":        {"+150"},
	})
	require.Equal(t, http.StatusOK, resp2.Code, resp2.Body.String())

	hubResp := get(fmt.Sprintf("/slips/%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, hubResp.Code)
	hubBody := hubResp.Body.String()
	assert.Contains(t, hubBody, `ui-ticket-rows`)
	assert.Contains(t, hubBody, `ui-ticket-row`)
	assert.Contains(t, hubBody, "29% chance at &#43;377 combined")
	assert.NotContains(t, hubBody, "21% implied")
	assert.Contains(t, hubBody, `data-slip-combined-odds`)
	assert.Equal(t, 1, strings.Count(hubBody, `data-slip-combined-odds`))
	assert.Contains(t, hubBody, "&#43;377 combined")
	assert.Contains(t, hubBody, `data-slip-profit-preview`)
	assert.Contains(t, hubBody, "$10 profits $37.73")
	assert.NotContains(t, hubBody, `id="slip-payout"`)

	// Voiding all legs drops CombinedOdds and omits combined odds on the slip.
	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 2)
	for _, leg := range legs {
		voidResp := putForm(t, fixture.handler, fmt.Sprintf("/legs/%d/result", leg.ID), url.Values{
			"result": {"VOID"},
		})
		require.Equal(t, http.StatusOK, voidResp.Code, voidResp.Body.String())
	}

	voidHub := get(fmt.Sprintf("/slips/%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, voidHub.Code)
	assert.NotContains(t, voidHub.Body.String(), `data-slip-combined-odds`)
}

func TestSlipHubHighlightsRenderChancePills(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	// Empty-slip Quick Picks cards show combined and per-leg chances beside
	// every price, plus the construction review and profit preview.
	assert.Contains(t, body, "data-quick-picks")
	assert.Contains(t, body, "data-quick-pick")
	assert.Contains(t, body, "data-quick-pick-leg")
	assert.Contains(t, body, "data-book-cut-short")
	assert.Contains(t, body, "Cut ")
	assert.NotContains(t, body, "data-parlay-grade")
	assert.NotContains(t, body, "data-book-cut-receipt")
	assert.Contains(t, body, "data-price-chance")
	assert.Contains(t, body, "data-quick-pick-profit-preview")
	assert.NotContains(t, body, "51% implied")
	assert.NotContains(t, body, "data-grade-drawer")
	assert.NotContains(t, body, "data-legs-toggle")
}

func TestSlipHubLiveProgressStates(t *testing.T) {
	t.Parallel()

	t.Run("scheduled", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
			"game_id":     {game.ID},
			"market_type": {"ML"},
			"team":        {"BUF"},
			"side":        {"TEAM"},
			"odds":        {"-110"},
		})
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.NotContains(t, body, "data-slip-live-progress")
		assert.NotContains(t, body, "data-leg-live-progress")
	})

	t.Run("live", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 3)
		liveGame := addGame(t, fixture, gameKickoff())
		schedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "sched-game-1",
			WeekID:     fixture.week.ID,
			HomeTeam:   "DAL",
			AwayTeam:   "PHI",
			HomeName:   "Dallas Cowboys",
			AwayName:   "Philadelphia Eagles",
			HomeESPNID: "6",
			AwayESPNID: "21",
			Kickoff:    gameKickoff(),
			Status:     db.GameScheduled,
		})
		require.NoError(t, err)

		// Add legs before the game kicks off.
		for _, form := range []url.Values{
			{
				"game_id":     {liveGame.ID},
				"market_type": {"SPREAD"},
				"team":        {"BUF"},
				"side":        {"TEAM"},
				"line":        {"-3.5"},
				"odds":        {"-110"},
			},
			{
				"game_id":     {liveGame.ID},
				"market_type": {"PASS_YDS"},
				"team":        {"BUF"},
				"player_id":   {"3918298"},
				"player_name": {"Josh Allen"},
				"side":        {"OVER"},
				"line":        {"245.5"},
				"odds":        {"-110"},
			},
			{
				"game_id":     {schedGame.ID},
				"market_type": {"ML"},
				"team":        {"DAL"},
				"side":        {"TEAM"},
				"odds":        {"+120"},
			},
		} {
			resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), form)
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		}

		// Transition game to LIVE with score, clock, and box score.
		liveGame.Status = db.GameLive
		liveGame.HomeScore = new(21)
		liveGame.AwayScore = new(17)
		liveGame.Period = new(3)
		liveGame.Clock = new("8:42")
		liveGame.Situation = new("KC · 1st & 10 at BUF 42")
		_, err = fixture.store.UpsertGame(t.Context(), liveGame)
		require.NoError(t, err)

		boxBytes, err := json.Marshal(espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{
					PlayerID:    "3918298",
					DisplayName: "Josh Allen",
					TeamAbbrev:  "BUF",
					Passing:     espn.PassingStats{PassingYards: 210},
				},
			},
		})
		require.NoError(t, err)
		_, err = fixture.store.SetGameSummary(t.Context(), liveGame.ID, "", new(string(boxBytes)))
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		assert.Contains(t, body, `data-slip-live-progress data-live-state="LIVE"`)
		assert.Contains(t, body, `role="progressbar"`)
		assert.Contains(t, body, "0/3 hit · 2 live")
		assert.Contains(t, body, "Before")
		assert.Contains(t, body, "Now")
		assert.Equal(t, 2, strings.Count(body, "data-leg-live-progress"))
		assert.Contains(t, body, "BUF 21-17 (-3.5) · Q3 8:42")
		assert.Contains(t, body, "210 / 245.5 yds · Q3 8:42")
	})

	t.Run("cashed", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		for _, form := range []url.Values{
			{"game_id": {game.ID}, "market_type": {"ML"}, "team": {"BUF"}, "side": {"TEAM"}, "odds": {"-110"}},
			{"game_id": {game.ID}, "market_type": {"TOTAL"}, "side": {"OVER"}, "line": {"47.5"}, "odds": {"-110"}},
		} {
			resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), form)
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		}
		legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
		require.NoError(t, err)
		require.Len(t, legs, 2)

		require.Equal(
			t,
			http.StatusOK,
			putForm(t, fixture.handler, fmt.Sprintf("/legs/%d/result", legs[0].ID), url.Values{"result": {"WON"}}).Code,
		)
		require.Equal(
			t,
			http.StatusOK,
			putForm(
				t,
				fixture.handler,
				fmt.Sprintf("/legs/%d/result", legs[1].ID),
				url.Values{"result": {"PUSH"}},
			).Code,
		)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		assert.Contains(t, body, `data-slip-live-progress data-live-state="CASHED"`)
		assert.Contains(t, body, "1/1 hit")
		assert.Contains(t, body, "100%")
		assert.Contains(t, body, `aria-valuenow="100"`)
	})

	t.Run("busted", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		for _, form := range []url.Values{
			{"game_id": {game.ID}, "market_type": {"ML"}, "team": {"BUF"}, "side": {"TEAM"}, "odds": {"-110"}},
			{"game_id": {game.ID}, "market_type": {"TOTAL"}, "side": {"OVER"}, "line": {"47.5"}, "odds": {"-110"}},
		} {
			resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), form)
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		}
		legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
		require.NoError(t, err)
		require.Len(t, legs, 2)

		require.Equal(
			t,
			http.StatusOK,
			putForm(t, fixture.handler, fmt.Sprintf("/legs/%d/result", legs[0].ID), url.Values{"result": {"WON"}}).Code,
		)
		require.Equal(
			t,
			http.StatusOK,
			putForm(
				t,
				fixture.handler,
				fmt.Sprintf("/legs/%d/result", legs[1].ID),
				url.Values{"result": {"LOST"}},
			).Code,
		)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		assert.Contains(t, body, `data-slip-live-progress data-live-state="BUSTED"`)
		assert.Contains(t, body, "1/2 hit · 1 lost")
		assert.Contains(t, body, "0%")
	})
}

func TestSlipPanelSSERefreshesLiveProgress(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"47.5"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

	server := httptest.NewServer(fixture.handler)
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("%s/slips/%d/events", server.URL, fixture.slip.ID),
		nil,
	)
	require.NoError(t, err)
	stream, err := server.Client().Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, stream.StatusCode)
	t.Cleanup(func() { assert.NoError(t, stream.Body.Close()) })

	// Simulate a live score update crossing the total line and publishing slip-updated.
	game.Status = db.GameLive
	game.HomeScore = new(28)
	game.AwayScore = new(24)
	game.Period = new(4)
	game.Clock = new("2:10")
	_, err = fixture.store.UpsertGame(t.Context(), game)
	require.NoError(t, err)
	fixture.hub.Publish(fmt.Sprintf("slip:%d", fixture.slip.ID))

	assert.Equal(t, "slip-updated", waitForEvent(t, stream.Body))

	// Fetch the refreshed panel partial that HTMX requests on slip-updated.
	panelRec := httptest.NewRecorder()
	panelReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(panelRec, panelReq)
	require.Equal(t, http.StatusOK, panelRec.Code)
	panelBody := panelRec.Body.String()

	assert.Contains(t, panelBody, `data-slip-live-progress data-live-state="CASHED"`)
	assert.Contains(t, panelBody, "52 / 47.5 pts · Q4 2:10")
	assert.Contains(t, panelBody, "100%")
}

func TestSlipPanelRendersReviewPillsAndConstructionReview(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	seedAGradeBoardForHubTest(t, fixture, game)

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerID:   new("3918298"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "RUSH_YDS",
		Selection:  "James Cook Over 65.5 Rush Yds",
		Team:       new("BUF"),
		PlayerID:   new("4379399"),
		PlayerName: new("James Cook"),
		Side:       new("OVER"),
		Line:       new(65.5),
		Odds:       -110,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "data-leg-review")
	assert.Contains(t, body, `data-chance-pill="`)
	assert.Contains(t, body, "data-chance-receipt")
	assert.Contains(t, body, "data-price-part")
	assert.Contains(t, body, "data-value-receipt")
	assert.Contains(t, body, "data-slip-review-tags")
	assert.Equal(t, 1, strings.Count(body, "data-slip-review>"), "open slip should not duplicate bottom review")
	assert.Less(t, strings.Index(body, "data-slip-review>"), strings.Index(body, `id="slip-leg-`),
		"open slip should mount review tags above member legs")
	assert.Contains(t, body, `data-book-cut="`)
	assert.Contains(t, body, "data-book-cut-receipt")
	assert.Contains(t, body, "data-book-cut-bar")
	assert.Contains(t, body, "data-pacing-line")
	assert.Contains(t, body, "data-construction-review")
	assert.Contains(t, body, `data-lint="pass_vs_rush"`)
	assert.NotContains(t, body, "<article", "construction flags render as details tags, not article cards")
	assert.NotContains(t, body, "data-market-reality")
	assert.NotContains(t, body, "data-slip-diagnostics")
	assert.NotContains(t, body, "data-grade-drawer")
	assert.NotContains(t, body, "data-rule=")
	assert.NotContains(t, body, "+EV")

	// Pre-kickoff locked slip reuses the same compact tag strip without stacked article cards.
	lockSlip(t, fixture)
	lockedRec := httptest.NewRecorder()
	lockedReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(lockedRec, lockedReq)
	require.Equal(t, http.StatusOK, lockedRec.Code)
	lockedBody := html.UnescapeString(lockedRec.Body.String())
	assert.Contains(t, lockedBody, "data-slip-review-tags")
	assert.Equal(t, 1, strings.Count(lockedBody, "data-slip-review>"))
	assert.Contains(t, lockedBody, `data-book-cut="`)
	assert.Contains(t, lockedBody, "data-pacing-line")
	assert.Contains(t, lockedBody, "data-construction-review")
	assert.Contains(t, lockedBody, `data-lint="pass_vs_rush"`)
	assert.NotContains(t, lockedBody, "<article", "locked slip lint flags should render as details pills")
}

func TestSlipPanelRendersSideBadgesForOULegs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	game := addGame(t, fixture, gameKickoff())

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Selection:  "Under 47.5",
		Side:       new("UNDER"),
		Line:       new(47.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -7.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-7.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ANYTIME_TD",
		Selection:  "James Cook Anytime TD",
		Team:       new("BUF"),
		PlayerName: new("James Cook"),
		Side:       new("YES"),
		Odds:       +120,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		MarketType: "OTHER",
		Selection:  "Bills win both halves",
		Odds:       +200,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `badge-over`)
	assert.Contains(t, body, `data-side-badge="OVER"`)
	assert.Contains(t, body, "▲")
	assert.Contains(t, body, `badge-under`)
	assert.Contains(t, body, `data-side-badge="UNDER"`)
	assert.Contains(t, body, "▼")
	assert.Equal(t, 2, strings.Count(body, "data-side-badge="))
}

func TestSlipHubCrossSlipLegAddButtons(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(),
		"Teammate",
		"teammate@example.com",
		"teammate-sub",
		"",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, teammate.ID))

	_, err = fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Second Slip",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)

	// Teammate's upcoming non-OTHER leg on slip 1 -> gets + Add chooser button.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     teammate.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Selection:  "Over 47.5",
		Side:       new("OVER"),
		Line:       new(47.5),
		Odds:       -110,
	})
	// Teammate's OTHER leg on slip 1 -> no + Add button.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     teammate.ID,
		GameID:     new(game.ID),
		MarketType: "OTHER",
		Selection:  "Custom teammate prop",
		Odds:       140,
	})
	// Viewer's own upcoming leg on open slip 1 -> Edit/Delete, no + Add button.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `<dialog id="bet-add-dialog" class="leg-sheet"`)
	assert.Contains(t, body, `hx-get="/bets/add-sheet?`)
	assert.Contains(t, body, `hx-target="#bet-add-dialog-body"`)
	// Only the teammate's upcoming non-OTHER leg gets the + Add chooser button.
	assert.Equal(t, 1, strings.Count(body, `hx-target="#bet-add-dialog-body"`))
}

type liveRefreshSpy struct {
	stubRefresher
	calls []struct {
		slipID int64
		weekID int64
	}
	err       error
	onRefresh func(context.Context, int64, int64) error
}

func (s *liveRefreshSpy) ForceLiveRefresh(ctx context.Context, slipID, weekID int64) error {
	s.calls = append(s.calls, struct {
		slipID int64
		weekID int64
	}{slipID: slipID, weekID: weekID})
	if s.onRefresh != nil {
		if err := s.onRefresh(ctx, slipID, weekID); err != nil {
			return err
		}
	}
	return s.err
}

func TestSlipLiveRefresh(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"47.5"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

	spy := &liveRefreshSpy{}
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	handler := webui.NewWithDeps(webui.Dependencies{
		Logger:     zerolog.Nop(),
		Renderer:   renderer,
		UserFrom:   func(context.Context) (db.User, bool) { return fixture.user, true },
		GroupsFrom: func(context.Context) []webui.GroupOption { return nil },
		GroupFrom:  func(context.Context) (db.Group, bool) { return fixture.group, true },
		SetGroup:   func(http.ResponseWriter, int64) {},
		Store:      fixture.store,
		Slips:      slips.New(fixture.store, fixture.hub, nil),
		Stream:     live.NewStream(fixture.hub, func(int64) bool { return false }),
		Refresh:    spy,
	})

	rec := postForm(t, handler, fmt.Sprintf("/slips/%d/live/refresh", fixture.slip.ID), nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `id="slip-panel"`)
	require.Len(t, spy.calls, 1)
	assert.Equal(t, fixture.slip.ID, spy.calls[0].slipID)
	assert.Equal(t, fixture.week.ID, spy.calls[0].weekID)

	// Refresh errors are logged and still render the panel partial.
	spy.err = assert.AnError
	recErr := postForm(t, handler, fmt.Sprintf("/slips/%d/live/refresh", fixture.slip.ID), nil)
	require.Equal(t, http.StatusOK, recErr.Code)
	assert.Contains(t, recErr.Body.String(), `id="slip-panel"`)
	require.Len(t, spy.calls, 2)

	// Unknown slip returns 404 without calling ForceLiveRefresh.
	recMissing := postForm(t, handler, "/slips/99999/live/refresh", nil)
	assert.Equal(t, http.StatusNotFound, recMissing.Code)
	assert.Len(t, spy.calls, 2)

	// Grading during ForceLiveRefresh reloads the slip so data-live-mode flips to "false".
	lockResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/finalize", fixture.slip.ID), nil)
	require.Equal(t, http.StatusOK, lockResp.Code, lockResp.Body.String())
	game.Status = db.GameLive
	_, err = fixture.store.UpsertGame(t.Context(), game)
	require.NoError(t, err)

	spy.err = nil
	spy.onRefresh = func(ctx context.Context, slipID, _ int64) error {
		game.Status = db.GameFinal
		if _, upsertErr := fixture.store.UpsertGame(ctx, game); upsertErr != nil {
			return upsertErr
		}
		return fixture.store.SetSlipGrade(ctx, slipID, parlay.Won, db.SlipGraded)
	}
	recGraded := postForm(t, handler, fmt.Sprintf("/slips/%d/live/refresh", fixture.slip.ID), nil)
	require.Equal(t, http.StatusOK, recGraded.Code)
	assert.Contains(t, recGraded.Body.String(), `data-live-mode="false"`)
	assert.NotContains(t, recGraded.Body.String(), `data-live-mode="true"`)
	require.Len(t, spy.calls, 3)
}

func TestSlipDedicatedLiveView(t *testing.T) {
	t.Parallel()

	t.Run("live_mode_layout_and_ordering", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		ben := addSam(t, fixture)

		baseKickoff := gameKickoff()
		liveGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "live-view-g1",
			WeekID:     fixture.week.ID,
			HomeTeam:   "BUF",
			AwayTeam:   "KC",
			HomeName:   "Buffalo Bills",
			AwayName:   "Kansas City Chiefs",
			HomeESPNID: "2",
			AwayESPNID: "12",
			Kickoff:    baseKickoff,
			Status:     db.GameScheduled,
		})
		require.NoError(t, err)
		schedGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "live-view-g2",
			WeekID:     fixture.week.ID,
			HomeTeam:   "DAL",
			AwayTeam:   "PHI",
			HomeName:   "Dallas Cowboys",
			AwayName:   "Philadelphia Eagles",
			HomeESPNID: "6",
			AwayESPNID: "21",
			Kickoff:    baseKickoff.Add(3 * time.Hour),
			Status:     db.GameScheduled,
		})
		require.NoError(t, err)
		finalGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "live-view-g3",
			WeekID:     fixture.week.ID,
			HomeTeam:   "MIA",
			AwayTeam:   "NYJ",
			HomeName:   "Miami Dolphins",
			AwayName:   "New York Jets",
			HomeESPNID: "15",
			AwayESPNID: "20",
			Kickoff:    baseKickoff.Add(-4 * time.Hour),
			Status:     db.GameScheduled,
		})
		require.NoError(t, err)

		// Add legs across both members before locking.
		for _, leg := range []db.Leg{
			{
				SlipID:     fixture.slip.ID,
				UserID:     fixture.user.ID,
				GameID:     new(liveGame.ID),
				MarketType: "ML",
				Team:       new("BUF"),
				Side:       new("TEAM"),
				Selection:  "BUF ML",
				Odds:       -120,
			},
			{
				SlipID:     fixture.slip.ID,
				UserID:     fixture.user.ID,
				GameID:     new(finalGame.ID),
				MarketType: "TOTAL",
				Side:       new("OVER"),
				Line:       new(44.5),
				Selection:  "Over 44.5",
				Odds:       -110,
			},
			{
				SlipID:     fixture.slip.ID,
				UserID:     ben.ID,
				GameID:     new(schedGame.ID),
				MarketType: "SPREAD",
				Team:       new("DAL"),
				Side:       new("TEAM"),
				Line:       new(-3.5),
				Selection:  "DAL -3.5",
				Odds:       -110,
			},
		} {
			_, err = fixture.store.CreateLeg(t.Context(), leg)
			require.NoError(t, err)
		}

		// Finalize the slip.
		lockSlip(t, fixture)

		// Transition games to LIVE / FINAL and record a sync timestamp.
		liveGame.Status = db.GameLive
		liveGame.HomeScore = new(21)
		liveGame.AwayScore = new(17)
		liveGame.Period = new(3)
		liveGame.Clock = new("8:42")
		liveGame.Situation = new("KC · 1st & 10 at BUF 42")
		_, err = fixture.store.UpsertGame(t.Context(), liveGame)
		require.NoError(t, err)

		finalGame.Status = db.GameFinal
		finalGame.HomeScore = new(28)
		finalGame.AwayScore = new(20)
		_, err = fixture.store.UpsertGame(t.Context(), finalGame)
		require.NoError(t, err)

		fetchedAt := time.Date(2026, 11, 8, 19, 15, 0, 0, time.UTC)
		require.NoError(t, fixture.store.RecordSync(t.Context(), "espn:scoreboard", fetchedAt, nil))

		// Full page render.
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := html.UnescapeString(rec.Body.String())

		// Live mode attributes and compact header.
		assert.Equal(t, 2, strings.Count(body, `data-live-mode="true"`))
		assert.Contains(t, body, `id="slip-shell"`)
		assert.NotContains(t, body, `data-next-kickoff`, "a live slip already has its stream")
		assert.Contains(t, body, `data-live-header`)
		assert.Contains(t, body, `data-live-status`, "the live header reports the stream's state")
		assert.Contains(t, body, `data-live-label="LIVE"`)
		assert.Contains(t, body, `data-live-resume`, "a paused stream offers a way back")
		assert.Contains(t, body, "Paused · Resume")
		assert.Contains(t, body, fetchedAt.Format(time.RFC3339))
		assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/live/refresh"`, fixture.slip.ID))
		assert.NotContains(t, body, "Ready to place")

		// Parlay Live Hero box.
		assert.Contains(t, body, `data-live-hero`)
		assert.Contains(t, body, `data-slip-live-progress`)
		assert.Contains(t, body, "Before")
		assert.Contains(t, body, "Now")

		// Game-time ordering: LIVE -> SCHEDULED -> FINAL.
		liveIdx := strings.Index(body, `data-live-game="live-view-g1"`)
		schedIdx := strings.Index(body, `data-live-game="live-view-g2"`)
		finalIdx := strings.Index(body, `data-live-game="live-view-g3"`)
		require.NotEqual(t, -1, liveIdx)
		require.NotEqual(t, -1, schedIdx)
		require.NotEqual(t, -1, finalIdx)
		assert.Less(t, liveIdx, schedIdx, "LIVE game should appear before SCHEDULED game")
		assert.Less(t, schedIdx, finalIdx, "SCHEDULED game should appear before FINAL game")

		// Game progress bars (LIVE and FINAL only; hidden on SCHEDULED), leg progress bars, owner badges, and Before/Now % on every leg.
		assert.Equal(t, 2, strings.Count(body, "data-game-progress"))
		assert.Equal(t, 3, strings.Count(body, "data-leg-live-progress"))
		assert.Equal(t, 3, strings.Count(body, "data-owner-badge"))
		assert.Equal(t, 3, strings.Count(body, "data-leg-chances"))
		assert.Contains(t, body, "Sam")

		// Live values carry stable keys for the client's change flash.
		assert.Contains(t, body, `data-live-key="score:live-view-g1"`)
		assert.Contains(t, body, `data-live-key="clock:live-view-g1"`)
		assert.Contains(t, body, `data-live-key="situation:live-view-g1"`)
		assert.Contains(t, body, `KC · 1st & 10 at BUF 42`)
		assert.Contains(t, body, fmt.Sprintf(`data-live-key="parlay-prob:%d"`, fixture.slip.ID))
		assert.Equal(t, 3, strings.Count(body, `data-live-key="leg-stat:`))
		assert.Equal(t, 3, strings.Count(body, `data-live-key="leg-prob:`))

		// Collapsed secondary <details> below #slip-panel containing export/activity.
		panelIdx := strings.Index(body, `id="slip-panel"`)
		secondaryIdx := strings.Index(body, `data-live-secondary`)
		exportIdx := strings.Index(body, `id="slip-export"`)
		activityIdx := strings.Index(body, `id="slip-activity"`)
		assert.Less(t, panelIdx, secondaryIdx, "#slip-panel comes before collapsed secondary drawer")
		assert.Less(t, secondaryIdx, exportIdx)
		assert.Less(t, secondaryIdx, activityIdx)
		assert.NotContains(t, body, `id="slip-wager"`)
		assert.Contains(t, body, `<dialog id="wager-dialog"`)
		assert.NotContains(t, body, `id="slip-payout"`)
		assert.NotContains(t, body, `<details class="ui-card" data-live-secondary open`)

		// Panel partial also carries data-live-mode="true".
		panelRec := httptest.NewRecorder()
		panelReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(panelRec, panelReq)
		require.Equal(t, http.StatusOK, panelRec.Code)
		assert.Contains(t, panelRec.Body.String(), `data-live-mode="true"`)
		assert.Contains(t, panelRec.Body.String(), "data-live-status", "a swapped panel keeps the status control")
	})

	t.Run("pre_kickoff_locked_uses_unified_ticket_card", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 1)
		futureKickoff := time.Now().UTC().Add(4 * time.Hour)
		game := addGame(t, fixture, futureKickoff)
		resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
			"game_id":     {game.ID},
			"market_type": {"ML"},
			"team":        {"BUF"},
			"side":        {"TEAM"},
			"odds":        {"-110"},
		})
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

		// Create a sibling slip so the sibling switcher renders above the unified card.
		_, err := fixture.store.CreateSlip(
			t.Context(),
			fixture.group.ID,
			fixture.week.ID,
			nil,
			"Backup slip",
			db.SlateScopeSundayMain,
			1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)

		lockSlip(t, fixture)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		assert.Equal(t, 2, strings.Count(body, `data-live-mode="false"`))
		assert.Contains(t, body, `id="slip-shell"`)
		assert.Contains(
			t,
			body,
			fmt.Sprintf(`data-next-kickoff="%s"`, futureKickoff.UTC().Format(time.RFC3339)),
			"a locked pre-kickoff slip wakes its stream at kickoff",
		)
		assert.NotContains(t, body, `data-live-secondary`)
		assert.NotContains(t, body, `data-live-hero`)
		assert.NotContains(t, body, "Ready to place")
		assert.NotContains(t, body, ">PENDING<")
		assert.NotContains(t, body, ">+ Add<")
		assert.Contains(t, body, `data-slip-overflow`)
		assert.Contains(t, body, "Reopen to edit")
		assert.Contains(t, body, fmt.Sprintf(`/slips/%d/manage`, fixture.slip.ID))
		assert.Less(
			t,
			strings.Index(body, `data-sibling-switcher`),
			strings.Index(body, `class="ui-slip-card overflow-hidden p-0"`),
		)
		assert.Less(t, strings.Index(body, `id="slip-panel"`), strings.Index(body, `id="slip-export"`))
	})
}

func TestSlipLiveUXSegmentedBarsQuartersPlaysAndCondensedGraded(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)

	box := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "p1",
				Period:     1,
				Clock:      "10:00",
				Text:       "J.Allen pass to S.Diggs for 14 yds",
				TeamAbbrev: "BUF",
				Yards:      14,
			},
			{
				ID:         "p2",
				Period:     2,
				Clock:      "05:00",
				Text:       "J.Allen pass to S.Diggs for 20 yds",
				TeamAbbrev: "BUF",
				Yards:      20,
			},
			{
				ID:          "p3",
				Period:      3,
				Clock:       "08:00",
				Text:        "J.Allen pass to S.Diggs for 12 yds, TOUCHDOWN",
				TeamAbbrev:  "BUF",
				Yards:       12,
				ScoringPlay: true,
			},
			{
				ID:         "p4",
				Period:     4,
				Clock:      "02:30",
				Text:       "J.Allen pass to S.Diggs for 18 yds",
				TeamAbbrev: "BUF",
				Yards:      18,
			},
		},
	}
	boxJSON, err := json.Marshal(box)
	require.NoError(t, err)

	liveGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "ux-live-g1",
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   kickoff,
		Status:    db.GameLive,
		Period:    new(4),
		Clock:     new("2:30"),
		HomeScore: new(24),
		AwayScore: new(17),
	})
	require.NoError(t, err)
	_, err = fixture.store.SetGameSummary(t.Context(), liveGame.ID, "[]", new(string(boxJSON)))
	require.NoError(t, err)

	finalGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "ux-final-g2",
		WeekID:    fixture.week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "LV",
		Kickoff:   kickoff.Add(-4 * time.Hour),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(10),
	})
	require.NoError(t, err)

	leg1, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(liveGame.ID),
		MarketType: "RECEPTIONS",
		PlayerName: new("Stefon Diggs"),
		Team:       new("BUF"),
		Side:       new("OVER"),
		Line:       new(4.5),
		Selection:  "S.Diggs Over 4.5 Rec",
		Odds:       -110,
	})
	require.NoError(t, err)

	leg2, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(finalGame.ID),
		MarketType: "ML",
		Team:       new("LV"),
		Side:       new("TEAM"),
		Selection:  "LV ML",
		Odds:       +200,
	})
	require.NoError(t, err)

	// Early bust: leg2 lost while liveGame is still LIVE -> LiveMode stays active.
	require.NoError(t, fixture.store.SetLegResult(t.Context(), leg2.ID, parlay.Lost, "auto"))
	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Lost, db.SlipGraded))
	_ = leg1

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-live-mode="true"`)
	assert.Contains(t, body, `data-segmented-bar="parlay"`)
	assert.Contains(t, body, `data-segmented-bar="leg"`)
	assert.Contains(t, body, `data-bar-segment`)
	assert.Contains(t, body, `data-game-quarter="Q1"`)
	assert.Contains(t, body, `data-game-quarter="Q4"`)
	assert.Contains(t, body, fmt.Sprintf(`datetime="%s"`, kickoff.Format(time.RFC3339)))
	assert.Contains(t, body, `data-play-marker="p1"`)
	assert.Contains(t, body, `data-notable-plays`)
	assert.Contains(t, body, "All 4 plays")
	assert.Contains(t, body, "33% implied pre-game")
	assert.NotContains(t, body, "data-slip-profit-preview")
	assert.NotContains(t, body, "data-chance-pill")

	// Transition liveGame to FINAL -> exits LiveMode and renders condensed GRADED top section.
	liveGame.Status = db.GameFinal
	liveGame.Period = new(4)
	liveGame.Clock = new("0:00")
	_, err = fixture.store.UpsertGame(t.Context(), liveGame)
	require.NoError(t, err)

	settledRec := httptest.NewRecorder()
	settledReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(settledRec, settledReq)
	require.Equal(t, http.StatusOK, settledRec.Code)
	settledBody := html.UnescapeString(settledRec.Body.String())

	assert.Contains(t, settledBody, `data-live-mode="false"`)
	assert.NotContains(t, settledBody, "ui-next-card")
	assert.NotContains(t, settledBody, "Placed ")
	assert.Contains(t, settledBody, `data-live-hero`)
	assert.Contains(t, settledBody, `data-segmented-bar="parlay"`)
	assert.Contains(t, settledBody, "Before")
	assert.Contains(t, settledBody, "Now")
	assert.Contains(t, settledBody, "pre-game")
	assert.NotContains(t, settledBody, "data-slip-profit-preview")
	assert.NotContains(t, settledBody, "data-chance-pill")
}

func TestSlipLivePlayMarkersPopoverAndParlayColors(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)

	box := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:          "p-mixed",
				Period:      1,
				Clock:       "10:00",
				Text:        "J.Allen 15 yd pass TD",
				TeamAbbrev:  "BUF",
				Yards:       15,
				ScoringPlay: true,
			},
			{
				ID:          "p-hurts",
				Period:      2,
				Clock:       "06:00",
				Text:        "T.Tagovailoa 12 yd pass TD",
				TeamAbbrev:  "MIA",
				Yards:       12,
				ScoringPlay: true,
			},
			{
				ID:         "p-helps",
				Period:     3,
				Clock:      "04:00",
				Text:       "T.Tagovailoa pass intercepted by M.Milano",
				TeamAbbrev: "MIA",
				Turnover:   true,
			},
		},
	}
	boxJSON, err := json.Marshal(box)
	require.NoError(t, err)

	liveGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "impact-live-g1",
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   kickoff,
		Status:    db.GameLive,
		Period:    new(3),
		Clock:     new("4:00"),
		HomeScore: new(7),
		AwayScore: new(7),
	})
	require.NoError(t, err)
	_, err = fixture.store.SetGameSummary(t.Context(), liveGame.ID, "[]", new(string(boxJSON)))
	require.NoError(t, err)

	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(liveGame.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Selection:  "BUF -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(liveGame.ID),
		MarketType: "TOTAL",
		Side:       new("UNDER"),
		Line:       new(48.5),
		Selection:  "Under 48.5",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	assertHTML := func(t *testing.T, body string) {
		t.Helper()
		// Live game cards must not clip upward-opening play popovers.
		assert.Contains(t, body, `data-live-game="impact-live-g1"`)
		assert.NotContains(t, body, `ui-slip-card overflow-hidden`)

		// Interactive button markers with pointer-events-auto wrapper and server-rendered popovers.
		assert.Contains(t, body, `data-play-marker-wrap="p-mixed"`)
		assert.Contains(t, body, `pointer-events-auto`)
		assert.Contains(t, body, `<button`)
		assert.Contains(t, body, `data-play-marker="p-mixed"`)
		assert.Contains(t, body, `data-play-sentiment="mixed"`)
		assert.Contains(t, body, `aria-expanded="false"`)
		assert.Contains(t, body, `data-play-popover="p-mixed"`)
		assert.Contains(t, body, "Mixed impact")
		assert.Contains(t, body, "Scoring play helps BUF -3.5")
		assert.Contains(t, body, "Scoring play hurts Under 48.5")

		assert.Contains(t, body, `data-play-marker="p-hurts"`)
		assert.Contains(t, body, `data-play-sentiment="hurts"`)
		assert.Contains(t, body, `data-play-popover="p-hurts"`)
		assert.Contains(t, body, "Hurts parlay")
		assert.Contains(t, body, "Opponent score hurts BUF -3.5")

		assert.Contains(t, body, `data-play-marker="p-helps"`)
		assert.Contains(t, body, `data-play-sentiment="helps"`)
		assert.Contains(t, body, `data-play-popover="p-helps"`)
		assert.Contains(t, body, "Helps parlay")
		assert.Contains(t, body, "Opponent turnover helps BUF -3.5")

		// Semantic classes in both timeline dots and notable-plays list.
		assert.Contains(t, body, "bg-warning")
		assert.Contains(t, body, "text-warning-ink")
		assert.Contains(t, body, "bg-danger")
		assert.Contains(t, body, "text-danger-ink")
		assert.Contains(t, body, "bg-positive")
		assert.Contains(t, body, "text-positive-ink")
	}

	t.Run("slip panel", func(t *testing.T) {
		t.Parallel()
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		assertHTML(t, html.UnescapeString(rec.Body.String()))
	})

	t.Run("share page", func(t *testing.T) {
		t.Parallel()
		token, err := fixture.store.EnsureSlipShareToken(t.Context(), fixture.slip.ID)
		require.NoError(t, err)

		renderer, err := sharedTestRenderer()
		require.NoError(t, err)
		mux := http.NewServeMux()
		mux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
			Logger:   zerolog.Nop(),
			Renderer: renderer,
			Store:    fixture.store,
			Now:      func() time.Time { return kickoff.Add(time.Hour) },
		}))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/s/"+token,
			nil,
		)
		mux.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		assertHTML(t, html.UnescapeString(rec.Body.String()))
	})
}

func TestSlipHighlightsRiskModes(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game1 := addGame(t, fixture, gameKickoff())
	game2 := addSecondGameAt(
		t, fixture, "401772099", "KC", "DEN", "Kansas City Chiefs", "Denver Broncos", gameKickoff().Add(3*time.Hour),
	)
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		// Game 1: tight 2-way ML with a Good Price safe favorite (-160) and a Good Price dog (+145).
		{GameID: game1.ID, Book: "fanduel", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: game1.ID, Book: "fanduel", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 145, FetchedAt: now},
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -162,
			FetchedAt:  now,
		},
		{GameID: game1.ID, Book: "draftkings", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 144, FetchedAt: now},
		{GameID: game1.ID, Book: "betmgm", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -175, FetchedAt: now},
		{GameID: game1.ID, Book: "betmgm", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 134, FetchedAt: now},
		{GameID: game1.ID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -175, FetchedAt: now},
		{GameID: game1.ID, Book: "pinnacle", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 134, FetchedAt: now},
		// Game 2: heavy chalk Rip Off (-450) and a Good Price longshot (+230 on TD).
		{GameID: game2.ID, Book: "fanduel", MarketType: "ML", Team: "KC", Side: "TEAM", Price: -450, FetchedAt: now},
		{GameID: game2.ID, Book: "fanduel", MarketType: "ML", Team: "DEN", Side: "TEAM", Price: 340, FetchedAt: now},
		{
			GameID: game2.ID, Book: "fanduel", MarketType: "ANYTIME_TD", Team: "KC",
			PlayerName: "Travis Kelce", Side: "YES", Price: 230, FetchedAt: now,
		},
		{
			GameID: game2.ID, Book: "draftkings", MarketType: "ANYTIME_TD", Team: "KC",
			PlayerName: "Travis Kelce", Side: "YES", Price: 225, FetchedAt: now,
		},
	})
	require.NoError(t, err)

	getHighlights := func(query string) string {
		rec := httptest.NewRecorder()
		path := fmt.Sprintf("/slips/%d/highlights%s", fixture.slip.ID, query)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return rec.Body.String()
	}

	safeBody := getHighlights("?risk=safe")
	assert.Contains(t, safeBody, `id="slip-highlights"`)
	assert.Contains(t, safeBody, `data-highlights-wrap`)
	assert.Contains(t, safeBody, `data-risk-active="safe"`)
	assert.Contains(t, safeBody, fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=safe"`, fixture.slip.ID))
	assert.Contains(t, safeBody, `hx-trigger="board-updated from:body"`)
	assert.Contains(t, safeBody, "Higher-chance legs that still avoid heavy chalk")
	assert.Contains(t, safeBody, "BUF")
	assert.NotContains(t, safeBody, "-450")

	longshotBody := getHighlights("?risk=longshot")
	assert.Contains(t, longshotBody, `data-risk-active="longshot"`)
	assert.Contains(t, longshotBody, fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=longshot"`, fixture.slip.ID))
	assert.Contains(t, longshotBody, "Longer payouts with no price problem")
	assert.Contains(t, longshotBody, "MIA ML")
	assert.NotContains(t, longshotBody, "BUF ML")

	bogusBody := getHighlights("?risk=bogus")
	assert.Contains(t, bogusBody, `data-risk-active="balanced"`)
	assert.Contains(t, bogusBody, fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=balanced"`, fixture.slip.ID))
	assert.Contains(t, bogusBody, "Picks with no price problem and clean numbers")
}

func TestSlipHighlightsEmptyBalancedKeepsWrapper(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -450, FetchedAt: now},
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 300, FetchedAt: now},
		{GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -460, FetchedAt: now},
		{GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 295, FetchedAt: now},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := rec.Body.String()
	assert.Contains(t, body, `id="slip-highlights"`)
	assert.Contains(t, body, `data-highlights-wrap`)
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/highlights"`, fixture.slip.ID))
	assert.Contains(t, body, `hx-trigger="board-updated from:body"`)
	assert.Contains(t, body, `hx-swap="outerHTML"`)
	assert.NotContains(t, body, "Cleanest builds on the board")
	assert.NotContains(t, body, "data-quick-picks", "zero qualifying bases hide the shelf")
}

func TestSlipHighlightsTargetLegsOptimizer(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	now := time.Now().UTC()
	kickoff := gameKickoff()

	gameSpecs := []struct {
		id   string
		home string
		away string
	}{
		{id: "opt-g1", home: "BUF", away: "MIA"},
		{id: "opt-g2", home: "KC", away: "LV"},
		{id: "opt-g3", home: "SF", away: "SEA"},
	}

	totalLine := 44.5
	var odds []db.Odds
	for _, g := range gameSpecs {
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:        g.id,
			WeekID:    fixture.week.ID,
			HomeTeam:  g.home,
			AwayTeam:  g.away,
			Kickoff:   kickoff,
			Status:    db.GameScheduled,
			UpdatedAt: now,
		})
		require.NoError(t, err)

		for _, book := range []string{"draftkings", "fanduel", "betmgm"} {
			homePrice, awayPrice, totalPrice := -160, 129, -113
			if book == "fanduel" {
				homePrice, awayPrice, totalPrice = -145, 135, -108
			}
			odds = append(
				odds,
				db.Odds{
					GameID:     g.id,
					Book:       book,
					MarketType: "ML",
					Team:       g.home,
					Side:       "TEAM",
					Price:      homePrice,
					FetchedAt:  now,
				},
				db.Odds{
					GameID:     g.id,
					Book:       book,
					MarketType: "ML",
					Team:       g.away,
					Side:       "TEAM",
					Price:      awayPrice,
					FetchedAt:  now,
				},
				db.Odds{
					GameID:     g.id,
					Book:       book,
					MarketType: "TOTAL",
					Side:       "OVER",
					Line:       &totalLine,
					Price:      totalPrice,
					FetchedAt:  now,
				},
				db.Odds{
					GameID:     g.id,
					Book:       book,
					MarketType: "TOTAL",
					Side:       "UNDER",
					Line:       &totalLine,
					Price:      totalPrice,
					FetchedAt:  now,
				},
			)
		}
	}
	_, err := fixture.store.UpsertOdds(t.Context(), odds)
	require.NoError(t, err)

	getHighlights := func(query string) string {
		rec := httptest.NewRecorder()
		path := fmt.Sprintf("/slips/%d/highlights%s", fixture.slip.ID, query)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return rec.Body.String()
	}

	// Empty 5-leg slip with ?risk=safe&legs=5 builds a 5-leg Safe combo and preserves both params.
	emptyBody := getHighlights("?risk=safe&legs=5")
	assert.Contains(t, emptyBody, `data-risk-active="safe"`)
	assert.Contains(t, emptyBody, `data-target-legs="5"`)
	assert.Contains(t, emptyBody, `data-legs-toggle`)
	assert.Contains(t, emptyBody, fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=safe&amp;legs=5"`, fixture.slip.ID))
	assert.Contains(
		t,
		emptyBody,
		fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=longshot&amp;legs=5"`, fixture.slip.ID),
	)
	assert.Contains(t, emptyBody, fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=safe"`, fixture.slip.ID))
	assert.Contains(t, emptyBody, "5-leg Safe build")
	assert.Contains(t, emptyBody, "Add all 5")
	assert.Contains(t, emptyBody, `data-highlight-profit-preview`)
	assert.Contains(t, emptyBody, "$10 profits $")
	assert.Contains(t, emptyBody, "data-book-cut-short")
	assert.Contains(t, emptyBody, "Book keeps about $")
	assert.NotContains(t, emptyBody, "data-parlay-grade")
	assert.NotContains(t, emptyBody, "data-book-cut-receipt")

	// Invalid/out-of-range legs falls back to Auto (target-legs 0).
	invalidBody := getHighlights("?risk=balanced&legs=9")
	assert.Contains(t, invalidBody, `data-target-legs="0"`)

	// Balanced + impossible legs=6 (only 6 unique line groups with max 2 per game, or if empty) keeps toggle visible.
	// Add 2 legs to the slip so 3 slots remain; ?risk=safe&legs=5 completes to 5 legs with 3 new legs.
	addResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID), url.Values{
		"legs[0][game_id]":     {"opt-g1"},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"-145"},
		"legs[1][game_id]":     {"opt-g2"},
		"legs[1][market_type]": {"ML"},
		"legs[1][team]":        {"KC"},
		"legs[1][side]":        {"TEAM"},
		"legs[1][odds]":        {"-145"},
	})
	require.Equal(t, http.StatusOK, addResp.Code, addResp.Body.String())

	partialBody := getHighlights("?risk=safe&legs=5")
	assert.Contains(t, partialBody, `data-target-legs="5"`)
	assert.Contains(t, partialBody, "Complete to 5 legs")
	assert.Contains(t, partialBody, "Add all 3")
	assert.Contains(t, partialBody, `name="legs[2][game_id]"`)
	assert.NotContains(t, partialBody, `name="legs[3][game_id]"`)

	// Balanced mode with no matching combos for legs=2 (already 2 legs on slip) still renders controls so the user can switch.
	noMatchBody := getHighlights("?risk=balanced&legs=2")
	assert.Contains(t, noMatchBody, `data-target-legs="2"`)
	assert.Contains(t, noMatchBody, "No plays match this mode right now.")
}

func TestSlipSlumpNudge(t *testing.T) {
	t.Parallel()

	t.Run("open slip with 3 straight losses renders banner and safe button", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		addGame(t, fixture, gameKickoff())

		for i := 1; i <= 3; i++ {
			lostSlip, err := fixture.store.CreateSlip(
				t.Context(),
				fixture.group.ID,
				fixture.week.ID,
				nil,
				fmt.Sprintf("Lost %d", i),
				db.SlateScopeFullWeek,
				2,
				[]int64{fixture.user.ID},
			)
			require.NoError(t, err)
			require.NoError(t, fixture.store.SetSlipGrade(t.Context(), lostSlip.ID, parlay.Lost, db.SlipGraded))
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		body := rec.Body.String()
		assert.Contains(t, body, `data-slump-nudge`)
		assert.Contains(t, body, "0-3 skid so far")
		assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/highlights?risk=safe"`, fixture.slip.ID))
		assert.Contains(t, body, `hx-target="#slip-highlights"`)
		assert.Contains(t, body, "Try Safe highlights")
	})

	t.Run("locked or graded slip never renders slump banner", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 1)
		addGame(t, fixture, gameKickoff())

		for i := 1; i <= 3; i++ {
			lostSlip, err := fixture.store.CreateSlip(
				t.Context(),
				fixture.group.ID,
				fixture.week.ID,
				nil,
				fmt.Sprintf("Lost %d", i),
				db.SlateScopeFullWeek,
				1,
				[]int64{fixture.user.ID},
			)
			require.NoError(t, err)
			require.NoError(t, fixture.store.SetSlipGrade(t.Context(), lostSlip.ID, parlay.Lost, db.SlipGraded))
		}

		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), `data-slump-nudge`)

		require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Lost, db.SlipGraded))
		recGraded := httptest.NewRecorder()
		reqGraded := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(recGraded, reqGraded)
		require.Equal(t, http.StatusOK, recGraded.Code, recGraded.Body.String())
		assert.NotContains(t, recGraded.Body.String(), `data-slump-nudge`)
	})

	t.Run("recent win or push resets streak and hides banner", func(t *testing.T) {
		t.Parallel()

		for _, resetResult := range []parlay.Result{parlay.Won, parlay.Push} {
			fixture := newSlipFixture(t, 2)
			addGame(t, fixture, gameKickoff())

			for i := 1; i <= 3; i++ {
				lostSlip, err := fixture.store.CreateSlip(
					t.Context(),
					fixture.group.ID,
					fixture.week.ID,
					nil,
					fmt.Sprintf("Lost %d", i),
					db.SlateScopeFullWeek,
					2,
					[]int64{fixture.user.ID},
				)
				require.NoError(t, err)
				require.NoError(t, fixture.store.SetSlipGrade(t.Context(), lostSlip.ID, parlay.Lost, db.SlipGraded))
			}

			resetSlip, err := fixture.store.CreateSlip(
				t.Context(),
				fixture.group.ID,
				fixture.week.ID,
				nil,
				"Reset Slip",
				db.SlateScopeFullWeek,
				2,
				[]int64{fixture.user.ID},
			)
			require.NoError(t, err)
			require.NoError(t, fixture.store.SetSlipGrade(t.Context(), resetSlip.ID, resetResult, db.SlipGraded))

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				fmt.Sprintf("/slips/%d", fixture.slip.ID),
				nil,
			)
			fixture.handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.NotContains(t, rec.Body.String(), `data-slump-nudge`)
		}
	})

	t.Run("replay-populated high-hold props surface vig-drag nudge", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		addGame(t, fixture, gameKickoff())

		pastKickoff := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
		pastWeek, err := fixture.store.UpsertWeek(t.Context(), fixture.week.Season, fixture.week.SeasonType, 1)
		require.NoError(t, err)
		pastGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:       "401772099",
			WeekID:   pastWeek.ID,
			HomeTeam: "BUF",
			AwayTeam: "MIA",
			HomeName: "Buffalo Bills",
			AwayName: "Miami Dolphins",
			Kickoff:  pastKickoff,
			Status:   db.GameFinal,
		})
		require.NoError(t, err)

		line := 250.5
		fetched := pastKickoff.Add(-time.Hour)
		_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID:     pastGame.ID,
				Book:       "draftkings",
				MarketType: "PASS_YDS",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       &line,
				Price:      -150,
				FetchedAt:  fetched,
			},
			{
				GameID:     pastGame.ID,
				Book:       "draftkings",
				MarketType: "PASS_YDS",
				PlayerName: "Josh Allen",
				Side:       "UNDER",
				Line:       &line,
				Price:      -150,
				FetchedAt:  fetched,
			},
			{
				GameID:     pastGame.ID,
				Book:       "fanduel",
				MarketType: "PASS_YDS",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       &line,
				Price:      -150,
				FetchedAt:  fetched,
			},
			{
				GameID:     pastGame.ID,
				Book:       "fanduel",
				MarketType: "PASS_YDS",
				PlayerName: "Josh Allen",
				Side:       "UNDER",
				Line:       &line,
				Price:      -150,
				FetchedAt:  fetched,
			},
		})
		require.NoError(t, err)

		for i := 1; i <= 3; i++ {
			lostSlip, err := fixture.store.CreateSlip(
				t.Context(),
				fixture.group.ID,
				pastWeek.ID,
				nil,
				fmt.Sprintf("High Hold Lost %d", i),
				db.SlateScopeFullWeek,
				2,
				[]int64{fixture.user.ID},
			)
			require.NoError(t, err)

			leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     lostSlip.ID,
				UserID:     fixture.user.ID,
				GameID:     new(pastGame.ID),
				MarketType: "PASS_YDS",
				PlayerName: new("Josh Allen"),
				Side:       new("OVER"),
				Line:       new(line),
				Selection:  "Josh Allen Over 250.5 Pass Yds",
				Odds:       -450,
			})
			require.NoError(t, err)
			require.NoError(t, fixture.store.SetLegResult(t.Context(), leg.ID, parlay.Lost, "auto"))
			require.NoError(t, fixture.store.SetSlipGrade(t.Context(), lostSlip.ID, parlay.Lost, db.SlipGraded))
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		body := rec.Body.String()
		assert.Contains(t, body, `data-slump-nudge`)
		assert.Contains(t, body, "Vig drag")
		assert.Contains(t, body, "low-hold")
	})
}

func TestSlipRiskVoteRemovedAndHighlightsDefaultToBalanced(t *testing.T) {
	t.Parallel()

	t.Run("risk-vote endpoint is gone and highlights default to balanced", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedAGradeBoardForHubTest(t, fixture, game)

		// Route is removed.
		form := url.Values{"risk_mode": {"safe"}}
		voteReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			fmt.Sprintf("/slips/%d/risk-vote", fixture.slip.ID),
			strings.NewReader(form.Encode()),
		)
		voteReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		voteRec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(voteRec, voteReq)
		assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, voteRec.Code)

		// Open slip panel renders no risk-vibe UI.
		panelReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
			nil,
		)
		panelRec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(panelRec, panelReq)
		require.Equal(t, http.StatusOK, panelRec.Code, panelRec.Body.String())
		assert.NotContains(t, panelRec.Body.String(), `data-risk-vote`)
		assert.NotContains(t, panelRec.Body.String(), `Slip risk vibe`)
		assert.NotContains(t, panelRec.Body.String(), `/risk-vote`)

		// Unconstrained empty slips show Quick Picks with no risk controls.
		hlReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID),
			nil,
		)
		hlRec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(hlRec, hlReq)
		require.Equal(t, http.StatusOK, hlRec.Code, hlRec.Body.String())
		assert.Contains(t, hlRec.Body.String(), `data-quick-picks`)
		assert.NotContains(t, hlRec.Body.String(), `data-risk-active`)

		// Explicit ?risk=safe and ?risk=longshot are still honored locally.
		for _, mode := range []string{"safe", "longshot"} {
			overrideReq := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				fmt.Sprintf("/slips/%d/highlights?risk=%s", fixture.slip.ID, mode),
				nil,
			)
			overrideRec := httptest.NewRecorder()
			fixture.handler.ServeHTTP(overrideRec, overrideReq)
			require.Equal(t, http.StatusOK, overrideRec.Code, overrideRec.Body.String())
			assert.Contains(t, overrideRec.Body.String(), fmt.Sprintf(`data-risk-active="%s"`, mode))
		}
	})

	t.Run("locked slip renders no risk vote UI", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 1)
		addGame(t, fixture, gameKickoff())
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

		panelReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
			nil,
		)
		panelRec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(panelRec, panelReq)
		require.Equal(t, http.StatusOK, panelRec.Code, panelRec.Body.String())
		assert.NotContains(t, panelRec.Body.String(), `data-risk-vote`)
		assert.NotContains(t, panelRec.Body.String(), `Slip risk vibe`)
		assert.NotContains(t, panelRec.Body.String(), `/risk-vote`)
	})
}

func TestSlipLiveChartAndSparklines(t *testing.T) {
	t.Parallel()

	t.Run("live slip with snapshots renders hero chart, leg chips, sparklines, and share view", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		kickoff := gameKickoff()
		liveGame := addGame(t, fixture, kickoff)

		resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
			"game_id":     {liveGame.ID},
			"market_type": {"SPREAD"},
			"team":        {"BUF"},
			"side":        {"TEAM"},
			"line":        {"-3.5"},
			"odds":        {"-110"},
		})
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

		// Transition game to LIVE.
		liveGame.Status = db.GameLive
		liveGame.HomeScore = new(21)
		liveGame.AwayScore = new(14)
		liveGame.Period = new(3)
		liveGame.Clock = new("5:10")
		_, err := fixture.store.UpsertGame(t.Context(), liveGame)
		require.NoError(t, err)

		// Before snapshots are recorded, the live hero renders without an empty chart frame.
		noChartRec := httptest.NewRecorder()
		noChartReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(noChartRec, noChartReq)
		require.Equal(t, http.StatusOK, noChartRec.Code)
		assert.Contains(t, noChartRec.Body.String(), "data-slip-live-progress")
		assert.NotContains(t, noChartRec.Body.String(), "data-slip-chart")

		// Record pre-game anchor + live snapshot for slip and leg.
		legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
		require.NoError(t, err)
		require.Len(t, legs, 1)
		legID := legs[0].ID

		snapTime := kickoff.Add(45 * time.Minute)
		require.NoError(
			t,
			fixture.store.RecordLiveProbSnapshots(t.Context(), fixture.slip.ID, snapTime, []db.LiveProbSeriesSample{
				{
					LegID:       nil,
					PreGameProb: 0.52,
					AnchorAt:    kickoff,
					Prob:        0.74,
					State:       "LIVE",
					ClockLabel:  "Q3 5:10",
					EventNote:   "BUF TD",
				},
				{
					LegID:       &legID,
					PreGameProb: 0.52,
					AnchorAt:    kickoff,
					Prob:        0.74,
					State:       "LIVE",
					ClockLabel:  "Q3 5:10",
					EventNote:   "BUF TD",
				},
			}),
		)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		for _, want := range []string{
			fmt.Sprintf(`data-slip-chart="%d"`, fixture.slip.ID),
			fmt.Sprintf(`id="slip-chart-grad-%d"`, fixture.slip.ID),
			fmt.Sprintf(`<linearGradient id="slip-chart-grad-%d" x1="0" y1="0" x2="0" y2="1" class="text-`, fixture.slip.ID),
			fmt.Sprintf(`fill="url(#slip-chart-grad-%d)"`, fixture.slip.ID),
			`data-chart-mode="auto"`,
			`data-chart-mode="overlay"`,
			fmt.Sprintf(`data-overlay-leg="%d"`, legID),
			`data-chart-toggle-leg=""`,
			fmt.Sprintf(`data-chart-toggle-leg="%d"`, legID),
			fmt.Sprintf(`data-chart-slip="%d"`, fixture.slip.ID),
			`data-chart-points="`,
			`BUF TD`,
			`data-chart-readout`,
			`data-chart-legend`,
			`slip-chart-pulse`,
			`Pre 52%`,
			`<path d="`,
			`Slip only`,
			`viewBox="0 0 320 112"`,
			`viewBox="0 0 56 18"`,
		} {
			assert.Contains(t, body, want)
		}
		assert.NotContains(t, body, "<polyline")

		// Public share page renders the same chart and sparklines.
		token, err := fixture.store.EnsureSlipShareToken(t.Context(), fixture.slip.ID)
		require.NoError(t, err)
		renderer, err := webui.NewRenderer(assets.Templates, false)
		require.NoError(t, err)

		shareMux := http.NewServeMux()
		shareMux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
			Logger:   zerolog.Nop(),
			Renderer: renderer,
			Store:    fixture.store,
			Now:      func() time.Time { return snapTime },
		}))
		shareRec := httptest.NewRecorder()
		shareReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/s/"+token, nil)
		shareMux.ServeHTTP(shareRec, shareReq)
		require.Equal(t, http.StatusOK, shareRec.Code)
		shareBody := shareRec.Body.String()
		assert.Contains(t, shareBody, fmt.Sprintf(`id="slip-share-view-grad-%d"`, fixture.slip.ID))
		assert.Contains(t, shareBody, `viewBox="0 0 320 112"`)
		assert.NotContains(t, shareBody, fmt.Sprintf(`data-slip-chart="%d"`, fixture.slip.ID))
		assert.NotContains(t, shareBody, fmt.Sprintf(`data-overlay-leg="%d"`, legID))
		assert.NotContains(t, shareBody, `viewBox="0 0 56 18"`)
	})

	t.Run("settled slip renders frozen chart with snapshots and omits chart without snapshots", func(t *testing.T) {
		t.Parallel()

		// Legacy settled slip with no snapshots.
		legacy := newSlipFixture(t, 1)
		kickoff := gameKickoff()
		legacyGame := addGame(t, legacy, kickoff)
		resp := postForm(t, legacy.handler, fmt.Sprintf("/slips/%d/legs", legacy.slip.ID), url.Values{
			"game_id":     {legacyGame.ID},
			"market_type": {"ML"},
			"team":        {"BUF"},
			"side":        {"TEAM"},
			"odds":        {"-110"},
		})
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

		legacyGame.Status = db.GameFinal
		legacyGame.HomeScore = new(28)
		legacyGame.AwayScore = new(17)
		_, err := legacy.store.UpsertGame(t.Context(), legacyGame)
		require.NoError(t, err)
		legacyLegs, err := legacy.store.LegsForSlip(t.Context(), legacy.slip.ID)
		require.NoError(t, err)
		require.NoError(t, legacy.store.SetLegResult(t.Context(), legacyLegs[0].ID, parlay.Won, "AUTO"))
		require.NoError(t, legacy.store.SetSlipGrade(t.Context(), legacy.slip.ID, parlay.Won, db.SlipGraded))

		legacyRec := httptest.NewRecorder()
		legacyReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", legacy.slip.ID),
			nil,
		)
		legacy.handler.ServeHTTP(legacyRec, legacyReq)
		require.Equal(t, http.StatusOK, legacyRec.Code)
		assert.Contains(t, legacyRec.Body.String(), "data-slip-live-progress")
		assert.NotContains(t, legacyRec.Body.String(), "data-slip-chart")

		// Settled slip with recorded snapshots renders the frozen post-game chart.
		settled := newSlipFixture(t, 1)
		settledGame := addGame(t, settled, kickoff)
		resp = postForm(t, settled.handler, fmt.Sprintf("/slips/%d/legs", settled.slip.ID), url.Values{
			"game_id":     {settledGame.ID},
			"market_type": {"ML"},
			"team":        {"BUF"},
			"side":        {"TEAM"},
			"odds":        {"-110"},
		})
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())

		settledGame.Status = db.GameFinal
		settledGame.HomeScore = new(31)
		settledGame.AwayScore = new(10)
		_, err = settled.store.UpsertGame(t.Context(), settledGame)
		require.NoError(t, err)
		settledLegs, err := settled.store.LegsForSlip(t.Context(), settled.slip.ID)
		require.NoError(t, err)
		settledLegID := settledLegs[0].ID
		require.NoError(t, settled.store.SetLegResult(t.Context(), settledLegID, parlay.Won, "AUTO"))
		require.NoError(t, settled.store.SetSlipGrade(t.Context(), settled.slip.ID, parlay.Won, db.SlipGraded))

		finalAt := kickoff.Add(3 * time.Hour)
		require.NoError(
			t,
			settled.store.RecordLiveProbSnapshots(t.Context(), settled.slip.ID, finalAt, []db.LiveProbSeriesSample{
				{
					LegID:       nil,
					PreGameProb: 0.52,
					AnchorAt:    kickoff,
					Prob:        1.0,
					State:       "CASHED",
					ClockLabel:  "Final",
				},
				{
					LegID:       &settledLegID,
					PreGameProb: 0.52,
					AnchorAt:    kickoff,
					Prob:        1.0,
					State:       "CASHED",
					ClockLabel:  "Final",
				},
			}),
		)

		settledRec := httptest.NewRecorder()
		settledReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d", settled.slip.ID),
			nil,
		)
		settled.handler.ServeHTTP(settledRec, settledReq)
		require.Equal(t, http.StatusOK, settledRec.Code)
		settledBody := settledRec.Body.String()
		assert.Contains(t, settledBody, fmt.Sprintf(`data-slip-chart="%d"`, settled.slip.ID))
		assert.Contains(t, settledBody, fmt.Sprintf(`id="slip-chart-grad-%d"`, settled.slip.ID))
		assert.Contains(t, settledBody, `<span>Final</span>`)
		assert.Contains(t, settledBody, `viewBox="0 0 56 18"`)
		assert.NotContains(t, settledBody, `slip-chart-pulse`)
	})

	t.Run("multiple live slips emit distinct gradient IDs", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 1)
		secondSlip, err := fixture.store.CreateSlip(
			t.Context(),
			fixture.group.ID,
			fixture.week.ID,
			nil,
			"Second Live Slip",
			db.SlateScopeFullWeek,
			1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)

		kickoff := gameKickoff()
		liveGame := addGame(t, fixture, kickoff)
		for _, slipID := range []int64{fixture.slip.ID, secondSlip.ID} {
			resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", slipID), url.Values{
				"game_id":     {liveGame.ID},
				"market_type": {"ML"},
				"team":        {"BUF"},
				"side":        {"TEAM"},
				"odds":        {"-110"},
			})
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		}

		liveGame.Status = db.GameLive
		liveGame.HomeScore = new(14)
		liveGame.AwayScore = new(7)
		liveGame.Period = new(2)
		liveGame.Clock = new("4:00")
		_, err = fixture.store.UpsertGame(t.Context(), liveGame)
		require.NoError(t, err)

		snapTime := kickoff.Add(30 * time.Minute)
		for _, slipID := range []int64{fixture.slip.ID, secondSlip.ID} {
			require.NoError(
				t,
				fixture.store.RecordLiveProbSnapshots(t.Context(), slipID, snapTime, []db.LiveProbSeriesSample{
					{
						LegID:       nil,
						PreGameProb: 0.52,
						AnchorAt:    kickoff,
						Prob:        0.68,
						State:       "LIVE",
						ClockLabel:  "Q2 4:00",
					},
				}),
			)
		}

		rec1 := httptest.NewRecorder()
		fixture.handler.ServeHTTP(
			rec1,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil),
		)
		require.Equal(t, http.StatusOK, rec1.Code)
		body1 := rec1.Body.String()

		rec2 := httptest.NewRecorder()
		fixture.handler.ServeHTTP(
			rec2,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", secondSlip.ID), nil),
		)
		require.Equal(t, http.StatusOK, rec2.Code)
		body2 := rec2.Body.String()

		grad1 := fmt.Sprintf(`slip-chart-grad-%d`, fixture.slip.ID)
		grad2 := fmt.Sprintf(`slip-chart-grad-%d`, secondSlip.ID)
		assert.NotEqual(t, grad1, grad2)
		assert.Contains(t, body1, fmt.Sprintf(`id="%s"`, grad1))
		assert.Contains(t, body1, fmt.Sprintf(`fill="url(#%s)"`, grad1))
		assert.NotContains(t, body1, grad2)
		assert.Contains(t, body2, fmt.Sprintf(`id="%s"`, grad2))
		assert.Contains(t, body2, fmt.Sprintf(`fill="url(#%s)"`, grad2))
		assert.NotContains(t, body2, grad1)
	})
}

func TestLockedSlipGroupsByGameInKickoffOrder(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 13, 14, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob Vance", "bob@example.com", "sub-bob", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, bob.ID))

	earlyKickoff := time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC)
	lateKickoff := time.Date(2026, 9, 13, 20, 25, 0, 0, time.UTC)
	snfKickoff := time.Date(2026, 9, 14, 0, 20, 0, 0, time.UTC)

	for _, g := range []db.Game{
		{
			ID: "g-snf", WeekID: fixture.week.ID, AwayTeam: "KC", HomeTeam: "BAL",
			Kickoff: snfKickoff, Status: db.GameScheduled,
		},
		{
			ID: "g-early", WeekID: fixture.week.ID, AwayTeam: "IND", HomeTeam: "PHI",
			Kickoff: earlyKickoff, Status: db.GameScheduled,
		},
		{
			ID: "g-late", WeekID: fixture.week.ID, AwayTeam: "BUF", HomeTeam: "MIA",
			Kickoff: lateKickoff, Status: db.GameScheduled,
		},
	} {
		_, upsertErr := fixture.store.UpsertGame(t.Context(), g)
		require.NoError(t, upsertErr)
	}

	// Add prop leg before game-line leg in the same early game to verify game-line-first ordering.
	propLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID: fixture.slip.ID, UserID: bob.ID, GameID: new("g-early"),
		MarketType: "PASS_YDS", PlayerName: new("Jalen Hurts"), Side: new("OVER"),
		Line: new(245.5), Selection: "Jalen Hurts Over 245.5", Odds: -110,
	})
	require.NoError(t, err)
	totalLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID: fixture.slip.ID, UserID: fixture.user.ID, GameID: new("g-early"),
		MarketType: "TOTAL", Side: new("OVER"), Line: new(47.5),
		Selection: "Over 47.5", Odds: -110,
	})
	require.NoError(t, err)
	lateLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID: fixture.slip.ID, UserID: bob.ID, GameID: new("g-late"),
		MarketType: "SPREAD", Team: new("BUF"), Side: new("TEAM"),
		Line: new(-3.5), Selection: "BUF -3.5", Odds: -110,
	})
	require.NoError(t, err)
	snfLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID: fixture.slip.ID, UserID: fixture.user.ID, GameID: new("g-snf"),
		MarketType: "ML", Team: new("KC"), Side: new("TEAM"),
		Selection: "KC ML", Odds: -125,
	})
	require.NoError(t, err)
	otherLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID: fixture.slip.ID, UserID: fixture.user.ID,
		MarketType: "OTHER", Selection: "First TD Scorer", Odds: 650,
	})
	require.NoError(t, err)

	// Open slip still groups by member, not by game.
	openRec := httptest.NewRecorder()
	openReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(openRec, openReq)
	require.Equal(t, http.StatusOK, openRec.Code)
	assert.NotContains(t, openRec.Body.String(), "data-locked-game")

	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	require.NoError(t, fixture.store.SetSlipMemberPlaced(t.Context(), fixture.slip.ID, bob.ID, &now))

	for _, path := range []string{
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		// Header subline shows N legs · M members, + New slip sits in ⋯ overflow, and unvoted risk vote is omitted.
		assert.Contains(t, body, "5 legs &middot; 2 members")
		assert.NotContains(t, body, "legs/member")
		assert.NotContains(t, body, "data-risk-vote")
		overflowStart := strings.Index(body, "data-slip-overflow")
		require.Positive(t, overflowStart)
		overflowEnd := strings.Index(body[overflowStart:], "</details>")
		require.Positive(t, overflowEnd)
		assert.Contains(t, body[overflowStart:overflowStart+overflowEnd], "+ New slip")

		// Kickoff order: early -> late -> SNF -> Other legs.
		idxEarly := strings.Index(body, `data-locked-game="g-early"`)
		idxLate := strings.Index(body, `data-locked-game="g-late"`)
		idxSNF := strings.Index(body, `data-locked-game="g-snf"`)
		idxOther := strings.Index(body, `data-locked-game=""`)
		require.Positive(t, idxEarly)
		assert.Less(t, idxEarly, idxLate)
		assert.Less(t, idxLate, idxSNF)
		assert.Less(t, idxSNF, idxOther)

		assert.Contains(t, body, "IND @ PHI")
		assert.Contains(t, body, "BUF @ MIA")
		assert.Contains(t, body, "KC @ BAL")
		assert.Contains(t, body, "Other legs")
		assert.Contains(t, body, fmt.Sprintf(`datetime="%s"`, earlyKickoff.UTC().Format(time.RFC3339)))

		// Within g-early, TOTAL renders before PASS_YDS prop.
		idxTotal := strings.Index(body, fmt.Sprintf(`id="slip-leg-%d"`, totalLeg.ID))
		idxProp := strings.Index(body, fmt.Sprintf(`id="slip-leg-%d"`, propLeg.ID))
		require.Positive(t, idxTotal)
		assert.Less(t, idxTotal, idxProp)

		// All leg anchors preserved.
		for _, id := range []int64{propLeg.ID, totalLeg.ID, lateLeg.ID, snfLeg.ID, otherLeg.ID} {
			assert.Contains(t, body, fmt.Sprintf(`id="slip-leg-%d"`, id))
		}

		// Compact picker attribution uses first name only, and member-header Placed ✓ / 2/2 are omitted.
		lockedLegsAndAfter := body[idxEarly:]
		legListHTML, _, _ := strings.Cut(lockedLegsAndAfter, `id="slip-export"`)
		assert.Contains(t, legListHTML, `<span class="sr-only">Bob</span>`)
		assert.Contains(t, legListHTML, "Picked by Bob")
		assert.NotContains(t, legListHTML, "Bob Vance")
		assert.NotContains(t, legListHTML, "Placed &#10003;")
		assert.NotContains(t, legListHTML, "&middot; 2/2")
		assert.Contains(t, legListHTML, "underline decoration-line-strong underline-offset-2")
	}
}

func TestLockedSlipDirectionalDriftAndQuietFooter(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kickoff := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        "g-drift",
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   kickoff,
		Status:    db.GameScheduled,
		UpdatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)

	// Both books have combined URLs and agree on 41.5 for the total, while DK
	// quotes 273.5 for the prop (leg still at 270.5 if added).
	changed, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -150,
			Link:       new("https://sportsbook.draftkings.com/?outcomes=dk-ml"),
			Sid:        new("dk-ml"),
			EventSid:   new("dk-evt"),
			FetchedAt:  kickoff.Add(-time.Hour),
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -145,
			Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=2&selectionId=fd-ml"),
			Sid:        new("fd-ml"),
			EventSid:   new("fd-evt"),
			FetchedAt:  kickoff.Add(-time.Hour),
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(41.5),
			Price:      -110,
			Link:       new("https://sportsbook.draftkings.com/?outcomes=dk-total"),
			Sid:        new("dk-total"),
			EventSid:   new("dk-evt"),
			FetchedAt:  kickoff.Add(-time.Hour),
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(41.5),
			Price:      -110,
			Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=1&selectionId=fd-total"),
			Sid:        new("fd-total"),
			EventSid:   new("fd-evt"),
			FetchedAt:  kickoff.Add(-time.Hour),
		},
	})
	require.NoError(t, err)
	require.True(t, changed)

	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -150,
	})
	require.NoError(t, err)

	// Add total leg at 42.5 while the market sits at 41.5.
	totalLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(42.5),
		Selection:  "Over 42.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	// Lock the slip and verify single persisted drift renders on show and panel.
	lockSlip(t, fixture)

	for _, path := range []string{
		fmt.Sprintf("/slips/%d", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, "Over 42.5")
		assert.Contains(t, body, `data-line-movement="favorable"`)
		assert.Contains(t, body, `data-movement-perspective="unplaced"`)
		assert.Contains(t, body, "Better now · 41.5")
		assert.Contains(t, body, "FD & DK ↓ 41.5")
		assert.Contains(t, body, "Saved:")
		assert.Contains(t, body, "Now:")
		assert.Contains(t, body, "Over 41.5")
		assert.NotContains(t, body, `data-leg-drift`)
		assert.Contains(t, body, `data-export-drift-summary`)
		assert.Contains(t, body, "1 line moved since lock")
		assert.NotContains(t, body, "Book at ")
	}

	// Auto-sync the leg to the market while preserving original_line for the
	// export drift count; the badge drops because the saved quote now matches.
	require.NoError(t, fixture.store.SyncLegLine(
		t.Context(),
		totalLeg.ID,
		41.5,
		"Over 41.5",
		-110,
		new(42.5),
	))
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	syncedBody := html.UnescapeString(rec.Body.String())
	assert.NotContains(t, syncedBody, `data-line-movement`)
	assert.Contains(t, syncedBody, "1 line moved since lock")

	// Mark placed and verify POST /slips/{id}/placed updates #slip-export cleanly.
	placedRec := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/placed", fixture.slip.ID), url.Values{
		"placed": {"1"},
	})
	require.Equal(t, http.StatusOK, placedRec.Code)
	placedBody := html.UnescapeString(placedRec.Body.String())
	assert.Contains(t, placedBody, `id="slip-export"`)
	assert.NotContains(t, placedBody, "Placed 1 of 1")
	assert.Contains(t, placedBody, "Placed ✓")
	assert.Contains(t, placedBody, "1 line moved since lock")
	assert.NotContains(t, placedBody, "Book at ")
}

func TestSlipPanelQuadrantAndLegBars(t *testing.T) {
	t.Parallel()

	t.Run(
		"OPEN and pre-kickoff LOCKED slips render quadrant, display-ordered badges, and leg bars",
		func(t *testing.T) {
			t.Parallel()

			fixture := newSlipFixture(t, 4)
			earlyKickoff := gameKickoff()
			lateKickoff := earlyKickoff.Add(3 * time.Hour)

			lateGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
				ID:       "nfl-late-game",
				WeekID:   fixture.week.ID,
				AwayTeam: "KC",
				HomeTeam: "BAL",
				Kickoff:  lateKickoff,
				Status:   db.GameScheduled,
			})
			require.NoError(t, err)

			earlyGame, err := fixture.store.UpsertGame(t.Context(), db.Game{
				ID:       "nfl-early-game",
				WeekID:   fixture.week.ID,
				AwayTeam: "BUF",
				HomeTeam: "MIA",
				Kickoff:  earlyKickoff,
				Status:   db.GameScheduled,
			})
			require.NoError(t, err)

			// Add late-game leg first, early-game leg second so member order differs
			// from LockedGames kickoff order.
			lateLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     fixture.slip.ID,
				UserID:     fixture.user.ID,
				GameID:     new(lateGame.ID),
				MarketType: "ML",
				Team:       new("KC"),
				Side:       new("TEAM"),
				Selection:  "KC ML",
				Odds:       -120,
			})
			require.NoError(t, err)

			earlyLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     fixture.slip.ID,
				UserID:     fixture.user.ID,
				GameID:     new(earlyGame.ID),
				MarketType: "ML",
				Team:       new("BUF"),
				Side:       new("TEAM"),
				Selection:  "BUF ML",
				Odds:       140,
			})
			require.NoError(t, err)

			// OPEN slip renders the horizontal hit-chance staircase without SVG quadrant, badges, or leg bars.
			openRec := httptest.NewRecorder()
			fixture.handler.ServeHTTP(openRec, httptest.NewRequestWithContext(
				t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil))
			require.Equal(t, http.StatusOK, openRec.Code, openRec.Body.String())
			openBody := html.UnescapeString(openRec.Body.String())
			assert.Contains(t, openBody, `data-slip-compounding`)
			assert.Contains(t, openBody, `data-compounding-staircase`)
			assert.Contains(t, openBody, `data-compounding-current`)
			assert.Contains(t, openBody, `data-compounding-takeaway`)
			assert.NotContains(t, openBody, `data-slip-quadrant`)
			assert.NotContains(t, openBody, `viewBox="0 0 320 148"`)
			assert.NotContains(t, openBody, `data-quadrant-dot`)
			assert.NotContains(t, openBody, `data-quadrant-index`)
			assert.NotContains(t, openBody, `data-leg-chance-bars`)

			// Pre-kickoff LOCKED slip renders the staircase without SVG quadrant, badges, or leg bars,
			// and still orders legs by kickoff time (earlyGame BUF ML before lateGame KC ML).
			lockSlip(t, fixture)

			for _, path := range []string{
				fmt.Sprintf("/slips/%d", fixture.slip.ID),
				fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
			} {
				lockedRec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(lockedRec, httptest.NewRequestWithContext(
					t.Context(), http.MethodGet, path, nil))
				require.Equal(t, http.StatusOK, lockedRec.Code, lockedRec.Body.String())
				lockedBody := html.UnescapeString(lockedRec.Body.String())

				assert.Contains(t, lockedBody, `data-slip-compounding`)
				assert.Contains(t, lockedBody, `data-compounding-staircase`)
				assert.Contains(t, lockedBody, `data-compounding-takeaway`)
				assert.NotContains(t, lockedBody, `data-slip-quadrant`)
				assert.NotContains(t, lockedBody, `data-quadrant-index`)
				assert.NotContains(t, lockedBody, `data-leg-chance-bars`)

				earlyRow := strings.Index(lockedBody, fmt.Sprintf(`id="slip-leg-%d"`, earlyLeg.ID))
				lateRow := strings.Index(lockedBody, fmt.Sprintf(`id="slip-leg-%d"`, lateLeg.ID))
				require.NotEqual(t, -1, earlyRow)
				require.NotEqual(t, -1, lateRow)
				assert.Less(t, earlyRow, lateRow)
			}
		},
	)

	t.Run("LiveMode and GRADED slips omit pre-game quadrant and leg bars", func(t *testing.T) {
		t.Parallel()

		// LiveMode slip.
		liveFixture := newSlipFixture(t, 2)
		liveGame := addGame(t, liveFixture, gameKickoff())
		for _, sel := range []struct {
			team string
			odds int
		}{{"BUF", -110}, {"MIA", 110}} {
			_, err := liveFixture.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     liveFixture.slip.ID,
				UserID:     liveFixture.user.ID,
				GameID:     new(liveGame.ID),
				MarketType: "ML",
				Team:       new(sel.team),
				Side:       new("TEAM"),
				Selection:  sel.team + " ML",
				Odds:       sel.odds,
			})
			require.NoError(t, err)
		}
		lockSlip(t, liveFixture)
		liveGame.Status = db.GameLive
		_, err := liveFixture.store.UpsertGame(t.Context(), liveGame)
		require.NoError(t, err)

		liveRec := httptest.NewRecorder()
		liveFixture.handler.ServeHTTP(liveRec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", liveFixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, liveRec.Code, liveRec.Body.String())
		liveBody := liveRec.Body.String()
		assert.NotContains(t, liveBody, `data-slip-compounding`)
		assert.NotContains(t, liveBody, `data-slip-quadrant`)
		assert.NotContains(t, liveBody, `data-quadrant-index`)
		assert.NotContains(t, liveBody, `data-leg-chance-bars`)

		// GRADED slip.
		gradedFixture := newSlipFixture(t, 2)
		gradedGame := addGame(t, gradedFixture, gameKickoff())
		for _, sel := range []struct {
			team string
			odds int
		}{{"BUF", -110}, {"MIA", 110}} {
			_, err := gradedFixture.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     gradedFixture.slip.ID,
				UserID:     gradedFixture.user.ID,
				GameID:     new(gradedGame.ID),
				MarketType: "ML",
				Team:       new(sel.team),
				Side:       new("TEAM"),
				Selection:  sel.team + " ML",
				Odds:       sel.odds,
			})
			require.NoError(t, err)
		}
		gradedGame.Status = db.GameFinal
		_, err = gradedFixture.store.UpsertGame(t.Context(), gradedGame)
		require.NoError(t, err)
		gradedLegs, err := gradedFixture.store.LegsForSlip(t.Context(), gradedFixture.slip.ID)
		require.NoError(t, err)
		for _, leg := range gradedLegs {
			require.NoError(t, gradedFixture.store.SetLegResult(t.Context(), leg.ID, parlay.Won, "AUTO"))
		}
		require.NoError(
			t,
			gradedFixture.store.SetSlipGrade(t.Context(), gradedFixture.slip.ID, parlay.Won, db.SlipGraded),
		)

		gradedRec := httptest.NewRecorder()
		gradedFixture.handler.ServeHTTP(gradedRec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", gradedFixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, gradedRec.Code, gradedRec.Body.String())
		gradedBody := gradedRec.Body.String()
		assert.NotContains(t, gradedBody, `data-slip-compounding`)
		assert.NotContains(t, gradedBody, `data-slip-quadrant`)
		assert.NotContains(t, gradedBody, `data-quadrant-index`)
		assert.NotContains(t, gradedBody, `data-leg-chance-bars`)
	})
}

func TestLegIsAltAndMultiTDPersistenceAcrossForms(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 5)
	game := addGame(t, fixture, gameKickoff())

	// 1. POST /slips/{id}/legs with is_alt=1 persists IsAlt.
	altForm := url.Values{
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"side":        {"OVER"},
		"line":        {"199.5"},
		"odds":        {"-240"},
		"is_alt":      {"1"},
	}
	postRec := httptest.NewRecorder()
	postReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(altForm.Encode()),
	)
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fixture.handler.ServeHTTP(postRec, postReq)
	require.Equal(t, http.StatusOK, postRec.Code, postRec.Body.String())

	// 2. POST /slips/{id}/legs with ANYTIME_TD + td_tier=1.5 persists 2+ TDs and IsAlt.
	tdForm := url.Values{
		"game_id":     {game.ID},
		"market_type": {"ANYTIME_TD"},
		"team":        {"BUF"},
		"player_name": {"James Cook"},
		"td_tier":     {"1.5"},
		"odds":        {"340"},
	}
	tdRec := httptest.NewRecorder()
	tdReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", fixture.slip.ID),
		strings.NewReader(tdForm.Encode()),
	)
	tdReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fixture.handler.ServeHTTP(tdRec, tdReq)
	require.Equal(t, http.StatusOK, tdRec.Code, tdRec.Body.String())

	// 3. POST /slips/{id}/legs/batch with legs[0][is_alt]=1 persists IsAlt.
	batchForm := url.Values{
		"legs[0][game_id]":     {game.ID},
		"legs[0][market_type]": {"REC_YDS"},
		"legs[0][team]":        {"BUF"},
		"legs[0][player_name]": {"Khalil Shakir"},
		"legs[0][side]":        {"OVER"},
		"legs[0][line]":        {"39.5"},
		"legs[0][odds]":        {"-210"},
		"legs[0][is_alt]":      {"1"},
	}
	batchRec := httptest.NewRecorder()
	batchReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID),
		strings.NewReader(batchForm.Encode()),
	)
	batchReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fixture.handler.ServeHTTP(batchRec, batchReq)
	require.Equal(t, http.StatusOK, batchRec.Code, batchRec.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 3)

	assert.True(t, legs[0].IsAlt)
	require.NotNil(t, legs[0].Line)
	assert.InDelta(t, 199.5, *legs[0].Line, 0.001)

	assert.True(t, legs[1].IsAlt)
	assert.Equal(t, "James Cook 2+ TDs", legs[1].Selection)
	require.NotNil(t, legs[1].Line)
	assert.InDelta(t, 1.5, *legs[1].Line, 0.001)

	assert.True(t, legs[2].IsAlt)
	require.NotNil(t, legs[2].Line)
	assert.InDelta(t, 39.5, *legs[2].Line, 0.001)

	// 4. GET /legs/{id}/edit renders td_tier options and checked is_alt.
	editGetRec := httptest.NewRecorder()
	editGetReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/legs/%d/edit", legs[1].ID),
		nil,
	)
	fixture.handler.ServeHTTP(editGetRec, editGetReq)
	require.Equal(t, http.StatusOK, editGetRec.Code)
	editBody := editGetRec.Body.String()
	assert.Contains(t, editBody, `name="td_tier"`)
	assert.Contains(t, editBody, `value="1.5" selected`)
	assert.Contains(t, editBody, `2+ TDs`)
	assert.Contains(t, editBody, `3+ TDs`)
	assert.Contains(t, editBody, `name="is_alt"`)
	assert.Contains(t, editBody, `checked`)

	// 5. PUT /legs/{id} switching td_tier to 2.5 updates to 3+ TDs + IsAlt, then back to 1 clears IsAlt.
	putForm := url.Values{
		"game_id":     {game.ID},
		"market_type": {"ANYTIME_TD"},
		"team":        {"BUF"},
		"player_name": {"James Cook"},
		"td_tier":     {"2.5"},
		"odds":        {"950"},
	}
	putRec := httptest.NewRecorder()
	putReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", legs[1].ID),
		strings.NewReader(putForm.Encode()),
	)
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fixture.handler.ServeHTTP(putRec, putReq)
	require.Equal(t, http.StatusOK, putRec.Code, putRec.Body.String())

	updatedTD, err := fixture.store.LegByID(t.Context(), legs[1].ID)
	require.NoError(t, err)
	assert.True(t, updatedTD.IsAlt)
	require.NotNil(t, updatedTD.Line)
	assert.InDelta(t, 2.5, *updatedTD.Line, 0.001)

	putPrimaryForm := url.Values{
		"game_id":     {game.ID},
		"market_type": {"ANYTIME_TD"},
		"team":        {"BUF"},
		"player_name": {"James Cook"},
		"td_tier":     {"1"},
		"odds":        {"110"},
	}
	putPrimRec := httptest.NewRecorder()
	putPrimReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/legs/%d", legs[1].ID),
		strings.NewReader(putPrimaryForm.Encode()),
	)
	putPrimReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	fixture.handler.ServeHTTP(putPrimRec, putPrimReq)
	require.Equal(t, http.StatusOK, putPrimRec.Code, putPrimRec.Body.String())

	updatedPrimary, err := fixture.store.LegByID(t.Context(), legs[1].ID)
	require.NoError(t, err)
	assert.False(t, updatedPrimary.IsAlt)
	assert.Nil(t, updatedPrimary.Line)
}

func TestOpenSlipUnifiedTicketCard(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	carol, err := fixture.store.CreateUserWithIdentity(t.Context(), "Carol", "carol@example.com", "google-carol", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), carol.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, bob.ID))

	// Add one leg for Ada so the slip is in the `pick` state for Ada.
	leg1 := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, leg1.Code, leg1.Body.String())

	assertSingleCard := func(t *testing.T, body string) {
		t.Helper()
		panel := body
		if start := strings.Index(body, `id="slip-panel"`); start != -1 {
			if end := strings.Index(body[start:], `<dialog id="slip-share-dialog"`); end != -1 {
				panel = body[start : start+end]
			} else {
				panel = body[start:]
			}
		}
		assert.Equal(t, 1, strings.Count(panel, `ui-slip-card`))
		assert.NotContains(t, panel, "ui-next-card")
		assert.NotContains(t, panel, ">OPEN<")
		assert.NotContains(t, panel, `data-wager-trigger`)
		assert.NotContains(t, panel, "Log wager")
		assert.NotContains(t, panel, ">PENDING<")
		assert.NotContains(t, panel, `data-quadrant-index`)
		assert.NotContains(t, panel, `data-leg-chance-bars`)
		assert.Contains(t, panel, `data-slip-overflow`)
		assert.Contains(t, panel, "Manage slip")
		assert.Contains(t, panel, "+ New slip")
		assert.Contains(t, panel, `data-next-strip`)
		assert.Contains(t, panel, `data-slip-hit-chance`)

		// Staircase footer appears after the leg rows inside the card.
		legIdx := strings.Index(panel, "BUF ML")
		compIdx := strings.Index(panel, `data-slip-compounding`)
		require.NotEqual(t, -1, legIdx)
		require.NotEqual(t, -1, compIdx)
		assert.Less(t, legIdx, compIdx, "compounding staircase should sit in the footer after legs")
	}

	// 1. pick state: #slip-highlights renders below the ticket card.
	pickRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(pickRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, pickRec.Code, pickRec.Body.String())
	pickBody := pickRec.Body.String()
	assertSingleCard(t, pickBody)
	assert.Contains(t, pickBody, "Pick 1 more")
	assert.Contains(t, pickBody, "id=\"slip-highlights\"")
	assert.Less(
		t,
		strings.Index(pickBody, `data-slip-compounding`),
		strings.Index(pickBody, `id="slip-highlights"`),
		"highlights should render below the ticket card",
	)

	// 2. waiting state: Ada finishes her picks while Bob still needs legs.
	leg2 := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"47.5"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, leg2.Code, leg2.Body.String())

	waitRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(waitRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, waitRec.Code, waitRec.Body.String())
	waitBody := waitRec.Body.String()
	assertSingleCard(t, waitBody)
	assert.Contains(t, waitBody, "Waiting on Bob")
	assert.Contains(t, waitBody, "Nudge Bob")

	// 3. join state: Carol is in the group but not on the slip yet.
	fixture.as(carol)
	joinRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(joinRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, joinRec.Code, joinRec.Body.String())
	joinBody := joinRec.Body.String()
	assertSingleCard(t, joinBody)
	assert.Contains(t, joinBody, "Join this slip")
	assert.Contains(t, joinBody, "You&#39;re in this group, but not on this slip yet.")

	// 4. finalize state: Bob finishes his picks.
	fixture.as(bob)
	for _, form := range []url.Values{
		{"game_id": {game.ID}, "market_type": {"ML"}, "team": {"MIA"}, "side": {"TEAM"}, "odds": {"110"}},
		{"game_id": {game.ID}, "market_type": {"TOTAL"}, "side": {"UNDER"}, "line": {"47.5"}, "odds": {"-110"}},
	} {
		resp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), form)
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	}
	finRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(finRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, finRec.Code, finRec.Body.String())
	finBody := finRec.Body.String()
	assertSingleCard(t, finBody)
	assert.Contains(t, finBody, "Finalize slip")
}

func TestSlipHeadersShowViewerStakeOnOpenAndLockedSlips(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "2026-w9-buf-mia-preview",
		WeekID:   fixture.week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	resp1 := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"game_id":     {game.ID},
		"market_type": {"ML"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	require.Equal(t, http.StatusOK, resp1.Code, resp1.Body.String())

	// Seed a prior logged wager so viewerPreviewStake returns $25.
	priorSlip, err := fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Prior",
		db.SlateScopeFullWeek,
		1,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	_, err = fixture.store.UpsertWager(t.Context(), db.Wager{
		SlipID: priorSlip.ID,
		UserID: fixture.user.ID,
		Stake:  25,
		Odds:   -110,
	})
	require.NoError(t, err)

	// Open slip header uses viewer's $25 preview stake with inline implied chance.
	openRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(openRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, openRec.Code)
	openBody := openRec.Body.String()
	assert.Contains(t, openBody, `data-slip-combined-implied`)
	assert.Contains(t, openBody, "52% implied")
	assert.NotContains(t, openBody, `title="52% implied"`)
	assert.Contains(t, openBody, `data-slip-profit-preview`)
	assert.Contains(t, openBody, "$25 profits $22.73")

	// Pre-kickoff locked slip header also renders inline implied chance and viewer stake.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	lockedRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(lockedRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, lockedRec.Code)
	lockedBody := lockedRec.Body.String()
	assert.Contains(t, lockedBody, `data-slip-combined-implied`)
	assert.Contains(t, lockedBody, "52% implied")
	assert.NotContains(t, lockedBody, `title="52% implied"`)
	assert.Contains(t, lockedBody, `data-slip-profit-preview`)
	assert.Contains(t, lockedBody, "$25 profits $22.73")
}

func TestOpenVersusSlipHeaderShowsImpliedAndProfitPreview(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 2)

	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "MONEYLINE",
		Team:       new("BUF"),
		Selection:  "Bills ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	f.handlerAs(f.ada).ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", slip.ID), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-versus-own-ticket`)
	assert.Contains(t, body, `data-slip-combined-odds`)
	assert.Contains(t, body, `data-slip-combined-implied`)
	assert.Contains(t, body, "52% implied")
	assert.Contains(t, body, `data-slip-profit-preview`)
	assert.Contains(t, body, "$10 profits $9.09")
}
