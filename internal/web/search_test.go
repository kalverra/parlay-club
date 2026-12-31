package web_test

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestSearchResultsEmptyQueryShowsUpcomingGamesWithNoPaidCalls(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	early := addSecondGameAt(
		t,
		fixture,
		"401772101",
		"SEA",
		"SF",
		"Seattle Seahawks",
		"San Francisco 49ers",
		gameKickoff(),
	)
	late := addSecondGameAt(
		t,
		fixture,
		"401772102",
		"DAL",
		"PHI",
		"Dallas Cowboys",
		"Philadelphia Eagles",
		gameKickoff().Add(2*time.Hour),
	)
	started := addSecondGameAt(
		t,
		fixture,
		"401772103",
		"JAX",
		"HOU",
		"Jacksonville Jaguars",
		"Houston Texans",
		gameKickoff().Add(-2*time.Hour),
	)
	spy := &playerPropSpyRefresher{}
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		spy,
		func() time.Time { return gameKickoff().Add(-time.Hour) },
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?from=/build",
		nil,
	)
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Upcoming games")
	assert.Contains(t, body, "data-search-hints")
	assert.Contains(t, body, `href="/build?game=`+early.ID+`"`)
	assert.Contains(t, body, `href="/build?game=`+late.ID+`"`)
	assert.NotContains(t, body, `href="/build?game=`+started.ID+`"`)
	assert.Less(t, strings.Index(body, early.ID), strings.Index(body, late.ID))
	assert.Contains(t, body, "Search games, players, and lines")
	assert.Zero(t, spy.totalCalls(), "opening search must never trigger paid odds refreshes")
}

func TestSearchResultsEmptyQueryQuickBrowseStaysSlipScoped(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	early := addSecondGameAt(
		t,
		fixture,
		"401772111",
		"SEA",
		"SF",
		"Seattle Seahawks",
		"San Francisco 49ers",
		gameKickoff(),
	)
	late := addSecondGameAt(
		t,
		fixture,
		"401772112",
		"DAL",
		"PHI",
		"Dallas Cowboys",
		"Philadelphia Eagles",
		gameKickoff().Add(2*time.Hour),
	)
	custom, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Slate Only",
		db.SlateScopeCustom,
		2,
		[]int64{fixture.user.ID},
		db.SlipCreateOptions{GameIDs: []string{early.ID}},
	)
	require.NoError(t, err)
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		&playerPropSpyRefresher{},
		func() time.Time { return gameKickoff().Add(-time.Hour) },
	)
	slipPrefix := "/slips/" + strconv.FormatInt(custom.ID, 10)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?slip_id="+strconv.FormatInt(custom.ID, 10)+"&from="+url.QueryEscape(slipPrefix+"/pick"),
		nil,
	)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `href="`+slipPrefix+`/pick?game=`+early.ID+`"`)
	assert.NotContains(t, body, late.ID)

	typedRec := httptest.NewRecorder()
	typedReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?q=dallas&slip_id="+strconv.FormatInt(
			custom.ID,
			10,
		)+"&from="+url.QueryEscape(
			slipPrefix+"/pick",
		),
		nil,
	)
	handler.ServeHTTP(typedRec, typedReq)
	require.Equal(t, http.StatusOK, typedRec.Code)
	assert.Contains(t, typedRec.Body.String(), `href="/build?game=`+late.ID+`"`)
}

