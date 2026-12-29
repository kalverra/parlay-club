package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestBuildScreenEmptyStarterBasesLoadAndSwitchToAutoFinish(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	seedStarterPickGames(t, fixture)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-build-starter-bases")
	assert.Contains(t, body, "data-starter-bases")
	assert.Contains(t, body, "Starter Bases")
	assert.Contains(t, body, "data-starter-base")
	assert.Contains(t, body, "data-starter-leg")
	assert.Contains(t, body, "$10 profits $")
	assert.Contains(t, body, `data-track="starter-base-add"`)
	assert.NotContains(t, body, "data-auto-finish", "empty target slip replaces the Auto-Finish bar")
	assert.NotContains(t, body, `aria-label="Total legs"`)

	starterIdx := strings.Index(body, "data-starter-bases")
	cardIdx := strings.Index(body, "data-best-fit-card")
	require.Greater(t, starterIdx, -1)
	if cardIdx >= 0 {
		assert.Less(t, starterIdx, cardIdx, "Starter Bases sit above the Best Fits proof cards")
	}

	forms := starterBatchForms(body, fixture.slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.Equal(t, "build", values.Get("from"))
	}

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	added := starterBatchLegCount(form.values)
	require.GreaterOrEqual(t, added, 2)
	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "build-updated")
	workbench := submitted.Body.String()
	assert.Contains(t, workbench, `hx-swap-oob="outerHTML:#build-workbench"`)
	assert.Contains(t, workbench, fmt.Sprintf("%d legs", added))

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	assert.Len(t, legs, added)

	after := httptest.NewRecorder()
	handler.ServeHTTP(after, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, after.Code, after.Body.String())
	afterBody := after.Body.String()
	assert.NotContains(t, afterBody, "data-starter-bases", "loaded legs switch Build to completion mode")
	assert.Contains(t, afterBody, "data-auto-finish")
	assert.Contains(t, afterBody, "Auto-Finish Slip")
}

func TestBuildScreenNoSlipUsesDraftBatchAndReusesDraft(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	seedStarterPickGames(t, fixture)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/explore?view=fits", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-starter-bases")
	assert.Contains(t, body, "Start draft with base")
	assert.NotContains(t, body, "data-auto-finish")
	form := findForm(t, body, "hx-post", "/slips/draft/legs/batch")
	assert.Equal(t, "build", form.values.Get("from"))
	added := starterBatchLegCount(form.values)
	require.GreaterOrEqual(t, added, 2)

	_, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	assert.False(t, found, "loading the shelf does not create a draft")

	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "build-updated")
	assert.Contains(t, submitted.Body.String(), `hx-swap-oob="outerHTML:#build-workbench"`)

	draft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	legs, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Len(t, legs, added)

	// Posting again reuses the same Draft slip and skips duplicate picks.
	submittedAgain := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submittedAgain.Code, submittedAgain.Body.String())
	draftAgain, found, err := fixture.store.DraftSlipForWeek(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, draft.ID, draftAgain.ID)
	legsAgain, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Len(t, legsAgain, added)

	// The next Build load shows the loaded draft in completion mode.
	after := httptest.NewRecorder()
	handler.ServeHTTP(after, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, after.Code, after.Body.String())
	afterBody := after.Body.String()
	assert.NotContains(t, afterBody, "data-starter-bases")
	assert.Contains(t, afterBody, "data-auto-finish")
	assert.Contains(t, afterBody, "Draft slip")
}

func TestDraftBatchRedirectsToLoadedDraft(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	form := url.Values{
		"from":                 {"build"},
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
	}
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/slips/draft/legs/batch",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	draft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, fmt.Sprintf("/build?slip_id=%d", draft.ID), rec.Header().Get("Location"))
	legs, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Len(t, legs, 2)
}

func TestDraftBatchRejectsMultiplayerGroup(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	form := url.Values{
		"legs[0][game_id]":     {game.ID},
		"legs[0][market_type]": {"SPREAD"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][line]":        {"-3.5"},
		"legs[0][odds]":        {"-110"},
	}
	rec := postForm(t, handler, "/slips/draft/legs/batch", form)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "solo groups")
	_, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	assert.False(t, found)
}
