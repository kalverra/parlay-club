package web_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestPickSuggestEndpoint(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kcGame := addSecondGameAt(
		t,
		fixture,
		"401772001",
		"BUF",
		"KC",
		"Buffalo Bills",
		"Kansas City Chiefs",
		gameKickoff(),
	)
	tenGame := addSecondGameAt(
		t,
		fixture,
		"401772002",
		"TEN",
		"IND",
		"Tennessee Titans",
		"Indianapolis Colts",
		gameKickoff().Add(3*time.Hour),
	)

	seedPlayerPageRoster(t, fixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	seedPlayerPageRoster(t, fixture.store, "4362887", "Chig Okonkwo", "TEN", "TE")
	seedPlayerPageRoster(t, fixture.store, "4429013", "Trent McDuffie", "KC", "CB")

	addPlayerPropPair(t, fixture.store, kcGame.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)
	addPlayerPropPair(t, fixture.store, kcGame.ID, "RUSH_YDS", "Patrick Mahomes", "KC", 24.5, -115, -105)

	_, err := fixture.store.UpsertNFLversePlayerAliases(t.Context(), []db.NFLversePlayerAlias{
		{
			ESPNID:    "4362887",
			NormName:  "chigoziem okonkwo",
			UpdatedAt: time.Now().UTC(),
		},
	})
	require.NoError(t, err)

	spy := &playerPropSpyRefresher{}
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		spy,
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)

	slipPrefix := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10)

	t.Run("returns ranked player and game links with zero refresher calls", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, slipPrefix+"/pick/suggest?q=mah", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `href="`+slipPrefix+`/pick/players/3139477"`)
		assert.Contains(t, body, "Patrick Mahomes")
		assert.Contains(t, body, "2 lines")
		assert.Contains(t, body, `role="option"`)
		assert.Contains(t, body, `min-h-12`)
		assert.Empty(t, spy.syncCalls)
		assert.Zero(t, spy.totalCalls())
	})

	t.Run("resolves nflverse alias and shows load props hint for unloaded game", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, slipPrefix+"/pick/suggest?q=chigoziem", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `href="`+slipPrefix+`/pick/players/4362887"`)
		assert.Contains(t, body, "Chig Okonkwo")
		assert.Contains(t, body, "Load props")
		assert.Contains(t, body, tenGame.AwayTeam+" @ "+tenGame.HomeTeam)
		assert.Zero(t, spy.totalCalls())
	})

	t.Run("team query surfaces game link without flooding roster", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, slipPrefix+"/pick/suggest?q=chiefs", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `href="`+slipPrefix+`/pick?game=`+kcGame.ID+`"`)
		assert.Contains(t, body, "BUF @ KC")
		assert.NotContains(t, body, "Trent McDuffie")
	})

	t.Run("blank query returns empty 200 fragment", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, slipPrefix+"/pick/suggest?q=%20%20", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, strings.TrimSpace(rec.Body.String()))
		assert.Zero(t, spy.totalCalls())
	})

	t.Run("enforces slip game scope", func(t *testing.T) {
		t.Parallel()

		thursdayGame := addSecondGameAt(
			t,
			fixture,
			"401772888",
			"CIN",
			"CLE",
			"Cincinnati Bengals",
			"Cleveland Browns",
			time.Date(2026, time.November, 6, 1, 15, 0, 0, time.UTC),
		)
		seedPlayerPageRoster(t, fixture.store, "4362628", "Ja'Marr Chase", "CIN", "WR")
		addPlayerPropPair(t, fixture.store, thursdayGame.ID, "REC_YDS", "Ja'Marr Chase", "CIN", 84.5, -110, -110)

		sunSlip, err := fixture.store.CreateSlip(
			t.Context(),
			fixture.group.ID,
			fixture.week.ID,
			nil,
			"Sunday Main",
			db.SlateScopeSundayMain,
			2,
			[]int64{fixture.user.ID},
		)
		require.NoError(t, err)

		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/slips/"+strconv.FormatInt(sunSlip.ID, 10)+"/pick/suggest?q=chase",
			nil,
		)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), "Ja&#39;Marr Chase")
		assert.Contains(t, rec.Body.String(), "No matching players or games.")
	})

	t.Run("404 for another group's slip", func(t *testing.T) {
		t.Parallel()

		outsider, err := fixture.store.CreateUserWithIdentity(
			t.Context(),
			"Outsider",
			"suggest-outsider@example.com",
			"sub-suggest-outsider",
			"",
		)
		require.NoError(t, err)
		otherGroup, err := fixture.store.Create(t.Context(), outsider.ID, "Other Group")
		require.NoError(t, err)
		otherHandler := pickHandlerWithGroupRefresher(
			t,
			fixture,
			outsider,
			otherGroup,
			spy,
			func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
		)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, slipPrefix+"/pick/suggest?q=mah", nil)
		rec := httptest.NewRecorder()
		otherHandler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestResearchSuggestEndpoint(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kcGame := addSecondGameAt(
		t,
		fixture,
		"401772001",
		"BUF",
		"KC",
		"Buffalo Bills",
		"Kansas City Chiefs",
		gameKickoff(),
	)
	seedPlayerPageRoster(t, fixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	seedPlayerPageRoster(t, fixture.store, "4362887", "Chig Okonkwo", "KC", "TE")
	addPlayerPropPair(t, fixture.store, kcGame.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)

	_, err := fixture.store.UpsertNFLversePlayerAliases(t.Context(), []db.NFLversePlayerAlias{
		{
			ESPNID:    "4362887",
			NormName:  "chigoziem okonkwo",
			UpdatedAt: time.Now().UTC(),
		},
	})
	require.NoError(t, err)

	spy := &playerPropSpyRefresher{}
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		spy,
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)

	t.Run("links players to /players/{id} and games to /research?game_id={id}", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/suggest?q=kc", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `href="/research?game_id=`+kcGame.ID+`"`)
		assert.Contains(t, body, "BUF @ KC")
		assert.Zero(t, spy.totalCalls())

		playerReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/suggest?q=mah", nil)
		playerRec := httptest.NewRecorder()
		handler.ServeHTTP(playerRec, playerReq)

		require.Equal(t, http.StatusOK, playerRec.Code)
		playerBody := playerRec.Body.String()
		assert.Contains(t, playerBody, `href="/players/3139477"`)
		assert.Contains(t, playerBody, "Patrick Mahomes")
		assert.Contains(t, playerBody, "1 line")
		assert.Contains(t, playerBody, `min-h-12`)
		assert.Empty(t, spy.syncCalls)
		assert.Zero(t, spy.totalCalls())
	})

	t.Run("resolves alias in research suggest", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/suggest?q=chigoziem", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `href="/players/4362887"`)
		assert.Contains(t, body, "Chig Okonkwo")
	})

	t.Run("blank query returns empty 200 fragment", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/research/suggest?q=", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, strings.TrimSpace(rec.Body.String()))
		assert.Zero(t, spy.totalCalls())
	})
}
