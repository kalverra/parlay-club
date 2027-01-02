package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func seedUpcomingDraftGames(t *testing.T, fixture *slipFixture, kickoff time.Time) []db.Game {
	t.Helper()
	games := []db.Game{
		{
			ID:       "draft-g1",
			WeekID:   fixture.week.ID,
			Kickoff:  kickoff,
			HomeTeam: "KC",
			AwayTeam: "BUF",
			Status:   "SCHEDULED",
		},
		{
			ID:       "draft-g2",
			WeekID:   fixture.week.ID,
			Kickoff:  kickoff.Add(time.Hour),
			HomeTeam: "PHI",
			AwayTeam: "DAL",
			Status:   "SCHEDULED",
		},
		{
			ID:       "draft-g3",
			WeekID:   fixture.week.ID,
			Kickoff:  kickoff.Add(2 * time.Hour),
			HomeTeam: "SF",
			AwayTeam: "SEA",
			Status:   "SCHEDULED",
		},
	}
	for i, g := range games {
		saved, err := fixture.store.UpsertGame(t.Context(), g)
		require.NoError(t, err)
		games[i] = saved
	}
	return games
}

func TestStartDraftSlipWorksInSoloAndSharedGroups(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	// Solo group redirects to a lazily created draft pick board.
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/draft?week=%d", fixture.week.ID),
		nil,
	)
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusSeeOther, rec.Code)

	draft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), rec.Header().Get("Location"))

	// Repeating GET /slips/draft reuses the same draft.
	recAgain := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recAgain,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/draft", nil),
	)
	require.Equal(t, http.StatusSeeOther, recAgain.Code)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), recAgain.Header().Get("Location"))

	// Visiting GET /slips/{draftID} redirects to its pick board.
	recHub := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recHub,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", draft.ID), nil),
	)
	require.Equal(t, http.StatusSeeOther, recHub.Code)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), recHub.Header().Get("Location"))

	// A shared group still starts and reuses a private draft per person.
	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	members, err := fixture.store.GroupMembers(t.Context(), fixture.group.ID)
	require.NoError(t, err)
	require.Len(t, members, 2)

	recShared := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recShared,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/draft", nil),
	)
	require.Equal(t, http.StatusSeeOther, recShared.Code)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), recShared.Header().Get("Location"))

	fixture.as(bob)
	recBob := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recBob,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/draft", nil),
	)
	require.Equal(t, http.StatusSeeOther, recBob.Code)
	bobDraft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, bob.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.NotEqual(t, draft.ID, bobDraft.ID)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", bobDraft.ID), recBob.Header().Get("Location"))
}