func TestSearchResultsTypedQueryGroupsGamesPlayersAndLines(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kcGame := addSecondGameAt(
		t,
		fixture,
		"401772202",
		"BUF",
		"KC",
		"Buffalo Bills",
		"Kansas City Chiefs",
		gameKickoff(),
	)
	miaGame := addSecondGameAt(
		t,
		fixture,
		"401772203",
		"MIA",
		"BUF",
		"Miami Dolphins",
		"Buffalo Bills",
		gameKickoff().Add(3*time.Hour),
	)
	addGameOdds(t, fixture.store, miaGame.ID)
	seedPlayerPageRoster(t, fixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	addPlayerPropPair(t, fixture.store, kcGame.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)

	spy := &playerPropSpyRefresher{}
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		spy,
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)

	t.Run("player query returns Players and analyzer-priced Lines", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/search/results?q=mah&from=/build",
			nil,
		)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `data-search-group="players"`)
		assert.Contains(t, body, `data-search-group="lines"`)
		assert.Contains(t, body, "Patrick Mahomes")
		assert.Contains(t, body, `href="/build/bet?`)
		assert.Contains(t, body, `data-price-chance`)
		assert.Regexp(t, `\d+%`, body)
		assert.Contains(t, body, `href="/players/3139477?return=%2Fbuild"`)
		assert.Contains(t, body, `hx-get="/bets/add-sheet?`)
		assert.Contains(t, body, `hx-target="#bet-add-dialog-body"`)
		assert.Contains(t, body, `data-close-search-on-add`)
		assert.Zero(t, spy.totalCalls())
	})

	t.Run("team query returns game link", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/search/results?q=chiefs&from=/build",
			nil,
		)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `data-search-group="games"`)
		assert.Contains(t, body, `href="/build?game=`+kcGame.ID+`"`)
		assert.Contains(t, body, "BUF @ KC")
	})

	t.Run("multi-token line query returns priced lines", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/search/results?q=buf+spread&from=/build",
			nil,
		)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `data-search-group="lines"`)
		assert.Contains(t, body, "BUF -3.5")
		assert.Contains(t, body, "data-price-chance")
		assert.Regexp(t, `\d+%`, body)
		assert.Zero(t, spy.totalCalls())
	})

	t.Run("no matches renders empty state", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/search/results?q=zzzznotarealteam",
			nil,
		)
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "No matching games, players, or lines.")
	})
}

func TestSearchResultsSlipContextDirectAddAndPickedState(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addSecondGameAt(
		t,
		fixture,
		"401772301",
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
	slipPrefix := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10)

	// Empty query in slip context keeps game jumps on the slip pick board.
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?slip_id="+strconv.FormatInt(fixture.slip.ID, 10)+"&from="+url.QueryEscape(slipPrefix+"/pick"),
		nil,
	)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `href="`+slipPrefix+`/pick?game=`+game.ID+`"`)

	// Typed query renders slip-scoped player and research links plus direct add.
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?q=mah&slip_id="+strconv.FormatInt(
			fixture.slip.ID,
			10,
		)+"&from="+url.QueryEscape(
			slipPrefix+"/pick",
		),
		nil,
	)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `hx-post="`+slipPrefix+`/legs"`)
	assert.Contains(t, body, `<input type="hidden" name="from" value="search">`)
	assert.Contains(t, body, `hx-swap="none"`)
	assert.Contains(t, body, `data-track="search-add-leg"`)
	assert.Contains(t, body, `href="`+slipPrefix+`/pick/players/3139477?return=`)
	assert.Contains(t, body, `slip_id=`+strconv.FormatInt(fixture.slip.ID, 10))
	assert.Contains(t, body, `href="/build/bet?`)
	assert.NotContains(t, body, `hx-get="/bets/add-sheet?`)

	// Direct add with from=search answers 200 with the refresh trigger JSON.
	addRec := sendForm(t, handler, http.MethodPost, slipPrefix+"/legs", url.Values{
		"from":        {"search"},
		"game_id":     {game.ID},
		"market_type": {"PASS_YDS"},
		"team":        {"KC"},
		"player_name": {"Patrick Mahomes"},
		"player_id":   {"3139477"},
		"side":        {"OVER"},
		"line":        {"265.5"},
		"odds":        {"-110"},
		"quick":       {"1"},
	})
	require.Equal(t, http.StatusOK, addRec.Code, addRec.Body.String())
	assert.Empty(t, strings.TrimSpace(addRec.Body.String()))
	triggers := map[string]bool{}
	require.NoError(t, json.Unmarshal([]byte(addRec.Header().Get("Hx-Trigger")), &triggers))
	for _, event := range []string{"search-leg-added", "tray-updated", "slip-updated", "board-updated"} {
		assert.True(t, triggers[event], "missing %s trigger in %q", event, addRec.Header().Get("Hx-Trigger"))
	}
	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	assert.Equal(t, "OVER", db.StringValue(legs[0].Side))
	assert.Equal(t, "PASS_YDS", legs[0].MarketType)

	// The added line now shows a quiet Picked badge instead of an add form.
	rec = httptest.NewRecorder()
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?q=mahomes+over&slip_id="+strconv.FormatInt(
			fixture.slip.ID,
			10,
		)+"&from="+url.QueryEscape(
			slipPrefix+"/pick",
		),
		nil,
	)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	pickedBody := rec.Body.String()
	assert.Contains(t, pickedBody, `data-search-picked`)
	assert.Contains(t, pickedBody, "Picked ✓")
	assert.NotContains(t, pickedBody, `hx-post="`+slipPrefix+`/legs"`)
	assert.Zero(t, spy.totalCalls())
}

