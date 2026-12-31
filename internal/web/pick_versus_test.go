package web_test

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

type versusPickFixture struct {
	store    *db.Store
	svc      *slips.Service
	ada      db.User
	ben      db.User
	group    db.Group
	week     db.Week
	game     db.Game
	now      time.Time
	renderer *webui.Renderer
}

func newVersusPickFixture(t *testing.T) *versusPickFixture {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	ada, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(t.Context(), "Ben", "ben@example.com", "google-ben", "")
	require.NoError(t, err)

	group, err := store.Create(t.Context(), ada.ID, "Versus Pick Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(t.Context(), ben.ID, group.InviteToken)
	require.NoError(t, err)

	now := time.Date(2026, 11, 5, 16, 0, 0, 0, time.UTC)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game := db.Game{
		ID:       "2026-wk9-buf-kc",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	}
	_, err = store.UpsertGame(t.Context(), game)
	require.NoError(t, err)

	// Dual-book odds with both an in-range coin-flip spread (-110 / ~52%) and
	// an out-of-range heavy favorite moneyline (-350 / ~78%) and dog (+300 / ~25%).
	fetchedAt := now
	odds := []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "SPREAD",
			Line:       new(-2.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "SPREAD",
			Line:       new(-2.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "SPREAD",
			Line:       new(2.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "SPREAD",
			Line:       new(2.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "MONEYLINE",
			Team:       "BUF",
			Side:       "MONEYLINE",
			Price:      -350,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "MONEYLINE",
			Team:       "BUF",
			Side:       "MONEYLINE",
			Price:      -350,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "MONEYLINE",
			Team:       "KC",
			Side:       "MONEYLINE",
			Price:      300,
			FetchedAt:  fetchedAt,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "MONEYLINE",
			Team:       "KC",
			Side:       "MONEYLINE",
			Price:      300,
			FetchedAt:  fetchedAt,
		},
	}
	_, err = store.UpsertOdds(t.Context(), odds)
	require.NoError(t, err)

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	hub := &live.Hub{}
	svc := slips.New(store, hub, func() time.Time { return now })

	return &versusPickFixture{
		store:    store,
		svc:      svc,
		ada:      ada,
		ben:      ben,
		group:    group,
		week:     week,
		game:     game,
		now:      now,
		renderer: renderer,
	}
}

func (f *versusPickFixture) handlerAs(user db.User) http.Handler {
	hub := &live.Hub{}
	stream := live.NewStream(hub, func(int64) bool { return false })
	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: f.renderer,
		UserFrom: func(context.Context) (db.User, bool) { return user, true },
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: f.group.ID, Name: f.group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) { return f.group, true },
		Store:     f.store,
		Slips:     f.svc,
		Stream:    stream,
		Now:       func() time.Time { return f.now },
	})
}

func TestVersusPickBoardPreRevealPrivacyAndPerLegRules(t *testing.T) {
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

	// Ada picks BUF -2.5 (in-range coin flip).
	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Side:       new("SPREAD"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	benHandler := f.handlerAs(f.ben)

	// 1. Pick board shows rules bar, badges out-of-range options, and never leaks
	// Ada's leg in combo warnings, tray, dock, or highlights.
	pickReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick?game=%s", slip.ID, f.game.ID),
		nil,
	)
	pickRec := httptest.NewRecorder()
	benHandler.ServeHTTP(pickRec, pickReq)
	require.Equal(t, http.StatusOK, pickRec.Code)
	pickBody := pickRec.Body.String()
	assert.Contains(t, pickBody, `data-versus-rules-bar`)
	assert.Contains(t, pickBody, "2 legs")
	assert.Contains(t, pickBody, "40–60% per leg")
	assert.Contains(t, pickBody, `data-outside-rules`)
	assert.Contains(t, pickBody, "Outside rules")
	assert.Contains(t, pickBody, `data-hide-ineligible-toggle`)
	assert.NotContains(t, pickBody, `data-combo-warning`)
	assert.NotContains(t, pickBody, "Ada")

	// 2. Detail with ?eligible=1 hides out-of-range options.
	eligReq := httptest.NewRequestWithContext(t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&eligible=1", slip.ID, f.game.ID),
		nil,
	)
	eligRec := httptest.NewRecorder()
	benHandler.ServeHTTP(eligRec, eligReq)
	require.Equal(t, http.StatusOK, eligRec.Code)
	eligBody := eligRec.Body.String()
	assert.NotContains(t, eligBody, `data-outside-rules`)
	assert.Contains(t, eligBody, "Showing eligible only")
	assert.Contains(t, eligBody, "BUF -2.5")

	// 3. Tray, dock, and highlights stay strictly scoped to Ben's own legs.
	for _, path := range []string{
		fmt.Sprintf("/slips/%d/tray", slip.ID),
		fmt.Sprintf("/slips/%d/pick/dock", slip.ID),
		fmt.Sprintf("/slips/%d/highlights?game=%s", slip.ID, f.game.ID),
		fmt.Sprintf("/slips/%d/highlights", slip.ID),
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		benHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, path)
		body := rec.Body.String()
		assert.NotContains(t, body, "Ada", "owner name leaked on %s", path)
		assert.NotContains(t, body, "Best fits for this slip", "opponent leg triggered fit-ranking on %s", path)
		assert.NotContains(t, body, `data-combo-warning`, "opponent leg triggered combo warning on %s", path)
	}
	// On tray and dock specifically, Ben has zero picks so BUF -2.5 must not appear.
	for _, path := range []string{
		fmt.Sprintf("/slips/%d/tray", slip.ID),
		fmt.Sprintf("/slips/%d/pick/dock", slip.ID),
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		benHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, path)
		assert.NotContains(t, rec.Body.String(), "BUF -2.5", "opponent leg leaked on %s", path)
	}
}

