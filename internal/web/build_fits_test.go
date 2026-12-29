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

func seedBestFitsSlate(t *testing.T, fixture *slipFixture) (db.Game, db.Game) {
	t.Helper()
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	game1 := db.Game{
		ID:        "bf-game-1",
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   gameKickoff(),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	}
	game2 := db.Game{
		ID:        "bf-game-2",
		WeekID:    fixture.week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "DEN",
		Kickoff:   gameKickoff().Add(3 * time.Hour),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	}
	game3 := db.Game{
		ID:        "bf-game-3",
		WeekID:    fixture.week.ID,
		HomeTeam:  "SF",
		AwayTeam:  "SEA",
		Kickoff:   gameKickoff().Add(6 * time.Hour),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	}
	for _, g := range []db.Game{game1, game2, game3} {
		_, err := fixture.store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}

	line35 := -3.5
	linePlus35 := 3.5
	line65 := -6.5
	linePlus65 := 6.5
	line25 := -2.5
	linePlus25 := 2.5

	_, err := fixture.store.UpsertOdds(ctx, []db.Odds{
		// Game 1: sharp Pinnacle edge on BUF -3.5 (+110 vs Pinnacle -115/+100)
		{
			GameID:     game1.ID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line35,
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       &linePlus35,
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line35,
			Price:      110,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       &linePlus35,
			Price:      -130,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       &line35,
			Price:      -108,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       &linePlus35,
			Price:      -112,
			FetchedAt:  now,
		},

		// Game 2: fair two-way lines (no +EV)
		{
			GameID:     game2.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       &line65,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "DEN",
			Side:       "TEAM",
			Line:       &linePlus65,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       &line65,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "DEN",
			Side:       "TEAM",
			Line:       &linePlus65,
			Price:      -110,
			FetchedAt:  now,
		},

		// Game 3: fair two-way lines (no +EV)
		{
			GameID:     game3.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "SF",
			Side:       "TEAM",
			Line:       &line25,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game3.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "SEA",
			Side:       "TEAM",
			Line:       &linePlus25,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game3.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "SF",
			Side:       "TEAM",
			Line:       &line25,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game3.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "SEA",
			Side:       "TEAM",
			Line:       &linePlus25,
			Price:      -110,
			FetchedAt:  now,
		},

		// One-way ATD prop: must never render a +EV badge.
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "ATD",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "YES",
			Price:      120,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)
	return game1, game2
}

func TestBuildBestFitsAutoFinishFiltersAndTermTips(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 4)
	seedBestFitsSlate(t, fixture)
	// Remove default open slip so /build binds directly to a solo Draft slip.
	require.NoError(t, fixture.store.DeleteSlip(ctx, fixture.slip.ID))
	dkUser, err := fixture.store.SetUserHomeBook(ctx, fixture.user.ID, new("draftkings"))
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, `data-build-view-panel="fits"`)
	assert.Contains(t, body, `data-auto-finish`)
	assert.Contains(t, body, "Auto-Finish Slip")
	assert.Contains(t, body, "Safe")
	assert.Contains(t, body, "Balanced")
	assert.Contains(t, body, "Longshot")
	assert.Contains(t, body, "Add all")
	assert.Contains(t, body, "&#43;EV Only")
	assert.Contains(t, body, "Stats Edge")
	assert.Contains(t, body, "Game Lines")
	assert.Contains(t, body, "Props")
	assert.Contains(t, body, `data-price-spectrum`)
	assert.Contains(t, body, `data-ev-badge`)

	// Term-tip pop-ups are mounted for all key glossary terms.
	for _, slug := range []string{"ev", "vig", "fair-odds", "sgp-tax", "xyds", "epa", "wopr", "cpoe"} {
		assert.Contains(t, body, fmt.Sprintf(`data-term-tip="%s"`, slug))
	}

	// Filter to +EV Only keeps strict +EV rows and excludes one-way ATD props.
	evRec := httptest.NewRecorder()
	handler.ServeHTTP(evRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/explore?fit=ev", nil))
	require.Equal(t, http.StatusOK, evRec.Code)
	evBody := evRec.Body.String()
	assert.Contains(t, evBody, `data-ev-badge`)
	assert.NotContains(t, evBody, "Josh Allen Anytime TD")
	assert.Contains(t, evRec.Header().Get("Hx-Push-Url"), "fit=ev")
}

func TestBuildAutoFinishBatchAddUpdatesWorkbenchOOB(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 4)
	game1, game2 := seedBestFitsSlate(t, fixture)

	form := url.Values{
		"from":                 {"build"},
		"oob":                  {"1"},
		"legs[0][game_id]":     {game1.ID},
		"legs[0][market_type]": {"SPREAD"},
		"legs[0][team]":        {"BUF"},
		"legs[0][side]":        {"TEAM"},
		"legs[0][line]":        {"-3.5"},
		"legs[0][odds]":        {"110"},
		"legs[1][game_id]":     {game2.ID},
		"legs[1][market_type]": {"SPREAD"},
		"legs[1][team]":        {"KC"},
		"legs[1][side]":        {"TEAM"},
		"legs[1][line]":        {"-6.5"},
		"legs[1][odds]":        {"-110"},
	}

	req := httptest.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID),
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Hx-Request", "true")

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	assert.Equal(t, "build-updated, slip-updated", rec.Header().Get("Hx-Trigger"))
	body := rec.Body.String()
	assert.Contains(t, body, `hx-swap-oob="outerHTML:#build-workbench"`)
	assert.Contains(t, body, "2 legs")

	legs, err := fixture.store.LegsForSlip(ctx, fixture.slip.ID)
	require.NoError(t, err)
	assert.Len(t, legs, 2)
}

func TestBuildAutoFinishEmptyComboKeepsControlsVisible(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 4)
	seedBestFitsSlate(t, fixture)
	dkUser, err := fixture.store.SetUserHomeBook(ctx, fixture.user.ID, new("draftkings"))
	require.NoError(t, err)

	handler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	// Only 2 games exist on the seeded slate; cross-game Auto-Finish cannot
	// build a 6-leg Red-free combo, but risk and leg controls must stay visible.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/explore?risk=safe&legs=6", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, `data-auto-finish`)
	assert.Contains(t, body, `data-auto-finish-empty`)
	assert.Contains(t, body, "Safe")
	assert.Contains(t, body, "Balanced")
	assert.Contains(t, body, "Longshot")
	assert.Contains(t, body, `aria-label="Total legs"`)
	assert.NotContains(t, body, "Add all")
}
