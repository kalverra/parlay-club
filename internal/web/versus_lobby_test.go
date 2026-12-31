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
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

type versusLobbyFixture struct {
	store     *db.Store
	svc       *slips.Service
	ada       db.User
	ben       db.User
	group     db.Group
	week      db.Week
	game1     db.Game
	game2     db.Game
	now       time.Time
	renderer  *webui.Renderer
	evalCache *eval.ReportCache
}

func newVersusLobbyFixture(t *testing.T) *versusLobbyFixture {
	t.Helper()

	store, _ := dbtest.OpenStore(t)
	ada, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(t.Context(), "Ben", "ben@example.com", "google-ben", "")
	require.NoError(t, err)

	group, err := store.Create(t.Context(), ada.ID, "Versus Lobby Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(t.Context(), ben.ID, group.InviteToken)
	require.NoError(t, err)

	now := time.Date(2026, 11, 5, 16, 0, 0, 0, time.UTC)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	game1 := db.Game{
		ID:       "2026-wk9-buf-kc",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	}
	game2 := db.Game{
		ID:       "2026-wk9-sf-dal",
		WeekID:   week.ID,
		HomeTeam: "SF",
		AwayTeam: "DAL",
		Kickoff:  time.Date(2026, 11, 8, 21, 0, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	}
	_, err = store.UpsertGame(t.Context(), game1)
	require.NoError(t, err)
	_, err = store.UpsertGame(t.Context(), game2)
	require.NoError(t, err)

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	f := &versusLobbyFixture{
		store:    store,
		ada:      ada,
		ben:      ben,
		group:    group,
		week:     week,
		game1:    game1,
		game2:    game2,
		now:      now,
		renderer: renderer,
	}
	f.svc = slips.New(store, &live.Hub{}, func() time.Time { return f.now })
	return f
}

func (f *versusLobbyFixture) handlerAs(user db.User) http.Handler {
	return f.handlerForGroup(user, f.group)
}

func (f *versusLobbyFixture) handlerForGroup(user db.User, group db.Group) http.Handler {
	hub := &live.Hub{}
	stream := live.NewStream(hub, func(int64) bool { return false })
	return webui.NewWithDeps(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: f.renderer,
		UserFrom: func(context.Context) (db.User, bool) { return user, true },
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) { return group, true },
		Store:     f.store,
		Slips:     f.svc,
		Stream:    stream,
		EvalCache: f.evalCache,
		Now:       func() time.Time { return f.now },
	})
}

func (f *versusLobbyFixture) createVersusSlip(t *testing.T, legsPerMember int) db.Slip {
	t.Helper()
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"Week 9 Duel",
		db.SlateScopeFullWeek,
		legsPerMember,
		[]int64{f.ada.ID, f.ben.ID},
		db.SlipCreateOptions{
			Mode:  db.SlipModeVersus,
			Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone},
		},
	)
	require.NoError(t, err)
	return slip
}

