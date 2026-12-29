package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func seedGameScriptsSlate(t *testing.T, fixture *slipFixture) (db.Game, db.Game, db.Game) {
	t.Helper()
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	shootoutGame := db.Game{
		ID:        "gs-shootout",
		WeekID:    fixture.week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "BUF",
		Kickoff:   gameKickoff(),
		Status:    db.GameScheduled,
		Indoor:    true,
		UpdatedAt: now,
	}
	windGame := db.Game{
		ID:          "gs-wind",
		WeekID:      fixture.week.ID,
		HomeTeam:    "CLE",
		AwayTeam:    "PIT",
		Kickoff:     gameKickoff().Add(3 * time.Hour),
		Status:      db.GameScheduled,
		Indoor:      false,
		WindMPH:     new(22.0),
		WindGustMPH: new(30.0),
		UpdatedAt:   now,
	}
	clockGame := db.Game{
		ID:        "gs-clock",
		WeekID:    fixture.week.ID,
		HomeTeam:  "SF",
		AwayTeam:  "CAR",
		Kickoff:   gameKickoff().Add(6 * time.Hour),
		Status:    db.GameScheduled,
		Indoor:    false,
		UpdatedAt: now,
	}
	for _, g := range []db.Game{shootoutGame, windGame, clockGame} {
		_, err := fixture.store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}
	_, err := fixture.store.SetGameWeather(ctx, windGame.ID, 42, 22, 30, 0.0, now)
	require.NoError(t, err)

	total51 := 51.5
	total37 := 37.5
	spreadNeg9 := -9.5
	spreadPos9 := 9.5
	passLine := 275.5
	recLine := 64.5
	kc := "KC"
	mahomes := "Patrick Mahomes"
	worthy := "Xavier Worthy"

	// Seed both DraftKings and FanDuel rows since BuildDualBook intersects both books.
	dkRows := []db.Odds{
		// Shootout game: high total + Green-lint QB/WR stack on KC.
		{
			GameID:     shootoutGame.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       &total51,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     shootoutGame.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       &total51,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     shootoutGame.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       kc,
			PlayerName: mahomes,
			Side:       "OVER",
			Line:       &passLine,
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     shootoutGame.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       kc,
			PlayerName: worthy,
			Side:       "OVER",
			Line:       &recLine,
			Price:      -110,
			FetchedAt:  now,
		},
		// Wind Under game.
		{
			GameID:     windGame.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       &total37,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     windGame.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       &total37,
			Price:      -110,
			FetchedAt:  now,
		},
		// Clock Drain game.
		{
			GameID:     clockGame.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "SF",
			Side:       "TEAM",
			Line:       &spreadNeg9,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     clockGame.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "CAR",
			Side:       "TEAM",
			Line:       &spreadPos9,
			Price:      -110,
			FetchedAt:  now,
		},
	}
	allOdds := make([]db.Odds, 0, len(dkRows)*2)
	for _, r := range dkRows {
		allOdds = append(allOdds, r)
		fd := r
		fd.Book = "fanduel"
		allOdds = append(allOdds, fd)
	}
	_, err = fixture.store.UpsertOdds(ctx, allOdds)
	require.NoError(t, err)

	return shootoutGame, windGame, clockGame
}

func TestBuildGameScriptsViewRendersCardsTopLegAndCollapsedSGP(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 4)
	shootoutGame, windGame, clockGame := seedGameScriptsSlate(t, fixture)

	dkUser, err := fixture.store.SetUserHomeBook(ctx, fixture.user.ID, new("draftkings"))
	require.NoError(t, err)
	handler := researchHandlerWithRefresher(t, fixture, dkUser, &researchTestRefresher{})

	// Full page render on /build?view=scripts.
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/build?view=scripts", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, `data-game-scripts-view`)
	assert.Contains(t, body, `data-build-view-panel="scripts"`)

	// All three game environment cards render with their script badges.
	assert.Contains(t, body, fmt.Sprintf(`data-game-script-card="%s"`, shootoutGame.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-game-script-card="%s"`, windGame.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-game-script-card="%s"`, clockGame.ID))
	assert.Contains(t, body, `data-script-badge="shootout"`)
	assert.Contains(t, body, `data-script-badge="wind_under"`)
	assert.Contains(t, body, `data-script-badge="matchup_spot"`)

	// Prominent Top Single Leg with one-tap add to the active slip.
	assert.Contains(t, body, `data-script-top-leg`)
	assert.Contains(t, body, "Top single leg")
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs"`, fixture.slip.ID))
	assert.Contains(t, body, `name="from" value="build"`)
	assert.Contains(t, body, `data-track="add-leg"`)

	// Collapsed same-game stack disclosure with SGP-tax disclaimer and term-tip.
	assert.Contains(t, body, `data-script-sgp-stack`)
	assert.NotContains(t, body, `data-script-sgp-stack open`)
	assert.Contains(t, body, "Same-game stack &mdash; SGP tax applies")
	assert.Contains(t, body, `data-sgp-tax-disclaimer`)
	assert.Contains(t, body, `data-term-tip="sgp-tax"`)
	assert.Contains(t, body, "Add pair")
	assert.Contains(t, body, fmt.Sprintf(`hx-post="/slips/%d/legs/batch"`, fixture.slip.ID))

	// HTMX view-switcher partial endpoint pushes view=scripts.
	htmxReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/explore?view=scripts", nil)
	htmxRec := httptest.NewRecorder()
	handler.ServeHTTP(htmxRec, htmxReq)
	require.Equal(t, http.StatusOK, htmxRec.Code)
	assert.Contains(t, htmxRec.Header().Get("Hx-Push-Url"), "view=scripts")
	assert.Contains(t, htmxRec.Body.String(), `data-game-scripts-view`)
	assert.Less(t, len(body), 150*1024, "Build Game Scripts page should stay under 150 KB")
}

func TestBuildGameScriptsEmptyState(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	fixture := newSlipFixture(t, 4)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/explore?view=scripts", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, `data-game-scripts-view`)
	assert.Contains(t, body, "No games scheduled for this week yet.")
}
