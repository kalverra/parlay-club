package web_test

import (
	"fmt"
	"html"
	"maps"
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

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func signalsGet(t *testing.T, handler http.Handler, slipID int64, suffix, query string) *httptest.ResponseRecorder {
	t.Helper()
	target := fmt.Sprintf("/slips/%d/pick/signals%s", slipID, suffix)
	if query != "" {
		target += "?" + query
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
	return recorder
}

func TestSignalsScreenTabsCountsFiltersAndReasons(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, other := seedSignalBoard(t, fixture)

	rec := signalsGet(t, fixture.handler, fixture.slip.ID, "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, fmt.Sprintf(`data-slip-id="%d"`, fixture.slip.ID))
	assert.Contains(t, body, `id="signals-body"`)
	assert.Contains(t, body, `id="signals-state"`)
	assert.Contains(t, body, `id="pick-state"`)
	assert.Contains(t, body, `id="pick-dock"`)
	assert.Contains(t, body, `id="pick-tray-sheet"`)
	assert.NotContains(t, body, "data-live-url", "the Signals screen opens no live stream")

	promisingTab := anchorContaining(t, body, `data-signal-tab="promising"`)
	assert.Contains(t, promisingTab, `aria-current="true"`)
	assert.Equal(t, "All 1", visibleText(promisingTab))
	evTab := anchorContaining(t, body, `data-signal-tab="ev"`)
	assert.Equal(t, "+EV 1", visibleText(evTab))
	assert.NotContains(t, body, `data-signal-tab="good_price"`, "Good Price is retired from signals")
	assert.Contains(t, body, `data-term-tip="promising-picks"`)
	assert.Contains(t, body, "Hints, not locks.")
	assert.Equal(t, 1, strings.Count(body, "data-signal-row"))
	assert.Contains(t, body, `data-signal-reason`)
	assert.Contains(t, body, "Over in 4 of last 4")
	assert.Contains(t, body, "Other Receiver out")
	assert.Contains(t, body, `data-promising-cue="last_five"`)
	assert.Contains(t, body, `data-promising-cue="vacated"`)
	assert.Contains(t, body, `data-promising-story-group=`)
	assert.NotContains(t, body, `data-promising-tier`)
	assert.Contains(t, body, `data-signal-cue="last_five"`)
	assert.Contains(t, body, `data-signal-cue="vacated"`)
	assert.Contains(t, body, `href="/docs/market-eval#promising"`)
	assert.Contains(t, body, "See eval results")
	assert.Contains(t, body, `name="from" value="signals"`, "rows post adds back to the Signals flow")
	assert.Contains(t, body, `hx-include="#signals-state"`)

	// The +EV tab says how far the price beats fair odds.
	evRec := signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=ev")
	require.Equal(t, http.StatusOK, evRec.Code, evRec.Body.String())
	evBody := html.UnescapeString(evRec.Body.String())
	assert.Equal(t, 1, strings.Count(evBody, "data-signal-row"))
	assert.Contains(t, anchorContaining(t, evBody, `data-signal-tab="ev"`), `aria-current="true"`)
	assert.Contains(t, evBody, `data-term-tip="ev"`)
	assert.Contains(t, evBody, "Worth a look; still loses often.")
	assert.Contains(t, evBody, "Pays ")
	assert.Contains(t, evBody, "over fair · Pinnacle")

	// Only markets and games with matches get filter chips.
	assert.NotContains(t, evBody, `data-signal-market="kicking"`)
	assert.Contains(t, evBody, `data-signal-game="`+game.ID+`"`)
	assert.NotContains(t, evBody, `data-signal-game="`+other.ID+`"`)

	// Tabs keep the window and game, drop the market, and reset the count.
	filteredRec := signalsGet(
		t,
		fixture.handler,
		fixture.slip.ID,
		"",
		"sig=ev&mk=lines&gm="+game.ID+"&by=chance&n=50",
	)
	require.Equal(t, http.StatusOK, filteredRec.Code, filteredRec.Body.String())
	filtered := html.UnescapeString(filteredRec.Body.String())
	assert.Contains(t, filtered, `data-filters-active`)
	assert.Contains(t, filtered, `data-filters-dot`)
	assert.Contains(t, filtered, "Lines · MIA @ BUF · Hit chance")
	assert.Contains(t, anchorContaining(t, filtered, `data-signal-sort="chance"`), `aria-current="true"`)
	promisingLink := anchorContaining(t, filtered, `data-signal-tab="promising"`)
	assert.Contains(t, promisingLink, "sig=promising")
	assert.Contains(t, promisingLink, "gm="+game.ID)
	assert.NotContains(t, promisingLink, "mk=", "changing tabs drops the market filter")
	assert.NotContains(t, promisingLink, "n=", "changing tabs resets the visible count")

	// Empty states: no lines, no legs for the signal, and nothing under filters.
	noLines := newSlipFixture(t, 2)
	addGame(t, noLines, gameKickoff())
	noLinesRec := signalsGet(t, noLines.handler, noLines.slip.ID, "", "")
	require.Equal(t, http.StatusOK, noLinesRec.Code, noLinesRec.Body.String())
	assert.Contains(t, noLinesRec.Body.String(), `data-signal-empty="no-lines"`)
	assert.Contains(t, noLinesRec.Body.String(), "No lines yet.")

	// Once every game in scope has kicked off, nothing will sync, so the screen
	// shows the signal-empty state instead of promising lines later.
	kickedOff := newSlipFixture(t, 2)
	addGame(t, kickedOff, time.Now().UTC().Add(-time.Hour).Truncate(time.Second))
	kickedOffRec := signalsGet(t, kickedOff.handler, kickedOff.slip.ID, "", "")
	require.Equal(t, http.StatusOK, kickedOffRec.Code, kickedOffRec.Body.String())
	kickedOffBody := html.UnescapeString(kickedOffRec.Body.String())
	assert.NotContains(t, kickedOffBody, `data-signal-empty="no-lines"`)
	assert.NotContains(t, kickedOffBody, "No lines yet.")
	assert.Contains(t, kickedOffBody, `data-signal-empty="signal"`)
	assert.Contains(t, kickedOffBody, "No Promising Picks legs right now. That's normal.")

	emptySignalSlip, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Other Game Only",
		db.SlateScopeCustom,
		2,
		[]int64{fixture.user.ID},
		db.SlipCreateOptions{GameIDs: []string{other.ID}},
	)
	require.NoError(t, err)
	emptySignals := html.UnescapeString(signalsGet(t, fixture.handler, emptySignalSlip.ID, "", "sig=ev").Body.String())
	assert.Contains(t, emptySignals, `data-signal-empty="signal"`)
	assert.Contains(t, emptySignals, "No +EV legs right now. That's normal.")

	filteredEmpty := html.UnescapeString(signalsGet(
		t, fixture.handler, fixture.slip.ID, "", "sig=ev&mk=receiving",
	).Body.String())
	assert.Contains(t, filteredEmpty, `data-signal-empty="filters"`)
	assert.Contains(t, filteredEmpty, "No legs under these filters.")
	clearLink := anchorContaining(t, filteredEmpty, "data-signal-clear-filters")
	assert.Contains(t, clearLink, "sig=ev")
	assert.NotContains(t, clearLink, "mk=receiving")
}

func TestSignalsListPartialAndRoundTrip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)

	query := "sig=ev&mk=lines&gm=" + game.ID + "&by=chance&n=50"
	rec := signalsGet(t, fixture.handler, fixture.slip.ID, "/list", query)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.NotContains(t, body, "<!doctype html>", "the list route is a partial")
	assert.Contains(
		t,
		rec.Header().Get("Hx-Push-Url"),
		"/slips/"+strconv.FormatInt(fixture.slip.ID, 10)+"/pick/signals?",
	)
	push, err := url.Parse(rec.Header().Get("Hx-Push-Url"))
	require.NoError(t, err)
	assert.Equal(t, "ev", push.Query().Get("sig"))
	assert.Equal(t, "lines", push.Query().Get("mk"))
	assert.Equal(t, game.ID, push.Query().Get("gm"))
	assert.Equal(t, "chance", push.Query().Get("by"))
	assert.Equal(t, "50", push.Query().Get("n"))

	// Unknown enum values open the default tab (Promising Picks), all markets, and strength.
	defaultRec := signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=bogus&mk=bogus&by=bogus&n=0")
	require.Equal(t, http.StatusOK, defaultRec.Code, defaultRec.Body.String())
	defaultBody := html.UnescapeString(defaultRec.Body.String())
	assert.Contains(t, anchorContaining(t, defaultBody, `data-signal-tab="promising"`), `aria-current="true"`)
	assert.Contains(t, anchorContaining(t, defaultBody, `data-signal-market=""`), `aria-current="true"`)
	assert.Contains(t, anchorContaining(t, defaultBody, `data-signal-sort="strength"`), `aria-current="true"`)
}

