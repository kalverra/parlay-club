package web_test

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/db"
)

type playerPropSpyRefresher struct {
	pickTestRefresher
	syncCalls []string
	onSync    func(gameID string)
}

func (r *playerPropSpyRefresher) SyncGameProps(_ context.Context, gameID string) error {
	r.syncCalls = append(r.syncCalls, gameID)
	if r.onSync != nil {
		r.onSync(gameID)
	}
	return nil
}

func seedPlayerPageRoster(t *testing.T, store *db.Store, athleteID, name, team, pos string) {
	t.Helper()
	err := store.UpsertRosterPlayers(t.Context(), []db.RosterPlayer{
		{
			Team:      team,
			AthleteID: athleteID,
			FullName:  name,
			Position:  pos,
		},
	})
	require.NoError(t, err)
}

func addPlayerPropPair(
	t *testing.T,
	store *db.Store,
	gameID, market, playerName, team string,
	line float64,
	overOdds, underOdds int,
) {
	t.Helper()
	fetched := time.Date(2026, time.November, 7, 15, 42, 0, 0, time.UTC)
	_, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: market,
			Team:       team,
			PlayerName: playerName,
			Side:       "OVER",
			Line:       &line,
			Price:      overOdds,
			FetchedAt:  fetched,
		},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: market,
			Team:       team,
			PlayerName: playerName,
			Side:       "OVER",
			Line:       &line,
			Price:      overOdds,
			FetchedAt:  fetched,
		},
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: market,
			Team:       team,
			PlayerName: playerName,
			Side:       "UNDER",
			Line:       &line,
			Price:      underOdds,
			FetchedAt:  fetched,
		},
		{
			GameID:     gameID,
			Book:       "fanduel",
			MarketType: market,
			Team:       team,
			PlayerName: playerName,
			Side:       "UNDER",
			Line:       &line,
			Price:      underOdds,
			FetchedAt:  fetched,
		},
	})
	require.NoError(t, err)
}

func TestSlipPlayerLinesPageRendersAndScoping(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addSecondGameAt(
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
	addPlayerPropPair(t, fixture.store, game.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)
	addPlayerPropPair(t, fixture.store, game.ID, "RUSH_YDS", "Patrick Mahomes", "KC", 24.5, -115, -105)

	spy := &playerPropSpyRefresher{}
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		spy,
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)

	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/pick/players/3139477",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Patrick Mahomes")
	assert.NotContains(t, body, "lg:overflow-hidden")
	assert.Contains(t, body, "Passing")
	assert.Contains(t, body, "Rushing")
	assert.Contains(t, body, "Pass Yds")
	assert.Contains(t, body, "Rush Yds")
	assert.Contains(t, body, `id="pick-dock"`)
	assert.Contains(t, body, `id="pick-swap"`)
	assert.Contains(t, body, `id="pick-tray-sheet"`)
	assert.Contains(t, body, `tabindex="-1" data-modal-focus>Your slip</h2>`,
		"the slip sheet focuses its heading instead of a text field that opens the phone keyboard")
	assert.Contains(t, body, `data-live-url="/slips/`+strconv.FormatInt(fixture.slip.ID, 10)+`/events?mode=pick"`)
	assert.Contains(t, body, `name="from" value="board"`)
	assert.Contains(t, body, `hx-get="/build/bet/preview?`)
	assert.Empty(t, spy.syncCalls, "GET must not call SyncGameProps")
	assert.Zero(t, spy.totalCalls(), "GET must not call Refresher")

	t.Run("one-tap pick adds leg with from=board and updates line group", func(t *testing.T) {
		t.Parallel()

		form := url.Values{
			"quick":       {"1"},
			"from":        {"board"},
			"game_id":     {game.ID},
			"market_type": {"PASS_YDS"},
			"team":        {"KC"},
			"side":        {"OVER"},
			"player_name": {"Patrick Mahomes"},
			"player_id":   {"3139477"},
			"line":        {"265.5"},
			"odds":        {"-110"},
		}
		pickReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/legs",
			strings.NewReader(form.Encode()),
		)
		pickReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		pickReq.Header.Set("Hx-Request", "true")
		pickRec := httptest.NewRecorder()
		handler.ServeHTTP(pickRec, pickReq)

		require.Equal(t, http.StatusOK, pickRec.Code)
		assert.Contains(t, pickRec.Header().Get("Hx-Trigger"), "tray-updated")
		assert.Contains(t, pickRec.Body.String(), `class="pick-line-group"`)
		assert.Contains(t, pickRec.Body.String(), `aria-pressed="true"`)
	})

	t.Run("body partial returns #player-lines-body without layout", func(t *testing.T) {
		t.Parallel()

		bodyReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/pick/players/3139477/body",
			nil,
		)
		bodyRec := httptest.NewRecorder()
		handler.ServeHTTP(bodyRec, bodyReq)
		require.Equal(t, http.StatusOK, bodyRec.Code)
		assert.Contains(t, bodyRec.Body.String(), `id="player-lines-body"`)
		assert.Contains(t, bodyRec.Body.String(), "Patrick Mahomes")
		assert.NotContains(t, bodyRec.Body.String(), "<!doctype html>")
	})

	t.Run("404 for unknown player", func(t *testing.T) {
		t.Parallel()

		missReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/pick/players/9999999",
			nil,
		)
		missRec := httptest.NewRecorder()
		handler.ServeHTTP(missRec, missReq)
		assert.Equal(t, http.StatusNotFound, missRec.Code)
	})

	t.Run("404 for another group's slip", func(t *testing.T) {
		t.Parallel()

		outsider, err := fixture.store.CreateUserWithIdentity(
			t.Context(),
			"Outsider",
			"outsider@example.com",
			"sub-outsider",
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
		otherReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/pick/players/3139477",
			nil,
		)
		otherRec := httptest.NewRecorder()
		otherHandler.ServeHTTP(otherRec, otherReq)
		assert.Equal(t, http.StatusNotFound, otherRec.Code)
	})

	t.Run("404 for player in out-of-scope game", func(t *testing.T) {
		t.Parallel()

		thursdayGame := addSecondGameAt(
			t,
			fixture,
			"401772888",
			"CIN",
			"CLE",
			"Cincinnati Bengals",
			"Cleveland Browns",
			// Thursday night before Sunday Main slate.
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

		scopeReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/slips/"+strconv.FormatInt(sunSlip.ID, 10)+"/pick/players/4362628",
			nil,
		)
		scopeRec := httptest.NewRecorder()
		handler.ServeHTTP(scopeRec, scopeReq)
		assert.Equal(t, http.StatusNotFound, scopeRec.Code)
	})
}