func TestSharedGroupDraftRoutesCapKickoffAndHub(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.DeleteSlip(t.Context(), fixture.slip.ID))

	weekURL := fmt.Sprintf("/groups/%d/week", fixture.group.ID)
	getPage := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return rec
	}

	// The shared group's hub offers the draft entry even with no draft yet.
	recWeek := getPage(weekURL)
	require.Equal(t, http.StatusOK, recWeek.Code)
	body := recWeek.Body.String()
	assert.Contains(t, body, "+ Build a slip")
	assert.Contains(t, body, fmt.Sprintf("/slips/draft?week=%d", fixture.week.ID))
	assert.NotContains(t, body, "Draft in progress")

	// GET /slips/draft creates Ada's private draft in the shared group.
	recStart := getPage(fmt.Sprintf("/slips/draft?week=%d", fixture.week.ID))
	require.Equal(t, http.StatusSeeOther, recStart.Code)
	adaDraft, found, err := fixture.store.DraftSlipForWeek(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		fixture.user.ID,
	)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", adaDraft.ID), recStart.Header().Get("Location"))

	// Adding to the existing draft honors return=.
	recLeg := postForm(t, fixture.handler, "/slips/draft/legs", url.Values{
		"game_id":     {games[0].ID},
		"market_type": {"ML"},
		"team":        {"KC"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
		"return":      {weekURL},
	})
	require.Equal(t, http.StatusOK, recLeg.Code, recLeg.Body.String())
	assert.Equal(t, weekURL, recLeg.Header().Get("Hx-Redirect"))
	adaLegs, err := fixture.store.LegsForSlip(t.Context(), adaDraft.ID)
	require.NoError(t, err)
	require.Len(t, adaLegs, 1)

	// Ada sees the Draft in progress card on the shared group's hub.
	recAdaWeek := getPage(weekURL)
	require.Equal(t, http.StatusOK, recAdaWeek.Code)
	adaBody := recAdaWeek.Body.String()
	assert.Contains(t, adaBody, "+ Build a slip")
	assert.Contains(t, adaBody, "Draft in progress")
	assert.Contains(t, adaBody, "Resume draft")
	assert.Contains(t, adaBody, fmt.Sprintf("/slips/%d/pick", adaDraft.ID))
	assert.Contains(t, adaBody, "1 pick")

	// Bob is in the same group but does not see Ada's draft card.
	fixture.as(bob)
	recBobWeek := getPage(weekURL)
	require.Equal(t, http.StatusOK, recBobWeek.Code)
	bobWeekBody := recBobWeek.Body.String()
	assert.Contains(t, bobWeekBody, "+ Build a slip")
	assert.NotContains(t, bobWeekBody, "Draft in progress")
	assert.NotContains(t, bobWeekBody, fmt.Sprintf("/slips/%d/pick", adaDraft.ID))

	// Bob's first add creates his own draft and lands on its pick board.
	recBobLeg := postForm(t, fixture.handler, "/slips/draft/legs", url.Values{
		"game_id":     {games[1].ID},
		"market_type": {"ML"},
		"team":        {"PHI"},
		"side":        {"TEAM"},
		"odds":        {"-120"},
		"return":      {weekURL},
	})
	require.Equal(t, http.StatusOK, recBobLeg.Code, recBobLeg.Body.String())
	bobDraft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, bob.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.NotEqual(t, adaDraft.ID, bobDraft.ID)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", bobDraft.ID), recBobLeg.Header().Get("Hx-Redirect"))

	// Bob's second add reuses his draft and honors return=.
	recBobLeg2 := postForm(t, fixture.handler, "/slips/draft/legs", url.Values{
		"game_id":     {games[2].ID},
		"market_type": {"ML"},
		"team":        {"SF"},
		"side":        {"TEAM"},
		"odds":        {"-130"},
		"return":      {weekURL},
	})
	require.Equal(t, http.StatusOK, recBobLeg2.Code, recBobLeg2.Body.String())
	assert.Equal(t, weekURL, recBobLeg2.Header().Get("Hx-Redirect"))
	bobLegs, err := fixture.store.LegsForSlip(t.Context(), bobDraft.ID)
	require.NoError(t, err)
	require.Len(t, bobLegs, 2)

	// Bob now sees his own draft card, never Ada's.
	recBobWeek2 := getPage(weekURL)
	require.Equal(t, http.StatusOK, recBobWeek2.Code)
	bobBody := recBobWeek2.Body.String()
	assert.Contains(t, bobBody, "Draft in progress")
	assert.Contains(t, bobBody, fmt.Sprintf("/slips/%d/pick", bobDraft.ID))
	assert.NotContains(t, bobBody, fmt.Sprintf("/slips/%d/pick", adaDraft.ID))

	// Batch adds work in the shared group, honoring from=build and return=.
	fixture.as(fixture.user)
	recBatch := postForm(t, fixture.handler, "/slips/draft/legs/batch", url.Values{
		"from":                 {"build"},
		"legs[0][game_id]":     {games[1].ID},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"PHI"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"-120"},
		"legs[1][game_id]":     {games[2].ID},
		"legs[1][market_type]": {"ML"},
		"legs[1][team]":        {"SF"},
		"legs[1][side]":        {"TEAM"},
		"legs[1][odds]":        {"-130"},
	})
	require.Equal(t, http.StatusOK, recBatch.Code, recBatch.Body.String())
	assert.Equal(t, fmt.Sprintf("/build?slip_id=%d", adaDraft.ID), recBatch.Header().Get("Hx-Redirect"))
	adaLegs, err = fixture.store.LegsForSlip(t.Context(), adaDraft.ID)
	require.NoError(t, err)
	require.Len(t, adaLegs, 3)

	recBatchReturn := postForm(t, fixture.handler, "/slips/draft/legs/batch", url.Values{
		"legs[0][game_id]":     {games[0].ID},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"100"},
		"return":               {weekURL},
	})
	require.Equal(t, http.StatusOK, recBatchReturn.Code, recBatchReturn.Body.String())
	assert.Equal(t, weekURL, recBatchReturn.Header().Get("Hx-Redirect"))
	adaLegs, err = fixture.store.LegsForSlip(t.Context(), adaDraft.ID)
	require.NoError(t, err)
	require.Len(t, adaLegs, 4)

	// Fill Ada's draft to the 20-leg cap, then both draft add routes refuse.
	svc := slips.New(fixture.store, fixture.hub, func() time.Time { return now })
	for i := len(adaLegs) + 1; i <= slips.MaxDraftLegs; i++ {
		selection := fmt.Sprintf("Fill %d", i)
		_, err = svc.AddLeg(t.Context(), fixture.user.ID, db.Leg{
			SlipID:     adaDraft.ID,
			GameID:     &games[0].ID,
			MarketType: "OTHER",
			Selection:  selection,
			Odds:       -110,
		})
		require.NoError(t, err)
	}
	recCap := postForm(t, fixture.handler, "/slips/draft/legs", url.Values{
		"game_id":     {games[1].ID},
		"market_type": {"ML"},
		"team":        {"DAL"},
		"side":        {"TEAM"},
		"odds":        {"150"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recCap.Code)
	assert.Contains(t, recCap.Body.String(), slips.ErrLegLimit.Error())

	recCapBatch := postForm(t, fixture.handler, "/slips/draft/legs/batch", url.Values{
		"legs[0][game_id]":     {games[2].ID},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"SEA"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"140"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recCapBatch.Code)
	assert.Contains(t, recCapBatch.Body.String(), slips.ErrLegLimit.Error())

	// A kicked-off game is still refused by both add routes.
	kicked, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:       "draft-kicked",
		WeekID:   fixture.week.ID,
		Kickoff:  now.Add(-time.Hour),
		HomeTeam: "NYG",
		AwayTeam: "WAS",
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	fixture.as(bob)
	recKicked := postForm(t, fixture.handler, "/slips/draft/legs", url.Values{
		"game_id":     {kicked.ID},
		"market_type": {"ML"},
		"team":        {"NYG"},
		"side":        {"TEAM"},
		"odds":        {"-110"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recKicked.Code)
	assert.Contains(t, recKicked.Body.String(), slips.ErrKickoffLocked.Error())

	recKickedBatch := postForm(t, fixture.handler, "/slips/draft/legs/batch", url.Values{
		"legs[0][game_id]":     {kicked.ID},
		"legs[0][market_type]": {"ML"},
		"legs[0][team]":        {"WAS"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][odds]":        {"-110"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, recKickedBatch.Code)
	assert.Contains(t, recKickedBatch.Body.String(), slips.ErrKickoffLocked.Error())
	bobLegs, err = fixture.store.LegsForSlip(t.Context(), bobDraft.ID)
	require.NoError(t, err)
	assert.Len(t, bobLegs, 2)
}

func TestDraftPickBoardTrayAndCommitFlow(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)

	// Empty pick board shows draft header, badge, empty dock bar, and back link to week.
	recBoard := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recBoard,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recBoard.Code)
	boardBody := recBoard.Body.String()
	assert.Contains(t, boardBody, "Build a slip")
	assert.Contains(t, boardBody, "data-draft-badge")
	assert.Contains(t, boardBody, `class="ui-dock-empty"`)
	assert.Contains(t, boardBody, "Tap a line to start")
	assert.Contains(t, boardBody, fmt.Sprintf("/groups/%d/week", fixture.group.ID))

	// Empty draft tray hides "Clear all selections".
	recEmptyTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recEmptyTray,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recEmptyTray.Code)
	assert.NotContains(t, recEmptyTray.Body.String(), `data-track="discard-draft"`)
	assert.NotContains(t, recEmptyTray.Body.String(), "Clear all selections")

	// Committing an empty draft returns 422 with inline error in #pick-tray.
	emptyForm := url.Values{"name": {"Empty Draft"}}
	reqEmpty := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/commit", draft.ID),
		strings.NewReader(emptyForm.Encode()),
	)
	reqEmpty.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqEmpty.Header.Set("Hx-Request", "true")
	recEmpty := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recEmpty, reqEmpty)
	require.Equal(t, http.StatusUnprocessableEntity, recEmpty.Code)
	assert.Contains(t, recEmpty.Body.String(), "data-draft-error")
	assert.Contains(t, recEmpty.Body.String(), slips.ErrDraftEmpty.Error())

	// Add 6 legs across 3 games without hitting the 5-leg cap.
	str := func(s string) *string { return &s }
	picks := []db.Leg{
		{
			SlipID:     draft.ID,
			GameID:     &games[0].ID,
			MarketType: "SPREAD",
			Team:       str("KC"),
			Side:       str("HOME"),
			Odds:       -110,
			Selection:  "KC -3.5",
		},
		{
			SlipID:     draft.ID,
			GameID:     &games[0].ID,
			MarketType: "TOTAL",
			Side:       str("OVER"),
			Odds:       -110,
			Selection:  "Over 47.5",
		},
		{
			SlipID:     draft.ID,
			GameID:     &games[1].ID,
			MarketType: "SPREAD",
			Team:       str("PHI"),
			Side:       str("HOME"),
			Odds:       -110,
			Selection:  "PHI -2.5",
		},
		{
			SlipID:     draft.ID,
			GameID:     &games[1].ID,
			MarketType: "TOTAL",
			Side:       str("UNDER"),
			Odds:       -110,
			Selection:  "Under 44.5",
		},
		{
			SlipID:     draft.ID,
			GameID:     &games[2].ID,
			MarketType: "MONEYLINE",
			Team:       str("SF"),
			Side:       str("HOME"),
			Odds:       -140,
			Selection:  "SF ML",
		},
		{
			SlipID:     draft.ID,
			GameID:     &games[2].ID,
			MarketType: "TOTAL",
			Side:       str("OVER"),
			Odds:       -110,
			Selection:  "Over 42.5",
		},
	}
	svc := slips.New(fixture.store, fixture.hub, func() time.Time { return now })
	for _, leg := range picks {
		_, err := svc.AddLeg(t.Context(), fixture.user.ID, leg)
		require.NoError(t, err)
	}

	// Dock shows six tiles, the stub's odds and chance, and $10 profits preview.
	recDock := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recDock,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recDock.Code)
	dockBody := recDock.Body.String()
	assert.Equal(t, 6, strings.Count(dockBody, `data-dock-tile="`))
	assert.Contains(t, dockBody, `class="ui-dock-tiles no-scrollbar"`)
	assert.Contains(t, dockBody, `class="ui-dock-stub"`)
	assert.NotContains(t, dockBody, `data-dock-overflow`)
	assert.Contains(t, dockBody, "6 legs picked")
	assert.NotContains(t, dockBody, "Make slip")
	assert.Contains(t, dockBody, "$10 profits $")

	// Tray shows six disclosure rows, prefilled default name ("Week 9 #2" since fixture.slip is "Week 9"), and controls.
	recTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recTray,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recTray.Code)
	trayBody := recTray.Body.String()
	assert.Contains(t, trayBody, "ui-ticket-rows")
	assert.Equal(t, 6, strings.Count(trayBody, "data-leg-row"))
	assert.Contains(t, trayBody, "ui-leg-row")
	assert.Contains(t, trayBody, "data-tray-progress")
	assert.Contains(t, trayBody, "6 picks")
	assert.Contains(t, trayBody, `ui-leg-name--nowrap">Total 44.5</span>`,
		"game total rows keep Total and the number together on one line")
	assert.NotContains(t, trayBody, ">Your picks<")
	assert.Contains(t, trayBody, `value="Week 9 #2"`)
	assert.Contains(t, trayBody, `data-track="commit-draft-lock"`)
	assert.NotContains(t, trayBody, `data-track="commit-draft"`)
	assert.Contains(t, trayBody, ">Save slip</button>")
	assert.Equal(t, 1, strings.Count(trayBody, `name="lock"`))
	assert.Contains(t, trayBody, `value="1"`)
	assert.Contains(t, trayBody, "Saving locks the picks. You can reopen to edit later.")
	assert.NotContains(t, trayBody, "Save open")
	assert.NotContains(t, trayBody, "Save &amp; lock")
	assert.Contains(t, trayBody, `data-track="discard-draft"`)
	assert.Contains(t, trayBody, ">Clear all selections</button>")
	assert.NotContains(t, trayBody, ">Clear draft</button>")

	// Duplicate name returns 422 inline in #pick-tray preserving entered name.
	dupForm := url.Values{"name": {fixture.slip.Name}}
	reqDup := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/commit", draft.ID),
		strings.NewReader(dupForm.Encode()),
	)
	reqDup.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqDup.Header.Set("Hx-Request", "true")
	recDup := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recDup, reqDup)
	require.Equal(t, http.StatusUnprocessableEntity, recDup.Code)
	assert.Contains(t, recDup.Body.String(), db.ErrSlipNameTaken.Error())
	assert.Contains(t, recDup.Body.String(), fmt.Sprintf(`value="%s"`, fixture.slip.Name))

	// Commit without a lock field still redirects via HX-Redirect and stores LOCKED with custom 3-game scope and 6 legs.
	commitForm := url.Values{"name": {"Six Leg Bomb"}}
	reqCommit := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/commit", draft.ID),
		strings.NewReader(commitForm.Encode()),
	)
	reqCommit.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqCommit.Header.Set("Hx-Request", "true")
	recCommit := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recCommit, reqCommit)
	require.Equal(t, http.StatusOK, recCommit.Code)
	assert.Equal(t, fmt.Sprintf("/slips/%d", draft.ID), recCommit.Header().Get("Hx-Redirect"))

	committed, err := fixture.store.SlipByID(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, committed.Status)
	assert.Equal(t, "Six Leg Bomb", committed.Name)
	assert.Equal(t, 6, committed.LegsPerMember)
	assert.Equal(t, db.SlateScopeCustom, committed.SlateScope)
	assert.Equal(t, []string{"draft-g1", "draft-g2", "draft-g3"}, committed.GameIDs)
}