func TestVersusPickDockAndTrayShowTicketChanceTarget(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"Longshot Shootout",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.ada.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRuleTicket,
				MinPct:     new(15),
				MaxPct:     new(35),
			},
		},
	)
	require.NoError(t, err)

	// One leg at -110 (~52% Hit chance) is above the 15–35% target band.
	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Side:       new("SPREAD"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	adaHandler := f.handlerAs(f.ada)
	for _, path := range []string{
		fmt.Sprintf("/slips/%d/pick/dock", slip.ID),
		fmt.Sprintf("/slips/%d/tray", slip.ID),
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		adaHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, path)
		body := rec.Body.String()
		assert.Contains(t, body, `data-versus-ticket-target`, path)
		assert.Contains(t, body, `data-in-bounds="false"`, path)
		assert.Contains(t, body, "Target 15–35%", path)
	}

	// Second leg at -110 brings combined chance to ~27%, inside 15–35%.
	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(47.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	for _, path := range []string{
		fmt.Sprintf("/slips/%d/pick/dock", slip.ID),
		fmt.Sprintf("/slips/%d/tray", slip.ID),
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		adaHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, path)
		body := rec.Body.String()
		assert.Contains(t, body, `data-versus-ticket-target`, path)
		assert.Contains(t, body, `data-in-bounds="true"`, path)
		assert.Contains(t, body, "✓", path)
	}
}

func TestVersusPickBoardOutsideRulesBeatsUpdateID(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	// Add a second spread line where one side is in range and the opposite side is out of range.
	_, err := f.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     f.game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(44.5),
			Price:      -110,
			FetchedAt:  f.now,
		},
		{
			GameID:     f.game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(44.5),
			Price:      -110,
			FetchedAt:  f.now,
		},
		{
			GameID:     f.game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(44.5),
			Price:      -350,
			FetchedAt:  f.now,
		},
		{
			GameID:     f.game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(44.5),
			Price:      -350,
			FetchedAt:  f.now,
		},
	})
	require.NoError(t, err)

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

	// Pick the in-range OVER 44.5 leg so the board sets UpdateID on its UNDER 44.5 sibling.
	picked, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(44.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	adaHandler := f.handlerAs(f.ada)
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s", slip.ID, f.game.ID),
		nil,
	)
	rec := httptest.NewRecorder()
	adaHandler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	// The out-of-range UNDER 44.5 sibling keeps its badge but opens the add
	// chooser instead of rendering a disabled cell or an hx-put switch form.
	assert.Contains(t, body, `data-outside-rules`)
	assert.Contains(t, body, `Outside rules`)
	assert.Contains(t, body, `data-track="pick-option"`)
	assert.Contains(t, body, `hx-get="/bets/add-sheet?`)
	assert.Contains(t, body, `hx-target="#bet-add-dialog-body"`)
	outsideButton := regexp.MustCompile(`(?s)<button[^>]*data-outside-rules[^>]*>`).FindString(body)
	require.NotEmpty(t, outsideButton)
	assert.NotContains(t, outsideButton, `disabled`)
	assert.NotContains(t, body, fmt.Sprintf(`hx-put="/legs/%d"`, picked.ID))

	sheetMatch := regexp.MustCompile(`hx-get="(/bets/add-sheet\?[^"]+)"`).
		FindStringSubmatch(html.UnescapeString(body))
	require.Len(t, sheetMatch, 2, "the outside-rules cell opens the chooser with the leg's fields")
	sheetURL, err := url.Parse(sheetMatch[1])
	require.NoError(t, err)
	query := sheetURL.Query()
	assert.Equal(t, f.game.ID, query.Get("game_id"))
	assert.Equal(t, "TOTAL", query.Get("market"))
	assert.Equal(t, "UNDER", query.Get("side"))
	assert.Equal(t, "44.5", query.Get("line"))
	assert.Equal(t, "-350", query.Get("odds"))
	assert.Contains(t, query.Get("return"), fmt.Sprintf("/slips/%d/pick", slip.ID))

	sheetRec := httptest.NewRecorder()
	adaHandler.ServeHTTP(
		sheetRec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, sheetURL.RequestURI(), nil),
	)
	require.Equal(t, http.StatusOK, sheetRec.Code, sheetRec.Body.String())
	assert.Contains(t, sheetRec.Body.String(), "+ Start a draft")
	assert.Contains(t, sheetRec.Body.String(), `data-track="add-to-draft"`)
	assert.Contains(t, sheetRec.Body.String(), "/slips/draft/legs")
	assert.NotContains(t, sheetRec.Body.String(), slip.Name,
		"a Versus slip whose rules reject the leg is not offered")
}