func TestSignalsShowMoreLoadsNextBatch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	now := gameKickoff()
	for i := range 26 {
		game, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:        fmt.Sprintf("signals-many-%02d", i),
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "MIA",
			HomeName:  "Buffalo Bills",
			AwayName:  "Miami Dolphins",
			Kickoff:   now.Add(time.Duration(i) * time.Minute),
			Status:    db.GameScheduled,
			UpdatedAt: time.Now().UTC(),
		})
		require.NoError(t, err)
		_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "BUF",
				Side: "TEAM", Price: -150, FetchedAt: time.Now().UTC(),
			},
			{
				GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "MIA",
				Side: "TEAM", Price: 130, FetchedAt: time.Now().UTC(),
			},
			{
				GameID: game.ID, Book: "pinnacle", MarketType: "ML", Team: "BUF",
				Side: "TEAM", Price: -160, FetchedAt: time.Now().UTC(),
			},
			{
				GameID: game.ID, Book: "pinnacle", MarketType: "ML", Team: "MIA",
				Side: "TEAM", Price: 140, FetchedAt: time.Now().UTC(),
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "BUF",
				Side: "TEAM", Price: 120, FetchedAt: time.Now().UTC(),
			},
			{
				GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "MIA",
				Side: "TEAM", Price: -140, FetchedAt: time.Now().UTC(),
			},
		})
		require.NoError(t, err)
	}

	rec := signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=ev")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.Equal(t, 25, strings.Count(body, "data-signal-row"))
	assert.Equal(t, "+EV 26", visibleText(anchorContaining(t, body, `data-signal-tab="ev"`)))
	more := anchorContaining(t, body, "data-signal-more")
	assert.Contains(t, more, "Show 25 more")
	assert.Contains(t, more, "n=50")

	moreURL := regexp.MustCompile(`href="([^"]+)"`).FindStringSubmatch(more)
	require.Len(t, moreURL, 2)
	parsed, err := url.Parse(html.UnescapeString(moreURL[1]))
	require.NoError(t, err)
	rec = signalsGet(t, fixture.handler, fixture.slip.ID, "/list", parsed.RawQuery)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body = html.UnescapeString(rec.Body.String())
	assert.Equal(t, 26, strings.Count(body, "data-signal-row"))
	assert.NotContains(t, body, "data-signal-more")
}