func TestDraftCommitKickedOffLegAndRemoveFromTray(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	games := seedUpcomingDraftGames(t, fixture, now.Add(30*time.Minute))

	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)

	str := func(s string) *string { return &s }
	svc := slips.New(fixture.store, fixture.hub, func() time.Time { return now })
	lateLeg, err := svc.AddLeg(t.Context(), fixture.user.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &games[0].ID,
		MarketType: "SPREAD",
		Team:       str("KC"),
		Side:       str("HOME"),
		Odds:       -110,
		Selection:  "KC -3.5",
	})
	require.NoError(t, err)
	_, err = svc.AddLeg(t.Context(), fixture.user.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &games[1].ID,
		MarketType: "SPREAD",
		Team:       str("PHI"),
		Side:       str("HOME"),
		Odds:       -110,
		Selection:  "PHI -2.5",
	})
	require.NoError(t, err)

	// Advance clock past game 0 kickoff.
	now = now.Add(45 * time.Minute)

	// Tray keeps Remove button enabled even for the kicked-off leg.
	recTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recTray,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recTray.Code)
	trayBody := recTray.Body.String()
	assert.Contains(t, trayBody, fmt.Sprintf(`hx-delete="/legs/%d?from=tray"`, lateLeg.ID))
	assert.NotContains(t, trayBody, ">Locked<")
	assert.Equal(t, 2, strings.Count(trayBody, "data-leg-row"), "both draft legs render as disclosure rows")
	assert.Contains(t, trayBody, "2 picks")

	// Commit fails with 422 inline naming the started game.
	commitForm := url.Values{"name": {"After Kickoff"}}
	reqCommit := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/commit", draft.ID),
		strings.NewReader(commitForm.Encode()),
	)
	reqCommit.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqCommit.Header.Set("Hx-Request", "true")
	recCommit := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recCommit, reqCommit)
	require.Equal(t, http.StatusUnprocessableEntity, recCommit.Code)
	assert.Contains(t, recCommit.Body.String(), "BUF @ KC")

	// Remove the kicked-off leg via tray DELETE and commit LOCKED.
	reqDel := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/legs/%d?from=tray", lateLeg.ID),
		nil,
	)
	recDel := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recDel, reqDel)
	require.Equal(t, http.StatusOK, recDel.Code)

	reqCommit2 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/commit", draft.ID),
		strings.NewReader(commitForm.Encode()),
	)
	reqCommit2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recCommit2 := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recCommit2, reqCommit2)
	require.Equal(t, http.StatusSeeOther, recCommit2.Code)
	assert.Equal(t, fmt.Sprintf("/slips/%d", draft.ID), recCommit2.Header().Get("Location"))

	committed, err := fixture.store.SlipByID(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, committed.Status)
	assert.Equal(t, 1, committed.LegsPerMember)
}

