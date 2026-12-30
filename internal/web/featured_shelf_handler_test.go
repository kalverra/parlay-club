package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func featuredShelfResponse(
	t *testing.T,
	fixture *slipFixture,
	slipID int64,
	query string,
) *httptest.ResponseRecorder {
	t.Helper()
	target := fmt.Sprintf("/slips/%d/pick/shelf", slipID)
	if query != "" {
		target += "?" + query
	}
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	return rec
}

func assertEveryPriceChanceHasPercent(t *testing.T, body string) {
	t.Helper()
	parts := strings.Split(body, "data-price-chance")
	require.Greater(t, len(parts), 1, "expected at least one price-chance pair")
	for i, part := range parts[1:] {
		snippet := part
		if len(snippet) > 400 {
			snippet = snippet[:400]
		}
		assert.Containsf(t, snippet, "%", "price-chance pair %d should show its Hit chance percent", i)
	}
}

func TestPickShelfHandlerRendersQuickPicksAndAddsBatch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	seedStarterPickGames(t, fixture)
	rec := featuredShelfResponse(t, fixture, fixture.slip.ID, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `data-featured-shelf="quick_picks"`)
	assert.Contains(t, body, "Quick Picks this week")
	assert.Contains(t, body, `data-featured-card="quick-pick"`)
	assert.Contains(t, body, "+ Add")
	assert.Contains(t, body, `data-track="starter-base-add"`)
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs/batch"`, fixture.slip.ID))
	assert.Contains(t, body, `name="from" value="board"`)
	assert.Contains(t, body, `hx-target="#pick-body"`)
	assert.Contains(t, body, `overflow-x-auto`)
	assert.Contains(t, body, `snap-x`)
	assert.Contains(t, body, "Hide")
	assert.Contains(t, body, "Show")
	assert.NotContains(t, body, "Starter Base")
	assert.NotContains(t, body, "Load base")
	assert.NotContains(t, body, "starter-bases-shelf")
	assertEveryPriceChanceHasPercent(t, body)

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	added := starterBatchLegCount(form.values)
	require.GreaterOrEqual(t, added, 2)
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Contains(t, submitted.Body.String(), `id="pick-body"`)

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	assert.Len(t, legs, added)
}

func TestPickShelfHandlerRendersFinishAndBestFitsWithRiskSwap(t *testing.T) {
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
	rec := featuredShelfResponse(t, fixture, fixture.slip.ID, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `data-featured-shelf="week_best_fits"`)
	assert.Contains(t, body, "Best fits for this slip")
	assert.Contains(t, body, "Finish my slip")
	assert.Contains(t, body, `data-featured-card="finish"`)
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.Contains(t, body, `data-finish-risk`)
	assert.Contains(t, body, "Safe")
	assert.Contains(t, body, "Balanced")
	assert.Contains(t, body, "Longshot")
	assert.Contains(t, body, "Why?")
	assert.Contains(t, body, "/build/bet/preview")
	assert.Contains(t, body, `data-fit-tag`)
	assert.Contains(t, body, `data-track="add-all-legs"`)
	assert.Contains(t, body, `data-track="add-leg"`)
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.NotContains(t, body, "Quick Picks this week")
	assertEveryPriceChanceHasPercent(t, body)

	safeChip := anchorContaining(t, body, "risk=safe")
	assert.Contains(t, safeChip, fmt.Sprintf(`hx-get="/slips/%d/pick/shelf?risk=safe"`, fixture.slip.ID))
	assert.NotContains(t, safeChip, `aria-current="true"`)
	balancedChip := anchorContaining(t, body, "risk=balanced")
	assert.Contains(t, balancedChip, `aria-current="true"`)

	safeRec := featuredShelfResponse(t, fixture, fixture.slip.ID, "risk=safe")
	require.Equal(t, http.StatusOK, safeRec.Code, safeRec.Body.String())
	safeBody := safeRec.Body.String()
	assert.Contains(t, safeBody, `data-featured-shelf="week_best_fits"`)
	assert.Contains(t, anchorContaining(t, safeBody, "risk=safe"), `aria-current="true"`)
	assert.Contains(t, safeBody, "Finish my slip")
	assertEveryPriceChanceHasPercent(t, safeBody)
}

func TestPickShelfHandlerRendersGameFitsStackAndSingleAdd(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)
	require.NoError(t, fixture.store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{AthleteID: "p-shakir", FullName: "Khalil Shakir", Team: "BUF", Position: "WR", UpdatedAt: time.Now().UTC()},
	}))
	existing, err := fixture.store.OddsForGame(t.Context(), game.ID)
	require.NoError(t, err)
	var fetched time.Time
	for _, row := range existing {
		if row.FetchedAt.After(fetched) {
			fetched = row.FetchedAt
		}
	}
	line := 50.5
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "OVER", Line: &line, Price: -110, FetchedAt: fetched,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "OVER", Line: &line, Price: -110, FetchedAt: fetched,
		},
		{
			GameID: game.ID, Book: "betmgm", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "OVER", Line: &line, Price: -110, FetchedAt: fetched,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "UNDER", Line: &line, Price: -110, FetchedAt: fetched,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "UNDER", Line: &line, Price: -110, FetchedAt: fetched,
		},
		{
			GameID: game.ID, Book: "betmgm", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "UNDER", Line: &line, Price: -110, FetchedAt: fetched,
		},
	})
	require.NoError(t, err)
	rec := featuredShelfResponse(t, fixture, fixture.slip.ID, "game="+game.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, body, "Best fits in this game")
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.Contains(t, body, "Why?")
	assert.Contains(t, body, "/build/bet/preview")
	assert.Contains(t, body, `data-featured-card="same-game-stack"`)
	assert.Contains(t, body, "Same-game stack")
	assert.Contains(t, body, "Books trim correlated same-game payouts")
	assert.Contains(t, body, `data-sgp-tax-note`)
	assert.NotContains(t, body, "Quick Picks this week")
	assertEveryPriceChanceHasPercent(t, body)

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs", fixture.slip.ID))
	assert.Equal(t, "board", form.values.Get("from"))
	assert.Equal(t, "1", form.values.Get("shelf"))
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Contains(t, submitted.Body.String(), `id="pick-body"`)

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
}

func TestPickShelfHandlerMakesNoExtraSyncCalls(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)
	now := time.Now().UTC()
	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	for _, query := range []string{"", "game=" + game.ID, "game=" + game.ID + "&risk=safe"} {
		target := fmt.Sprintf("/slips/%d/pick/shelf", fixture.slip.ID)
		if query != "" {
			target += "?" + query
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}
	assert.Equal(t, 0, refresher.totalCalls(), "featured shelf reads cached rows without paid syncs")
}