func TestSignalsResearchLinkRoundTripAndBuildBack(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)
	window := signalsTestWindow(game.Kickoff)
	query := fmt.Sprintf("sig=ev&mk=lines&gm=%s&win=%s&by=chance&n=50", game.ID, window)

	rec := signalsGet(t, fixture.handler, fixture.slip.ID, "", query)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	leg := anchorContaining(t, body, "data-signal-leg")
	hrefMatch := regexp.MustCompile(`href="([^"]+)"`).FindStringSubmatch(leg)
	require.Len(t, hrefMatch, 2, "the leg link carries a research href")
	researchURL := html.UnescapeString(hrefMatch[1])
	parsed, err := url.Parse(researchURL)
	require.NoError(t, err)
	assert.Equal(t, "/build/bet", parsed.Path)
	from := parsed.Query().Get("from")
	require.NotEmpty(t, from)
	pageURL, err := url.Parse(from)
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("/slips/%d/pick/signals", fixture.slip.ID), pageURL.Path)
	assert.Equal(t, "ev", pageURL.Query().Get("sig"))
	assert.Equal(t, "lines", pageURL.Query().Get("mk"))
	assert.Equal(t, game.ID, pageURL.Query().Get("gm"))
	assert.Equal(t, window, pageURL.Query().Get("win"))
	assert.Equal(t, "chance", pageURL.Query().Get("by"))
	assert.Equal(t, "50", pageURL.Query().Get("n"))

	researchRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		researchRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, researchURL, nil),
	)
	require.Equal(t, http.StatusOK, researchRec.Code, researchRec.Body.String())
	assert.Contains(t, html.UnescapeString(researchRec.Body.String()), `href="`+from+`"`,
		"Back on the research page returns to the same Signals URL")

	// A Build visit keeps the Boost goal in #pick-state and marks Build active,
	// while keeping the Boost bar hidden because its form swaps #pick-body.
	buildRec := signalsGet(
		t, fixture.handler, fixture.slip.ID, "",
		"sig=ev&build=1&bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300",
	)
	require.Equal(t, http.StatusOK, buildRec.Code, buildRec.Body.String())
	buildBody := html.UnescapeString(buildRec.Body.String())
	assert.Contains(t, buildBody, `data-build-mode="1"`)
	assert.Regexp(t, `(?s)<a\s+href="/build"[^>]*aria-current="page"[^>]*>.*?Build</a`, buildBody)
	assert.Contains(t, buildBody, `name="bb" value="draftkings"`)
	assert.Contains(t, buildBody, `name="bp" value="25"`)
	assert.NotContains(t, buildBody, `id="pick-boost-bar"`, "the Boost bar stays hidden on Signals")
	back := anchorContaining(t, buildBody, `data-back`)
	assert.Contains(t, back, `href="/build?`)
	assert.Contains(t, back, "slip_id=")
}

func TestSignalsLockedSlipRedirectsToPickBoard(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	seedSignalBoard(t, fixture)
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

	want := fmt.Sprintf("/slips/%d/pick", fixture.slip.ID)
	page := signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=ev")
	assert.Equal(t, http.StatusSeeOther, page.Code)
	assert.Equal(t, want, page.Header().Get("Location"))

	list := signalsGet(t, fixture.handler, fixture.slip.ID, "/list", "sig=ev")
	assert.Equal(t, http.StatusSeeOther, list.Code)
	assert.Equal(t, want, list.Header().Get("Location"))

	htmxRec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/signals/list?sig=ev", fixture.slip.ID), nil,
	)
	req.Header.Set("Hx-Request", "true")
	fixture.handler.ServeHTTP(htmxRec, req)
	assert.Equal(t, http.StatusOK, htmxRec.Code)
	assert.Equal(t, want, htmxRec.Header().Get("Hx-Redirect"))
}

func TestSignalsVersusRowsMarkOutsideRules(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	seedSignalBoard(t, fixture)

	strict, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Strict Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(99),
				MaxPct:     new(99),
			},
		},
	)
	require.NoError(t, err)
	strictBody := html.UnescapeString(signalsGet(
		t, fixture.handler, strict.ID, "", "sig=ev",
	).Body.String())
	assert.Contains(t, strictBody, "Outside rules")
	assert.Contains(t, strictBody, `data-outside-rules`)
	assert.Contains(t, strictBody, `hx-get="/bets/add-sheet?`)
	assert.Contains(t, strictBody, `hx-target="#bet-add-dialog-body"`)
	assert.Contains(t, strictBody, `data-track="add-leg"`)
	assert.NotContains(t, strictBody, `name="from" value="signals"`,
		"an out-of-range row opens the chooser instead of posting a direct add")
	assert.Equal(t, 1, strings.Count(strictBody, "data-signal-row"),
		"out-of-range legs still list so counts hold")

	sheetMatch := regexp.MustCompile(`hx-get="(/bets/add-sheet\?[^"]+)"`).
		FindStringSubmatch(strictBody)
	require.Len(t, sheetMatch, 2)
	sheetURL, err := url.Parse(sheetMatch[1])
	require.NoError(t, err)
	query := sheetURL.Query()
	assert.NotEmpty(t, query.Get("game_id"))
	assert.Equal(t, "BUF", query.Get("team"))
	assert.NotEmpty(t, query.Get("market"))
	assert.Contains(t, query.Get("return"), fmt.Sprintf("/slips/%d/pick/signals", strict.ID))

	chooserRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		chooserRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL.RequestURI(), nil),
	)
	require.Equal(t, http.StatusOK, chooserRec.Code, chooserRec.Body.String())
	assert.Contains(t, chooserRec.Body.String(), "+ Start a draft")
	assert.Contains(t, chooserRec.Body.String(), `data-track="add-to-draft"`)
	assert.NotContains(t, chooserRec.Body.String(), strict.Name,
		"a Versus slip whose rules reject the row is not offered")

	loose, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Loose Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(1),
				MaxPct:     new(99),
			},
		},
	)
	require.NoError(t, err)
	looseBody := html.UnescapeString(signalsGet(
		t, fixture.handler, loose.ID, "", "sig=ev",
	).Body.String())
	assert.NotContains(t, looseBody, `data-outside-rules`)
	assert.Contains(t, looseBody, `name="from" value="signals"`)
	assert.Contains(t, looseBody, "+ Add")
}

