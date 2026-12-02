package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

type spyShareRefresher struct {
	calls int
}

func (s *spyShareRefresher) SyncGameProps(context.Context, string) error {
	s.calls++
	return nil
}

func (s *spyShareRefresher) KickPickLines(context.Context, int64) {
	s.calls++
}

func (s *spyShareRefresher) KickPickGame(context.Context, int64, string) {
	s.calls++
}

func (s *spyShareRefresher) KickSlipExportEnrich(context.Context, int64) {
	s.calls++
}

func (s *spyShareRefresher) ForcePickRefresh(context.Context, int64, string) error {
	s.calls++
	return nil
}

func (s *spyShareRefresher) ForceLiveRefresh(context.Context, int64, int64) error {
	s.calls++
	return nil
}

func newShareTestSetup(t *testing.T, now time.Time) (*db.Store, *spyShareRefresher, http.Handler) {
	t.Helper()

	database, err := db.Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	require.NoError(t, db.Migrate(t.Context(), database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	renderer, err := webui.NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	refresher := &spyShareRefresher{}
	mux := http.NewServeMux()
	mux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		Store:    store,
		Refresh:  refresher,
		UserFrom: func(context.Context) (db.User, bool) {
			return db.User{ID: 999, Name: "Leaked Viewer"}, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: 999, Name: "Private Group", Current: true}}
		},
		ReplayCache: replay.NewCache(),
		Now:         func() time.Time { return now },
	}))
	return store, refresher, mux
}

func assertPublicShareIsolation(t *testing.T, body string) {
	t.Helper()

	assert.NotContains(t, body, `data-live-url=`)
	assert.NotContains(t, body, `id="slip-wager"`)
	assert.NotContains(t, body, `id="slip-export"`)
	assert.NotContains(t, body, `aria-label="Main"`)
	assert.NotContains(t, body, `data-group-switcher`)
	assert.NotContains(t, body, `data-sibling-switcher`)
	assert.NotContains(t, body, `data-nudge`)
	assert.NotContains(t, body, `<form`)
	assert.NotContains(t, body, `hx-post=`)
	assert.NotContains(t, body, `hx-put=`)
	assert.NotContains(t, body, `hx-delete=`)
	assert.NotContains(t, body, `hx-get=`)
	assert.NotContains(t, body, `Reopen to edit`)
	assert.NotContains(t, body, `Leaked Viewer`)
	assert.NotContains(t, body, `Private Group`)
	assert.Contains(t, body, `Sunday Parlay Club`)
}

func TestShareHandlerNotFound(t *testing.T) {
	t.Parallel()

	_, refresher, handler := newShareTestSetup(t, time.Date(2026, 10, 11, 17, 0, 0, 0, time.UTC))

	t.Run("unknown token", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/s/does-not-exist", nil)
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, 0, refresher.calls)
	})

	t.Run("nil store", func(t *testing.T) {
		t.Parallel()

		mux := http.NewServeMux()
		mux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{Logger: zerolog.Nop()}))
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/s/abc", nil)
		mux.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestShareHandlerOpenSlip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 11, 15, 0, 0, 0, time.UTC)
	store, refresher, handler := newShareTestSetup(t, now)
	ctx := t.Context()

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 6)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Week 6 Open",
		db.SlateScopeFullWeek,
		1,
		[]int64{user.ID},
	)
	require.NoError(t, err)

	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "2026-w6-buf-kc",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)

	token, err := store.EnsureSlipShareToken(ctx, slip.ID)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil)
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, 0, refresher.calls)

	body := rec.Body.String()
	assert.Contains(t, body, "Week 6 Open")
	assert.Contains(t, body, "Ada")
	assert.Contains(t, body, "BUF ML")
	assert.Contains(t, body, "1/1 picks")
	assert.Contains(t, body, `data-slip-status`)
	assert.Contains(t, body, "OPEN")
	assert.Contains(t, body, `data-leg-review`)
	assert.Contains(t, body, `data-parlay-grade`)
	assertPublicShareIsolation(t, body)
}

func TestShareHandlerLiveSlip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 11, 18, 30, 0, 0, time.UTC)
	store, refresher, handler := newShareTestSetup(t, now)
	ctx := t.Context()

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 6)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Week 6 Live",
		db.SlateScopeFullWeek,
		1,
		[]int64{user.ID},
	)
	require.NoError(t, err)

	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "2026-w6-buf-kc-live",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Kickoff:   now.Add(-30 * time.Minute),
		Status:    db.GameLive,
		Period:    new(2),
		Clock:     new("7:00"),
		HomeScore: new(14),
		AwayScore: new(10),
	})
	require.NoError(t, err)

	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))

	token, err := store.EnsureSlipShareToken(ctx, slip.ID)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil)
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, 0, refresher.calls)

	body := rec.Body.String()
	assert.Contains(t, body, `data-live-mode="true"`)
	assert.Contains(t, body, `data-live-status`)
	assert.Contains(t, body, "Week 6 Live")
	assert.Contains(t, body, `data-slip-live-progress`)
	assert.Contains(t, body, `data-live-game="2026-w6-buf-kc-live"`)
	assert.Contains(t, body, "10 - 14")
	assert.Contains(t, body, "BUF ML")
	assert.NotContains(t, body, ">Refresh<")
	assertPublicShareIsolation(t, body)
}

func TestShareHandlerSettledSlip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	store, refresher, handler := newShareTestSetup(t, now)
	ctx := t.Context()

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 6)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Week 6 Settled",
		db.SlateScopeFullWeek,
		1,
		[]int64{user.ID},
	)
	require.NoError(t, err)

	game, err := store.UpsertGame(ctx, db.Game{
		ID:        "2026-w6-buf-kc-final",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Kickoff:   now.Add(-18 * time.Hour),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, "auto"))
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	token, err := store.EnsureSlipShareToken(ctx, slip.ID)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil)
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, 0, refresher.calls)

	body := rec.Body.String()
	assert.Contains(t, body, "Week 6 Settled")
	assert.Contains(t, body, `data-slip-status`)
	assert.Contains(t, body, "WON")
	assert.Contains(t, body, `data-process-outcome=`)
	assert.Contains(t, body, `data-process-outcome-summary`)
	assert.Contains(t, body, "BUF ML")
	assert.Contains(t, body, `data-slip-review`)
	assertPublicShareIsolation(t, body)
}