func TestDiscardDraftHandler(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/discard", draft.ID),
		nil,
	)
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, fmt.Sprintf("/groups/%d/week", fixture.group.ID), rec.Header().Get("Hx-Redirect"))

	_, err = fixture.store.SlipByID(t.Context(), draft.ID)
	assert.ErrorIs(t, err, db.ErrSlipNotFound)
}

func TestWeekPageShowsBuildSlipAndResumeDraftCard(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	weekURL := fmt.Sprintf("/groups/%d/week", fixture.group.ID)
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, weekURL, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "+ Build a slip")
	assert.Contains(t, body, fmt.Sprintf("/slips/draft?week=%d", fixture.week.ID))
	assert.NotContains(t, body, "Custom / recurring", "solo schedule links moved to /groups")
	assert.NotContains(t, body, "Draft in progress")

	// Once a draft has picks, the Resume draft card appears with odds and profit preview.
	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	svc := slips.New(fixture.store, fixture.hub, func() time.Time { return now })
	gid := games[0].ID
	team := "KC"
	_, err = svc.AddLeg(t.Context(), fixture.user.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &gid,
		MarketType: "ML",
		Team:       &team,
		Odds:       -110,
		Selection:  "KC ML",
	})
	require.NoError(t, err)

	recDraft := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recDraft, httptest.NewRequestWithContext(t.Context(), http.MethodGet, weekURL, nil))
	require.Equal(t, http.StatusOK, recDraft.Code)
	draftBody := recDraft.Body.String()
	assert.Contains(t, draftBody, "Draft in progress")
	assert.Contains(t, draftBody, "Resume draft")
	assert.Contains(t, draftBody, "1 pick")
	assert.Contains(t, draftBody, "$10 profits")
	assert.Contains(t, draftBody, fmt.Sprintf("/slips/%d/pick", draft.ID))
	assert.Contains(t, draftBody, fmt.Sprintf("/slips/%d/discard", draft.ID))

	// Shared groups keep the draft entry, the viewer's draft card, and the
	// create-slip entry, but not solo-only chrome like the Custom / recurring link.
	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
	require.NoError(t, err)

	recMulti := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recMulti, httptest.NewRequestWithContext(t.Context(), http.MethodGet, weekURL, nil))
	require.Equal(t, http.StatusOK, recMulti.Code)
	multiBody := recMulti.Body.String()
	assert.Contains(t, multiBody, "+ Build a slip")
	assert.Contains(t, multiBody, fmt.Sprintf("/slips/draft?week=%d", fixture.week.ID))
	assert.Contains(t, multiBody, "+ New slip")
	assert.Contains(t, multiBody, fmt.Sprintf("/slips/new?week=%d", fixture.week.ID))
	assert.NotContains(t, multiBody, "+ Use a profit boost")
	assert.Contains(t, multiBody, "Draft in progress")
	assert.Contains(t, multiBody, "Resume draft")
	assert.NotContains(t, multiBody, "Custom / recurring")

	// The shared group's quiet state also keeps "+ Start a slip" beside the draft entry.
	schedules, err := fixture.store.GroupSlipSchedules(t.Context(), fixture.group.ID)
	require.NoError(t, err)
	for _, s := range schedules {
		_, err = fixture.store.SetGroupSlipScheduleActive(t.Context(), s.ID, false)
		require.NoError(t, err)
	}
	weekSlips, err := fixture.store.SlipsForWeek(t.Context(), fixture.group.ID, fixture.week.ID)
	require.NoError(t, err)
	for _, s := range weekSlips {
		require.NoError(t, fixture.store.DeleteSlip(t.Context(), s.ID))
	}
	recQuiet := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recQuiet, httptest.NewRequestWithContext(t.Context(), http.MethodGet, weekURL, nil))
	require.Equal(t, http.StatusOK, recQuiet.Code)
	quietBody := recQuiet.Body.String()
	assert.Contains(t, quietBody, "No active slip right now")
	assert.Contains(t, quietBody, "+ Build a slip")
	assert.Contains(t, quietBody, "+ Start a slip")
	assert.Contains(t, quietBody, fmt.Sprintf("/slips/new?week=%d", fixture.week.ID))
}

