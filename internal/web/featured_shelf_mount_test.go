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
	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestPickBoardMountsWeekShelfInSlateAndDesktopPane(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	seedStarterPickGames(t, fixture)

	rec := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `id="pick-slate-shelf"`)
	assert.Contains(t, body, `id="pick-body-week-shelf"`)
	assert.Contains(t, body, `data-featured-shelf="quick_picks"`)
	assert.Contains(t, body, `data-featured-card="quick-pick"`)
	assert.NotContains(t, body, `id="pick-slate-bases"`)
	assert.NotContains(t, body, "data-quick-picks")
	assert.NotContains(t, body, "data-highlight-leg")
	assert.NotContains(t, body, "data-highlights-wrap")

	// The phone week shelf sits at the top of #pick-slate above the slate filters.
	shelfIdx := strings.Index(body, `id="pick-slate-shelf"`)
	stateIdx := strings.Index(body, `id="pick-state"`)
	require.Greater(t, shelfIdx, -1)
	require.Greater(t, stateIdx, -1)
	assert.Less(t, shelfIdx, stateIdx, "week shelf must mount above the slate filter state")
	assert.NotContains(t, body, `id="pick-q"`)

	// The desktop week shelf replaces the empty right pane and keeps a prompt.
	desktopIdx := strings.Index(body, `id="pick-body-week-shelf"`)
	require.Greater(t, desktopIdx, -1)
	desktopPane := body[desktopIdx:]
	assert.Contains(t, desktopPane, "Pick a game to see its lines and props.")
	assert.Less(t, desktopIdx, strings.Index(body, `id="pick-dock"`))
}

func TestPickBoardMountsGameShelfAtTopOfDetail(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)

	rec := pickBoard(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `id="pick-detail"`)
	assert.Contains(t, body, `data-featured-shelf="game_best_fits"`)
	assert.Contains(t, body, "Best fits in this game")
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.NotContains(t, body, `id="pick-slate-shelf"`)
	assert.NotContains(t, body, `id="pick-body-week-shelf"`)
	assert.NotContains(t, body, "data-highlights-wrap")
	assert.NotContains(t, body, "data-highlight-leg")
	assert.NotContains(t, body, "data-quick-picks")

	detailIdx := strings.Index(body, `id="pick-detail"`)
	shelfIdx := strings.Index(body, `data-featured-shelf="game_best_fits"`)
	marketsIdx := strings.Index(body, `aria-label="Markets"`)
	sectionIdx := strings.Index(body, `data-section=`)
	require.Greater(t, detailIdx, -1)
	require.Greater(t, shelfIdx, -1)
	require.Greater(t, marketsIdx, -1)
	assert.Less(t, detailIdx, shelfIdx, "game shelf must mount inside #pick-detail")
	assert.Less(t, marketsIdx, shelfIdx, "game shelf sits below the sticky header and market tabs")
	if sectionIdx != -1 {
		assert.Less(t, shelfIdx, sectionIdx, "game shelf sits above the first market section")
	}
	assert.NotContains(t, body, `class="hidden sm:block"`)
	shelfTagIdx := strings.Index(body[shelfIdx:], "<details")
	require.Greater(t, shelfTagIdx, -1)
	shelfDetailsEnd := strings.Index(body[shelfIdx+shelfTagIdx:], ">")
	require.Greater(t, shelfDetailsEnd, -1)
	shelfDetailsOpen := body[shelfIdx+shelfTagIdx : shelfIdx+shelfTagIdx+shelfDetailsEnd+1]
	assert.NotContains(t, shelfDetailsOpen, " open", "game shelf starts collapsed on phones")
}

func TestPickBoardWeekShelfShowsFinishAndBestFitsForSlipWithLegs(t *testing.T) {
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

	rec := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, `id="pick-slate-shelf"`)
	assert.Contains(t, body, `id="pick-body-week-shelf"`)
	assert.Contains(t, body, `data-featured-shelf="week_best_fits"`)
	assert.Contains(t, body, "Best fits for this slip")
	assert.Contains(t, body, "Finish my slip")
	assert.Contains(t, body, `data-featured-card="finish"`)
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.NotContains(t, body, "Quick Picks this week")
}

