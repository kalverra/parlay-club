package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func buildWorkbenchTestHandler(
	t *testing.T,
	fixture *slipFixture,
	user db.User,
	group db.Group,
) http.Handler {
	t.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		Store:  fixture.store,
		Slips:  slips.New(fixture.store, hub, nil),
		Stream: live.NewStream(hub, func(int64) bool { return false }),
	})
}

func TestBuildWorkbenchDraftFallbackAndReuse(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	addGame(t, fixture, gameKickoff())
	// Close the fixture's default open slip so no editable open slip exists.
	require.NoError(t, fixture.store.SetSlipStatus(ctx, fixture.slip.ID, db.SlipLocked))
	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)

	// No open slip exists: GET /build seamlessly creates and binds a Draft
	// slip inside the unified pick shell.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	draft, found, err := fixture.store.DraftSlipForWeek(ctx, fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)

	assert.Contains(t, body, `id="pick-body"`)
	assert.Contains(t, body, `data-build-mode="1"`)
	assert.Contains(t, body, `id="build-slip-select"`)
	assert.Contains(t, body, "Build a slip")
	assert.Contains(t, body, "Draft slip")
	assert.Contains(t, body, `href="/build?draft=1"`)
	assert.NotContains(t, body, `id="build-workbench"`)
	assert.Contains(t, body, fmt.Sprintf(`data-slip-id="%d"`, draft.ID))
	assert.Contains(t, body, fmt.Sprintf(`value="/build?slip_id=%d" selected`, draft.ID))

	// A second visit reuses the same Draft slip without creating a duplicate.
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, rec2.Code)
	assert.Contains(t, rec2.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, draft.ID))
}

func TestBuildWorkbenchSelectsActiveOpenSlipAndSwitches(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	addGame(t, fixture, gameKickoff())

	openSlip, err := fixture.store.CreateSlip(
		ctx, fixture.group.ID, fixture.week.ID, nil,
		"Club Main", db.SlateScopeSundayMain, 3, []int64{fixture.user.ID},
	)
	require.NoError(t, err)

	// Another group's slip must not be selectable via ?slip_id=.
	otherUser, err := fixture.store.CreateUserWithIdentity(ctx, "Other", "other@example.com", "google-other", "")
	require.NoError(t, err)
	otherGroup, err := fixture.store.Create(ctx, otherUser.ID, "Other Group")
	require.NoError(t, err)
	otherSlip, err := fixture.store.CreateSlip(
		ctx, otherGroup.ID, fixture.week.ID, nil,
		"Private Other Slip", db.SlateScopeSundayMain, 2, []int64{otherUser.ID},
	)
	require.NoError(t, err)

	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)

	// Default prefers the editable open slip.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, fmt.Sprintf(`data-slip-id="%d"`, openSlip.ID))
	assert.Contains(t, body, "Club Main")
	assert.Contains(t, body, `id="build-slip-select"`)
	assert.Contains(t, body, "+ New draft")

	// ?slip_id= pointing to another group's slip falls back safely to own open slip.
	crossRec := httptest.NewRecorder()
	handler.ServeHTTP(
		crossRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/build?slip_id=%d", otherSlip.ID), nil),
	)
	require.Equal(t, http.StatusOK, crossRec.Code)
	assert.Contains(t, crossRec.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, openSlip.ID))
	assert.NotContains(t, crossRec.Body.String(), "Private Other Slip")

	// ?draft=1 creates and switches to a Draft slip.
	draftRec := httptest.NewRecorder()
	handler.ServeHTTP(draftRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build?draft=1", nil))
	require.Equal(t, http.StatusOK, draftRec.Code)
	draft, found, err := fixture.store.DraftSlipForWeek(ctx, fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, draftRec.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, draft.ID))
	assert.Contains(t, draftRec.Body.String(), `id="build-slip-select"`)
	assert.Contains(t, draftRec.Body.String(), fmt.Sprintf(`value="/build?slip_id=%d" selected`, draft.ID))
}

