package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestStartDraftSlipSoloAndMultiplayer(t *testing.T) {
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

	// Multiplayer group falls back to /slips/new.
	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
	require.NoError(t, err)

	recMulti := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recMulti,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/draft", nil),
	)
	require.Equal(t, http.StatusSeeOther, recMulti.Code)
	assert.Equal(t, "/slips/new", recMulti.Header().Get("Location"))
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
	assert.Contains(t, dockBody, `class="ui-dock-tiles"`)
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

	// Commit with lock=1 redirects via HX-Redirect and stores LOCKED with custom 3-game scope and 6 legs.
	commitForm := url.Values{"name": {"Six Leg Bomb"}, "lock": {"1"}}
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

	lockForm := url.Values{"name": {"After Kickoff"}, "lock": {"1"}}
	reqCommit2 := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/commit", draft.ID),
		strings.NewReader(lockForm.Encode()),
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

func TestSoloWeekPageShowsBuildSlipAndResumeDraftCard(t *testing.T) {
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
	assert.Contains(t, body, "Custom / recurring")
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

	// Multiplayer groups keep "+ New slip" and do not render solo draft chrome.
	bob, err := fixture.store.CreateUserWithIdentity(t.Context(), "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), bob.ID, fixture.group.InviteToken)
	require.NoError(t, err)

	recMulti := httptest.NewRecorder()
	fixture.handler.ServeHTTP(recMulti, httptest.NewRequestWithContext(t.Context(), http.MethodGet, weekURL, nil))
	require.Equal(t, http.StatusOK, recMulti.Code)
	multiBody := recMulti.Body.String()
	assert.Contains(t, multiBody, "+ New slip")
	assert.NotContains(t, multiBody, "Draft in progress")
	assert.NotContains(t, multiBody, "Custom / recurring")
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
