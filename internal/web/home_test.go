package web_test

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

// landingFixture wires the routing screens with a fixed active group and a
// record of every group switch the handlers asked for.
type landingFixture struct {
	handler    http.Handler
	store      *db.Store
	user       db.User
	first      db.Group
	second     db.Group
	week       db.Week
	selections []int64
	clock      func() time.Time
}

// newLandingFixture builds a person in two groups with one slip in the first.
func newLandingFixture(t *testing.T) *landingFixture {
	t.Helper()

	return newLandingFixtureWithWeek(t, true)
}

// newLandingFixtureWithWeek builds the landing fixture with or without a
// stored week, so the create form's no-week state can be tested.
func newLandingFixtureWithWeek(t *testing.T, withWeek bool) *landingFixture {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	first, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	second, err := store.Create(t.Context(), user.ID, "Lake House")
	require.NoError(t, err)

	fixture := &landingFixture{
		store:  store,
		user:   user,
		first:  first,
		second: second,
	}
	if withWeek {
		week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
		require.NoError(t, err)
		fixture.week = week
		scheds, _ := store.GroupSlipSchedules(t.Context(), first.ID)
		var sID *int64
		if len(scheds) > 0 {
			sID = &scheds[0].ID
		}
		_, err = store.CreateSlip(
			t.Context(),
			first.ID,
			week.ID,
			sID,
			"Week 9",
			db.SlateScopeSundayMain,
			2,
			[]int64{user.ID},
		)
		require.NoError(t, err)
	}

	fixture.handler = fixture.build()
	return fixture
}

// build returns the app's routes with the first group active.
func (f *landingFixture) build() http.Handler {
	renderer, err := sharedTestRenderer()
	if err != nil {
		panic(err)
	}
	hub := &live.Hub{}

	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return f.user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{
				{ID: f.first.ID, Name: f.first.Name, Current: true},
				{ID: f.second.ID, Name: f.second.Name},
			}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return f.first, true
		},
		SetGroup: func(_ http.ResponseWriter, id int64) {
			f.selections = append(f.selections, id)
		},
		Store:  f.store,
		Slips:  slips.New(f.store, hub, nil),
		Stream: live.NewStream(hub, func(int64) bool { return false }),
		Now:    f.clock,
	})
}

// get serves one GET and returns the recorder.
func (f *landingFixture) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()

	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return recorder
}

// getHTMX serves one GET with the HTMX header.
func (f *landingFixture) getHTMX(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	request.Header.Set("Hx-Request", "true")
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	return recorder
}

func TestLandingListsEveryGroup(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)

	recorder := fixture.get(t, "/")
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()

	assert.Contains(t, body, "Sunday Parlay Club")
	assert.Contains(t, body, "Lake House")
	assert.Contains(t, body, fmt.Sprintf(`href="/groups/%d/week"`, fixture.first.ID))
	assert.Contains(t, body, fmt.Sprintf(`href="/groups/%d/week"`, fixture.second.ID))
	assert.Contains(t, body, "Pick 2 more", "the card shows the viewer's next step")
	assert.Contains(t, body, "No slip yet", "a group with no slip says so")
	assert.Contains(t, body, "data-refresh-on-visible", "the list refetches when the tab is visible")
	assert.NotContains(t, body, "data-live-url", "the group list holds no stream open")
	assert.Empty(t, fixture.selections, "landing on the list chooses no group")
}