func TestResearchBetAddSheetAndPostDraftLeg(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	// With zero slips in a solo group, bet-add-sheet offers "+ Start a draft".
	sheetURL := fmt.Sprintf(
		"/bets/add-sheet?game_id=%s&market=ML&team=KC&odds=-110&return=%s",
		url.QueryEscape(games[0].ID),
		url.QueryEscape("/build"),
	)
	recSheet := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recSheet, httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL, nil))
	require.Equal(t, http.StatusOK, recSheet.Code)
	sheetBody := recSheet.Body.String()
	assert.Contains(t, sheetBody, "+ Start a draft")
	assert.Contains(t, sheetBody, `data-track="add-to-draft"`)
	assert.Contains(t, sheetBody, "/slips/draft/legs")

	// Posting the first leg creates the draft and redirects straight to its pick board.
	form1 := url.Values{
		"game_id":     {games[0].ID},
		"market_type": {"ML"},
		"team":        {"KC"},
		"odds":        {"-110"},
		"return":      {"/build"},
	}
	req1 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/slips/draft/legs",
		strings.NewReader(form1.Encode()),
	)
	req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req1.Header.Set("Hx-Request", "true")
	rec1 := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusOK, rec1.Code)

	draft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), rec1.Header().Get("Hx-Redirect"))

	// Now bet-add-sheet shows "+ Add to draft (1 pick)".
	recSheet2 := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recSheet2, httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL, nil))
	require.Equal(t, http.StatusOK, recSheet2.Code)
	assert.Contains(t, recSheet2.Body.String(), "+ Add to draft (1 pick)")

	// Adding a second leg to the existing draft honors return=/research.
	form2 := url.Values{
		"game_id":     {games[1].ID},
		"market_type": {"ML"},
		"team":        {"PHI"},
		"odds":        {"-120"},
		"return":      {"/build"},
	}
	req2 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/slips/draft/legs",
		strings.NewReader(form2.Encode()),
	)
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Hx-Request", "true")
	rec2 := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)
	assert.Equal(t, "/build", rec2.Header().Get("Hx-Redirect"))

	legs, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Len(t, legs, 2)

	// Passing open=1 redirects back to the draft pick board even when the draft exists.
	form3 := url.Values{
		"game_id":     {games[2].ID},
		"market_type": {"ML"},
		"team":        {"SF"},
		"odds":        {"-130"},
		"return":      {"/build"},
		"open":        {"1"},
	}
	req3 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/slips/draft/legs",
		strings.NewReader(form3.Encode()),
	)
	req3.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req3.Header.Set("Hx-Request", "true")
	rec3 := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec3, req3)
	require.Equal(t, http.StatusOK, rec3.Code)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), rec3.Header().Get("Hx-Redirect"))
}

