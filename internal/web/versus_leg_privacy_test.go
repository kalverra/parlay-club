package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestVersusHiddenLegAnswersNotFoundOnEveryLegRoute(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 1)
	leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "MONEYLINE",
		Team:       new("BUF"),
		Selection:  "Ada Secret Pick",
		Odds:       -110,
	})
	require.NoError(t, err)

	opponent := f.handlerAs(f.ben)
	do := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		if method == http.MethodGet {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
			opponent.ServeHTTP(rec, req)
			return rec
		}
		if form == nil {
			form = url.Values{}
		}
		return sendForm(t, opponent, method, path, form)
	}

	editPath := fmt.Sprintf("/legs/%d/edit", leg.ID)
	previewPath := fmt.Sprintf("/build/legs/%d/preview", leg.ID)
	legPath := fmt.Sprintf("/legs/%d", leg.ID)
	updateForm := url.Values{
		"game_id":     {f.game1.ID},
		"market_type": {"MONEYLINE"},
		"team":        {"BUF"},
		"selection":   {"Ben Edited Ada Pick"},
		"odds":        {"-110"},
	}
	reasoningForm := url.Values{
		"conviction_tier": {"strong"},
		"take":            {"Ben edited take"},
	}
	routes := []struct {
		name   string
		method string
		path   string
		form   url.Values
	}{
		{"edit", http.MethodGet, editPath, nil},
		{"reasoning_get", http.MethodGet, legPath + "/reasoning", nil},
		{"reasoning_put", http.MethodPut, legPath + "/reasoning", reasoningForm},
		{"research_preview", http.MethodGet, previewPath, nil},
		{"update", http.MethodPut, legPath, updateForm},
		{"vote", http.MethodPost, legPath + "/vote", url.Values{"value": {"1"}}},
		{"result", http.MethodPut, legPath + "/result", url.Values{"result": {"WON"}}},
		{"delete", http.MethodDelete, legPath, nil},
	}

	for _, route := range routes {
		rec := do(route.method, route.path, route.form)
		assert.Equal(t, http.StatusNotFound, rec.Code, "%s before reveal: %s", route.name, rec.Body.String())
	}

	stored, err := f.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, "Ada Secret Pick", stored.Selection)
	assert.Equal(t, parlay.Pending, stored.Result)
	votes, err := f.store.VotesForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Empty(t, votes)

	// Move the clock past the first kickoff so the Versus slip reveals.
	f.now = f.game1.Kickoff.Add(time.Minute)

	rec := do(http.MethodGet, editPath, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "Ada Secret Pick",
		"edit form shows the leg once revealed")

	rec = do(http.MethodGet, previewPath, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), fmt.Sprintf(`data-leg-research-preview="%d"`, leg.ID),
		"research preview serves the leg once revealed")

	rec = do(http.MethodPut, legPath, updateForm)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "belongs to someone else",
		"update reaches the owner check after reveal")

	rec = do(http.MethodPost, legPath+"/vote", url.Values{"value": {"1"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "voting is disabled on Versus slips",
		"vote reaches the Versus rule after reveal")

	rec = do(http.MethodDelete, legPath, nil)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "belongs to someone else",
		"delete reaches the owner check after reveal")

	stored, err = f.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, "Ada Secret Pick", stored.Selection,
		"opponent's edit did not change the revealed leg")

	rec = do(http.MethodPut, legPath+"/result", url.Values{"result": {"WON"}})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	stored, err = f.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, stored.Result)
}