func TestHomeArcadeModeSelect(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	ctx := t.Context()
	store := fixture.store

	existing, err := store.SlipsForWeek(ctx, fixture.first.ID, fixture.week.ID)
	require.NoError(t, err)
	require.Len(t, existing, 1)
	require.NoError(t, store.SetSlipGrade(ctx, existing[0].ID, parlay.Won, db.SlipGraded))

	memberIDs := []int64{fixture.user.ID}
	for i, name := range []string{"Ben", "Cyd", "Dev", "Eve", "Finn"} {
		picture := ""
		if name == "Ben" {
			picture = "https://example.com/ben.png"
		}
		user, err := store.CreateUserWithIdentity(
			ctx, name, strings.ToLower(name)+"@example.com", "google-"+strings.ToLower(name), picture)
		require.NoError(t, err)
		memberIDs = append(memberIDs, user.ID)
		if i < 3 {
			_, err = store.JoinByToken(ctx, user.ID, fixture.first.InviteToken)
			require.NoError(t, err)
		}
		_, err = store.JoinByToken(ctx, user.ID, fixture.second.InviteToken)
		require.NoError(t, err)
	}

	_, err = store.CreateSlipWithOptions(
		ctx, fixture.first.ID, fixture.week.ID, nil, "Club Co-Op",
		db.SlateScopeSundayMain, 2, memberIDs[:4],
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)

	_, err = store.CreateSlipWithOptions(
		ctx, fixture.second.ID, fixture.week.ID, nil, "Sunday Showdown",
		db.SlateScopeSundayMain, 2, memberIDs[:6],
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	solo, err := store.Create(ctx, fixture.user.ID, "Solo Corner")
	require.NoError(t, err)
	priorWeek, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)
	for i := range 2 {
		slip, err := store.CreateSlip(
			ctx, solo.ID, priorWeek.ID, nil, fmt.Sprintf("Solo %d", i+1),
			db.SlateScopeSundayMain, 1, []int64{fixture.user.ID},
		)
		require.NoError(t, err)
		require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))
	}

	idle, err := store.Create(ctx, fixture.user.ID, "Idle Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, memberIDs[1], idle.InviteToken)
	require.NoError(t, err)

	recorder := fixture.get(t, "/")
	require.Equal(t, http.StatusOK, recorder.Code)
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "SELECT MODE")
	assert.Contains(t, body, "MULTIPLAYER · YOUR GROUPS")
	assert.Contains(t, body, "SINGLE PLAYER")
	assert.Contains(t, body, "2-0 (W2)")
	assert.Contains(t, body, "Solo Corner")
	assert.Contains(t, body, "4P")
	assert.Contains(t, body, "6P")
	assert.Contains(t, body, "2P")
	assert.Contains(t, body, `data-mode="single_player"`)
	assert.Contains(t, body, `data-mode="coop"`)
	assert.Contains(t, body, `data-mode="versus"`)
	assert.NotContains(t, body, "FREE")
	assert.NotContains(t, body, "ui-ticket-stub", "solo and multiplayer group cards share one card shell")
	assert.Contains(t, body, "data-group-card")
	soloStart := strings.Index(body, "data-solo-hero")
	require.NotEqual(t, -1, soloStart)
	soloEnd := strings.Index(body[soloStart:], "</a>")
	require.NotEqual(t, -1, soloEnd)
	soloHero := body[soloStart : soloStart+soloEnd]
	assert.Contains(t, soloHero, `class="ui-mode-emblem"`)
	assert.Contains(t, soloHero, `data-mode="single_player"`)
	assert.Contains(t, soloHero, `>1P</span>`)
	assert.Contains(t, soloHero, `<span class="sr-only">Single-Player</span>`)
	assert.Contains(t, soloHero, "data-group-member")
	assert.Contains(t, soloHero, ">Ada<", "the solo card shows its member's avatar and name")
	assert.Contains(t, body, `src="https://example.com/ben.png"`, "member pictures render when set")
	assert.Contains(t, body, "data-group-members")
	assert.Contains(t, body, ">Cyd<", "group cards list member names")
	assert.Equal(t, 3, strings.Count(body, "data-mode-badge"),
		"solo hero plus active Co-Op and Versus stubs show emblems; the idle group does not")

	idleHref := fmt.Sprintf(`href="/groups/%d/week"`, idle.ID)
	idleIndex := strings.Index(body, idleHref)
	require.NotEqual(t, -1, idleIndex)
	idleEnd := strings.Index(body[idleIndex:], "</a>")
	require.NotEqual(t, -1, idleEnd)
	idleCard := body[idleIndex : idleIndex+idleEnd]
	assert.NotContains(t, idleCard, "data-mode-badge", "idle group omits the mode emblem")
	assert.Contains(t, idleCard, "2P")
	assert.Contains(t, idleCard, "No slip yet")

	htmxRec := fixture.getHTMX(t, "/")
	require.Equal(t, http.StatusOK, htmxRec.Code)
	htmxBody := html.UnescapeString(htmxRec.Body.String())
	assert.Contains(t, htmxBody, `id="group-list"`)
	assert.Contains(t, htmxBody, "SELECT MODE")
	assert.Contains(t, htmxBody, "MULTIPLAYER · YOUR GROUPS")
	assert.NotContains(t, htmxBody, "<title>")
}

func TestLandingSendsOneGroupStraightToThisWeek(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	require.NoError(t, fixture.store.Leave(t.Context(), fixture.second.ID, fixture.user.ID))

	recorder := fixture.get(t, "/")
	require.Equal(t, http.StatusSeeOther, recorder.Code)
	assert.Equal(t, fmt.Sprintf("/groups/%d/week", fixture.first.ID), recorder.Header().Get("Location"))
}

func TestLandingRefetchesTheListForHTMX(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	require.NoError(t, fixture.store.Leave(t.Context(), fixture.second.ID, fixture.user.ID))

	recorder := fixture.getHTMX(t, "/")
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()

	assert.Contains(t, body, `id="group-list"`)
	assert.Contains(t, body, "Sunday Parlay Club")
	assert.NotContains(t, body, "<title>", "an HTMX refresh returns the list, not the page")
}

// TestGroupRoutesRecordPhaseTimings proves the group list and group overview
// report real database and render work, in both the full-page and HTMX shapes.
func TestGroupRoutesRecordPhaseTimings(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)

	assertRouteTiming := func(label, path string, htmx bool) {
		t.Helper()

		reqCtx, timings := webui.WithPhaseTimings(t.Context())
		request := httptest.NewRequestWithContext(reqCtx, http.MethodGet, path, nil)
		if htmx {
			request.Header.Set("Hx-Request", "true")
		}
		recorder := httptest.NewRecorder()
		start := time.Now()
		fixture.handler.ServeHTTP(recorder, request)
		elapsed := time.Since(start)

		require.Equal(t, http.StatusOK, recorder.Code, "%s: %s", label, recorder.Body.String())
		assert.Greater(t, timings.DB(), time.Duration(0), "%s should record db_ms > 0", label)
		assert.Greater(t, timings.Render(), time.Duration(0), "%s should record render_ms > 0", label)
		assert.LessOrEqual(t, timings.DB(), elapsed, "%s db_ms should not exceed total request time", label)
		assert.LessOrEqual(t, timings.Render(), elapsed, "%s render_ms should not exceed total request time", label)
	}

	assertRouteTiming("group list full page", "/", false)
	assertRouteTiming("group list htmx", "/", true)
	assertRouteTiming("group overview", fmt.Sprintf("/groups/%d/week", fixture.first.ID), false)
}