func TestVersusPickBoardEligibleFilterPersistence(t *testing.T) {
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

	adaHandler := f.handlerAs(f.ada)

	// 1. Detail with ?eligible=1 preserves eligible=1 on Tabs, Teams, Groups, Sorts, and RefreshURL.
	detailReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&eligible=1", slip.ID, f.game.ID),
		nil,
	)
	detailRec := httptest.NewRecorder()
	adaHandler.ServeHTTP(detailRec, detailReq)
	require.Equal(t, http.StatusOK, detailRec.Code)
	detailBody := detailRec.Body.String()

	assert.Contains(t, detailBody, `hx-get="/slips/`)
	assert.Contains(t, detailBody, "eligible=1")
	assert.Contains(t, detailBody, fmt.Sprintf(`hx-get="/slips/%d/pick/detail?cat=lines&amp;eligible=1`, slip.ID))
	assert.Contains(
		t,
		detailBody,
		fmt.Sprintf(`hx-get="/slips/%d/pick/detail?eligible=1&amp;game=%s&amp;group=`, slip.ID, f.game.ID),
	)
	assert.Contains(
		t,
		detailBody,
		fmt.Sprintf(`hx-get="/slips/%d/pick/detail?eligible=1&amp;game=%s&amp;sort=`, slip.ID, f.game.ID),
	)
	assert.Contains(
		t,
		detailBody,
		fmt.Sprintf(
			`hx-get="/slips/%d/pick/detail?eligible=1&amp;game=%s&amp;sort=popular&amp;tf=`,
			slip.ID,
			f.game.ID,
		),
	)

	// 2. pickResults preserves eligible=1 in Hx-Push-Url.
	resultsReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/results?game=%s&eligible=1", slip.ID, f.game.ID),
		nil,
	)
	resultsRec := httptest.NewRecorder()
	adaHandler.ServeHTTP(resultsRec, resultsReq)
	require.Equal(t, http.StatusOK, resultsRec.Code)
	assert.Contains(t, resultsRec.Header().Get("Hx-Push-Url"), "eligible=1")
	assert.NotContains(t, resultsRec.Body.String(), `data-outside-rules`)

	// 3. pickRefresh preserves eligible=1 from POST form.
	form := url.Values{
		"game":     {f.game.ID},
		"eligible": {"1"},
	}
	refreshReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/pick/refresh", slip.ID),
		strings.NewReader(form.Encode()),
	)
	refreshReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	refreshRec := httptest.NewRecorder()
	adaHandler.ServeHTTP(refreshRec, refreshReq)
	require.Equal(t, http.StatusOK, refreshRec.Code)
	refreshBody := refreshRec.Body.String()
	assert.Contains(t, refreshBody, "Showing eligible only")
	assert.NotContains(t, refreshBody, `data-outside-rules`)
}

