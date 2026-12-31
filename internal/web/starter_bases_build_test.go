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

func TestDraftBatchWorksInSharedGroup(t *testing.T) {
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
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	draft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick", draft.ID), rec.Header().Get("Hx-Redirect"))
	legs, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Len(t, legs, 1)
}