func TestBuildWorkbenchAddAndRemoveLegHTMX(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	game1 := addGame(t, fixture, gameKickoff())
	game2, err := fixture.store.UpsertGame(ctx, db.Game{
		ID:         "401772002",
		WeekID:     fixture.week.ID,
		HomeTeam:   "DEN",
		AwayTeam:   "KC",
		HomeName:   "Denver Broncos",
		AwayName:   "Kansas City Chiefs",
		HomeESPNID: "7",
		AwayESPNID: "12",
		Kickoff:    gameKickoff().Add(72 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)

	draft, err := fixture.store.FindOrCreateDraftSlip(ctx, fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)

	// Add first leg via POST /slips/{id}/legs with from=build.
	form1 := url.Values{
		"from":        {"build"},
		"game_id":     {game1.ID},
		"market_type": {"SPREAD"},
		"team":        {game1.HomeTeam},
		"line":        {"-3.5"},
		"odds":        {"-110"},
	}
	addReq1 := httptest.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", draft.ID),
		strings.NewReader(form1.Encode()),
	)
	addReq1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addRec1 := httptest.NewRecorder()
	handler.ServeHTTP(addRec1, addReq1)
	require.Equal(t, http.StatusOK, addRec1.Code)
	assert.Equal(t, "build-updated, slip-updated", addRec1.Header().Get("Hx-Trigger"))
	addBody1 := addRec1.Body.String()
	assert.Contains(t, addBody1, `hx-swap-oob="outerHTML:#build-workbench"`)
	assert.Contains(t, addBody1, game1.HomeTeam+" -3.5")
	assert.Contains(t, addBody1, `data-slip-compounding`)
	assert.Contains(t, addBody1, `data-pacing-line`)

	// Add second leg to exercise Parlay grade and hit-chance staircase.
	form2 := url.Values{
		"from":        {"build"},
		"game_id":     {game2.ID},
		"market_type": {"TOTAL"},
		"side":        {"OVER"},
		"line":        {"46.5"},
		"odds":        {"-110"},
	}
	addReq2 := httptest.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs", draft.ID),
		strings.NewReader(form2.Encode()),
	)
	addReq2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addRec2 := httptest.NewRecorder()
	handler.ServeHTTP(addRec2, addReq2)
	require.Equal(t, http.StatusOK, addRec2.Code)
	addBody2 := addRec2.Body.String()
	assert.Contains(t, addBody2, "2 legs")
	assert.Contains(t, addBody2, "Over 46.5")
	assert.Contains(t, addBody2, `data-compounding-staircase`)

	// Fetch leg ID through slips.LoadPicks and delete it via DELETE /legs/{id}?from=build.
	picks, err := slips.LoadPicks(ctx, fixture.store, draft, fixture.user.ID, time.Now().UTC(), slips.GamesNever)
	require.NoError(t, err)
	require.Len(t, picks.Mine, 2)

	delReq := httptest.NewRequestWithContext(
		ctx,
		http.MethodDelete,
		fmt.Sprintf("/legs/%d?from=build", picks.Mine[1].ID),
		nil,
	)
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	require.Equal(t, http.StatusOK, delRec.Code)
	assert.Equal(t, "build-updated, slip-updated", delRec.Header().Get("Hx-Trigger"))
	delBody := delRec.Body.String()
	assert.Contains(t, delBody, `id="build-workbench"`)
	assert.NotContains(t, delBody, "hx-swap-oob")
	assert.Contains(t, delBody, "1 leg")
	assert.NotContains(t, delBody, "Over 46.5")
}

func TestBuildWorkbenchHidesOpponentVersusLegs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	opponent, err := fixture.store.CreateUserWithIdentity(ctx, "Opponent", "opp@example.com", "google-opp", "")
	require.NoError(t, err)

	versusSlip, err := fixture.store.CreateSlipWithOptions(
		ctx, fixture.group.ID, fixture.week.ID, nil,
		"Head to Head", db.SlateScopeSundayMain, 2,
		[]int64{fixture.user.ID, opponent.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	line := -3.5
	oppTeam := "SUPERSECRET_TEAM"
	_, err = fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     versusSlip.ID,
		UserID:     opponent.ID,
		GameID:     &game.ID,
		MarketType: "SPREAD",
		Team:       &oppTeam,
		Line:       &line,
		Selection:  "SUPERSECRET_PICK -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/build?slip_id=%d", versusSlip.ID), nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Head to Head")
	assert.NotContains(t, body, "SUPERSECRET_PICK")
}