func TestSearchResultsAtLimitShowsSwapOnPickBoardAndHub(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addSecondGameAt(
		t,
		fixture,
		"401772401",
		"MIA",
		"BUF",
		"Miami Dolphins",
		"Buffalo Bills",
		gameKickoff(),
	)
	addGameOdds(t, fixture.store, game.ID)
	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -150,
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
	slipPrefix := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10)

	pickRec := httptest.NewRecorder()
	pickReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?q=mia+spread&slip_id="+strconv.FormatInt(
			fixture.slip.ID,
			10,
		)+"&from="+url.QueryEscape(
			slipPrefix+"/pick",
		),
		nil,
	)
	handler.ServeHTTP(pickRec, pickReq)
	require.Equal(t, http.StatusOK, pickRec.Code)
	pickBody := pickRec.Body.String()
	assert.Contains(t, pickBody, `hx-get="`+slipPrefix+`/pick/swap?`)
	assert.Contains(t, pickBody, `hx-target="#pick-swap-body"`)
	assert.Contains(t, pickBody, ">Swap<")
	assert.NotContains(t, pickBody, `hx-post="`+slipPrefix+`/legs"`)

	// The search URL rendered on the pick-board page must carry enough context
	// for an at-limit row to render the in-place swap sheet trigger.
	pageRec := httptest.NewRecorder()
	pageReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		slipPrefix+"/pick?game="+game.ID,
		nil,
	)
	handler.ServeHTTP(pageRec, pageReq)
	require.Equal(t, http.StatusOK, pageRec.Code, pageRec.Body.String())
	match := regexp.MustCompile(`data-search-results-url="([^"]+)"`).FindStringSubmatch(pageRec.Body.String())
	require.Len(t, match, 2, "pick board should render the header search results URL")
	resultsURL, err := url.Parse(html.UnescapeString(match[1]))
	require.NoError(t, err)
	resultsQuery := resultsURL.Query()
	resultsQuery.Set("q", "mia spread")
	resultsURL.RawQuery = resultsQuery.Encode()
	linkedRec := httptest.NewRecorder()
	linkedReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		resultsURL.RequestURI(),
		nil,
	)
	handler.ServeHTTP(linkedRec, linkedReq)
	require.Equal(t, http.StatusOK, linkedRec.Code)
	linkedBody := linkedRec.Body.String()
	assert.Contains(t, linkedBody, `hx-get="`+slipPrefix+`/pick/swap?`)
	assert.Contains(t, linkedBody, `hx-target="#pick-swap-body"`)

	hubRec := httptest.NewRecorder()
	hubReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?q=mia+spread&slip_id="+strconv.FormatInt(
			fixture.slip.ID,
			10,
		)+"&from="+url.QueryEscape(
			slipPrefix,
		),
		nil,
	)
	handler.ServeHTTP(hubRec, hubReq)
	require.Equal(t, http.StatusOK, hubRec.Code)
	hubBody := hubRec.Body.String()
	assert.Contains(t, hubBody, `href="`+slipPrefix+`/pick?game=`+game.ID+`"`)
	assert.Contains(t, hubBody, ">Swap<")
	assert.NotContains(t, hubBody, `hx-get="`+slipPrefix+`/pick/swap?`)

	buildRec := httptest.NewRecorder()
	buildReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/search/results?q=mia&build=1&slip_id="+strconv.FormatInt(
			fixture.slip.ID,
			10,
		),
		nil,
	)
	handler.ServeHTTP(buildRec, buildReq)
	require.Equal(t, http.StatusOK, buildRec.Code)
	buildBody := buildRec.Body.String()
	assert.Contains(
		t,
		buildBody,
		`href="/build?slip_id=`+strconv.FormatInt(fixture.slip.ID, 10)+`&amp;game=`+game.ID+`"`,
	)
	assert.Contains(
		t,
		buildBody,
		`hx-get="`+slipPrefix+`/pick/swap?build=1&amp;game_id=`+game.ID+`&amp;`,
	)
	assert.NotContains(t, buildBody, `hx-post="`+slipPrefix+`/legs"`)
}

