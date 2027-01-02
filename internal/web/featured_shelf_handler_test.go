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

// buttonContaining returns the full <button> element that holds marker.
func buttonContaining(t *testing.T, body, marker string) string {
	t.Helper()

	idx := strings.Index(body, marker)
	require.NotEqual(t, -1, idx, "missing %s", marker)
	start := strings.LastIndex(body[:idx], "<button")
	require.GreaterOrEqual(t, start, 0, "marker %s is not inside a button", marker)
	endRel := strings.Index(body[idx:], "</button")
	require.GreaterOrEqual(t, endRel, 0, "button for %s is not closed", marker)
	tail := body[idx+endRel:]
	closeRel := strings.Index(tail, ">")
	require.GreaterOrEqual(t, closeRel, 0, "closing tag for %s is malformed", marker)
	return body[start : idx+endRel+closeRel+1]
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
		before := parts[i]
		if len(before) > 400 {
			before = before[len(before)-400:]
		}
		paired := strings.Contains(snippet, "%") || strings.Contains(before, "data-chance-pill=")
		assert.Truef(
			t,
			paired,
			"price-chance pair %d should show its Hit chance percent inline or in a chance pill",
			i,
		)
	}
}

// assertSGPTaxNoteWrapped checks every data-sgp-tax-note row is a div wrapper
// whose contents include the note text, so the details pop-up stays inside the
// styled border row instead of being parsed outside a <p>.
func assertSGPTaxNoteWrapped(t *testing.T, body, note string) int {
	t.Helper()

	count := 0
	for pos := 0; pos < len(body); {
		rel := strings.Index(body[pos:], "data-sgp-tax-note>")
		if rel == -1 {
			break
		}
		idx := pos + rel
		start := strings.LastIndex(body[:idx], "<")
		require.GreaterOrEqual(t, start, 0)
		openTag := body[start:idx]
		assert.Truef(t, strings.HasPrefix(openTag, "<div"), "SGP note wrapper must be a div, got %q", openTag)
		endRel := strings.Index(body[idx:], "</div>")
		require.Positive(t, endRel)
		end := idx + endRel + len("</div>")
		assert.Contains(t, body[start:end], note)
		count++
		pos = end
	}
	require.Positive(t, count, "expected at least one data-sgp-tax-note wrapper")
	return count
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
	assert.Contains(t, body, "data-book-cut-short")
	assert.Contains(t, body, "Cut ")
	assert.NotContains(t, body, "data-parlay-grade")
	assert.NotContains(t, body, "data-book-cut-receipt")
	assert.Contains(t, body, "+ Add")
	assert.Contains(t, body, `data-track="quick-pick-add"`)
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs/batch"`, fixture.slip.ID))
	assert.Contains(t, body, `name="from" value="pick"`)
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
	game1, game2 := seedBestFitsSlate(t, fixture)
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
	finishIdx := strings.Index(body, `data-featured-card="finish"`)
	require.Greater(t, finishIdx, -1)
	finishEnd := strings.Index(body[finishIdx:], "</article>")
	require.Greater(t, finishEnd, -1)
	finishCard := body[finishIdx : finishIdx+finishEnd]
	assert.Contains(t, finishCard, "data-book-cut-short")
	assert.Contains(t, finishCard, "Cut ")
	assert.NotContains(t, finishCard, "data-parlay-grade")
	assert.NotContains(t, finishCard, "data-book-cut-receipt")
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.Contains(t, body, `data-finish-risk`)
	assert.Contains(t, body, "Safe")
	assert.Contains(t, body, "Balanced")
	assert.Contains(t, body, "Longshot")
	assert.Contains(t, body, "Research")
	assert.Contains(t, body, `data-ticket-research-toggle`)
	assert.Contains(t, body, `data-bet-preview-drawer`)
	assert.Contains(t, body, "/build/bet/preview")
	assert.Contains(t, body, `data-fit-tag`)
	assert.Contains(t, body, `data-term-tip=`)
	assert.Contains(t, body, `data-track="add-all-legs"`)
	assert.Contains(t, body, `data-track="add-leg"`)
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.NotContains(t, body, "Quick Picks this week")
	assertEveryPriceChanceHasPercent(t, body)

	fitIdx := strings.Index(body, `data-featured-card="best-fit"`)
	require.Greater(t, fitIdx, -1)
	fitEnd := strings.Index(body[fitIdx:], "</li>")
	require.Greater(t, fitEnd, -1)
	fitCard := body[fitIdx : fitIdx+fitEnd]
	assert.Contains(t, body, `data-best-fit-list`)
	assert.Contains(
		t,
		body,
		`class="ui-ticket-row bg-surface" data-featured-card="best-fit" data-best-fit-card`,
	)
	assert.Contains(t, fitCard, `data-ticket-research-toggle`)
	assert.Contains(t, fitCard, `data-bet-preview-drawer`)
	assert.Contains(t, fitCard, `ui-btn ui-btn--secondary ui-btn--sm`)
	assert.Contains(t, fitCard, `data-chance-pill="`)
	assert.Contains(t, fitCard, "ui-badge ui-badge--pill chance-")
	assert.Contains(t, fitCard, "ui-odds")

	safeChip := buttonContaining(t, body, `data-risk-mode="safe"`)
	assert.Contains(t, safeChip, `data-track="highlight-risk"`)
	assert.Contains(t, safeChip, fmt.Sprintf(`hx-get="/slips/%d/pick/shelf?risk=safe"`, fixture.slip.ID))
	assert.Contains(t, safeChip, `aria-pressed="false"`)
	balancedChip := buttonContaining(t, body, `data-risk-mode="balanced"`)
	assert.Contains(t, balancedChip, `aria-pressed="true"`)

	safeRec := featuredShelfResponse(t, fixture, fixture.slip.ID, "risk=safe")
	require.Equal(t, http.StatusOK, safeRec.Code, safeRec.Body.String())
	safeBody := safeRec.Body.String()
	assert.Contains(t, safeBody, `data-featured-shelf="week_best_fits"`)
	safePressed := buttonContaining(t, safeBody, `data-risk-mode="safe"`)
	assert.Contains(t, safePressed, `aria-pressed="true"`)
	assert.Contains(t, safeBody, `id="pick-state"`, "a shelf swap also refreshes #pick-state out of band")
	assert.Contains(t, safeBody, `name="risk" value="safe"`, "the chosen Finish style lands in #pick-state")
	assert.Contains(t, safeBody, "Finish my slip")
	assertEveryPriceChanceHasPercent(t, safeBody)

	// The chosen Finish style round-trips through #pick-state and the shelf
	// "+ Add" handler, so the refreshed body keeps Longshot active.
	longPage := pickBoard(t, fixture, "risk=longshot")
	require.Equal(t, http.StatusOK, longPage.Code, longPage.Body.String())
	assert.Contains(t, longPage.Body.String(), `name="risk" value="longshot"`)
	assert.Contains(t, buttonContaining(t, longPage.Body.String(), `data-risk-mode="longshot"`), `aria-pressed="true"`)
	addState := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
		"from":        {"pick"},
		"risk":        {"longshot"},
		"game_id":     {game1.ID},
		"market_type": {"SPREAD"},
		"team":        {"BUF"},
		"side":        {"TEAM"},
		"line":        {"-3.5"},
		"odds":        {"110"},
	})
	require.Equal(t, http.StatusOK, addState.Code, addState.Body.String())
	assert.Contains(t, addState.Body.String(), `name="risk" value="longshot"`)
	assert.Contains(t, buttonContaining(t, addState.Body.String(), `data-risk-mode="longshot"`), `aria-pressed="true"`)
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
	seedPromisingStackStats(t, fixture, game, "p-allen", "QB", "p-shakir", "WR")
	rec := featuredShelfResponse(t, fixture, fixture.slip.ID, "game="+game.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, body, "Best fits in this game")
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.Contains(t, body, "Research")
	assert.Contains(t, body, `data-ticket-research-toggle`)
	assert.Contains(t, body, `data-bet-preview-drawer`)
	assert.Contains(t, body, "/build/bet/preview")
	assert.Contains(t, body, `data-featured-card="same-game-stack"`)
	stackIdx := strings.Index(body, `data-featured-card="same-game-stack"`)
	require.Greater(t, stackIdx, -1)
	stackEnd := strings.Index(body[stackIdx:], "</article>")
	require.Greater(t, stackEnd, -1)
	stackCard := body[stackIdx : stackIdx+stackEnd]
	assert.Contains(t, stackCard, "data-book-cut-short")
	assert.Contains(t, stackCard, "Cut ")
	assert.NotContains(t, stackCard, "data-parlay-grade")
	assert.NotContains(t, stackCard, "data-book-cut-receipt")
	assert.Contains(t, body, "Same-game stack")
	assert.Contains(t, body, "Books trim correlated same-game payouts")
	assert.Contains(t, body, `data-sgp-tax-note`)
	assert.Contains(t, body, `data-term-tip="sgp-tax"`)
	assertSGPTaxNoteWrapped(t, body, "Books trim correlated same-game payouts")
	assert.NotContains(t, body, "Quick Picks this week")
	assertEveryPriceChanceHasPercent(t, body)

	form := findFormWithField(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), "game_id", game.ID)
	assert.Equal(t, "pick", form.values.Get("from"))
	assert.Empty(t, form.values.Get("shelf"))
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Contains(t, submitted.Body.String(), `id="pick-body"`)

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
}

func TestPickSlateRefreshKeepsFinishAddForm(t *testing.T) {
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
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/slate", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `data-featured-card="finish"`)
	idx := strings.Index(body, `data-featured-card="finish"`)
	require.NotEqual(t, -1, idx)
	end := strings.Index(body[idx:], "</article>")
	require.Positive(t, end)
	finish := body[idx : idx+end]
	assert.Contains(t, finish, "+ Add")
	assert.Contains(t, finish, fmt.Sprintf(`hx-post="/slips/%d/legs/batch"`, fixture.slip.ID))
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