func TestSignalsPrivacyHoldsForHiddenVersusLeg(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)
	opponent, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Ben", "ben-signals@example.com", "google-ben-signals", "",
	)
	require.NoError(t, err)
	slip, err := fixture.store.CreateSlipWithOptions(
		t.Context(),
		fixture.group.ID,
		fixture.week.ID,
		nil,
		"Hidden Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{fixture.user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), slip.ID, opponent.ID))

	before := html.UnescapeString(signalsGet(t, fixture.handler, slip.ID, "", "sig=ev").Body.String())
	beforeTab := visibleText(anchorContaining(t, before, `data-signal-tab="ev"`))
	beforeRows := strings.Count(before, "data-signal-row")

	secretSelection := "Secret Opponent Pick"
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     opponent.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		PlayerName: new("Secret Player"),
		PlayerID:   new("espn-secret-signals"),
		Selection:  secretSelection,
		Odds:       120,
	})
	require.NoError(t, err)

	after := html.UnescapeString(signalsGet(t, fixture.handler, slip.ID, "", "sig=ev").Body.String())
	assert.Equal(t, beforeTab, visibleText(anchorContaining(t, after, `data-signal-tab="ev"`)),
		"an opponent's hidden leg changes no count")
	assert.Equal(t, beforeRows, strings.Count(after, "data-signal-row"),
		"an opponent's hidden leg marks no row")
	assert.NotContains(t, after, secretSelection)
	assert.NotContains(t, after, "Secret Player")
	assert.NotContains(t, after, "espn-secret-signals")
	assert.NotContains(t, after, `data-signal-added`)

	listed := html.UnescapeString(signalsGet(t, fixture.handler, slip.ID, "/list", "sig=ev").Body.String())
	assert.Equal(t, beforeTab, visibleText(anchorContaining(t, listed, `data-signal-tab="ev"`)))
	assert.NotContains(t, listed, secretSelection)
	assert.NotContains(t, listed, "Secret Player")
}

func TestSignalsRoutesMakeNoSyncCalls(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	now := gameKickoff().Add(-2 * time.Hour)
	game, _ := seedSignalBoard(t, fixture)
	refresher := &pickTestRefresher{}
	handler := pickHandlerWithRefresher(t, fixture, fixture.user, refresher, func() time.Time { return now })

	get := func(path string) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}

	get(fmt.Sprintf("/slips/%d/pick/signals?sig=ev", fixture.slip.ID))
	get(fmt.Sprintf(
		"/slips/%d/pick/signals?sig=good_price&mk=lines&gm=%s&by=chance&n=50",
		fixture.slip.ID, game.ID,
	))
	get(fmt.Sprintf("/slips/%d/pick/signals/list?sig=promising", fixture.slip.ID))
	assert.Equal(t, 0, refresher.totalCalls(), "the Signals screen and list never kick a paid sync")
}

var (
	signalRowBlockRE = regexp.MustCompile(`(?s)<li[^>]*data-signal-row[^>]*>.*?</li>`)
	signalHiddenRE   = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)"`)
)

func signalsRowForms(t *testing.T, body string) []url.Values {
	t.Helper()

	var forms []url.Values
	for _, match := range signalRowBlockRE.FindAllString(body, -1) {
		form := url.Values{}
		for _, input := range signalHiddenRE.FindAllStringSubmatch(match, -1) {
			form.Set(input[1], html.UnescapeString(input[2]))
		}
		if form.Get("game_id") != "" {
			forms = append(forms, form)
		}
	}
	require.NotEmpty(t, forms, "page has no signal row add forms")
	return forms
}

func signalsStateForm(t *testing.T, body string) url.Values {
	t.Helper()

	start := strings.Index(body, `id="signals-state"`)
	require.NotEqual(t, -1, start, "page has no signals state block")
	rest := body[start:]
	tagEnd := strings.Index(rest, ">")
	require.NotEqual(t, -1, tagEnd)
	rest = rest[tagEnd:]
	closeAt := strings.Index(rest, "</div>")
	require.NotEqual(t, -1, closeAt)
	form := url.Values{}
	for _, input := range signalHiddenRE.FindAllStringSubmatch(rest[:closeAt], -1) {
		form.Set(input[1], html.UnescapeString(input[2]))
	}
	return form
}

func signalsAddForm(t *testing.T, page string, row url.Values) url.Values {
	t.Helper()

	form := url.Values{}
	maps.Copy(form, row)
	for key, values := range signalsStateForm(t, page) {
		if _, exists := form[key]; !exists {
			form[key] = values
		}
	}
	return form
}

func postSignalsAdd(
	t *testing.T,
	handler http.Handler,
	slipID int64,
	form url.Values,
) *httptest.ResponseRecorder {
	t.Helper()
	return postForm(t, handler, fmt.Sprintf("/slips/%d/legs", slipID), form)
}