func TestSearchResultsVersusRulesAndPrivacy(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"Coin-Flip Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.ada.ID},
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
	require.NoError(t, f.svc.AddMember(t.Context(), f.ben.ID, slip.ID, f.ben.ID))

	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game.ID),
		MarketType: "REC_YDS",
		Team:       new("BUF"),
		PlayerName: new("Zelda Secret"),
		PlayerID:   new("espn-secret-player"),
		Side:       new("OVER"),
		Line:       new(987.5),
		Selection:  "Ada Secret Pick",
		Odds:       -110,
	})
	require.NoError(t, err)

	benHandler := f.handlerAs(f.ben)
	slipPrefix := "/slips/" + strconv.FormatInt(slip.ID, 10)

	t.Run("out-of-range row keeps its badge and opens the chooser", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/search/results?q=buf+ml&slip_id="+strconv.FormatInt(
				slip.ID,
				10,
			)+"&from="+url.QueryEscape(
				slipPrefix+"/pick",
			),
			nil,
		)
		benHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, `data-outside-rules`)
		assert.Contains(t, body, "Outside rules")
		assert.Contains(t, body, `hx-get="/bets/add-sheet?`)
		assert.Contains(t, body, `hx-target="#bet-add-dialog-body"`)
		assert.Contains(t, body, `data-close-search-on-add`)
		assert.Contains(t, body, `data-track="search-add-leg"`)
		assert.NotContains(t, body, "disabled")
		assert.NotContains(t, body, `hx-post="`+slipPrefix+`/legs"`)
		assert.NotContains(t, body, "Ada Secret Pick")
		assert.NotContains(t, body, "Zelda Secret")
		assert.NotContains(t, body, "987.5")

		sheetMatch := regexp.MustCompile(`hx-get="(/bets/add-sheet\?[^"]+)"`).FindStringSubmatch(body)
		require.Len(t, sheetMatch, 2)
		sheetURL, err := url.Parse(sheetMatch[1])
		require.NoError(t, err)
		query := sheetURL.Query()
		assert.Equal(t, f.game.ID, query.Get("game_id"))
		assert.Equal(t, "MONEYLINE", query.Get("market"))
		assert.Equal(t, "BUF", query.Get("team"))
		assert.Equal(t, "-350", query.Get("odds"))
		assert.Contains(t, query.Get("return"), slipPrefix+"/pick")

		sheetRec := httptest.NewRecorder()
		benHandler.ServeHTTP(
			sheetRec,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL.RequestURI(), nil),
		)
		require.Equal(t, http.StatusOK, sheetRec.Code, sheetRec.Body.String())
		assert.Contains(t, sheetRec.Body.String(), "+ Start a draft")
		assert.Contains(t, sheetRec.Body.String(), `data-track="add-to-draft"`)
		assert.NotContains(t, sheetRec.Body.String(), "Coin-Flip Duel",
			"the Versus slip whose rules reject the row is not offered")
	})

	t.Run("in-range row can be added directly without leaking opponent legs", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/search/results?q=buf+spread&slip_id="+strconv.FormatInt(
				slip.ID,
				10,
			)+"&from="+url.QueryEscape(
				slipPrefix+"/pick",
			),
			nil,
		)
		benHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `hx-post="`+slipPrefix+`/legs"`)
		assert.NotContains(t, body, `data-outside-rules`)
		assert.NotContains(t, body, "Ada Secret Pick")
		assert.NotContains(t, body, "Zelda Secret")
		assert.NotContains(t, body, "987.5")
	})

	t.Run("foreign or missing slip_id falls back to browse mode", func(t *testing.T) {
		t.Parallel()

		outsider, err := f.store.CreateUserWithIdentity(
			t.Context(),
			"Outsider",
			"search-outsider@example.com",
			"google-search-outsider",
			"",
		)
		require.NoError(t, err)
		otherGroup, err := f.store.Create(t.Context(), outsider.ID, "Other Search Club")
		require.NoError(t, err)
		outsiderHandler := webui.NewWithDeps(webui.Dependencies{
			Logger:   zerolog.Nop(),
			Renderer: f.renderer,
			UserFrom: func(context.Context) (db.User, bool) { return outsider, true },
			GroupsFrom: func(context.Context) []webui.GroupOption {
				return []webui.GroupOption{{ID: otherGroup.ID, Name: otherGroup.Name, Current: true}}
			},
			GroupFrom: func(context.Context) (db.Group, bool) { return otherGroup, true },
			Store:     f.store,
			Slips:     f.svc,
			Now:       func() time.Time { return f.now },
		})

		for _, slipID := range []int64{slip.ID, 999999} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				"/search/results?q=buf+spread&slip_id="+strconv.FormatInt(slipID, 10),
				nil,
			)
			outsiderHandler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, "slip_id=%d", slipID)
			body := rec.Body.String()
			assert.Contains(t, body, `hx-get="/bets/add-sheet?`)
			assert.NotContains(t, body, `hx-post="`+slipPrefix+`/legs"`)
			assert.NotContains(t, body, "Coin-Flip Duel")
			assert.NotContains(t, body, "Ada Secret Pick")
			assert.NotContains(t, body, "Zelda Secret")
		}
	})
}