func TestBetAddSheetOffersSharedAndSoloDrafts(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	sheetURL := func(gameID string) string {
		return fmt.Sprintf(
			"/bets/add-sheet?game_id=%s&market=ML&team=KC&odds=-110&return=%s",
			url.QueryEscape(gameID),
			url.QueryEscape("/build"),
		)
	}
	getSheet := func(t *testing.T, fixture *slipFixture, path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		return rec.Body.String()
	}

	t.Run("shared group with nothing open starts and reuses a private draft", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

		bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
		require.NoError(t, err)
		_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
		require.NoError(t, err)

		body := getSheet(t, fixture, sheetURL(games[0].ID))
		assert.Contains(t, body, "+ Start a draft")
		assert.Contains(t, body, `data-track="add-to-draft"`)
		assert.Contains(t, body, `/slips/draft/legs`)
		assert.NotContains(t, body, `data-track="add-to-slip"`)

		addRec := postForm(t, fixture.handler, "/slips/draft/legs", url.Values{
			"game_id":     {games[0].ID},
			"market_type": {"ML"},
			"team":        {"KC"},
			"odds":        {"-110"},
			"return":      {"/build"},
		})
		require.Equal(t, http.StatusOK, addRec.Code, addRec.Body.String())

		body = getSheet(t, fixture, sheetURL(games[1].ID))
		assert.Contains(t, body, "+ Add to draft (1 pick)")
		assert.NotContains(t, body, "+ Start a draft")

		// Bob is in the same shared group but cannot see or add to Ada's draft.
		fixture.as(bob)
		bobBody := getSheet(t, fixture, sheetURL(games[1].ID))
		assert.Contains(t, bobBody, "+ Start a draft")
		assert.NotContains(t, bobBody, "+ Add to draft")

		// A full draft turns the chooser into the DraftFull reason sentence.
		fixture.as(fixture.user)
		draft, found, err := fixture.store.DraftSlipForWeek(
			t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
		)
		require.NoError(t, err)
		require.True(t, found)
		for i := 2; i <= slips.MaxDraftLegs; i++ {
			_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     draft.ID,
				UserID:     fixture.user.ID,
				GameID:     &games[0].ID,
				MarketType: "ML",
				Selection:  fmt.Sprintf("Pick %d", i),
				Odds:       -110,
			})
			require.NoError(t, err)
		}
		fullBody := getSheet(t, fixture, sheetURL(games[1].ID))
		assert.Contains(t, fullBody, "Your draft already has 20 picks.")
		assert.NotContains(t, fullBody, `data-track="add-to-draft"`)
		assert.Contains(t, fullBody, "+ New slip")
	})

	t.Run("solo group with an existing draft adds to its picks", func(t *testing.T) {
		t.Parallel()
		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
		draft, err := fixture.store.FindOrCreateDraftSlip(
			t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
		)
		require.NoError(t, err)
		_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     draft.ID,
			UserID:     fixture.user.ID,
			GameID:     &games[0].ID,
			MarketType: "ML",
			Selection:  "KC ML",
			Odds:       -110,
		})
		require.NoError(t, err)

		body := getSheet(t, fixture, sheetURL(games[1].ID))
		assert.Contains(t, body, "+ Add to draft (1 pick)")
		assert.NotContains(t, body, "+ Start a draft")
		assert.Contains(t, body, `data-track="add-to-draft"`)
		assert.Contains(t, body, `/slips/draft/legs`)
	})
}