func TestStandalonePlayerLinesPage(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addSecondGameAt(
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
	addPlayerPropPair(t, fixture.store, game.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)

	spy := &playerPropSpyRefresher{}
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		spy,
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)

	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/players/3139477?return=/build/games/"+game.ID,
		nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Patrick Mahomes")
	assert.NotContains(t, body, "lg:overflow-hidden")
	assert.Contains(t, body, "Pass Yds")
	assert.Contains(t, body, `hx-get="/bets/add-sheet?`)
	assert.Contains(t, body, `hx-target="#bet-add-dialog-body"`)
	assert.Contains(t, body, `hx-get="/build/bet/preview?`)
	assert.Contains(t, body, `href="/build/games/`+game.ID+`"`)
	assert.Empty(t, spy.syncCalls, "GET must not call SyncGameProps")
	assert.Zero(t, spy.totalCalls(), "GET must not call Refresher")

	t.Run("unsafe return path falls back to /build", func(t *testing.T) {
		t.Parallel()

		unsafeReq := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/players/3139477?return=//evil.example.com",
			nil,
		)
		unsafeRec := httptest.NewRecorder()
		handler.ServeHTTP(unsafeRec, unsafeReq)
		require.Equal(t, http.StatusOK, unsafeRec.Code)
		assert.Contains(t, unsafeRec.Body.String(), `href="/build"`)
		assert.NotContains(t, unsafeRec.Body.String(), `evil.example.com`)
	})

	t.Run("404 for unknown player", func(t *testing.T) {
		t.Parallel()

		missReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/players/unknown", nil)
		missRec := httptest.NewRecorder()
		handler.ServeHTTP(missRec, missReq)
		assert.Equal(t, http.StatusNotFound, missRec.Code)
	})
}