func TestGroupWeekSwitchesTheGroupAndRendersSpotlightForSingleSlip(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	scheds, err := fixture.store.GroupSlipSchedules(t.Context(), fixture.second.ID)
	require.NoError(t, err)
	var sID *int64
	if len(scheds) > 0 {
		sID = &scheds[0].ID
	}
	created, err := fixture.store.CreateSlip(
		t.Context(), fixture.second.ID, fixture.week.ID, sID, "Lake House Week 9", db.SlateScopeSundayMain, 2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)

	recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
	require.Equal(t, http.StatusOK, recorder.Code)
	body := html.UnescapeString(recorder.Body.String())

	assert.Equal(t, []int64{fixture.second.ID}, fixture.selections)
	assert.Contains(t, body, "Lake House")
	assert.Contains(t, body, "Lake House Week 9")
	assert.Contains(t, body, fmt.Sprintf(`/slips/%d/pick`, created.ID))
	assert.Equal(t, 1, strings.Count(body, "Pick 2 more"),
		"the button carries the viewer's next step, and no stub repeats it")
	assert.NotContains(t, body, "ui-ticket-stub-stub",
		"a pick-step card drops the stub because its copy matched the button")
	assert.Contains(t, body, "Group record")
	assert.Equal(t, 1, strings.Count(body, `href="/record?season=`),
		"the Club strip links to Record Book exactly once")
	assert.Contains(t, body, "Record Book →")
	assert.NotContains(t, body, "Full record book")
	assert.Contains(t, body, `data-club-strip`)
	assert.Contains(t, body, "1 member · invite & schedules")
	mainStart := strings.Index(body, `id="content"`)
	require.NotEqual(t, -1, mainStart)
	mainEnd := strings.Index(body[mainStart:], `</main>`)
	require.NotEqual(t, -1, mainEnd)
	mainBody := body[mainStart : mainStart+mainEnd]
	assert.Equal(t, 1, strings.Count(mainBody, `href="/groups"`),
		"the Club strip holds the only /groups link in main content")
	assert.NotContains(t, body, "Recent slips")
	assert.NotContains(t, body, "Recurring schedules")
	assert.NotContains(t, body, `data-match-log="recent"`)
	assert.NotContains(t, body, `href="/slips/new?mode=recurring"`)
	assert.NotContains(t, body, ">Members</h2>")
	assert.NotContains(t, body, "Invite friends")
	assert.NotContains(t, body, "No finished slips yet.")
}

func TestGroupWeekRendersMultiSlipViewWhenMultipleSlipsExist(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	fixture.clock = func() time.Time { return now }
	fixture.handler = fixture.build()

	thuKick := time.Date(2026, 11, 5, 20, 15, 0, 0, time.UTC)
	sunKick := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	_, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401873037",
		WeekID:     fixture.week.ID,
		HomeTeam:   "BAL",
		AwayTeam:   "CIN",
		HomeName:   "Baltimore Ravens",
		AwayName:   "Cincinnati Bengals",
		HomeESPNID: "33",
		AwayESPNID: "4",
		Kickoff:    thuKick,
		Status:     db.GameScheduled,
		UpdatedAt:  thuKick.Add(-24 * time.Hour),
	})
	require.NoError(t, err)
	_, err = fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401873038",
		WeekID:     fixture.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "BUF",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Buffalo Bills",
		HomeESPNID: "12",
		AwayESPNID: "2",
		Kickoff:    sunKick,
		Status:     db.GameScheduled,
		UpdatedAt:  sunKick.Add(-24 * time.Hour),
	})
	require.NoError(t, err)

	thuSlip, err := fixture.store.CreateSlip(
		t.Context(), fixture.second.ID, fixture.week.ID, nil, "Thursday Night", db.SlateScopeThursday, 2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)

	sunSlip, err := fixture.store.CreateSlip(
		t.Context(), fixture.second.ID, fixture.week.ID, nil, "Sunday Main", db.SlateScopeSundayMain, 2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)

	recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
	require.Equal(t, http.StatusOK, recorder.Code)
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "Lake House")
	assert.Contains(t, body, "Thursday Night")
	assert.Contains(t, body, "Thursday Slate")
	assert.Contains(t, body, "Sunday Main")
	assert.Contains(t, body, "Sunday Slate")
	assert.Less(t, strings.Index(body, "Thursday Night"), strings.Index(body, "Sunday Main"),
		"earlier deadline spotlight card appears first")
	assert.Contains(t, body, fmt.Sprintf(`/slips/%d`, thuSlip.ID))
	assert.Contains(t, body, fmt.Sprintf(`/slips/%d`, sunSlip.ID))
	assert.Contains(t, body, fmt.Sprintf(`/slips/%d/pick`, thuSlip.ID))
	assert.Contains(t, body, "+ Build a slip")
	assert.Contains(t, body, fmt.Sprintf(`/slips/draft?week=%d`, fixture.week.ID))
	assert.NotContains(t, body, "Custom / recurring", "solo schedule links moved to /groups")
	assert.Contains(t, body, "Pick 2 more")
	assert.Contains(t, body, "Solo · 0/2 picks")
	assert.Contains(t, body, thuKick.Format(time.RFC3339))
	assert.Equal(t, []int64{fixture.second.ID}, fixture.selections)
}