func TestResearchBetDraftAddAndReasonStates(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, time.Now().UTC().Add(24*time.Hour))
	seedBetResearchPlayer(t, fixture, game)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}
	betURL := "/build/bet?" + values.Encode()

	// Reading the research page with no draft leaves no draft behind and
	// offers to start one.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "+ Start a draft")
	_, found, err := fixture.store.DraftSlipForWeek(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	assert.False(t, found)

	// With a draft, research offers it and one tap stores the leg and returns
	// to the same research page.
	draft, err := fixture.store.FindOrCreateDraftSlip(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     draft.ID,
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	draftBetURL := betURL + "&slip_id=" + strconv.FormatInt(draft.ID, 10)
	recDraft := httptest.NewRecorder()
	handler.ServeHTTP(recDraft, httptest.NewRequestWithContext(t.Context(), http.MethodGet, draftBetURL, nil))
	require.Equal(t, http.StatusOK, recDraft.Code)
	body := recDraft.Body.String()
	assert.Contains(t, body, "+ Add to draft (1 pick)")
	assert.Contains(t, body, `data-track="add-to-draft"`)
	assert.Contains(t, body, `action="/slips/draft/legs"`)
	assert.Contains(t, body, `hx-post="/slips/draft/legs"`)
	assert.Contains(t, body, `name="from" value="research"`)
	assert.Contains(t, body, `name="return" value="`+html.EscapeString(draftBetURL)+`"`)

	addRec := postForm(t, handler, "/slips/draft/legs", url.Values{
		"quick":       {"1"},
		"from":        {"research"},
		"return":      {draftBetURL},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"BUF"},
		"player_name": {"Josh Allen"},
		"player_id":   {"3918298"},
		"side":        {"OVER"},
		"line":        {"265.5"},
		"odds":        {"-105"},
	})
	require.Equal(t, http.StatusOK, addRec.Code, addRec.Body.String())
	assert.Equal(t, draftBetURL, addRec.Header().Get("Hx-Redirect"))

	legs, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	require.Len(t, legs, 2)
	var added bool
	for _, leg := range legs {
		if leg.MarketType == "PASS_YDS" {
			added = true
		}
	}
	assert.True(t, added, "the research page add stored the posted leg on the draft")

	recDraftAgain := httptest.NewRecorder()
	handler.ServeHTTP(recDraftAgain, httptest.NewRequestWithContext(t.Context(), http.MethodGet, draftBetURL, nil))
	require.Equal(t, http.StatusOK, recDraftAgain.Code)
	assert.Contains(t, recDraftAgain.Body.String(), "+ Add to draft (2 picks)")

	// A full draft leaves no target and renders the reason line.
	for i := len(legs) + 1; i <= slips.MaxDraftLegs; i++ {
		_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
			SlipID:     draft.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Selection:  fmt.Sprintf("Fill %d", i),
			Odds:       -110,
		})
		require.NoError(t, err)
	}
	recFull := httptest.NewRecorder()
	handler.ServeHTTP(recFull, httptest.NewRequestWithContext(t.Context(), http.MethodGet, draftBetURL, nil))
	require.Equal(t, http.StatusOK, recFull.Code)
	fullBody := recFull.Body.String()
	assert.Contains(t, fullBody, `data-bet-add-reason`)
	assert.Contains(t, fullBody, "Your draft already has 20 picks.")
	assert.NotContains(t, fullBody, `data-track="add-to-draft"`)
	assert.NotContains(t, fullBody, `data-track="add-to-slip"`)
}