func TestHeaderSearchContextFollowsSlipBuildAndPlayerPages(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addSecondGameAt(
		t,
		fixture,
		"401772901",
		"BUF",
		"KC",
		"Buffalo Bills",
		"Kansas City Chiefs",
		gameKickoff(),
	)
	seedPlayerPageRoster(t, fixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	addPlayerPropPair(t, fixture.store, game.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		&playerPropSpyRefresher{},
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)
	slipPrefix := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10)
	slipID := strconv.FormatInt(fixture.slip.ID, 10)

	tests := []struct {
		name  string
		path  string
		wants []string
	}{
		{
			name:  "slip hub",
			path:  slipPrefix,
			wants: []string{"slip_id=" + slipID, "from=" + url.QueryEscape(slipPrefix)},
		},
		{
			name: "pick board",
			path: slipPrefix + "/pick?game=" + game.ID + "&bp=25",
			wants: []string{
				"slip_id=" + slipID,
				"bp=25",
				"from=" + url.QueryEscape(slipPrefix+"/pick?bp=25"),
			},
		},
		{
			name: "build",
			path: "/build?slip_id=" + slipID + "&bp=25",
			wants: []string{
				"build=1",
				"slip_id=" + slipID,
				"bp=25",
				"from=" + url.QueryEscape("/build?slip_id="+slipID+"&bp=25"),
			},
		},
		{
			name: "slip player",
			path: slipPrefix + "/pick/players/3139477",
			wants: []string{
				"slip_id=" + slipID,
				"from=" + url.QueryEscape(slipPrefix+"/pick/players/3139477"),
			},
		},
		{
			name:  "standalone player",
			path:  "/players/3139477",
			wants: []string{"from=" + url.QueryEscape("/players/3139477")},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, nil)
			handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			body := rec.Body.String()
			assert.Contains(t, body, `id="universal-search-dialog"`)
			for _, want := range test.wants {
				assert.Contains(t, body, want)
			}
		})
	}
}

func TestHeaderSearchPreservesBoostGoalInResultReturnLinks(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addSecondGameAt(
		t,
		fixture,
		"401772911",
		"BUF",
		"KC",
		"Buffalo Bills",
		"Kansas City Chiefs",
		gameKickoff(),
	)
	seedPlayerPageRoster(t, fixture.store, "3139477", "Patrick Mahomes", "KC", "QB")
	addPlayerPropPair(t, fixture.store, game.ID, "PASS_YDS", "Patrick Mahomes", "KC", 265.5, -110, -110)
	handler := pickHandlerWithGroupRefresher(
		t,
		fixture,
		fixture.user,
		fixture.group,
		&playerPropSpyRefresher{},
		func() time.Time { return gameKickoff().Add(-2 * time.Hour) },
	)
	slipPrefix := "/slips/" + strconv.FormatInt(fixture.slip.ID, 10)

	pageRec := httptest.NewRecorder()
	pageReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		slipPrefix+"/pick?game="+game.ID+"&bp=25",
		nil,
	)
	handler.ServeHTTP(pageRec, pageReq)
	require.Equal(t, http.StatusOK, pageRec.Code, pageRec.Body.String())
	match := regexp.MustCompile(`data-search-results-url="([^"]+)"`).FindStringSubmatch(pageRec.Body.String())
	require.Len(t, match, 2)
	resultsURL, err := url.Parse(html.UnescapeString(match[1]))
	require.NoError(t, err)
	resultsQuery := resultsURL.Query()
	resultsQuery.Set("q", "mah")
	resultsURL.RawQuery = resultsQuery.Encode()

	resultsRec := httptest.NewRecorder()
	resultsReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		resultsURL.RequestURI(),
		nil,
	)
	handler.ServeHTTP(resultsRec, resultsReq)
	require.Equal(t, http.StatusOK, resultsRec.Code)
	body := resultsRec.Body.String()
	returnQuery := url.QueryEscape(slipPrefix + "/pick?bp=25")
	assert.Contains(t, body, `href="`+slipPrefix+`/pick/players/3139477?return=`+returnQuery+`"`)
	assert.Contains(t, body, `href="/build/bet?`)
	assert.Contains(t, body, `return=`+returnQuery)
}