func TestGroupWeekAutoCreatesMultipleScheduledSlipsAndRendersView(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	_, err := fixture.store.CreateGroupSlipSchedule(
		t.Context(),
		fixture.second.ID,
		"Sunday Main",
		db.SlateScopeSundayMain,
		2,
	)
	require.NoError(t, err)
	_, err = fixture.store.CreateGroupSlipSchedule(
		t.Context(),
		fixture.second.ID,
		"Thursday Night",
		db.SlateScopeThursday,
		2,
	)
	require.NoError(t, err)
	_, err = fixture.store.CreateGroupSlipSchedule(
		t.Context(),
		fixture.second.ID,
		"Playoff Weekend",
		db.SlateScopeWeekend,
		2,
	)
	require.NoError(t, err)

	recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
	require.Equal(t, http.StatusOK, recorder.Code)
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "Thursday Night")
	assert.Contains(t, body, "Thursday Slate")
	assert.Contains(t, body, "Sunday Main")
	assert.Contains(t, body, "Sunday Slate")
	assert.Contains(t, body, "Playoff Weekend")
	assert.Contains(t, body, "Weekend Slate")
	assert.Contains(t, body, "+ New slip")
	assert.NotContains(t, body, "Recurring schedules")
	assert.NotContains(t, body, `href="/slips/new?mode=recurring"`)
	assert.NotContains(t, body, fmt.Sprintf(`/groups/%d/schedules`, fixture.second.ID))
	assert.Equal(t, []int64{fixture.second.ID}, fixture.selections)
}

func TestGroupWeekSkipsSchedulesWithoutUpcomingGames(t *testing.T) {
	t.Parallel()

	t.Run("playoff week skips thursday schedule and creates weekend and sunday slips", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		now := time.Date(2027, 1, 8, 17, 0, 0, 0, time.UTC) // Friday noon ET
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		satKick := time.Date(2027, 1, 9, 21, 30, 0, 0, time.UTC) // Saturday 4:30 PM ET
		sunKick := time.Date(2027, 1, 10, 18, 0, 0, 0, time.UTC) // Sunday 1:00 PM ET
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401900001",
			WeekID:     fixture.week.ID,
			HomeTeam:   "BUF",
			AwayTeam:   "DEN",
			HomeName:   "Buffalo Bills",
			AwayName:   "Denver Broncos",
			HomeESPNID: "2",
			AwayESPNID: "7",
			Kickoff:    satKick,
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
		_, err = fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401900002",
			WeekID:     fixture.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "LAC",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Los Angeles Chargers",
			HomeESPNID: "12",
			AwayESPNID: "24",
			Kickoff:    sunKick,
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		// Disable the default schedule on fixture.second and set up explicit schedules.
		existingScheds, err := fixture.store.GroupSlipSchedules(t.Context(), fixture.second.ID)
		require.NoError(t, err)
		for _, s := range existingScheds {
			_, err := fixture.store.SetGroupSlipScheduleActive(t.Context(), s.ID, false)
			require.NoError(t, err)
		}
		_, err = fixture.store.CreateGroupSlipSchedule(
			t.Context(), fixture.second.ID, "Thursday Night", db.SlateScopeThursday, 2,
		)
		require.NoError(t, err)
		_, err = fixture.store.CreateGroupSlipSchedule(
			t.Context(), fixture.second.ID, "Sunday Main", db.SlateScopeSundayMain, 2,
		)
		require.NoError(t, err)
		_, err = fixture.store.CreateGroupSlipSchedule(
			t.Context(), fixture.second.ID, "Playoff Weekend", db.SlateScopeWeekend, 2,
		)
		require.NoError(t, err)

		recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
		require.Equal(t, http.StatusOK, recorder.Code)
		body := html.UnescapeString(recorder.Body.String())

		assert.Contains(t, body, "Sunday Main")
		assert.Contains(t, body, "Playoff Weekend")
		assert.NotContains(t, body, `class="slip-card-title">Thursday Night`)

		createdSlips, err := fixture.store.SlipsForWeek(t.Context(), fixture.second.ID, fixture.week.ID)
		require.NoError(t, err)
		require.Len(t, createdSlips, 2)
	})

	t.Run("completed week skips auto-creating dead slips", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		now := time.Date(2026, 11, 10, 17, 0, 0, 0, time.UTC) // Tuesday noon ET
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		sunKick := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
		monKick := time.Date(2026, 11, 10, 1, 15, 0, 0, time.UTC)
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401900010",
			WeekID:     fixture.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "BUF",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Buffalo Bills",
			HomeESPNID: "12",
			AwayESPNID: "2",
			Kickoff:    sunKick,
			Status:     db.GameFinal,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
		_, err = fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401900011",
			WeekID:     fixture.week.ID,
			HomeTeam:   "DAL",
			AwayTeam:   "PHI",
			HomeName:   "Dallas Cowboys",
			AwayName:   "Philadelphia Eagles",
			HomeESPNID: "6",
			AwayESPNID: "21",
			Kickoff:    monKick,
			Status:     db.GameFinal,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
		require.Equal(t, http.StatusOK, recorder.Code)
		body := html.UnescapeString(recorder.Body.String())

		assert.Contains(t, body, "No active slip right now")
		assert.Contains(t, body, "No upcoming games are loaded yet.")
		assert.Contains(t, body, "+ Start a slip")
		createdSlips, err := fixture.store.SlipsForWeek(t.Context(), fixture.second.ID, fixture.week.ID)
		require.NoError(t, err)
		assert.Empty(t, createdSlips)
	})
}

