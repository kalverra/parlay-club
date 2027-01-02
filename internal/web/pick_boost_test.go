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
)

func TestSoloWeekBoostShortcutAndDraftRedirect(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	weekURL := fmt.Sprintf("/groups/%d/week", fixture.group.ID)
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, weekURL, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "+ Use a profit boost")
	assert.Contains(t, body, fmt.Sprintf("/slips/draft?week=%d&amp;boost_open=1", fixture.week.ID))

	// Following the shortcut creates/reuses the draft and forwards boost_open=1.
	draftReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/draft?week=%d&boost_open=1", fixture.week.ID),
		nil,
	)
	draftRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(draftRec, draftReq)
	require.Equal(t, http.StatusSeeOther, draftRec.Code)

	draft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick?boost_open=1", draft.ID), draftRec.Header().Get("Location"))

	// Landing on the draft pick board with boost_open=1 renders the trigger bar
	// and marks the dedicated boost dialog to auto-open.
	pickRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		pickRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, draftRec.Header().Get("Location"), nil),
	)
	require.Equal(t, http.StatusOK, pickRec.Code)
	pickBody := pickRec.Body.String()
	assert.Contains(t, pickBody, `id="pick-boost-bar"`)
	assert.Contains(t, pickBody, `id="pick-tray-boost-trigger"`)
	assert.Contains(t, pickBody, `id="pick-boost-dialog"`)
	assert.Contains(t, pickBody, `data-track="boost-goal-toggle"`)
	assert.Contains(t, pickBody, `data-boost-dialog-open`)
	assert.Contains(t, pickBody, `data-boost-open="1"`)
	assert.Contains(t, pickBody, "DK 25% SGP&#43;")
	assert.Contains(t, pickBody, "FD 30% 3&#43; Leg")
	assert.Contains(t, pickBody, "50% SGP")
	assert.Contains(t, pickBody, "BUF @ KC")
}

func TestPickBoostBarApplyAndClearViaResults(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)

	// Applying a boost preset via /pick/results pushes the clean URL and swaps #pick-boost-bar OOB.
	applyURL := fmt.Sprintf(
		"/slips/%d/pick/results?bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300&boost_sync=1",
		draft.ID,
	)
	applyRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(applyRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, applyURL, nil))
	require.Equal(t, http.StatusOK, applyRec.Code)

	pushURL := applyRec.Header().Get("Hx-Push-Url")
	assert.Contains(t, pushURL, "bb=draftkings")
	assert.Contains(t, pushURL, "bp=25")
	assert.Contains(t, pushURL, "bt=sgp_plus")
	assert.NotContains(t, pushURL, "boost_sync")

	applyBody := applyRec.Body.String()
	assert.Contains(t, applyBody, `id="pick-boost-bar" hx-swap-oob="true"`)
	assert.Contains(t, applyBody, `id="pick-tray-boost-trigger" hx-swap-oob="true"`)
	assert.Contains(t, applyBody, `id="pick-boost-dialog" hx-swap-oob="true"`)
	assert.NotContains(t, applyBody, `data-boost-open="1"`)
	assert.Contains(t, applyBody, `data-boost-active="1"`)
	assert.Contains(t, applyBody, "DK &#43;25% SGP&#43;")
	assert.Contains(t, applyBody, `name="bb" value="draftkings"`)
	assert.Contains(t, applyBody, `name="bt" value="sgp_plus"`)

	// Clearing removes active state and omits boost params from Hx-Push-Url.
	clearURL := fmt.Sprintf("/slips/%d/pick/results?boost_sync=1", draft.ID)
	clearRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(clearRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, clearURL, nil))
	require.Equal(t, http.StatusOK, clearRec.Code)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), clearRec.Header().Get("Hx-Push-Url"))
	clearBody := clearRec.Body.String()
	assert.Contains(t, clearBody, `id="pick-boost-bar" hx-swap-oob="true"`)
	assert.Contains(t, clearBody, `id="pick-boost-dialog" hx-swap-oob="true"`)
	assert.NotContains(t, clearBody, `data-boost-active="1"`)
}

func TestPickBoostBarHiddenOnLockedSlip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick", fixture.slip.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), `id="pick-boost-bar"`)
	assert.NotContains(t, rec.Body.String(), `id="pick-boost-dialog"`)
	assert.NotContains(t, rec.Body.String(), `id="pick-tray-boost-trigger"`)
}