func TestPickBoardShelfAddsUpdatePickBodyAndRefreshDockAndTray(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	seedStarterPickGames(t, fixture)

	page := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, page.Code, page.Body.String())
	batchForm := findForm(
		t,
		page.Body.String(),
		"hx-post",
		fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID),
	)
	assert.Equal(t, "pick", batchForm.values.Get("from"))
	submitted := submitForm(t, fixture.handler, batchForm)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "slip-updated")
	pickBody := submitted.Body.String()
	assert.Contains(t, pickBody, `id="pick-body"`)
	assert.NotContains(t, pickBody, `data-featured-shelf="quick_picks"`)

	dock := pickDock(t, fixture)
	require.Equal(t, http.StatusOK, dock.Code, dock.Body.String())
	assert.Equal(t, 2, strings.Count(dock.Body.String(), `data-dock-tile="`))
	tray := httptest.NewRecorder()
	fixture.handler.ServeHTTP(tray, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	assert.Equal(t, starterBatchLegCount(batchForm.values), strings.Count(tray.Body.String(), "data-leg-delete-btn"))

	// A single shelf add from the Game shelf refreshes #pick-body and fires the
	// same events so the dock and tray reload their legs.
	singleFixture := newSlipFixture(t, 4)
	game := addGame(t, singleFixture, gameKickoff())
	seedAGradeBoardForHubTest(t, singleFixture, game)
	gamePage := pickBoard(t, singleFixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, gamePage.Code, gamePage.Body.String())
	singleForm := findForm(
		t,
		gamePage.Body.String(),
		"hx-post",
		fmt.Sprintf("/slips/%d/legs", singleFixture.slip.ID),
	)
	assert.Equal(t, "pick", singleForm.values.Get("from"))
	assert.Empty(t, singleForm.values.Get("shelf"))
	singleSubmitted := submitForm(t, singleFixture.handler, singleForm)
	require.Equal(t, http.StatusOK, singleSubmitted.Code, singleSubmitted.Body.String())
	assert.Contains(t, singleSubmitted.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, singleSubmitted.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Contains(t, singleSubmitted.Body.String(), `id="pick-body"`)
	assert.Contains(t, singleSubmitted.Body.String(), `data-featured-shelf="game_best_fits"`)

	singleDock := pickDock(t, singleFixture)
	require.Equal(t, http.StatusOK, singleDock.Code, singleDock.Body.String())
	assert.Equal(t, 1, strings.Count(singleDock.Body.String(), `data-dock-tile="`))
	legs, err := singleFixture.store.LegsForSlip(t.Context(), singleFixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	assert.Equal(t, game.ID, *legs[0].GameID)
}

func TestFeaturedShelfWrapsSGPTaxNotesInDivs(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	note := "Books trim correlated same-game payouts"
	raw, err := renderer.RenderPartial("featured-shelf", &webui.FeaturedShelfView{
		Kind:  "week_best_fits",
		Title: "Best fits for this slip",
		QuickPicks: []webui.FeaturedQuickPickView{{
			Name:     "Game-Script Stack",
			SGPNote:  note,
			LegCount: 2,
		}},
		Stack: &webui.FeaturedStackCardView{
			SGPNote:  note,
			LegCount: 2,
		},
	})
	require.NoError(t, err)
	body := string(raw)

	assert.Equal(t, 2, assertSGPTaxNoteWrapped(t, body, note))
	assert.NotContains(
		t,
		body,
		`<p class="border-t border-line px-3 py-1.5 text-2xs text-surface-ink-muted" data-sgp-tax-note>`,
	)
}

func TestPickBoardFeaturedShelvesStayUnder150KB(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	kickoff := gameKickoff()
	var first db.Game
	for i := range 16 {
		game := addSecondGameAt(
			t,
			fixture,
			fmt.Sprintf("401774%03d", i),
			fmt.Sprintf("A%02d", i),
			fmt.Sprintf("H%02d", i),
			fmt.Sprintf("Away %d", i),
			fmt.Sprintf("Home %d", i),
			kickoff.Add(time.Duration(i)*time.Hour),
		)
		seedStarterHubLineOdds(t, fixture, game)
		if i == 0 {
			first = game
		}
	}

	week := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, week.Code, week.Body.String())
	assert.Contains(t, week.Body.String(), `data-featured-shelf="quick_picks"`)
	assert.Less(t, len(week.Body.String()), 150*1024, "Pick board with Week shelf must stay under 150 KB")

	game := pickBoard(t, fixture, "game="+first.ID)
	require.Equal(t, http.StatusOK, game.Code, game.Body.String())
	assert.Contains(t, game.Body.String(), `data-featured-shelf="game_best_fits"`)
	assert.Less(t, len(game.Body.String()), 150*1024, "Pick board with Game shelf must stay under 150 KB")
}