func TestGroupWeekRendersQuietStateWithRecentSlipsAndRecord(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	fixture.clock = func() time.Time { return now }
	fixture.handler = fixture.build()

	_, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         "401900099",
		WeekID:     fixture.week.ID,
		HomeTeam:   "KC",
		AwayTeam:   "BUF",
		HomeName:   "Kansas City Chiefs",
		AwayName:   "Buffalo Bills",
		HomeESPNID: "12",
		AwayESPNID: "2",
		Kickoff:    now.Add(72 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  now,
	})
	require.NoError(t, err)

	schedules, err := fixture.store.GroupSlipSchedules(t.Context(), fixture.second.ID)
	require.NoError(t, err)
	for _, s := range schedules {
		_, err := fixture.store.SetGroupSlipScheduleActive(t.Context(), s.ID, false)
		require.NoError(t, err)
	}

	gradedSlip, err := fixture.store.CreateSlip(
		t.Context(), fixture.second.ID, fixture.week.ID, nil, "Completed Week 9", db.SlateScopeSundayMain, 2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetSlipGrade(t.Context(), gradedSlip.ID, parlay.Won, db.SlipGraded))

	recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
	require.Equal(t, http.StatusOK, recorder.Code)
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "No active slip right now")
	assert.Contains(t, body, "Next up: Week 9.")
	assert.Contains(t, body, "+ Build a slip")
	assert.Contains(t, body, fmt.Sprintf(`/slips/draft?week=%d`, fixture.week.ID))
	assert.NotContains(t, body, "Custom / recurring", "solo schedule links moved to /groups")
	assert.NotContains(t, body, "Completed Week 9", "graded slips live in the Record Book, not /week")
	assert.NotContains(t, body, `data-match-log="recent"`)
	assert.Contains(t, body, "1-0")
	assert.Contains(t, body, "W1")
	assert.Contains(t, body, ">Lake House</span>", "the top bar shows the group the page acts in")
	assert.Contains(t, body, fmt.Sprintf(`href="/groups/%d/week"`, fixture.second.ID))
	assert.Equal(t, []int64{fixture.second.ID}, fixture.selections)
}

func TestGroupWeekQuietStateWithoutAWeekSaysSo(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixtureWithWeek(t, false)

	recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
	require.Equal(t, http.StatusOK, recorder.Code)
	body := html.UnescapeString(recorder.Body.String())

	assert.Contains(t, body, "No active slip right now")
	assert.Contains(t, body, "No upcoming games are loaded yet.")
	assert.Contains(t, body, "+ Start a slip")
	assert.Contains(t, body, `href="/slips/new"`)
	assert.Contains(t, body, "0-0")
	assert.Equal(t, 1, strings.Count(body, `href="/record?season=`),
		"the Club strip links to Record Book before any slips settle")
	assert.NotContains(t, body, "No finished slips yet.")
	assert.NotContains(t, body, "Recent slips")
	assert.NotContains(t, body, "Recurring schedules")
	assert.NotContains(t, body, ">Members</h2>")
	assert.Contains(t, body, "1 member · invite & schedules")
	assert.Contains(t, body, `href="/groups"`)
}

func TestGroupWeekRefusesANonMember(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	stranger, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	other, err := fixture.store.Create(t.Context(), stranger.ID, "Strangers")
	require.NoError(t, err)

	recorder := fixture.get(t, fmt.Sprintf("/groups/%d/week", other.ID))
	assert.Equal(t, http.StatusNotFound, recorder.Code)
	assert.Empty(t, fixture.selections, "a refused group is never made active")
}

func TestOpeningASlipFromAnotherGroupSwitchesTheActiveGroup(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	scheds, err := fixture.store.GroupSlipSchedules(t.Context(), fixture.second.ID)
	require.NoError(t, err)
	var sID *int64
	if len(scheds) > 0 {
		sID = &scheds[0].ID
	}
	created, err := fixture.store.CreateSlip(
		t.Context(), fixture.second.ID, fixture.week.ID, sID, "Lake House Week 9", db.SlateScopeSundayMain, 2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)

	recorder := fixture.get(t, fmt.Sprintf("/slips/%d", created.ID))
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()

	assert.Contains(t, body, "Lake House Week 9")
	assert.Equal(t, []int64{fixture.second.ID}, fixture.selections)
	assert.Contains(t, body, fmt.Sprintf(`href="/groups/%d/week"`, fixture.second.ID))
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d/pick"`, created.ID), "the hub keeps the pick board reachable")
}

