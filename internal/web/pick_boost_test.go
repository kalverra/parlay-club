package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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

	// Landing on the draft pick board with boost_open=1 renders the bar expanded.
	pickRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		pickRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, draftRec.Header().Get("Location"), nil),
	)
	require.Equal(t, http.StatusOK, pickRec.Code)
	pickBody := pickRec.Body.String()
	assert.Contains(t, pickBody, `id="pick-boost-bar"`)
	assert.Contains(t, pickBody, `data-track="boost-goal-toggle"`)
	assert.Contains(t, pickBody, `<details class="group" open>`)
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
}