func TestVersusLobbyPrivacyAndActivityFiltering(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 2)

	// Ada completes her 2-leg ticket.
	adaPick1 := "Secret Ada Bills ML"
	adaPick2 := "Secret Ada Niners -3.5"
	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "MONEYLINE",
		Team:       new("BUF"),
		Selection:  adaPick1,
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Team:       new("SF"),
		Line:       new(-3.5),
		Selection:  adaPick2,
		Odds:       -110,
	})
	require.NoError(t, err)

	// Ada marks Ready.
	require.NoError(t, f.svc.SetReady(t.Context(), f.ada.ID, slip.ID, true))

	// Ben adds 1 of his 2 legs.
	benPick1 := "Ben Chiefs +2.5"
	_, err = f.svc.AddLeg(t.Context(), f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ben.ID,
		GameID:     new(f.game1.ID),
		MarketType: "SPREAD",
		Team:       new("KC"),
		Line:       new(2.5),
		Selection:  benPick1,
		Odds:       -110,
	})
	require.NoError(t, err)

	h := f.handlerAs(f.ben)
	endpoints := []string{
		fmt.Sprintf("/slips/%d", slip.ID),
		fmt.Sprintf("/slips/%d/panel", slip.ID),
		fmt.Sprintf("/slips/%d/activity", slip.ID),
		fmt.Sprintf("/slips/%d/export", slip.ID),
		fmt.Sprintf("/slips/%d/wagers/me", slip.ID),
	}

	for _, ep := range endpoints {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, ep, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, "GET %s", ep)
		body := rec.Body.String()
		assert.NotContains(t, body, adaPick1, "Ada pick 1 leaked on %s", ep)
		assert.NotContains(t, body, adaPick2, "Ada pick 2 leaked on %s", ep)
	}

	// Verify Ben's full page shows lobby structure, his own pick, and Ada's mystery card.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `data-versus-lobby`)
	assert.Contains(t, body, `data-versus-own-ticket`)
	assert.Contains(t, body, `data-versus-opponents`)
	assert.Contains(t, body, "Ben Chiefs &#43;2.5")
	assert.Contains(t, body, "Ada")
	assert.Contains(t, body, "Hidden until kickoff")
	assert.Contains(t, body, "Ada is ready")
	assert.NotContains(t, body, `data-votes`)
	// Ben is incomplete, so his export card is not shown yet.
	assert.NotContains(t, body, `data-placed-bar`)
}

func TestVersusReadyToggleAndPersonalExport(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 1)
	adaH := f.handlerAs(f.ada)

	// Incomplete entry cannot mark Ready (422).
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/ready", slip.ID),
		strings.NewReader("ready=1"),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	adaH.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)

	// Ada and Ben each add 1 leg.
	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "MONEYLINE",
		Team:       new("BUF"),
		Selection:  "Ada Only Bills ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = f.svc.AddLeg(t.Context(), f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ben.ID,
		GameID:     new(f.game2.ID),
		MarketType: "MONEYLINE",
		Team:       new("DAL"),
		Selection:  "Ben Only Cowboys ML",
		Odds:       120,
	})
	require.NoError(t, err)

	// Ada marks Ready via POST /slips/{id}/ready.
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/ready", slip.ID),
		strings.NewReader("ready=1"),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	adaH.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-viewer-ready-badge`)
	assert.Contains(t, rec.Body.String(), "Ada Only Bills ML")
	assert.NotContains(t, rec.Body.String(), "Ben Only Cowboys ML")
	// Personal pre-kickoff export is visible for Ada's completed ticket.
	assert.Contains(t, rec.Body.String(), `data-placed-bar`)
	assert.Contains(t, rec.Body.String(), "Copy slip as text")

	// Ada can un-ready before kickoff.
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/ready", slip.ID),
		strings.NewReader("ready=0"),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	adaH.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), `data-viewer-ready-badge`)

	// Ada can mark placed and log a wager pre-kickoff.
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/placed", slip.ID),
		strings.NewReader("placed=1"),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	adaH.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Placed 1 of 2")
	assert.NotContains(t, rec.Body.String(), "Ben Only Cowboys ML")

	wagerForm := url.Values{
		"book":  {"DraftKings"},
		"stake": {"25"},
		"odds":  {"-110"},
	}
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPut,
		fmt.Sprintf("/slips/%d/wagers/me", slip.ID),
		strings.NewReader(wagerForm.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	adaH.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "25")
}

func TestVersusAutoLocksOnSlipLoadAtKickoff(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 1)

	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "MONEYLINE",
		Team:       new("BUF"),
		Selection:  "Ada Bills ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	// Advance clock to first kickoff.
	f.now = f.game1.Kickoff.Add(time.Second)

	h := f.handlerAs(f.ada)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d", slip.ID), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	updated, err := f.store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, updated.Status)

	// Subsequent Ready toggle after auto-lock is rejected with 422.
	req = httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		fmt.Sprintf("/slips/%d/ready", slip.ID),
		strings.NewReader("ready=0"),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}