func TestResearchBetOrdersRequestedSlipThenOthersThenDraft(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, time.Now().UTC().Add(24*time.Hour))
	seedBetResearchPlayer(t, fixture, game)
	second, err := fixture.store.CreateSlip(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Second slip",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	draft, err := fixture.store.FindOrCreateDraftSlip(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}
	betURL := "/build/bet?" + values.Encode()
	getBody := func(t *testing.T, path string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		return rec.Body.String()
	}
	assertFormOrder := func(t *testing.T, body string, paths ...string) {
		t.Helper()
		last := -1
		for _, path := range paths {
			needle := fmt.Sprintf(` action="%s"`, path)
			idx := strings.Index(body, needle)
			require.Greater(t, idx, last, "expected %s after the previous add form", path)
			last = idx
		}
	}

	firstPath := fmt.Sprintf("/slips/%d/legs", fixture.slip.ID)
	secondPath := fmt.Sprintf("/slips/%d/legs", second.ID)
	draftPath := "/slips/draft/legs"
	actionAt := func(body, path string) int {
		return strings.Index(body, fmt.Sprintf(` action="%s"`, path))
	}

	body := getBody(t, betURL)
	require.NotEqual(t, -1, actionAt(body, firstPath))
	require.NotEqual(t, -1, actionAt(body, secondPath))
	assert.Greater(t, actionAt(body, draftPath), actionAt(body, firstPath),
		"the draft comes after open slips")
	assert.Greater(t, actionAt(body, draftPath), actionAt(body, secondPath),
		"the draft comes after open slips")
	assert.Contains(t, body, "+ Add to draft (0 picks)")

	requestedSecond := betURL + "&slip_id=" + strconv.FormatInt(second.ID, 10)
	secondBody := getBody(t, requestedSecond)
	assertFormOrder(t, secondBody, secondPath, firstPath, draftPath)
	assert.Equal(t, 1, strings.Count(secondBody, fmt.Sprintf(` action="%s"`, secondPath)),
		"the requested slip is not duplicated among the other open slips")

	requestedFirst := betURL + "&slip_id=" + strconv.FormatInt(fixture.slip.ID, 10)
	firstBody := getBody(t, requestedFirst)
	assertFormOrder(t, firstBody, firstPath, secondPath, draftPath)

	requestedDraft := betURL + "&slip_id=" + strconv.FormatInt(draft.ID, 10)
	draftBody := getBody(t, requestedDraft)
	assert.Equal(t, 1, strings.Count(draftBody, fmt.Sprintf(` action="%s"`, draftPath)),
		"the requested draft appears once as the draft target")
	assert.Greater(t, actionAt(draftBody, draftPath), actionAt(draftBody, firstPath))
	assert.Greater(t, actionAt(draftBody, draftPath), actionAt(draftBody, secondPath))
}

func TestResearchBetKickedOffGameStays404WithoutDraft(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, time.Now().UTC().Add(-time.Hour))
	seedBetResearchPlayer(t, fixture, game)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	values := url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/build/bet?"+values.Encode(), nil,
	))
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "Bet not found")
	assert.NotContains(t, rec.Body.String(), "Add to slip")
	_, found, err := fixture.store.DraftSlipForWeek(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	assert.False(t, found, "a kicked-off research page must not create a draft")
}

func TestDraftSlipPlayerLinesPage(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	seedPlayerPageRoster(t, fixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	addPlayerPropPair(t, fixture.store, games[0].ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)
	addPlayerPropPair(t, fixture.store, games[0].ID, "RUSH_YDS", "Patrick Mahomes", "KC", 24.5, -115, -105)

	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, draft.LegsPerMember)

	// Add 1 pick so a naive slip.LegsPerMember check would falsely lock the player board.
	svc := slips.New(fixture.store, fixture.hub, func() time.Time { return now })
	team := "KC"
	side := "HOME"
	_, err = svc.AddLeg(t.Context(), fixture.user.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &games[0].ID,
		MarketType: "SPREAD",
		Team:       &team,
		Side:       &side,
		Odds:       -110,
		Selection:  "KC -3.5",
	})
	require.NoError(t, err)

	playerURL := fmt.Sprintf("/slips/%d/pick/players/3139477", draft.ID)
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, playerURL, nil))
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, "Build a slip")
	assert.NotContains(t, body, "__draft__:")
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs"`, draft.ID))
	assert.NotContains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pick/swap"`, draft.ID))

	// Partial /body endpoint also keeps unpicked props addable rather than swap-locked.
	recBody := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recBody,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, playerURL+"/body", nil),
	)
	require.Equal(t, http.StatusOK, recBody.Code)
	partial := recBody.Body.String()
	assert.Contains(t, partial, fmt.Sprintf(`hx-post="/slips/%d/legs"`, draft.ID))
	assert.NotContains(t, partial, fmt.Sprintf(`hx-get="/slips/%d/pick/swap"`, draft.ID))
}
