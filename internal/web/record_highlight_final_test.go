package web_test

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// TestGroupHighlightsShowTheBetOddsAndFinalNumbers proves each group
// highlight card names the bet, its price, and the settled number that
// decided it.
func TestGroupHighlightsShowTheBetOddsAndFinalNumbers(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	gameID := "g-highlight-final"
	homeScore, awayScore := 24, 17
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID:        gameID,
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: &homeScore,
		AwayScore: &awayScore,
	})
	require.NoError(t, err)

	seedWebGradedSlip(t, f, week.ID, "Long Shot", parlay.Won, []db.Leg{{
		UserID: f.user.ID, GameID: &gameID, MarketType: "ML", Team: new("BUF"),
		Odds: 300, Selection: "BUF ML", Result: parlay.Won,
	}})
	seedWebGradedSlip(t, f, week.ID, "One Leg Short", parlay.Lost, []db.Leg{{
		UserID: f.user.ID, GameID: &gameID, MarketType: "ML", Team: new("MIA"),
		Odds: -110, Selection: "MIA ML", Result: parlay.Lost,
	}})

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	bestCard := recordHighlightCard(t, body, `data-record-highlight="best-bet"`)
	assert.Contains(t, bestCard, "BUF ML", "the card names the bet")
	assert.Contains(t, bestCard, "+300", "the card shows the odds")
	assert.Contains(t, bestCard, "BUF 24, MIA 17", "the card shows the final score")
	assert.Contains(t, bestCard, "Won by 7", "the card shows how far it landed")

	beatCard := recordHighlightCard(t, body, `data-record-highlight="worst-beat"`)
	assert.Contains(t, beatCard, "MIA ML", "the card names the leg that lost it")
	assert.Contains(t, beatCard, "-110", "the card shows the odds")
	assert.Contains(t, beatCard, "MIA 17, BUF 24", "the card shows the final score")
	assert.Contains(t, beatCard, "Lost by 7", "the card shows how far it missed")
}

// TestLandingSoloCardIsNotDrawnSelected proves the Single-Player card reads as
// one option among several instead of a permanently selected tile.
func TestLandingSoloCardIsNotDrawnSelected(t *testing.T) {
	t.Parallel()

	fixture := newLandingFixture(t)
	recorder := fixture.get(t, "/")
	require.Equal(t, http.StatusOK, recorder.Code)
	body := html.UnescapeString(recorder.Body.String())

	start := strings.Index(body, "data-solo-hero")
	require.NotEqual(t, -1, start)
	open := strings.LastIndex(body[:start], "<a")
	require.NotEqual(t, -1, open)
	end := strings.Index(body[start:], "</a>")
	require.NotEqual(t, -1, end)
	soloHero := body[open : start+end] // both indices are checked above

	assert.Contains(t, soloHero, `data-mode="single_player"`)
	assert.Contains(t, soloHero, "SINGLE PLAYER")
	assert.NotContains(t, soloHero, "mode-solo-soft", "no always-on filled selection background")
	assert.NotContains(t, soloHero, "mode-solo)", "no always-on selection ring or cursor")
	assert.NotContains(t, soloHero, "&#9658;", "no selected-tile cursor")
	assert.Contains(t, soloHero, "ui-mode-rail", "the mode still reads from its rail")
}