func TestOpeningASlipOutsideEveryGroupIs404(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	stranger, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	other, err := fixture.store.Create(t.Context(), stranger.ID, "Strangers")
	require.NoError(t, err)
	created, err := fixture.store.CreateSlip(
		t.Context(), other.ID, fixture.week.ID, nil, "Strangers Week 9", db.SlateScopeSundayMain, 2,
		[]int64{stranger.ID},
	)
	require.NoError(t, err)

	recorder := fixture.get(t, fmt.Sprintf("/slips/%d", created.ID))
	assert.Equal(t, http.StatusNotFound, recorder.Code)
	assert.Empty(t, fixture.selections, "a slip outside every group switches nothing")
}

func TestHubKeepsTheThreeTabBar(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	groupSlips, err := fixture.store.SlipsForWeek(t.Context(), fixture.first.ID, fixture.week.ID)
	require.NoError(t, err)
	require.NotEmpty(t, groupSlips)

	recorder := fixture.get(t, fmt.Sprintf("/slips/%d", groupSlips[0].ID))
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()

	for _, label := range []string{"Week", "Live", "Build"} {
		assert.Contains(t, body, ">"+label+"</a")
	}
	assert.Contains(t, body, fmt.Sprintf(`href="/groups/%d/week"`, fixture.first.ID))
	assert.Equal(t, 1, strings.Count(body, `aria-current="page"`))
}

func TestHomeGroupSummaryPrioritizesActionableSlips(t *testing.T) {
	t.Parallel()

	t.Run("open Sunday slip beats newer graded Thanksgiving slip", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		// fixture.first already has an open Sunday slip (2 legs per member -> "Pick 2 more").
		thuSlip, err := fixture.store.CreateSlip(
			t.Context(), fixture.first.ID, fixture.week.ID, nil, "Thanksgiving", db.SlateScopeThursday, 1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetSlipGrade(t.Context(), thuSlip.ID, parlay.Won, db.SlipGraded))

		recorder := fixture.get(t, "/")
		require.Equal(t, http.StatusOK, recorder.Code)
		body := recorder.Body.String()

		assert.Contains(t, body, "Pick 2 more")
		assert.NotContains(t, body, "Won")
	})

	t.Run("earlier upcoming deadline breaks ties among actionable slips", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		thuKick := time.Date(2026, 11, 26, 17, 30, 0, 0, time.UTC)
		sunKick := time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401873101",
			WeekID:     fixture.week.ID,
			HomeTeam:   "DET",
			AwayTeam:   "GB",
			HomeName:   "Detroit Lions",
			AwayName:   "Green Bay Packers",
			HomeESPNID: "8",
			AwayESPNID: "9",
			Kickoff:    thuKick,
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
		_, err = fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401873102",
			WeekID:     fixture.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "BUF",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Buffalo Bills",
			HomeESPNID: "12",
			AwayESPNID: "2",
			Kickoff:    sunKick,
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		// fixture.first already has Sunday (2 legs -> "Pick 2 more"). Add a 1-leg Thursday slip ("Pick 1 more").
		_, err = fixture.store.CreateSlip(
			t.Context(), fixture.first.ID, fixture.week.ID, nil, "Thanksgiving", db.SlateScopeThursday, 1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)

		recorder := fixture.get(t, "/")
		require.Equal(t, http.StatusOK, recorder.Code)
		body := recorder.Body.String()

		assert.Contains(t, body, "Pick 1 more")
		assert.NotContains(t, body, "Pick 2 more")
	})

	t.Run("actionable Sunday slip beats locked Thursday slip", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		thuKick := time.Date(2026, 11, 26, 17, 30, 0, 0, time.UTC)
		sunKick := time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401873201",
			WeekID:     fixture.week.ID,
			HomeTeam:   "DET",
			AwayTeam:   "GB",
			HomeName:   "Detroit Lions",
			AwayName:   "Green Bay Packers",
			HomeESPNID: "8",
			AwayESPNID: "9",
			Kickoff:    thuKick,
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)
		_, err = fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401873202",
			WeekID:     fixture.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "BUF",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Buffalo Bills",
			HomeESPNID: "12",
			AwayESPNID: "2",
			Kickoff:    sunKick,
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		thuSlip, err := fixture.store.CreateSlip(
			t.Context(), fixture.first.ID, fixture.week.ID, nil, "Thanksgiving", db.SlateScopeThursday, 1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), thuSlip.ID, db.SlipLocked))

		recorder := fixture.get(t, "/")
		require.Equal(t, http.StatusOK, recorder.Code)
		body := recorder.Body.String()

		assert.Contains(t, body, "Pick 2 more")
		assert.NotContains(t, body, "Ready to place")
	})

	t.Run("waiting or export beats closed which beats done", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		now := time.Date(2026, 11, 29, 23, 0, 0, 0, time.UTC)
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		sunKick := time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)
		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401873301",
			WeekID:     fixture.week.ID,
			HomeTeam:   "KC",
			AwayTeam:   "BUF",
			HomeName:   "Kansas City Chiefs",
			AwayName:   "Buffalo Bills",
			HomeESPNID: "12",
			AwayESPNID: "2",
			Kickoff:    sunKick,
			Status:     db.GameFinal,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		// fixture.first has Sunday slip with all Sunday games kicked off -> StepClosed ("Picks are closed").
		// Add a newer graded slip -> StepDone ("Won"). Closed should beat Done.
		doneSlip, err := fixture.store.CreateSlip(
			t.Context(), fixture.first.ID, fixture.week.ID, nil, "Thursday Done", db.SlateScopeThursday, 1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetSlipGrade(t.Context(), doneSlip.ID, parlay.Won, db.SlipGraded))

		recorder := fixture.get(t, "/")
		require.Equal(t, http.StatusOK, recorder.Code)
		body := recorder.Body.String()
		assert.Contains(t, body, "Picks are closed")
		assert.NotContains(t, body, "Won")

		// Add a locked slip -> StepExport ("Ready to place"). Export should beat Closed and Done.
		exportSlip, err := fixture.store.CreateSlip(
			t.Context(), fixture.first.ID, fixture.week.ID, nil, "Sunday Export", db.SlateScopeSundayMain, 1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), exportSlip.ID, db.SlipLocked))

		recorder = fixture.get(t, "/")
		require.Equal(t, http.StatusOK, recorder.Code)
		body = recorder.Body.String()
		assert.Contains(t, body, "Ready to place")
		assert.NotContains(t, body, "Picks are closed")
	})
}

