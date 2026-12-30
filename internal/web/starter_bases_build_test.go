package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestBuildScreenEmptyStarterBasesLoadAndSwitchToAutoFinish(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	seedStarterPickGames(t, fixture)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build?view=slip", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-build-starter-bases")
	assert.Contains(t, body, "data-starter-bases")
	assert.Contains(t, body, "Quick Picks")
	assert.Contains(t, body, "data-starter-base")
	assert.Contains(t, body, "data-starter-leg")
	assert.Contains(t, body, "$10 profits $")
	assert.Contains(t, body, `data-track="starter-base-add"`)
	assert.NotContains(t, body, "data-auto-finish", "empty target slip replaces the Auto-Finish bar")
	assert.NotContains(t, body, `aria-label="Total legs"`)

	starterIdx := strings.Index(body, "data-starter-bases")
	cardIdx := strings.Index(body, "data-best-fit-card")
	require.Greater(t, starterIdx, -1)
	if cardIdx >= 0 {
		assert.Less(t, starterIdx, cardIdx, "Quick Picks sit above the Best Fits proof cards")
	}

	forms := starterBatchForms(body, fixture.slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.Equal(t, "build", values.Get("from"))
	}

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	added := starterBatchLegCount(form.values)
	require.GreaterOrEqual(t, added, 2)
	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "build-updated")
	workbench := submitted.Body.String()
	assert.Contains(t, workbench, `hx-swap-oob="outerHTML:#build-workbench"`)
	assert.Contains(t, workbench, fmt.Sprintf("%d legs", added))

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	assert.Len(t, legs, added)

	after := httptest.NewRecorder()
	handler.ServeHTTP(after, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build?view=slip", nil))
	require.Equal(t, http.StatusOK, after.Code, after.Body.String())
	afterBody := after.Body.String()
	assert.NotContains(t, afterBody, "data-starter-bases", "loaded legs switch Build to completion mode")
	assert.Contains(t, afterBody, "data-auto-finish")
	assert.Contains(t, afterBody, "Finish my slip")
}

func TestBuildScreenNoSlipUsesDraftBatchAndReusesDraft(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	seedStarterPickGames(t, fixture)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build/view?view=slip", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-starter-bases")
	assert.Contains(t, body, "Quick Picks")
	assert.Contains(t, body, "+ Add")
	assert.NotContains(t, body, "data-auto-finish")
	form := findForm(t, body, "hx-post", "/slips/draft/legs/batch")
	assert.Equal(t, "build", form.values.Get("from"))
	added := starterBatchLegCount(form.values)
	require.GreaterOrEqual(t, added, 2)

	_, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	assert.False(t, found, "loading the shelf does not create a draft")

	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Contains(t, submitted.Header().Get("Hx-Trigger"), "build-updated")
	assert.Contains(t, submitted.Body.String(), `hx-swap-oob="outerHTML:#build-workbench"`)

	draft, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	require.True(t, found)
	legs, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Len(t, legs, added)

	// Posting again reuses the same Draft slip and skips duplicate picks.
	submittedAgain := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submittedAgain.Code, submittedAgain.Body.String())
	draftAgain, found, err := fixture.store.DraftSlipForWeek(
		t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
	)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, draft.ID, draftAgain.ID)
	legsAgain, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	assert.Len(t, legsAgain, added)

	// The next Build load shows the loaded draft in completion mode.
	after := httptest.NewRecorder()
	handler.ServeHTTP(after, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build?view=slip", nil))
	require.Equal(t, http.StatusOK, after.Code, after.Body.String())
	afterBody := after.Body.String()
	assert.NotContains(t, afterBody, "data-starter-bases")
	assert.Contains(t, afterBody, "data-auto-finish")
	assert.Contains(t, afterBody, "Draft slip")
}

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

func TestDraftBatchRejectsMultiplayerGroup(t *testing.T) {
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
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "solo groups")
	_, found, err := fixture.store.DraftSlipForWeek(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestBuildScreenCoOpStarterBasesScopeAndOpenSlots(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)
	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)

	slip, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Scoped Co-Op",
		db.SlateScopeCustom,
		2,
		[]int64{fixture.user.ID, teammate.ID},
		db.SlipCreateOptions{GameIDs: []string{games[0].ID}},
	)
	require.NoError(t, err)
	teammateLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     teammate.ID,
		GameID:     new(games[0].ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerID:   new("p-allen"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -105,
		Selection:  "Josh Allen Over 245.5 Pass Yds",
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/build?view=slip&slip_id=%d", slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-starter-bases")
	assertStarterCardsIncludeSlipChance(t, body)
	forms := starterBatchForms(body, slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.LessOrEqual(t, starterBatchLegCount(values), 2, "remaining viewer slots cap base length")
		for _, gameID := range starterBatchLegGameIDs(values) {
			assert.Equal(t, games[0].ID, gameID, "shelf stays scoped to the slip's games")
		}
	}

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", slip.ID))
	added := starterBatchLegCount(form.values)
	require.Equal(t, 2, added)
	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	var teammateLegs, viewerLegs int
	for _, leg := range legs {
		switch leg.UserID {
		case teammate.ID:
			teammateLegs++
			assert.Equal(t, teammateLeg.ID, leg.ID)
		case fixture.user.ID:
			viewerLegs++
		}
	}
	assert.Equal(t, 1, teammateLegs, "teammate picks are never overwritten or removed")
	assert.Equal(t, added, viewerLegs, "+ Add fills only the viewer's open slots")
}