func TestPickDockAndTrayRenderBoostChecklistAndOOBUpdate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)

	// Add two same-game legs to trigger the SGP cushion heads-up on SGP+.
	games, err := fixture.store.GamesForWeek(t.Context(), fixture.week.ID)
	require.NoError(t, err)
	require.NotEmpty(t, games)
	gameID := games[0].ID
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     draft.ID,
		UserID:     fixture.user.ID,
		GameID:     &gameID,
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("HOME"),
		Selection:  "BUF ML",
		Odds:       -120,
	})
	require.NoError(t, err)
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     draft.ID,
		UserID:     fixture.user.ID,
		GameID:     &gameID,
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(47.5),
		Selection:  "Over 47.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	query := "bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300"

	// Applying via /pick/results?boost_sync=1 swaps #pick-dock OOB alongside #pick-boost-bar.
	resRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		resRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/results?%s&boost_sync=1", draft.ID, query),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, resRec.Code)
	resBody := resRec.Body.String()
	assert.Contains(t, resBody, `id="pick-dock" hx-swap-oob="true"`)
	assert.Equal(t, 2, strings.Count(resBody, `data-dock-tile="`))
	assert.Contains(t, resBody, `data-boost-book="draftkings"`)
	assert.Contains(t, resBody, `data-boost-pct="25"`)
	assert.Contains(t, resBody, `data-dock-boost-rules`)
	assert.Contains(t, resBody, `data-dock-boost-preview`)

	// Direct /pick/dock carries the same rule chips and payout preview.
	dockRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		dockRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/dock?%s", draft.ID, query),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, dockRec.Code)
	dockBody := dockRec.Body.String()
	assert.Equal(t, 2, strings.Count(dockBody, `data-dock-tile="`))
	assert.Contains(t, dockBody, `class="ui-dock-stub"`)
	assert.Contains(t, dockBody, `class="ui-dock-cues"`)
	assert.Contains(t, dockBody, `data-dock-slim-boost`)
	assert.Contains(t, dockBody, `class="ui-dock-slim-boost`)
	assert.Contains(t, dockBody, `2/3 legs`)
	assert.Contains(t, dockBody, `SGP&#43;`)
	assert.Contains(t, dockBody, `w/ &#43;25%`)

	// Tray shows checklist, boosted return preview, SGP cushion heads-up, and disclosure rows.
	trayRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		trayRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/tray?%s", draft.ID, query),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, trayRec.Code)
	trayBody := trayRec.Body.String()
	assert.Contains(t, trayBody, `data-tray-boost-checklist`)
	assert.Contains(t, trayBody, `data-boost-eligible="false"`)
	assert.Contains(t, trayBody, `data-tray-boost-preview`)
	assert.Contains(t, trayBody, `data-boost-sgp-note`)
	assert.Contains(t, trayBody, `SGP odds on the book may be lower than straight math`)
	assert.Equal(t, 2, strings.Count(trayBody, "data-leg-row"))
	assert.Contains(t, trayBody, `data-note-chip="same_game_parlay"`)
	assert.Contains(t, trayBody, `data-book-cut-notes`)
	assert.Contains(t, trayBody, "Books pay less on same-game combos, so the real cut is probably higher.")
	assert.NotContains(t, trayBody, `data-sgp-straight-math-note`)
	assert.Contains(t, trayBody, `data-tray-progress`)
	assert.NotContains(t, trayBody, ">Your picks<")
}

func TestWagerPrefillFromBoostQueryRespectsSavedWager(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })

	// No saved wager yet: ?book= and ?boost= prefill book and boost_pct.
	prefillRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		prefillRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/wagers/me?book=draftkings&boost=25", fixture.slip.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, prefillRec.Code)
	prefillBody := prefillRec.Body.String()
	assert.Contains(t, prefillBody, `value="draftkings"`)
	assert.Contains(t, prefillBody, `name="boost"`)
	assert.Contains(t, prefillBody, `value="25"`)

	// Save a wager with a different book and boost.
	saveRec := putForm(t, fixture.handler, fmt.Sprintf("/slips/%d/wagers/me", fixture.slip.ID), url.Values{
		"book":  {"fanduel"},
		"stake": {"20"},
		"odds":  {"350"},
		"boost": {"50"},
	})
	require.Equal(t, http.StatusOK, saveRec.Code)

	// Reopening with ?book=&boost= never overwrites the saved wager.
	savedRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		savedRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/wagers/me?book=draftkings&boost=25", fixture.slip.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, savedRec.Code)
	savedBody := savedRec.Body.String()
	assert.Contains(t, savedBody, `value="fanduel"`)
	assert.Contains(t, savedBody, `value="50"`)
	assert.NotContains(t, savedBody, `value="25"`)
}

func TestDraftBoostHighlightsAndTrayPreserveBoost(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)

	games, err := fixture.store.GamesForWeek(t.Context(), fixture.week.ID)
	require.NoError(t, err)
	require.NotEmpty(t, games)
	gameID := games[0].ID

	leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     draft.ID,
		UserID:     fixture.user.ID,
		GameID:     &gameID,
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("HOME"),
		Selection:  "BUF ML",
		Odds:       -120,
	})
	require.NoError(t, err)

	query := "bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300"

	// Draft highlights endpoint should render the strip instead of an empty 200.
	hlRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		hlRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/highlights?%s", draft.ID, query),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, hlRec.Code)
	assert.Contains(t, hlRec.Body.String(), "data-highlights")

	// Commit validation error (422) on duplicate slip name preserves the boost checklist in #pick-tray.
	commitRec := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/commit", draft.ID), url.Values{
		"name": {fixture.slip.Name},
		"bb":   {"draftkings"},
		"bp":   {"25"},
		"bt":   {"sgp_plus"},
		"bl":   {"3"},
		"bo":   {"300"},
	})
	require.Equal(t, http.StatusUnprocessableEntity, commitRec.Code)
	commitBody := commitRec.Body.String()
	assert.Contains(t, commitBody, "data-draft-error")
	assert.Contains(t, commitBody, "DK &#43;25% SGP&#43;")
	assert.Contains(t, commitBody, "data-leg-row", "the 422 tray keeps the leg disclosure")
	assert.Contains(t, commitBody, "data-tray-boost-checklist")

	// Removing a leg from the tray preserves the boost checklist when #pick-state is included.
	delReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodDelete,
		fmt.Sprintf("/legs/%d?from=tray&%s", leg.ID, query),
		nil,
	)
	delRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code)
	assert.Contains(t, delRec.Body.String(), "DK &#43;25% SGP&#43;")
	assert.Contains(t, delRec.Body.String(), "data-tray-boost-checklist")
	assert.NotContains(t, delRec.Body.String(), "data-leg-row", "the last leg's row is gone with it")
}