func TestGroupWeekSpotlightLiveProgress(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 19, 30, 0, 0, time.UTC)

	setupGroupWeekSlip := func(t *testing.T, gameStatus db.GameStatus, legResult parlay.Result) string {
		t.Helper()
		fixture := newLandingFixture(t)
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		liveGame := db.Game{
			ID:         "401873401",
			WeekID:     fixture.week.ID,
			HomeTeam:   "BUF",
			AwayTeam:   "KC",
			HomeName:   "Buffalo Bills",
			AwayName:   "Kansas City Chiefs",
			HomeESPNID: "2",
			AwayESPNID: "12",
			Kickoff:    now.Add(-90 * time.Minute),
			Status:     gameStatus,
			UpdatedAt:  now,
		}
		if gameStatus == db.GameLive {
			liveGame.HomeScore = new(24)
			liveGame.AwayScore = new(17)
			liveGame.Period = new(3)
			liveGame.Clock = new("6:15")
		}
		_, err := fixture.store.UpsertGame(t.Context(), liveGame)
		require.NoError(t, err)

		_, err = fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401873402",
			WeekID:     fixture.week.ID,
			HomeTeam:   "DAL",
			AwayTeam:   "PHI",
			HomeName:   "Dallas Cowboys",
			AwayName:   "Philadelphia Eagles",
			HomeESPNID: "6",
			AwayESPNID: "21",
			Kickoff:    now.Add(2 * time.Hour),
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		slip, err := fixture.store.CreateSlip(
			t.Context(),
			fixture.second.ID,
			fixture.week.ID,
			nil,
			"Sunday Spotlight",
			db.SlateScopeSundayMain,
			2,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)

		leg1, err := fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     slip.ID,
			UserID:     fixture.user.ID,
			GameID:     new(liveGame.ID),
			MarketType: "SPREAD",
			Selection:  "BUF -3.5",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Line:       new(-3.5),
			Odds:       -110,
		})
		require.NoError(t, err)
		if legResult != parlay.Pending {
			require.NoError(t, fixture.store.SetLegResult(t.Context(), leg1.ID, legResult, "manual"))
		}

		_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     slip.ID,
			UserID:     fixture.user.ID,
			GameID:     new("401873402"),
			MarketType: "ML",
			Selection:  "DAL ML",
			Team:       new("DAL"),
			Side:       new("TEAM"),
			Odds:       +120,
		})
		require.NoError(t, err)

		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), slip.ID, db.SlipLocked))

		rec := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
		require.Equal(t, http.StatusOK, rec.Code)
		return html.UnescapeString(rec.Body.String())
	}

	t.Run("scheduled slip hides live progress bar", func(t *testing.T) {
		t.Parallel()
		body := setupGroupWeekSlip(t, db.GameScheduled, parlay.Pending)
		assert.Contains(t, body, "Sunday Spotlight")
		assert.NotContains(t, body, "data-spotlight-live-progress")
	})

	t.Run("live slip renders compact single-row progress bar and phone-width classes", func(t *testing.T) {
		t.Parallel()
		body := setupGroupWeekSlip(t, db.GameLive, parlay.Pending)
		assert.Contains(t, body, "data-spotlight-live-progress")
		assert.Contains(t, body, `data-live-state="LIVE"`)
		assert.Contains(t, body, `role="progressbar"`)
		assert.Contains(t, body, `aria-label="Live parlay progress"`)
		assert.Contains(t, body, "0/2 hit · 1 live")
		assert.Contains(t, body, "Live ")
		assert.Contains(t, body, "min-w-0")
		assert.Contains(t, body, "ui-identity-wrap text-surface-ink-muted")
		assert.Contains(t, body, "shrink-0 font-semibold tabular-nums")
		assert.Contains(t, body, "h-1 w-full overflow-hidden rounded-full")
	})

	t.Run("busted slip renders danger bar and 0% live chance", func(t *testing.T) {
		t.Parallel()
		body := setupGroupWeekSlip(t, db.GameLive, parlay.Lost)
		assert.Contains(t, body, `data-live-state="BUSTED"`)
		assert.Contains(t, body, "Live 0%")
		assert.Contains(t, body, "bg-danger")
	})

	t.Run("cashed slip renders positive bar and 100% live chance", func(t *testing.T) {
		t.Parallel()
		fixture := newLandingFixture(t)
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		_, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:         "401873499",
			WeekID:     fixture.week.ID,
			HomeTeam:   "DAL",
			AwayTeam:   "PHI",
			HomeName:   "Dallas Cowboys",
			AwayName:   "Philadelphia Eagles",
			HomeESPNID: "6",
			AwayESPNID: "21",
			Kickoff:    now.Add(2 * time.Hour),
			Status:     db.GameScheduled,
			UpdatedAt:  now,
		})
		require.NoError(t, err)

		slip, err := fixture.store.CreateSlip(
			t.Context(),
			fixture.second.ID,
			fixture.week.ID,
			nil,
			"Cashed Spotlight",
			db.SlateScopeSundayMain,
			1,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)

		leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     slip.ID,
			UserID:     fixture.user.ID,
			GameID:     new("401873499"),
			MarketType: "ML",
			Selection:  "DAL ML",
			Team:       new("DAL"),
			Side:       new("TEAM"),
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetLegResult(t.Context(), leg.ID, parlay.Won, "manual"))
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), slip.ID, db.SlipLocked))

		rec := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.second.ID))
		require.Equal(t, http.StatusOK, rec.Code)
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, `data-live-state="CASHED"`)
		assert.Contains(t, body, "Live 100%")
		assert.Contains(t, body, "bg-positive")
	})
}