func TestBuildViewSwitcherAndExploreSlipImpact(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	game1 := addGame(t, fixture, gameKickoff())
	game2, err := fixture.store.UpsertGame(ctx, db.Game{
		ID:         "401772002",
		WeekID:     fixture.week.ID,
		HomeTeam:   "DEN",
		AwayTeam:   "KC",
		HomeName:   "Denver Broncos",
		AwayName:   "Kansas City Chiefs",
		HomeESPNID: "7",
		AwayESPNID: "12",
		Kickoff:    gameKickoff().Add(72 * time.Hour),
		Status:     db.GameScheduled,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)

	seedResearchExplorer(t, fixture, game1)
	fetched := time.Now().UTC()
	denLine := -2.5
	_, err = fixture.store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game2.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "DEN",
			Side:       "TEAM",
			Line:       &denLine,
			Price:      -110,
			FetchedAt:  fetched,
		},
		{
			GameID:     game2.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "DEN",
			Side:       "TEAM",
			Line:       &denLine,
			Price:      -110,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)

	// Close the default open slip so /build binds to a fresh Draft slip.
	require.NoError(t, fixture.store.SetSlipStatus(ctx, fixture.slip.ID, db.SlipLocked))
	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)

	// 1. The unified /build shell renders the pick board with the Draft slip
	// selected as the target.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	draft, found, err := fixture.store.DraftSlipForWeek(ctx, fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)

	assert.Contains(t, body, `id="pick-body"`)
	assert.Contains(t, body, `data-build-mode="1"`)
	assert.Contains(t, body, `id="build-slip-select"`)
	assert.Contains(t, body, fmt.Sprintf(`value="/build?slip_id=%d" selected`, draft.ID))
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pick/results"`, draft.ID))
	assert.Contains(t, body, `id="pick-dock"`)
	assert.NotContains(t, body, `data-build-view-switcher`)
	assert.NotContains(t, body, `data-build-view-panel="slip"`)

	// 2. Switching to Best Fits and Game Scripts via HTMX swaps cleanly and keeps slip_id.
	fitsRec := httptest.NewRecorder()
	handler.ServeHTTP(
		fitsRec,
		httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			fmt.Sprintf("/build/view?view=slip&slip_id=%d", draft.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, fitsRec.Code)
	assert.Equal(t, fmt.Sprintf("/build?slip_id=%d", draft.ID), fitsRec.Header().Get("Hx-Push-Url"))
	assert.Contains(t, fitsRec.Body.String(), `data-build-view-panel="slip"`)
	assert.Contains(t, fitsRec.Body.String(), `data-best-fit-card`)

	scriptsRec := httptest.NewRecorder()
	handler.ServeHTTP(
		scriptsRec,
		httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			fmt.Sprintf("/build/view?view=games&slip_id=%d", draft.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, scriptsRec.Code)
	assert.Equal(t, fmt.Sprintf("/build?slip_id=%d&view=games", draft.ID), scriptsRec.Header().Get("Hx-Push-Url"))
	assert.Contains(t, scriptsRec.Body.String(), `data-build-view-panel="games"`)

	// 3. Adding a leg from game1 marks that card "On slip" in Explore, warns
	// same-game cards about SGP tax, and marks game2 cards as cross-game fit.
	passLine := 265.5
	passSide := "OVER"
	passPlayer := "Josh Allen"
	passPlayerID := "3918298"
	passTeam := "BUF"
	_, err = fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     draft.ID,
		UserID:     fixture.user.ID,
		GameID:     &game1.ID,
		MarketType: "PASS_YDS",
		Team:       &passTeam,
		PlayerID:   &passPlayerID,
		PlayerName: &passPlayer,
		Side:       &passSide,
		Line:       &passLine,
		Selection:  "Josh Allen Over 265.5 Pass Yds",
		Odds:       -110,
	})
	require.NoError(t, err)

	afterRec := httptest.NewRecorder()
	handler.ServeHTTP(
		afterRec,
		httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			fmt.Sprintf("/build/view?view=search&slip_id=%d", draft.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, afterRec.Code)
	afterBody := afterRec.Body.String()
	assert.Contains(t, afterBody, "On slip")
	assert.Contains(t, afterBody, "Same game as another leg")
	assert.Contains(t, afterBody, "Different game from your other legs")
	assert.Contains(t, afterBody, "Adds ")
}

