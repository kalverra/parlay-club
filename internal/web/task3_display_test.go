package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestReadOnlyPickBoardStillShowsHitChanceBesidePrice(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	boardRec := pickBoard(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, boardRec.Code, boardRec.Body.String())
	boardBody := boardRec.Body.String()
	assert.Contains(t, boardBody, `data-price-chance`)
	assert.Contains(t, boardBody, `data-chance-pill="`)
	assert.Contains(t, boardBody, `title="Chance to hit `)

	detailRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(detailRec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s", fixture.slip.ID, game.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, detailRec.Code, detailRec.Body.String())
	assert.Contains(t, detailRec.Body.String(), `data-price-chance`)
	assert.Contains(t, detailRec.Body.String(), `data-chance-pill="`)
}

func TestBuildBestFitsAndAutoFinishShowChances(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	_, game2 := seedBestFitsSlate(t, fixture)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game2.ID),
		MarketType: "SPREAD",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Line:       new(-6.5),
		Odds:       -110,
		Selection:  "KC -6.5",
	})
	dkUser, err := fixture.store.SetUserHomeBook(t.Context(), fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	handler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build?view=slip", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-best-fit-card`)
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, `data-price-spectrum`)
	autoIdx := strings.Index(body, `data-auto-finish`)
	require.Greater(t, autoIdx, -1)
	cardIdx := strings.Index(body, `data-best-fit-card`)
	require.Greater(t, cardIdx, -1)
	assert.Contains(t, body[autoIdx:cardIdx], `data-price-chance`, "Auto-Finish legs and total pair every price")
	assert.Contains(t, body[cardIdx:], `data-price-chance`, "Best Fits cards pair every price")
}

func TestBuildWorkbenchDockShowsCombinedPriceChance(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/workbench", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-build-dock`)
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, `52% implied`)
}