func TestGroupWeekShowsPickEmSummaryCard(t *testing.T) {
	t.Parallel()

	t.Run("omitted when no games exist", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		rec := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.first.ID))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), "data-pickem-summary")
	})

	t.Run("shows prompt, partial count, and complete count for viewer only", func(t *testing.T) {
		t.Parallel()

		fixture := newLandingFixture(t)
		now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
		fixture.clock = func() time.Time { return now }
		fixture.handler = fixture.build()

		other, err := fixture.store.CreateUserWithIdentity(
			t.Context(), "Ben", "ben@example.com", "google-ben", "")
		require.NoError(t, err)
		_, err = fixture.store.JoinByToken(t.Context(), other.ID, fixture.first.InviteToken)
		require.NoError(t, err)

		for _, g := range []db.Game{
			{
				ID:         "401875001",
				WeekID:     fixture.week.ID,
				HomeTeam:   "KC",
				AwayTeam:   "BUF",
				HomeName:   "Kansas City Chiefs",
				AwayName:   "Buffalo Bills",
				HomeESPNID: "12",
				AwayESPNID: "2",
				Kickoff:    now.Add(24 * time.Hour),
				Status:     db.GameScheduled,
				UpdatedAt:  now,
			},
			{
				ID:         "401875002",
				WeekID:     fixture.week.ID,
				HomeTeam:   "DAL",
				AwayTeam:   "PHI",
				HomeName:   "Dallas Cowboys",
				AwayName:   "Philadelphia Eagles",
				HomeESPNID: "6",
				AwayESPNID: "21",
				Kickoff:    now.Add(48 * time.Hour),
				Status:     db.GameScheduled,
				UpdatedAt:  now,
			},
		} {
			_, err := fixture.store.UpsertGame(t.Context(), g)
			require.NoError(t, err)
		}

		// Another member's pick must not count toward the viewer's progress.
		_, err = fixture.store.UpsertPickEmPick(
			t.Context(), fixture.first.ID, fixture.week.ID, "401875001", other.ID, "KC", now)
		require.NoError(t, err)

		rec := fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.first.ID))
		require.Equal(t, http.StatusOK, rec.Code)
		body := html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, "data-pickem-summary")
		assert.Contains(t, body, "Make your Week 9 picks")
		assert.Contains(t, body, "Pick games")
		assert.Contains(t, body, fmt.Sprintf(`href="/pickem?week=%d"`, fixture.week.ID))

		// One pick by the viewer.
		_, err = fixture.store.UpsertPickEmPick(
			t.Context(), fixture.first.ID, fixture.week.ID, "401875001", fixture.user.ID, "BUF", now)
		require.NoError(t, err)

		rec = fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.first.ID))
		require.Equal(t, http.StatusOK, rec.Code)
		body = html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, "1 of 2 picked")
		assert.Contains(t, body, "Finish picks")

		// Both games picked by the viewer.
		_, err = fixture.store.UpsertPickEmPick(
			t.Context(), fixture.first.ID, fixture.week.ID, "401875002", fixture.user.ID, "PHI", now)
		require.NoError(t, err)

		rec = fixture.get(t, fmt.Sprintf("/groups/%d/week", fixture.first.ID))
		require.Equal(t, http.StatusOK, rec.Code)
		body = html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, "2 of 2 picked")
		assert.Contains(t, body, "View picks")
	})
}
