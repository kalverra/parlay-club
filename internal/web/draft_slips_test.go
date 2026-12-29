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

	// Empty pick board shows draft header, badge, 0 picks, Review button, and back link to week.
	recBoard := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recBoard,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recBoard.Code)
	boardBody := recBoard.Body.String()
	assert.Contains(t, boardBody, "Build a slip")
	assert.Contains(t, boardBody, "data-draft-badge")
	assert.Contains(t, boardBody, "0 picks")
	assert.Contains(t, boardBody, "Review")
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

	// Dock shows 6 picks, Make slip button, combined odds, and $10 profits preview.
	recDock := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recDock,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/dock", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recDock.Code)
	dockBody := recDock.Body.String()
	assert.Contains(t, dockBody, "6 picks")
	assert.Contains(t, dockBody, "Make slip")
	assert.Contains(t, dockBody, "data-dock-odds")
	assert.Contains(t, dockBody, "$10 profits $")

	// Tray shows 6 picks, prefilled default name ("Week 9 #2" since fixture.slip is "Week 9"), and controls.
	recTray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		recTray,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", draft.ID), nil),
	)
	require.Equal(t, http.StatusOK, recTray.Code)
	trayBody := recTray.Body.String()
	assert.Contains(t, trayBody, "6 picks")
	assert.Contains(t, trayBody, `value="Week 9 #2"`)
	assert.Contains(t, trayBody, `data-track="commit-draft-lock"`)
	assert.Contains(t, trayBody, `data-track="commit-draft"`)
	assert.Contains(t, trayBody, `data-track="discard-draft"`)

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
	assert.Contains(t, recTray.Body.String(), fmt.Sprintf(`hx-delete="/legs/%d?from=tray"`, lateLeg.ID))
	assert.NotContains(t, recTray.Body.String(), ">Locked<")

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

	// Remove the kicked-off leg via tray DELETE and commit OPEN.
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
	assert.Equal(t, db.SlipOpen, committed.Status)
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