func TestSignalsAddLegSwapsOneRowAndFiresTriggers(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	seedSignalBoard(t, fixture)

	page := html.UnescapeString(signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=ev").Body.String())
	forms := signalsRowForms(t, page)
	require.Len(t, forms, 1)

	rec := postSignalsAdd(t, fixture.handler, fixture.slip.ID, signalsAddForm(t, page, forms[0]))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Empty(t, rec.Header().Get("Hx-Retarget"), "one swap stays on its row")
	body := html.UnescapeString(rec.Body.String())
	assert.Equal(t, 1, strings.Count(body, "data-signal-row"))
	assert.Contains(t, body, `data-signal-added`)
	assert.Contains(t, body, "Added")
	assert.Contains(t, body, `data-track="remove-pick"`)
	assert.Contains(t, body, `hx-delete="/legs/`)
	assert.Contains(t, body, `?from=signals"`)
	assert.Contains(t, body, `hx-include="#signals-state"`)
	assert.Contains(t, body, `hx-target="closest li"`)
	assert.Contains(t, body, `hx-swap="outerHTML"`)
	assert.Contains(t, body, `data-signal-reason`)
	assert.Contains(t, body, `data-price-chance`)
	assert.Contains(t, body, "Pays ")
	assert.NotContains(t, body, `id="signals-body"`)
	assert.NotContains(t, body, `name="from" value="signals"`, "the swapped row shows Added instead of + Add")

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)

	// 1-tap undo removes the leg and swaps the row back to + Add.
	stateQuery := signalsStateForm(t, page)
	undoTarget := fmt.Sprintf("/legs/%d?from=signals&%s", legs[0].ID, stateQuery.Encode())
	undoRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		undoRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodDelete, undoTarget, nil),
	)
	require.Equal(t, http.StatusOK, undoRec.Code, undoRec.Body.String())
	assert.Contains(t, undoRec.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, undoRec.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Empty(t, undoRec.Header().Get("Hx-Retarget"))
	undoBody := html.UnescapeString(undoRec.Body.String())
	assert.Equal(t, 1, strings.Count(undoBody, "data-signal-row"))
	assert.NotContains(t, undoBody, `data-signal-added`)
	assert.Contains(t, undoBody, `name="from" value="signals"`)
	assert.Contains(t, undoBody, "+ Add")

	legsAfterUndo, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, legsAfterUndo)
}

func TestSignalsDeleteUnmatchedLegRetargetsBody(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game, _ := seedSignalBoard(t, fixture)
	line := 99.5
	leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       &line,
		Selection:  "Over 99.5",
		Odds:       -110,
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	target := fmt.Sprintf("/legs/%d?from=signals&sig=ev", leg.ID)
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodDelete, target, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "#signals-body", rec.Header().Get("Hx-Retarget"))
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Contains(t, rec.Body.String(), `id="signals-body"`)
}

func TestSignalsInlineResearchDrawerAndWrapping(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	seedSignalBoard(t, fixture)

	rec := signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=ev")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	// Note caveat stays single-line within the 128px first-row phone budget.
	noteAttr := strings.Index(body, `data-signal-note`)
	require.NotEqual(t, -1, noteAttr)
	noteStart := strings.LastIndex(body[:noteAttr], `<div`)
	require.NotEqual(t, -1, noteStart)
	noteBlock := body[noteStart:]
	listStart := strings.Index(noteBlock, `<ul`)
	require.NotEqual(t, -1, listStart)
	noteBlock = noteBlock[:listStart]
	assert.Contains(t, noteBlock, "truncate")

	// Row uses ui-ticket-row for drawer toggling, keeps compact 1-line reason within 64px budget, and includes preview drawer.
	row := signalRowBlockRE.FindString(body)
	require.NotEmpty(t, row)
	assert.Contains(t, row, "ui-ticket-row")
	assert.Contains(t, row, `data-ticket-research-toggle`)
	assert.Contains(t, row, `hx-get="/build/bet/preview?`)
	assert.Contains(t, row, `hx-target="next [data-bet-preview-body]"`)
	assert.Contains(t, row, `data-load-once`)
	assert.Contains(t, row, `data-bet-preview-drawer hidden`)
	assert.Contains(t, row, `data-bet-preview-body`)
	assert.Contains(t, row, `truncate`)
	assert.Contains(t, row, `data-signal-leg`)
}

func TestSignalsBoostAndSlipFitBadges(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	game, _ := seedSignalBoard(t, fixture)

	// Boost goal with high MinLegOdd and RequiredGameID surfaces non-blocking cues.
	boostBody := html.UnescapeString(signalsGet(
		t, fixture.handler, fixture.slip.ID, "",
		"sig=ev&bb=draftkings&bp=25&blo=500&bg="+game.ID,
	).Body.String())
	assert.Contains(t, boostBody, `data-signal-boost-floor`)
	assert.Contains(t, boostBody, `Below +500`)
	assert.Contains(t, boostBody, `name="from" value="signals"`, "boost warning never blocks adding")

	// Required game badge shows when odds clear the floor.
	gameBody := html.UnescapeString(signalsGet(
		t, fixture.handler, fixture.slip.ID, "",
		"sig=ev&bb=draftkings&bp=25&bg="+game.ID,
	).Body.String())
	assert.Contains(t, gameBody, `data-signal-boost-game`)
	assert.Contains(t, gameBody, `Boost game`)

	// Same-game opposing ML on the slip surfaces an inline Conflicts badge on BUF ML.
	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("MIA"),
		Side:       new("TEAM"),
		Selection:  "MIA ML",
		Odds:       130,
	})
	require.NoError(t, err)
	conflictBody := html.UnescapeString(signalsGet(
		t, fixture.handler, fixture.slip.ID, "", "sig=ev",
	).Body.String())
	assert.Contains(t, conflictBody, `data-signal-slip-fit="conflict"`)
	assert.Contains(t, conflictBody, `Conflicts`)

	// Same-team QB pass yards Over on the slip surfaces a Stacks badge on Khalil Shakir Rec Yds Over.
	passLine := 245.5
	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		PlayerID:   new("qb-allen"),
		Side:       new("OVER"),
		Line:       &passLine,
		Selection:  "Josh Allen Over 245.5 Passing Yards",
		Odds:       -110,
	})
	require.NoError(t, err)
	stackBody := html.UnescapeString(signalsGet(
		t, fixture.handler, fixture.slip.ID, "", "sig=promising",
	).Body.String())
	assert.Contains(t, stackBody, `data-signal-slip-fit="stack"`)
	assert.Contains(t, stackBody, `Stacks`)
}