func TestVersusPickBoardLockedIgnoresEligibilityAndHitSort(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"Locked Coin-Flip Duel",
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
	require.NoError(t, f.store.SetSlipStatus(t.Context(), slip.ID, db.SlipLocked))

	adaHandler := f.handlerAs(f.ada)
	for _, path := range []string{
		fmt.Sprintf("/slips/%d/pick?game=%s", slip.ID, f.game.ID),
		fmt.Sprintf("/slips/%d/pick?game=%s&eligible=1", slip.ID, f.game.ID),
		fmt.Sprintf("/slips/%d/pick/detail?game=%s&eligible=1", slip.ID, f.game.ID),
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		adaHandler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, path)
		body := rec.Body.String()
		assert.Contains(t, body, "BUF -2.5", path)
		assert.NotContains(t, body, "data-outside-rules", path)
		assert.NotContains(t, body, "Showing eligible only", path)
		assert.NotContains(t, body, "data-hide-ineligible-toggle", path)
		assert.NotContains(t, body, "sort=hit", path)
	}
}

// Build-page player lines omit inline combo warnings regardless of slip mode;
// combo warnings live on the slip screens once conflicting legs are picked.
func TestPlayerLinesOmitInlineComboWarnings(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		mode        db.SlipMode
		afterReveal bool
	}{
		{name: "co-op", mode: db.SlipModeCoOp},
		{name: "versus before reveal", mode: db.SlipModeVersus},
		{name: "versus after reveal", mode: db.SlipModeVersus, afterReveal: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newVersusPickFixture(t)
			// A later game keeps the player's lines open after the slip's first kickoff.
			lateGame, err := f.store.UpsertGame(t.Context(), db.Game{
				ID: "late", WeekID: f.week.ID, HomeTeam: "MIA", AwayTeam: "NYJ",
				Kickoff: f.game.Kickoff.Add(3 * time.Hour), Status: db.GameScheduled,
			})
			require.NoError(t, err)
			seedPlayerPageRoster(t, f.store, "p1", "Tua Test", "MIA", "QB")
			addPlayerPropPair(t, f.store, lateGame.ID, "PASS_YDS", "Tua Test", "MIA", 250.5, -110, -110)
			slip, err := f.store.CreateSlipWithOptions(
				t.Context(), f.group.ID, f.week.ID, &f.ada.ID, "Duel", db.SlateScopeFullWeek, 2,
				[]int64{f.ada.ID, f.ben.ID}, db.SlipCreateOptions{Mode: tc.mode},
			)
			require.NoError(t, err)
			_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
				SlipID: slip.ID, UserID: f.ada.ID, GameID: new(lateGame.ID), MarketType: "PASS_YDS",
				Team: new("MIA"), PlayerName: new("Tua Test"), PlayerID: new("p1"),
				Side: new("UNDER"), Line: new(250.5), Odds: -110,
			})
			require.NoError(t, err)
			if tc.afterReveal {
				f.now = f.game.Kickoff.Add(time.Minute)
			}

			rec := httptest.NewRecorder()
			f.handlerAs(f.ben).ServeHTTP(rec, httptest.NewRequestWithContext(
				t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick/players/p1/body", slip.ID), nil,
			))
			require.Equal(t, http.StatusOK, rec.Code)
			body := rec.Body.String()
			require.Contains(t, body, "Tua Test")
			assert.NotContains(t, body, `data-combo-warning`)
			assert.NotContains(t, body, "opposite sides")
		})
	}
}

// A Versus slip closes at its first kickoff, so a later game must not make the
// add sheet offer it.
func TestBetAddSheetOmitsVersusSlipAfterFirstKickoff(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	lateGame, err := f.store.UpsertGame(t.Context(), db.Game{
		ID: "late", WeekID: f.week.ID, HomeTeam: "MIA", AwayTeam: "NYJ",
		Kickoff: f.game.Kickoff.Add(3 * time.Hour), Status: db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = f.store.CreateSlipWithOptions(
		t.Context(), f.group.ID, f.week.ID, &f.ada.ID, "Kickoff Duel", db.SlateScopeFullWeek, 2,
		[]int64{f.ada.ID, f.ben.ID}, db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	sheet := func() string {
		t.Helper()
		rec := httptest.NewRecorder()
		f.handlerAs(f.ben).ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet,
			"/bets/add-sheet?game_id="+lateGame.ID+"&market=SPREAD&side=SPREAD&team=MIA&line=-2.5&odds=-110", nil,
		))
		require.Equal(t, http.StatusOK, rec.Code)
		return rec.Body.String()
	}
	assert.Contains(t, sheet(), "Kickoff Duel")
	f.now = f.game.Kickoff.Add(time.Minute)
	assert.NotContains(t, sheet(), "Kickoff Duel")
}
