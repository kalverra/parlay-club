package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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