func TestMatchupLogosFallbackSizingPreventsOverlap(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	rendered, err := renderer.RenderPartial("leg-visual", webui.LegVisual{
		Show:     true,
		AwayTeam: "HOU",
		HomeTeam: "LAC",
		AwayLogo: "https://a.espncdn.com/hou.png",
		HomeLogo: "https://a.espncdn.com/lac.png",
	})
	require.NoError(t, err)
	out := string(rendered)
	assert.Contains(t, out, `gap-1`)
	assert.Contains(t, out, `h-5 min-w-5 w-auto px-1`)
	assert.Contains(t, out, `overflow-hidden whitespace-nowrap`)
	assert.Contains(t, out, `leading-none`)
	assert.Contains(t, out, `>HOU</span>`)
	assert.Contains(t, out, `>LAC</span>`)

	compact, err := renderer.RenderPartial("leg-visual", webui.LegVisual{
		Show:     true,
		Compact:  true,
		AwayTeam: "HOU",
		HomeTeam: "LAC",
		AwayLogo: "https://a.espncdn.com/hou.png",
		HomeLogo: "https://a.espncdn.com/lac.png",
	})
	require.NoError(t, err)
	compactOut := string(compact)
	assert.Contains(t, compactOut, `h-4 min-w-4 w-auto px-1`)
	assert.Contains(t, compactOut, `overflow-hidden whitespace-nowrap`)

	single, err := renderer.RenderPartial("team-logo", map[string]string{
		"Fallback": "HOU",
		"Size":     "h-5 w-5",
	})
	require.NoError(t, err)
	assert.Contains(t, string(single), `h-5 min-w-5 w-auto px-1`)
}

func TestSignalsAddLegPromisingStoryBadgeGroupedVsUngrouped(t *testing.T) {
	t.Parallel()

	seedBounceBack := func(t *testing.T) *slipFixture {
		t.Helper()
		fixture := newSlipFixture(t, 2)
		seedSignalBoard(t, fixture)
		now := time.Now().UTC()
		// Cold L5 (1/5) + weak MIA pass defense => Bounce-back story.
		require.NoError(t, fixture.store.UpsertPlayerGameLog(t.Context(), db.PlayerGameLog{
			AthleteID:   "wr-shakir",
			GamesPlayed: 5,
			StatsJSON:   `{"REC_YDS":[70,40,35,30,25]}`,
			UpdatedAt:   now,
		}))
		teams := []string{
			"BUF", "NE", "NYJ", "BAL", "CIN", "CLE", "PIT",
			"HOU", "IND", "JAX", "TEN", "DEN", "KC", "LV", "LAC",
			"DAL", "NYG", "PHI", "WAS", "CHI", "DET", "GB", "MIN",
			"ATL", "CAR", "NO", "TB", "ARI", "LAR", "SF", "SEA", "MIA",
		}
		twRows := make([]db.NFLverseTeamWeek, 0, len(teams))
		for i, team := range teams {
			twRows = append(twRows, db.NFLverseTeamWeek{
				Season:            fixture.week.Season,
				SeasonType:        fixture.week.SeasonType,
				WeekNum:           1,
				Team:              team,
				DefPassEPAAllowed: float64(i) * 0.02, // MIA is rank 32
				PlaysPerGame:      62,
				PassRate:          0.56,
				UpdatedAt:         now,
			})
		}
		_, err := fixture.store.UpsertNFLverseTeamWeeks(t.Context(), twRows)
		require.NoError(t, err)
		require.NoError(t, fixture.store.RecordSync(
			t.Context(),
			fmt.Sprintf("nflverse:season:%d", fixture.week.Season),
			now,
			nil,
		))
		return fixture
	}

	shakirForm := func(t *testing.T, page string) url.Values {
		t.Helper()
		for _, f := range signalsRowForms(t, page) {
			if f.Get("player_id") == "wr-shakir" {
				return f
			}
		}
		t.Fatal("expected Khalil Shakir form in promising picks page")
		return nil
	}

	t.Run("grouped clears duplicate story badge", func(t *testing.T) {
		t.Parallel()
		fixture := seedBounceBack(t)
		page := html.UnescapeString(signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=promising").Body.String())
		require.Contains(t, page, `data-promising-story-group="bounce_back"`)

		rec := postSignalsAdd(t, fixture.handler, fixture.slip.ID, signalsAddForm(t, page, shakirForm(t, page)))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, `data-signal-added`)
		assert.NotContains(t, body, `data-promising-story`, "grouped + Add must not pop a duplicate story badge")
	})

	t.Run("ungrouped keeps story badge", func(t *testing.T) {
		t.Parallel()
		fixture := seedBounceBack(t)
		page := html.UnescapeString(
			signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=promising&by=chance").Body.String(),
		)
		require.NotContains(t, page, `data-promising-story-group=`)
		require.Contains(t, page, `data-promising-story`)

		rec := postSignalsAdd(t, fixture.handler, fixture.slip.ID, signalsAddForm(t, page, shakirForm(t, page)))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())
		assert.Contains(t, body, `data-signal-added`)
		assert.Contains(t, body, `data-promising-story`, "ungrouped + Add keeps the story badge")
	})
}

