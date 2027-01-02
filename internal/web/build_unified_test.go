package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func buildPage(t *testing.T, handler http.Handler, query string) *httptest.ResponseRecorder {
	t.Helper()
	target := "/build"
	if query != "" {
		target += "?" + query
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	return rec
}

func TestBuildRouteRendersUnifiedPickShellWithTargetSwitcher(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	seedStarterHubLineOdds(t, fixture, game)
	other, err := fixture.store.CreateSlip(
		t.Context(), fixture.group.ID, fixture.week.ID, nil,
		"Club Main", db.SlateScopeFullWeek, 3, []int64{fixture.user.ID},
	)
	require.NoError(t, err)

	rec := buildPage(t, fixture.handler, fmt.Sprintf("slip_id=%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	// Same game-first markup as the focused pick board.
	assert.Contains(t, body, `id="pick-body"`)
	assert.Contains(t, body, `id="pick-slate"`)
	assert.Contains(t, body, `id="pick-dock"`)
	assert.Contains(t, body, `id="pick-tray-sheet"`)
	assert.Contains(t, body, fmt.Sprintf(`data-slip-id="%d"`, fixture.slip.ID))
	assert.Contains(t, body, `data-build-mode="1"`)

	// Build bottom tab is active and the bottom-tab entry has no back arrow or top switcher.
	assert.Regexp(t, `(?s)<a\s+href="/build"[^>]*aria-current="page"[^>]*>.*?Build</a`, body)
	assert.NotContains(t, body, `data-back`, "main Build entry has no back arrow")
	assert.NotContains(t, body, `data-build-slip-switcher`)
	assert.NotContains(t, body, `id="build-slip-select"`)
	assert.NotContains(t, body, "+ New draft")
	assert.Contains(t, body, "Week 9")

	// The focused pick board keeps its own back chrome without the switcher.
	focused := pickBoard(t, fixture, "")
	require.Equal(t, http.StatusOK, focused.Code, focused.Body.String())
	focusedBody := focused.Body.String()
	assert.Contains(t, focusedBody, `id="pick-slate"`)
	assert.Contains(t, focusedBody, `id="pick-dock"`)
	assert.Contains(t, focusedBody, `data-back`)
	assert.NotContains(t, focusedBody, `data-build-slip-switcher`)
	assert.NotContains(t, focusedBody, `id="build-slip-select"`)

	// Switching via ?slip_id selects another open club slip.
	switched := buildPage(t, fixture.handler, fmt.Sprintf("slip_id=%d", other.ID))
	require.Equal(t, http.StatusOK, switched.Code, switched.Body.String())
	assert.Contains(t, switched.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, other.ID))
	assert.Contains(t, switched.Body.String(), "Club Main")

	// An open game yields the same detail markup on both entry points.
	buildGame := buildPage(t, fixture.handler, fmt.Sprintf("slip_id=%d&game=%s", fixture.slip.ID, game.ID))
	require.Equal(t, http.StatusOK, buildGame.Code, buildGame.Body.String())
	assert.Contains(t, buildGame.Body.String(), `id="pick-detail"`)
	assert.Contains(t, buildGame.Body.String(), fmt.Sprintf(`data-game="%s"`, game.ID))
	assert.NotContains(t, buildGame.Body.String(), `title="Research this game"`)
	focusedGame := pickBoard(t, fixture, "game="+game.ID)
	require.Equal(t, http.StatusOK, focusedGame.Code, focusedGame.Body.String())
	assert.Contains(t, focusedGame.Body.String(), `id="pick-detail"`)
	assert.Contains(t, focusedGame.Body.String(), fmt.Sprintf(`data-game="%s"`, game.ID))
	assert.NotContains(t, focusedGame.Body.String(), `title="Research this game"`)

	// ?draft=1 creates and selects the viewer's Draft slip even with an open slip.
	draftRec := buildPage(t, fixture.handler, "draft=1")
	require.Equal(t, http.StatusOK, draftRec.Code, draftRec.Body.String())
	draft, found, err := fixture.store.DraftSlipForWeek(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, draftRec.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, draft.ID))
	assert.Contains(t, draftRec.Body.String(), "Build a slip")
}

func TestBuildRouteDraftFallbackCreatesAndReusesDraft(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedStarterHubLineOdds(t, fixture, game)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	rec := buildPage(t, fixture.handler, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	draft, found, err := fixture.store.DraftSlipForWeek(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	require.True(t, found)
	body := rec.Body.String()
	assert.Contains(t, body, fmt.Sprintf(`data-slip-id="%d"`, draft.ID))
	assert.Contains(t, body, `data-draft-badge`)
	assert.Contains(t, body, "Build a slip")
	assert.Contains(t, body, `id="pick-body"`)

	again := buildPage(t, fixture.handler, "")
	require.Equal(t, http.StatusOK, again.Code, again.Body.String())
	assert.Contains(t, again.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, draft.ID))

	// No games stored for the latest week still renders the unified empty state.
	emptyFixture := newSlipFixture(t, 2)
	empty := buildPage(t, emptyFixture.handler, "")
	require.Equal(t, http.StatusOK, empty.Code, empty.Body.String())
	assert.Contains(t, empty.Body.String(), `id="pick-body"`)
	assert.Contains(t, empty.Body.String(), "No games are stored for this week yet.")
}

func TestBuildRouteWithoutWeekOmitsDockAndZeroSlipLinks(t *testing.T) {
	t.Parallel()

	handler := newShell(t)
	rec := buildPage(t, handler, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, "Build a slip")
	assert.Contains(t, body, "No games are stored for this week yet.")
	assert.NotContains(t, body, `/slips/0`)
	assert.NotContains(t, body, `data-slip-id="0"`)
	assert.NotContains(t, body, `id="pick-dock"`)
	assert.NotContains(t, body, `id="pick-tray-sheet"`)
	assert.NotContains(t, body, `id="pick-boost-bar"`)
}

func TestBuildRoutePreservesBuildURLOnHTMXPushesAndReload(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game, _ := seedSignalBoard(t, fixture)

	page := buildPage(t, fixture.handler, fmt.Sprintf("slip_id=%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, page.Code, page.Body.String())
	pageBody := page.Body.String()
	assert.Contains(t, pageBody, fmt.Sprintf(`hx-get="/slips/%d/pick/results"`, fixture.slip.ID))
	assert.Contains(t, pageBody, fmt.Sprintf(`hx-push-url="/build?game=%s&amp;slip_id=%d"`, game.ID, fixture.slip.ID))
	assert.Contains(
		t,
		pageBody,
		fmt.Sprintf(`href="/slips/%d/pick/signals?build=1&amp;sig=ev"`, fixture.slip.ID),
		"signal chips are plain links to the Signals screen that keep Build mode",
	)

	// A filter swap pushes /build, not the partial URL, and keeps the build
	// flag in #pick-state for the next request. Legacy ?q= is dropped.
	searchRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		searchRec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/results?build=1&q=allen", fixture.slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, searchRec.Code, searchRec.Body.String())
	assert.Equal(t, fmt.Sprintf("/build?slip_id=%d", fixture.slip.ID), searchRec.Header().Get("Hx-Push-Url"))
	assert.Contains(t, searchRec.Body.String(), `name="build" value="1"`)
	assert.NotContains(t, searchRec.Header().Get("Hx-Push-Url"), "build=1")
	assert.NotContains(t, searchRec.Header().Get("Hx-Push-Url"), "q=allen")

	// Partial swaps ignore the retired sig param and keep the pushed /build URL.
	filterRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		filterRec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/results?build=1&game=%s&sig=good_price", fixture.slip.ID, game.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, filterRec.Code, filterRec.Body.String())
	pushURL := filterRec.Header().Get("Hx-Push-Url")
	parsed, err := url.Parse(pushURL)
	require.NoError(t, err)
	assert.Equal(t, "/build", parsed.Path)
	assert.Equal(t, strconv.FormatInt(fixture.slip.ID, 10), parsed.Query().Get("slip_id"))
	assert.Equal(t, game.ID, parsed.Query().Get("game"))
	assert.Empty(t, parsed.Query().Get("sig"), "the board drops the retired signal param")
	assert.Empty(t, parsed.Query().Get("build"))

	// Reloading the pushed /build URL renders the unified shell with the game
	// preserved, not the retired explorer.
	reloadRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		reloadRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, pushURL, nil),
	)
	require.Equal(t, http.StatusOK, reloadRec.Code, reloadRec.Body.String())
	reloadBody := reloadRec.Body.String()
	assert.Contains(t, reloadBody, `data-build-mode="1"`)
	assert.Contains(t, reloadBody, `id="pick-detail"`)
	assert.Contains(t, reloadBody, fmt.Sprintf(`data-game="%s"`, game.ID))
	assert.NotContains(t, reloadBody, `name="sig"`)

	// Detail and slate partial swaps also carry the build flag forward.
	detailRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		detailRec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/detail?build=1&game=%s&sig=ev", fixture.slip.ID, game.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, detailRec.Code, detailRec.Body.String())
	assert.Contains(t, detailRec.Body.String(), `name="build" value="1"`)
	assert.Contains(t, detailRec.Body.String(), `hx-push-url="/build?`)
	assert.NotContains(t, detailRec.Body.String(), `name="sig"`)

	slateRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		slateRec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/slate?build=1", fixture.slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, slateRec.Code, slateRec.Body.String())
	assert.Contains(t, slateRec.Body.String(), `name="build" value="1"`)
}

func TestBuildRouteMakesZeroCreditCallsAndRendersBoostGoals(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))
	seedStarterHubLineOdds(t, fixture, games[0])
	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	rec := buildPage(t, handler, fmt.Sprintf("slip_id=%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Equal(t, 0, refresher.totalCalls(), "GET /build must read cached rows only")
	assert.Contains(t, body, `id="pick-body"`)
	assert.Contains(t, body, `id="pick-boost-bar"`)
	assert.Contains(t, body, `data-boost-goal-bar`)
	assert.Contains(t, body, "Profit boost")

	// Opening a game in the full-page URL still makes no provider calls on this
	// cached read; pick-time syncs stay behind explicit HTMX interactions.
	gameRec := buildPage(t, handler, fmt.Sprintf("slip_id=%d&game=%s", fixture.slip.ID, games[0].ID))
	require.Equal(t, http.StatusOK, gameRec.Code, gameRec.Body.String())
	assert.Equal(t, 0, refresher.totalCalls())

	// Applying a boost preset via results pushes the /build URL and swaps the
	// boost bar out of band.
	applyRec := httptest.NewRecorder()
	handler.ServeHTTP(
		applyRec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet,
			fmt.Sprintf(
				"/slips/%d/pick/results?build=1&bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300&boost_sync=1",
				fixture.slip.ID,
			),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, applyRec.Code, applyRec.Body.String())
	pushURL := applyRec.Header().Get("Hx-Push-Url")
	parsed, err := url.Parse(pushURL)
	require.NoError(t, err)
	assert.Equal(t, "/build", parsed.Path)
	assert.Equal(t, strconv.FormatInt(fixture.slip.ID, 10), parsed.Query().Get("slip_id"))
	assert.Equal(t, "draftkings", parsed.Query().Get("bb"))
	assert.Equal(t, "25", parsed.Query().Get("bp"))
	assert.Equal(t, "sgp_plus", parsed.Query().Get("bt"))
	assert.Equal(t, "3", parsed.Query().Get("bl"))
	assert.Equal(t, "300", parsed.Query().Get("bo"))
	assert.Empty(t, parsed.Query().Get("build"))
	assert.Contains(t, applyRec.Body.String(), `id="pick-boost-bar" hx-swap-oob="true"`)
	assert.Contains(t, applyRec.Body.String(), `data-boost-active="1"`)

	// Reloading the pushed boost URL keeps the active boost goal on /build.
	reload := httptest.NewRecorder()
	handler.ServeHTTP(reload, httptest.NewRequestWithContext(t.Context(), http.MethodGet, pushURL, nil))
	require.Equal(t, http.StatusOK, reload.Code, reload.Body.String())
	assert.Contains(t, reload.Body.String(), `data-build-mode="1"`)
	assert.Contains(t, reload.Body.String(), `data-boost-active="1"`)
	assert.Contains(t, reload.Body.String(), `value="draftkings" selected`)

	// boost_open=1 opens the boost dialog on the unified Build page.
	openRec := buildPage(t, handler, fmt.Sprintf("slip_id=%d&boost_open=1", fixture.slip.ID))
	require.Equal(t, http.StatusOK, openRec.Code, openRec.Body.String())
	assert.Contains(t, openRec.Body.String(), `id="pick-boost-dialog"`)
	assert.Contains(t, openRec.Body.String(), `data-boost-open="1"`)
	assert.Equal(t, 0, refresher.totalCalls(), "full-page Build reads never kick paid syncs")
}

func TestBuildRouteVersusPrivacyHoldsOnTargetSlip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedStarterHubLineOdds(t, fixture, game)
	opponent, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Opponent", "opp-build@example.com", "google-opp-build", "",
	)
	require.NoError(t, err)
	versusSlip, err := fixture.store.CreateSlipWithOptions(
		t.Context(), fixture.group.ID, fixture.week.ID, nil,
		"Head to Head", db.SlateScopeFullWeek, 2,
		[]int64{fixture.user.ID, opponent.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	line := -3.5
	secretTeam := "SUPERSECRET_TEAM"
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     versusSlip.ID,
		UserID:     opponent.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Team:       new(secretTeam),
		Line:       &line,
		Selection:  "SUPERSECRET_PICK -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	rec := buildPage(t, fixture.handler, fmt.Sprintf("slip_id=%d", versusSlip.ID))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, "Head to Head")
	assert.Contains(t, body, `id="pick-body"`)
	assert.Contains(t, body, `data-versus-rules-bar`)
	assert.NotContains(t, body, "SUPERSECRET_PICK")
	assert.NotContains(t, body, "SUPERSECRET_TEAM")
}

func TestBuildRouteQuickPicksAddThroughPickBody(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	seedStarterPickGames(t, fixture)

	rec := buildPage(t, fixture.handler, fmt.Sprintf("slip_id=%d", fixture.slip.ID))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-featured-shelf="quick_picks"`)
	assert.Contains(t, body, "Quick Picks this week")
	assert.Contains(t, body, "+ Add")
	assert.NotContains(t, body, "Starter Base")
	assert.NotContains(t, body, "Load base")

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	assert.Equal(t, "pick", form.values.Get("from"))
	assert.Equal(t, "1", form.values.Get("build"))
	added := starterBatchLegCount(form.values)
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "slip-updated")
	submittedBody := submitted.Body.String()
	assert.Contains(t, submittedBody, `id="pick-body"`)
	assert.Contains(t, submittedBody, `name="build" value="1"`)
	assert.Contains(t, submittedBody, `data-featured-shelf="week_best_fits"`)
	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, added)
	assert.Less(t, len(body), 150*1024, "Build page with Quick Picks must stay under 150 KB")
}

func TestBuildShelfResearchLinksReturnToBuildWithoutRetiredParams(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	games := seedStarterPickGames(t, fixture)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(games[1].ID),
		MarketType: "SPREAD",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Line:       new(-3.0),
		Odds:       -110,
		Selection:  "KC -3",
	})
	rec := buildPage(
		t,
		fixture.handler,
		fmt.Sprintf("slip_id=%d&q=KC&sig=good_price", fixture.slip.ID),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-featured-card="best-fit"`)
	assert.Contains(
		t,
		body,
		fmt.Sprintf("from=%%2Fbuild%%3Fslip_id%%3D%d", fixture.slip.ID),
		"Build shelf research links return to /build without retired filters",
	)
	assert.NotContains(t, body, "q%3DKC", "retired search text is not carried into shelf links")
	assert.NotContains(t, body, "%3Fsig%3D", "retired signal text is not carried into shelf links")

	natural := html.UnescapeString(body)
	chip := anchorContaining(t, natural, `data-signal-chip="good_price"`)
	assert.Contains(t, chip, fmt.Sprintf(`href="/slips/%d/pick/signals?build=1&sig=good_price"`, fixture.slip.ID))
	assert.NotContains(t, chip, "hx-get")
}

func TestRetiredSlipBuilderRoutesAndTemplatesAreGone(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	seedStarterHubLineOdds(t, fixture, game)

	for _, path := range []string{"/build/view", "/build/workbench", "/build/suggest"} {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(
			rec,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil),
		)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
	}

	// Old explorer-only query params no longer dispatch to a Slip Builder view.
	legacy := buildPage(t, fixture.handler, fmt.Sprintf("slip_id=%d&view=search&game_id=%s", fixture.slip.ID, game.ID))
	require.Equal(t, http.StatusOK, legacy.Code, legacy.Body.String())
	body := legacy.Body.String()
	assert.Contains(t, body, `id="pick-body"`)
	assert.Contains(t, body, `data-featured-shelf="quick_picks"`)
	assert.NotContains(t, body, `id="research-explore"`)
	assert.NotContains(t, body, `id="build-workbench"`)
	assert.NotContains(t, body, "For your slip")

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	for _, name := range []string{"research-explore", "research-best-fits", "research-game-scripts", "build-workbench"} {
		_, err := renderer.RenderPartial(name, nil)
		require.Error(t, err, "retired partial %q must not be mounted", name)
	}
	_, err = renderer.Render("research", nil)
	require.Error(t, err, "retired research page must not be mounted")
}