func TestPostPlayerPropsLoadsOnDemandAndEnforcesCSRF(t *testing.T) {
	t.Parallel()

	newPropsTest := func(t *testing.T, now time.Time) (*slipFixture, db.Game, *playerPropSpyRefresher, http.Handler) {
		t.Helper()
		fixture := newSlipFixture(t, 2)
		game := addSecondGameAt(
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
		addSpreadOdds(t, fixture.store, game.ID, "KC")

		spy := &playerPropSpyRefresher{
			onSync: func(gameID string) {
				addPlayerPropPair(t, fixture.store, gameID, "PASS_YDS", "Patrick Mahomes", "KC", 275.5, -110, -110)
			},
		}
		handler := pickHandlerWithGroupRefresher(
			t,
			fixture,
			fixture.user,
			fixture.group,
			spy,
			func() time.Time { return now },
		)
		csrfGuarded := auth.NewHandlers(zerolog.Nop(), nil, nil, nil, nil, false).CSRF(handler)
		return fixture, game, spy, csrfGuarded
	}

	t.Run("rejects non-HTMX POST via CSRF", func(t *testing.T) {
		t.Parallel()

		_, _, spy, csrfGuarded := newPropsTest(t, gameKickoff().Add(-2*time.Hour))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/players/3139477/props", nil)
		rec := httptest.NewRecorder()
		csrfGuarded.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Empty(t, spy.syncCalls)
	})

	t.Run("HTMX POST calls SyncGameProps once and returns updated #player-lines-body", func(t *testing.T) {
		t.Parallel()

		_, game, spy, csrfGuarded := newPropsTest(t, gameKickoff().Add(-2*time.Hour))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/players/3139477/props", nil)
		req.Header.Set("Hx-Request", "true")
		rec := httptest.NewRecorder()
		csrfGuarded.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []string{game.ID}, spy.syncCalls)
		body := rec.Body.String()
		assert.Contains(t, body, `id="player-lines-body"`)
		assert.Contains(t, body, "Pass Yds")
		assert.Contains(t, body, "275.5")
	})

	t.Run("HTMX POST with slip_id returns pick-line-group partial", func(t *testing.T) {
		t.Parallel()

		fixture, game, spy, csrfGuarded := newPropsTest(t, gameKickoff().Add(-2*time.Hour))
		form := url.Values{"slip_id": {strconv.FormatInt(fixture.slip.ID, 10)}}
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/players/3139477/props",
			strings.NewReader(form.Encode()),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Hx-Request", "true")
		rec := httptest.NewRecorder()
		csrfGuarded.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []string{game.ID}, spy.syncCalls)
		assert.Contains(t, rec.Body.String(), `class="pick-line-group"`)
	})

	t.Run("nil Refresher or kicked-off game returns partial without erroring", func(t *testing.T) {
		t.Parallel()

		now := gameKickoff().Add(-2 * time.Hour)
		fixture, _, spy, _ := newPropsTest(t, now)
		nilHandler := pickHandlerWithGroupRefresher(
			t,
			fixture,
			fixture.user,
			fixture.group,
			nil,
			func() time.Time { return now },
		)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/players/3139477/props", nil)
		req.Header.Set("Hx-Request", "true")
		rec := httptest.NewRecorder()
		nilHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `id="player-lines-body"`)

		_, _, spyStarted, csrfStarted := newPropsTest(t, gameKickoff().Add(15*time.Minute))
		startedReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/players/3139477/props", nil)
		startedReq.Header.Set("Hx-Request", "true")
		startedRec := httptest.NewRecorder()
		csrfStarted.ServeHTTP(startedRec, startedReq)
		require.Equal(t, http.StatusOK, startedRec.Code)
		assert.Empty(t, spy.syncCalls, "nil refresher must not sync")
		assert.Empty(t, spyStarted.syncCalls, "started game must not call SyncGameProps")
		assert.Contains(t, startedRec.Body.String(), "This game has kicked off")
	})
}

func TestPlayerLinesTuckedAltDrawer(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addSecondGameAt(
		t,
		fixture,
		"game-player-alt",
		"KC",
		"BUF",
		"Kansas City Chiefs",
		"Buffalo Bills",
		gameKickoff(),
	)
	now := time.Now().UTC()
	seedPlayerPageRoster(t, fixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(275.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(275.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "UNDER",
			Line:       new(275.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "UNDER",
			Line:       new(275.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(224.5),
			Price:      -240,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       new(224.5),
			Price:      -235,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Price:      450,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Price:      460,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Line:       new(1.5),
			Price:      2400,
			IsAlt:      true,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ANYTIME_TD",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "YES",
			Line:       new(1.5),
			Price:      2500,
			IsAlt:      true,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		&playerPropSpyRefresher{},
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)

	// 1. Standalone player page renders player-line-group with tucked alt drawers.
	standaloneReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/players/3139477", nil)
	standaloneRec := httptest.NewRecorder()
	handler.ServeHTTP(standaloneRec, standaloneReq)
	require.Equal(t, http.StatusOK, standaloneRec.Code)
	standaloneBody := html.UnescapeString(standaloneRec.Body.String())
	assert.Contains(t, standaloneBody, `class="player-line-group`)
	assert.Contains(t, standaloneBody, `data-alt-drawer`)
	assert.Contains(t, standaloneBody, "Alt lines (1)")
	assert.Contains(t, standaloneBody, "224.5")
	assert.Contains(t, standaloneBody, "2+ / 3+ TDs")
	assert.Contains(t, standaloneBody, "2+ TDs")
	assert.NotContains(t, standaloneBody, "2+ TDs 1.5")

	// 2. Slip-scoped player page renders pick-line-group with tucked alt drawers, picked-alt bar, and is_alt=1.
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Team:       new("KC"),
		PlayerName: new("Patrick Mahomes"),
		PlayerID:   new("3139477"),
		Side:       new("OVER"),
		Line:       new(224.5),
		IsAlt:      true,
		Odds:       -235,
		Selection:  "Patrick Mahomes Over 224.5 Pass Yds",
	})
	require.NoError(t, err)

	slipReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/pick/players/3139477",
		nil,
	)
	slipRec := httptest.NewRecorder()
	handler.ServeHTTP(slipRec, slipReq)
	require.Equal(t, http.StatusOK, slipRec.Code)
	slipBody := html.UnescapeString(slipRec.Body.String())
	assert.Contains(t, slipBody, `class="pick-line-group"`)
	assert.Contains(t, slipBody, `data-picked-alt-bar`)
	assert.Contains(t, slipBody, "Over 224.5")
	assert.Contains(t, slipBody, `data-alt-drawer`)
	assert.Contains(t, slipBody, `name="is_alt" value="1"`)
}