func TestSignalsAddLegLastSlotRetargetsBody(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	_, other := seedSignalBoard(t, fixture)
	// Add a second +EV leg on the other game so one row remains after filling the slip.
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: other.ID, Book: "draftkings", MarketType: "ML", Team: "CIN",
			Side: "TEAM", Price: -150, FetchedAt: time.Now().UTC(),
		},
		{
			GameID: other.ID, Book: "draftkings", MarketType: "ML", Team: "CLE",
			Side: "TEAM", Price: 130, FetchedAt: time.Now().UTC(),
		},
		{
			GameID: other.ID, Book: "pinnacle", MarketType: "ML", Team: "CIN",
			Side: "TEAM", Price: -160, FetchedAt: time.Now().UTC(),
		},
		{
			GameID: other.ID, Book: "pinnacle", MarketType: "ML", Team: "CLE",
			Side: "TEAM", Price: 140, FetchedAt: time.Now().UTC(),
		},
		{
			GameID: other.ID, Book: "fanduel", MarketType: "ML", Team: "CIN",
			Side: "TEAM", Price: 120, FetchedAt: time.Now().UTC(),
		},
		{
			GameID: other.ID, Book: "fanduel", MarketType: "ML", Team: "CLE",
			Side: "TEAM", Price: -140, FetchedAt: time.Now().UTC(),
		},
	})
	require.NoError(t, err)

	page := html.UnescapeString(signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=ev").Body.String())
	forms := signalsRowForms(t, page)
	require.GreaterOrEqual(t, len(forms), 2)

	rec := postSignalsAdd(t, fixture.handler, fixture.slip.ID, signalsAddForm(t, page, forms[0]))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "#signals-body", rec.Header().Get("Hx-Retarget"))
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "slip-updated")
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `id="signals-body"`)
	assert.Contains(t, body, `data-signal-slip-full`)
	assert.Contains(t, body, "Slip full")
	assert.NotContains(t, body, `name="from" value="signals"`, "direct adds are gone on a full slip")
	assert.NotContains(t, body, `disabled`, "no full-slip signal row is left without an add path")
	assert.Contains(t, body, `hx-get="/bets/add-sheet?`, "full-slip rows open the chooser")
	assert.Contains(t, body, `hx-target="#bet-add-dialog-body"`)
	assert.Contains(t, body, `data-track="add-leg"`)
	assert.NotContains(t, body, "data-signal-added")
	assert.Equal(t, len(forms)-1, strings.Count(body, "data-signal-row"))
	assert.Equal(t, len(forms)-1, strings.Count(body, `hx-get="/bets/add-sheet?`),
		"every remaining row keeps a way to add through the chooser")

	sheetMatch := regexp.MustCompile(`hx-get="(/bets/add-sheet\?[^"]+)"`).FindStringSubmatch(body)
	require.Len(t, sheetMatch, 2)
	sheetURL, err := url.Parse(sheetMatch[1])
	require.NoError(t, err)
	chooserRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(
		chooserRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL.RequestURI(), nil),
	)
	require.Equal(t, http.StatusOK, chooserRec.Code, chooserRec.Body.String())
	assert.Contains(t, chooserRec.Body.String(), "+ Start a draft")
	assert.Contains(t, chooserRec.Body.String(), `data-track="add-to-draft"`)

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
}

func TestSignalsAddLegWithNoMatchingRowAnswersBody(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game, _ := seedSignalBoard(t, fixture)
	form := url.Values{
		"from":        {"signals"},
		"game_id":     {game.ID},
		"market_type": {"TOTAL"},
		"team":        {"BUF"},
		"side":        {"OVER"},
		"line":        {"999"},
		"odds":        {"-110"},
		"sig":         {"ev"},
	}

	rec := postSignalsAdd(t, fixture.handler, fixture.slip.ID, form)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "#signals-body", rec.Header().Get("Hx-Retarget"))
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "slip-updated")
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `id="signals-body"`)
	assert.Contains(t, body, `data-signal-row`)
	assert.Contains(t, body, `name="from" value="signals"`, "the rest of the list keeps its add buttons")
	assert.NotContains(t, body, `data-signal-added`)

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
}