func TestExploreSlipImpactRespectsVersusPrivacy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)

	opponent, err := fixture.store.CreateUserWithIdentity(
		ctx,
		"Opponent",
		"opp-impact@example.com",
		"google-opp-impact",
		"",
	)
	require.NoError(t, err)
	versusSlip, err := fixture.store.CreateSlipWithOptions(
		ctx, fixture.group.ID, fixture.week.ID, nil,
		"Private Versus", db.SlateScopeSundayMain, 2,
		[]int64{fixture.user.ID, opponent.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	// Opponent already picked Josh Allen Over 265.5 Pass Yds (same game).
	passLine := 265.5
	passSide := "OVER"
	passPlayer := "Josh Allen"
	passPlayerID := "3918298"
	passTeam := "BUF"
	_, err = fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     versusSlip.ID,
		UserID:     opponent.ID,
		GameID:     &game.ID,
		MarketType: "PASS_YDS",
		Team:       &passTeam,
		PlayerID:   &passPlayerID,
		PlayerName: &passPlayer,
		Side:       &passSide,
		Line:       &passLine,
		Selection:  "SUPERSECRET_VERSUS_LEG",
		Odds:       -110,
	})
	require.NoError(t, err)

	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			fmt.Sprintf("/build/view?slip_id=%d", versusSlip.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.NotContains(t, body, "SUPERSECRET_VERSUS_LEG")
	assert.NotContains(
		t,
		body,
		"Same game as another leg",
		"opponent's unrevealed Versus leg must not influence Slip Impact",
	)
	assert.Contains(t, body, "Starts your slip at Grade")
}