func TestHeaderSearchURLFollowsBoostAppliedThroughPickPartial(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))
	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)
	slipPrefix := fmt.Sprintf("/slips/%d/pick", draft.ID)

	searchURLFromPage := func(path string) *url.URL {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		match := regexp.MustCompile(`data-search-results-url="([^"]+)"`).FindStringSubmatch(rec.Body.String())
		require.Len(t, match, 2)
		raw := html.UnescapeString(match[1])
		parsed, err := url.Parse(raw)
		require.NoError(t, err)
		return parsed
	}

	// Boot state: the header renders the search URL without any boost.
	initialURL := searchURLFromPage(slipPrefix)
	assert.Empty(t, initialURL.Query().Get("bb"))
	assert.Empty(t, initialURL.Query().Get("bp"))

	// Applying a boost through the pick-results partial swaps #pick-state OOB.
	boostQuery := url.Values{
		"bb":         {"draftkings"},
		"bp":         {"25"},
		"bt":         {"sgp_plus"},
		"bl":         {"3"},
		"bo":         {"300"},
		"boost_sync": {"1"},
	}
	applyRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		applyRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/results?%s", draft.ID, boostQuery.Encode()),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, applyRec.Code)
	applyBody := applyRec.Body.String()
	assert.Contains(t, applyBody, `id="pick-state"`)
	for name, value := range map[string]string{
		"bb": "draftkings",
		"bp": "25",
		"bt": "sgp_plus",
		"bl": "3",
		"bo": "300",
	} {
		assert.Contains(t, applyBody, fmt.Sprintf(`name="%s" value="%s"`, name, value),
			"the partial's #pick-state carries the live boost field %s", name)
	}

	// The canonical URL the server renders for the boosted board matches what
	// the overlay computes from the partial's live boost fields and rendered base.
	boostedURL := searchURLFromPage(slipPrefix + "?bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300")
	rebuilt := *initialURL
	rebuiltQuery := rebuilt.Query()
	for name, value := range map[string]string{
		"bb": "draftkings",
		"bp": "25",
		"bt": "sgp_plus",
		"bl": "3",
		"bo": "300",
	} {
		rebuiltQuery.Set(name, value)
	}
	fromURL, err := url.Parse(rebuiltQuery.Get("from"))
	require.NoError(t, err)
	fromPairs := make([]string, 0, 5)
	for _, pair := range [][2]string{
		{"bb", "draftkings"},
		{"bp", "25"},
		{"bt", "sgp_plus"},
		{"bl", "3"},
		{"bo", "300"},
	} {
		fromPairs = append(fromPairs, url.QueryEscape(pair[0])+"="+url.QueryEscape(pair[1]))
	}
	fromURL.RawQuery = strings.Join(fromPairs, "&")
	rebuiltQuery.Set("from", fromURL.Path+"?"+fromURL.RawQuery)
	rebuilt.RawQuery = rebuiltQuery.Encode()
	assert.Equal(t, boostedURL.Query(), rebuilt.Query(),
		"the overlay URL computed from the partial's live boost matches the rendered board")

	// Clearing the boost through the partial empties the fields, so the
	// overlay URL falls back to the boot state without stale boost params.
	clearRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		clearRec,
		httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick/results?boost_sync=1", draft.ID),
			nil,
		),
	)
	require.Equal(t, http.StatusOK, clearRec.Code)
	clearBody := clearRec.Body.String()
	assert.Contains(t, clearBody, `name="bb" value=""`)
	assert.Contains(t, clearBody, `name="bp" value=""`)
	assert.NotContains(t, clearBody, `name="bb" value="draftkings"`)
}

func TestSearchResultsSignedOutRedirects(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	handler := webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		UserFrom: func(context.Context) (db.User, bool) { return db.User{}, false },
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search/results?q=allen", nil)
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/login", rec.Header().Get("Location"))
	assert.NotContains(t, rec.Body.String(), "data-universal-search-results")
}