func TestSignalsAddLegRefusalsAnswer422(t *testing.T) {
	t.Parallel()

	t.Run("full slip", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 1)
		seedSignalBoard(t, fixture)
		page := html.UnescapeString(signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=ev").Body.String())
		forms := signalsRowForms(t, page)

		first := addLeg(t, fixture.handler, fixture.slip.ID, "BUF ML")
		require.Equal(t, http.StatusOK, first.Code, first.Body.String())

		rec := postSignalsAdd(t, fixture.handler, fixture.slip.ID, signalsAddForm(t, page, forms[0]))
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, rec.Body.String(), "you've already added all your legs")
		assert.Empty(t, rec.Header().Get("Hx-Trigger"))

		legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
		require.NoError(t, err)
		assert.Len(t, legs, 1)
	})

	t.Run("kicked off game", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		addGame(t, fixture, gameKickoff())
		started, err := fixture.store.UpsertGame(t.Context(), db.Game{
			ID:        "signals-started",
			WeekID:    fixture.week.ID,
			HomeTeam:  "NYJ",
			AwayTeam:  "NE",
			HomeName:  "New York Jets",
			AwayName:  "New England Patriots",
			Kickoff:   time.Now().UTC().Add(-time.Hour).Truncate(time.Second),
			Status:    db.GameScheduled,
			UpdatedAt: time.Now().UTC(),
		})
		require.NoError(t, err)

		form := url.Values{
			"from":        {"signals"},
			"game_id":     {started.ID},
			"market_type": {"ML"},
			"team":        {"NE"},
			"side":        {"TEAM"},
			"odds":        {"-110"},
			"sig":         {"ev"},
		}
		rec := postSignalsAdd(t, fixture.handler, fixture.slip.ID, form)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, rec.Body.String(), "that game already kicked off")
		assert.Empty(t, rec.Header().Get("Hx-Trigger"))

		legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
		require.NoError(t, err)
		assert.Empty(t, legs)
	})

	t.Run("versus range", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game, _ := seedSignalBoard(t, fixture)
		strict, err := fixture.store.CreateSlipWithOptions(
			t.Context(),
			fixture.group.ID,
			fixture.week.ID,
			nil,
			"Strict Signals Duel",
			db.SlateScopeFullWeek,
			2,
			[]int64{fixture.user.ID},
			db.SlipCreateOptions{
				Mode: db.SlipModeVersus,
				Rules: db.VersusRules{
					ChanceRule: db.ChanceRulePerLeg,
					MinPct:     new(99),
					MaxPct:     new(99),
				},
			},
		)
		require.NoError(t, err)

		form := url.Values{
			"from":        {"signals"},
			"game_id":     {game.ID},
			"market_type": {"ML"},
			"team":        {"BUF"},
			"side":        {"TEAM"},
			"odds":        {"120"},
			"sig":         {"ev"},
		}
		rec := postSignalsAdd(t, fixture.handler, strict.ID, form)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "outside this Versus slip's rules")
		assert.Empty(t, rec.Header().Get("Hx-Trigger"))

		legs, err := fixture.store.LegsForSlip(t.Context(), strict.ID)
		require.NoError(t, err)
		assert.Empty(t, legs)
	})
}

func TestSignalsAddLegOnDraftSlip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	seedSignalBoard(t, fixture)
	draft, err := fixture.store.FindOrCreateDraftSlip(t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
	require.NoError(t, err)

	pageRec := signalsGet(t, fixture.handler, draft.ID, "", "sig=good_price")
	require.Equal(t, http.StatusOK, pageRec.Code, pageRec.Body.String())
	page := html.UnescapeString(pageRec.Body.String())
	forms := signalsRowForms(t, page)

	rec := postSignalsAdd(t, fixture.handler, draft.ID, signalsAddForm(t, page, forms[0]))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "tray-updated")
	assert.Contains(t, rec.Header().Get("Hx-Trigger"), "slip-updated")
	assert.Empty(t, rec.Header().Get("Hx-Retarget"))
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `data-signal-row`)
	assert.Contains(t, body, `data-signal-added`)

	legs, err := fixture.store.LegsForSlip(t.Context(), draft.ID)
	require.NoError(t, err)
	require.Len(t, legs, 1)
	assert.Equal(t, draft.ID, legs[0].SlipID)
}

func TestSignalsBodyRefetchesOnBoardUpdated(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	seedSignalBoard(t, fixture)

	rec := signalsGet(t, fixture.handler, fixture.slip.ID, "", "sig=good_price")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	tag := regexp.MustCompile(`(?s)<div[^>]*id="signals-body"[^>]*>`).FindString(rec.Body.String())
	require.NotEmpty(t, tag)
	assert.Contains(t, tag, fmt.Sprintf(`hx-get="/slips/%d/pick/signals/list"`, fixture.slip.ID))
	assert.Contains(t, tag, `hx-trigger="board-updated from:body"`)
	assert.Contains(t, tag, `hx-include="#signals-state"`)
	assert.Contains(t, tag, `hx-swap="outerHTML"`)

	listed := signalsGet(t, fixture.handler, fixture.slip.ID, "/list", "sig=good_price")
	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	listTag := regexp.MustCompile(`(?s)<div[^>]*id="signals-body"[^>]*>`).FindString(listed.Body.String())
	assert.Equal(t, tag, listTag, "the partial keeps the same refetch attributes")
	assert.NotEmpty(t, listed.Header().Get("Hx-Push-Url"), "a chip link pushes its page URL")

	refetchReq := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/signals/list?sig=good_price", fixture.slip.ID), nil,
	)
	refetchReq.Header.Set("Hx-Trigger", "signals-body")
	refetchRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(refetchRec, refetchReq)
	require.Equal(t, http.StatusOK, refetchRec.Code, refetchRec.Body.String())
	assert.Empty(t, refetchRec.Header().Get("Hx-Push-Url"), "the body's own refetch must not push history")
}

func signalsTestWindow(kickoff time.Time) string {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		location = time.UTC
	}
	easternTime := kickoff.In(location)
	switch easternTime.Weekday() {
	case time.Thursday:
		return "thursday"
	case time.Monday:
		return "monday"
	}
	switch hour := easternTime.Hour(); {
	case hour < 12:
		return "sun_morning"
	case hour < 16:
		return "sun_early"
	case hour < 19:
		return "sun_late"
	default:
		return "sun_night"
	}
}