func TestBuildScreenVersusStarterBasesPerLegBoundsAndPrivacy(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)
	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)

	slip, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Coin-Flip Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID, teammate.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(40),
				MaxPct:     new(60),
			},
		},
	)
	require.NoError(t, err)
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     teammate.ID,
		GameID:     new(games[0].ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -350,
		Selection:  "BUF ML",
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/build?view=slip&slip_id=%d", slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-starter-bases")
	assert.NotContains(t, body, "Sam", "opponent name never leaks before reveal")
	assert.NotContains(t, body, `value="-350"`, "out-of-range opponent leg never leaks")
	assert.NotContains(t, body, `value="300"`)

	forms := starterBatchForms(body, slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.Equal(t, 2, starterBatchLegCount(values), "Versus locks bases to remaining slots")
		for _, odds := range starterBatchLegOdds(values) {
			price, err := strconv.Atoi(odds)
			require.NoError(t, err)
			pct := analyzer.HitChanceFromPrice(price).Prob * 100
			assert.GreaterOrEqual(t, pct, 40.0, "only 40-60%% per-leg picks qualify")
			assert.LessOrEqual(t, pct, 60.0, "only 40-60%% per-leg picks qualify")
		}
	}
	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", slip.ID))
	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	var viewerLegs int
	for _, leg := range legs {
		if leg.UserID == fixture.user.ID {
			viewerLegs++
		}
	}
	assert.Equal(t, 2, viewerLegs, "a rule-compliant Quick Pick adds into the viewer's Versus entry")
}

func TestBuildScreenVersusStarterBasesTicketBounds(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	games := seedStarterPickGames(t, fixture)
	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)

	slip, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Longshot Shootout",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID, teammate.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRuleTicket,
				MinPct:     new(25),
				MaxPct:     new(30),
			},
		},
	)
	require.NoError(t, err)
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     teammate.ID,
		GameID:     new(games[0].ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -350,
		Selection:  "BUF ML",
	})
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/build?view=slip&slip_id=%d", slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-starter-bases")
	assert.NotContains(t, body, "Sam", "opponent name never leaks before reveal")
	assert.NotContains(t, body, `value="-350"`, "out-of-range opponent leg never leaks")

	forms := starterBatchForms(body, slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.Equal(t, 2, starterBatchLegCount(values), "Versus locks bases to remaining slots")
		for _, odds := range starterBatchLegOdds(values) {
			assert.NotEqual(t, "-350", odds, "out-of-range opponent odds never qualify")
		}
	}
	combinedRe := regexp.MustCompile(`aria-label="(\d+)%[^"]* at [^"]* combined"`)
	matches := combinedRe.FindAllStringSubmatch(body, -1)
	require.NotEmpty(t, matches, "cards show combined Hit chance")
	for _, match := range matches {
		var pct int
		_, err := fmt.Sscanf(match[1], "%d", &pct)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, pct, 25)
		assert.LessOrEqual(t, pct, 30)
	}
	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", slip.ID))
	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	var viewerLegs int
	for _, leg := range legs {
		if leg.UserID == fixture.user.ID {
			viewerLegs++
		}
	}
	assert.Equal(t, 2, viewerLegs, "a ticket-rule Quick Pick adds into the viewer's Versus entry")
}

func TestBuildScreenHidesStarterBasesWithOneOpenSlot(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	seedStarterPickGames(t, fixture)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build?view=slip", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.NotContains(t, body, "data-starter-bases")
	assert.NotContains(t, body, "Quick Picks")
}

func TestBuildScreenHidesStarterBasesWhenSlipPastPick(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kickoff := gameKickoff()
	pastGame := addGame(t, fixture, kickoff.Add(-72*time.Hour))
	seedStarterHubLineOdds(t, fixture, pastGame)
	futureGame := addSecondGameAt(
		t, fixture, "401772002", "KC", "DEN", "Kansas City Chiefs", "Denver Broncos", kickoff,
	)
	seedStarterHubLineOdds(t, fixture, futureGame)

	slip, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Past Reveal Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(40),
				MaxPct:     new(60),
			},
		},
	)
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/build?view=slip&slip_id=%d", slip.ID), nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.NotContains(t, body, "data-starter-bases")
	assert.NotContains(t, body, "Quick Picks")
}