func TestBuildWorkbenchEndpoint(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	opponent, err := fixture.store.CreateUserWithIdentity(
		ctx, "Opponent", "opp-wb@example.com", "google-opp-wb", "",
	)
	require.NoError(t, err)

	versusSlip, err := fixture.store.CreateSlipWithOptions(
		ctx, fixture.group.ID, fixture.week.ID, nil,
		"WB Versus", db.SlateScopeSundayMain, 2,
		[]int64{fixture.user.ID, opponent.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	line := -3.5
	oppTeam := "WB_SECRET_TEAM"
	_, err = fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     versusSlip.ID,
		UserID:     opponent.ID,
		GameID:     &game.ID,
		MarketType: "SPREAD",
		Team:       &oppTeam,
		Line:       &line,
		Selection:  "WB_SECRET_PICK -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)

	// Default GET /build/workbench returns the partial without OOB.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build/workbench", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `id="build-workbench"`)
	assert.NotContains(t, body, "hx-swap-oob")
	assert.Contains(t, body, fmt.Sprintf(`data-slip-id="%d"`, versusSlip.ID))

	// ?oob=1 wraps with hx-swap-oob.
	oobRec := httptest.NewRecorder()
	handler.ServeHTTP(oobRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build/workbench?oob=1", nil))
	require.Equal(t, http.StatusOK, oobRec.Code)
	assert.Contains(t, oobRec.Body.String(), `hx-swap-oob="outerHTML:#build-workbench"`)

	// ?draft=1 creates and returns the Draft slip.
	draftRec := httptest.NewRecorder()
	handler.ServeHTTP(draftRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build/workbench?draft=1", nil))
	require.Equal(t, http.StatusOK, draftRec.Code)
	draft, found, err := fixture.store.DraftSlipForWeek(ctx, fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, draftRec.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, draft.ID))

	// Versus privacy holds on /build/workbench?slip_id=<versusID>.
	versusRec := httptest.NewRecorder()
	handler.ServeHTTP(
		versusRec,
		httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/build/workbench?slip_id=%d", versusSlip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, versusRec.Code)
	assert.Contains(t, versusRec.Body.String(), "WB Versus")
	assert.NotContains(t, versusRec.Body.String(), "WB_SECRET_PICK")
}

func TestBuildRejectsUnjoinedSlipAndNormalizesStaleSlipID(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)

	// Another open slip in the SAME group that fixture.user has NOT joined.
	otherUser, err := fixture.store.CreateUserWithIdentity(
		ctx, "Other Member", "other-unjoined@example.com", "google-other-unjoined", "",
	)
	require.NoError(t, err)
	unjoinedSlip, err := fixture.store.CreateSlip(
		ctx, fixture.group.ID, fixture.week.ID, nil,
		"Unjoined Club Slip", db.SlateScopeSundayMain, 2,
		[]int64{otherUser.ID},
	)
	require.NoError(t, err)

	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)

	// Full-page GET /build?slip_id=<unjoined> falls back to fixture.slip and
	// normalizes view switcher tabs away from the rejected ID.
	pageRec := httptest.NewRecorder()
	handler.ServeHTTP(
		pageRec,
		httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/build?slip_id=%d", unjoinedSlip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, pageRec.Code)
	pageBody := pageRec.Body.String()
	assert.Contains(t, pageBody, fmt.Sprintf(`data-slip-id="%d"`, fixture.slip.ID))
	assert.NotContains(t, pageBody, "Unjoined Club Slip")
	assert.Contains(
		t,
		pageBody,
		fmt.Sprintf(`value="/build?slip_id=%d" selected`, fixture.slip.ID),
	)
	assert.NotContains(t, pageBody, fmt.Sprintf(`slip_id=%d`, unjoinedSlip.ID))

	// HTMX GET /build/view?slip_id=<unjoined> normalizes Hx-Push-Url and tabs.
	expRec := httptest.NewRecorder()
	handler.ServeHTTP(
		expRec,
		httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/build/view?slip_id=%d&view=search", unjoinedSlip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, expRec.Code)
	assert.Equal(
		t,
		fmt.Sprintf("/build?slip_id=%d&view=search", fixture.slip.ID),
		expRec.Header().Get("Hx-Push-Url"),
	)
	assert.NotContains(t, expRec.Body.String(), fmt.Sprintf(`slip_id=%d`, unjoinedSlip.ID))

	// ?draft=1&slip_id=<openID> normalizes tab slip_id to the resolved Draft slip.
	draftRec := httptest.NewRecorder()
	handler.ServeHTTP(
		draftRec,
		httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/build?draft=1&slip_id=%d", fixture.slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, draftRec.Code)
	draft, found, err := fixture.store.DraftSlipForWeek(ctx, fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Contains(t, draftRec.Body.String(), fmt.Sprintf(`data-slip-id="%d"`, draft.ID))
	assert.Contains(
		t,
		draftRec.Body.String(),
		fmt.Sprintf(`value="/build?slip_id=%d" selected`, draft.ID),
	)
}

func TestBuildFullOpenSlipDisablesAddAndKeepsSelectOption(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	seedResearchExplorer(t, fixture, game)

	// Add a second open slip that is still editable so the dropdown has another option.
	otherOpen, err := fixture.store.CreateSlip(
		ctx, fixture.group.ID, fixture.week.ID, nil,
		"Other Open Slip", db.SlateScopeSundayMain, 3,
		[]int64{fixture.user.ID},
	)
	require.NoError(t, err)
	require.NotEqual(t, fixture.slip.ID, otherOpen.ID)

	// Fill fixture.slip to its 1-leg limit so Next.Step becomes StepFinalize.
	team := game.HomeTeam
	line := -3.5
	_, err = fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "SPREAD",
		Team:       &team,
		Line:       &line,
		Selection:  game.HomeTeam + " -3.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	handler := buildWorkbenchTestHandler(t, fixture, fixture.user, fixture.group)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/build?slip_id=%d", fixture.slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// The full slip stays present and selected in #build-slip-select.
	assert.Contains(t, body, fmt.Sprintf(`data-slip-id="%d"`, fixture.slip.ID))
	expectedSelected := fmt.Sprintf(`value="/build?slip_id=%d"`, fixture.slip.ID)
	idx := strings.Index(body, expectedSelected)
	require.Greater(t, idx, -1, "full active slip option missing from #build-slip-select")
	snippet := body[idx:min(len(body), idx+120)]
	assert.Contains(t, snippet, "selected")

	// Explore cards must not offer + Add forms for a slip past StepPick.
	assert.NotContains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs"`, fixture.slip.ID))
}
