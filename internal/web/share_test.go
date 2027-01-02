package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
	webui "github.com/kalverra/parlay-club/internal/web"
)

type spyShareRefresher struct {
	calls int
}

func (s *spyShareRefresher) SyncGameProps(context.Context, string) error {
	s.calls++
	return nil
}

func (s *spyShareRefresher) KickGameProps(context.Context, string) {
	s.calls++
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

	store, _ := dbtest.OpenStore(t)

	renderer, err := sharedTestRenderer()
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
	assert.NotContains(t, body, `id="universal-search-trigger"`)
	assert.NotContains(t, body, `id="universal-search-dialog"`)
	assert.NotContains(t, body, `data-sibling-switcher`)
	assert.NotContains(t, body, `data-nudge`)
	assert.NotContains(t, body, `<form`)
	assert.NotContains(t, body, `hx-post=`)
	assert.NotContains(t, body, `hx-put=`)
	assert.NotContains(t, body, `hx-delete=`)
	assert.NotContains(t, body, `hx-get=`)
	assert.NotContains(t, body, `Reopen to edit`)
	assert.NotContains(t, body, `/manage`)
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

	_, err = store.UpsertWager(ctx, db.Wager{
		SlipID: slip.ID,
		UserID: user.ID,
		Stake:  25,
		Odds:   -110,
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
	assert.Contains(t, body, `data-slip-review-tags`)
	assert.Contains(t, body, `data-mode-badge`)
	assert.Contains(t, body, `data-book-cut=`)
	reviewStart := strings.Index(body, `data-slip-review`)
	require.NotEqual(t, -1, reviewStart)
	reviewEnd := strings.Index(body[reviewStart:], `</section>`)
	require.NotEqual(t, -1, reviewEnd)
	reviewSection := body[reviewStart : reviewStart+reviewEnd]
	assert.NotContains(t, reviewSection, `data-help-bubble`)
	assert.NotContains(t, reviewSection, `ui-disclosure-chevron`)
	assert.NotContains(t, body, `PENDING`)
	assert.Contains(t, body, `ui-ticket-rows`)
	assert.Contains(t, body, `ui-ticket-row`)
	assert.Contains(t, body, `data-slip-combined-implied`)
	assert.Contains(t, body, "52% implied")
	assert.Contains(t, body, `data-slip-profit-preview`)
	assert.Contains(t, body, "$10 profits $9.09")
	assert.NotContains(t, body, "$25 profits")
	assert.NotContains(t, body, `title="52% implied"`)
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
	assert.Contains(t, body, "Snapshot")
	assert.NotContains(t, body, "Live updates")
	assert.NotContains(t, body, `data-help-bubble`)
	assert.NotContains(t, body, `data-slip-chart=`)
	assert.NotContains(t, body, `data-chart-toggle-leg`)
	assert.NotContains(t, body, `Slip only`)
	assert.NotContains(t, body, `slip-chart-pulse`)
	assert.NotContains(t, body, `PENDING`)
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
	assert.Contains(t, body, `ui-settled-row`)
	assert.Contains(t, body, `data-leg-result="WON"`)
	assert.Contains(t, body, `data-leg-outcome="WON"`)
	assert.NotContains(t, body, `WON · Auto`)
	assert.Contains(t, body, `data-process-outcome=`)
	assert.Contains(t, body, `data-process-outcome-summary`)
	assert.Contains(t, body, "BUF ML")
	assert.Contains(t, body, `data-slip-review`)
	assert.Contains(t, body, `data-slip-review-tags`)
	assert.Contains(t, body, `data-mode-badge`)
	assert.NotContains(t, body, `data-help-bubble`)
	assert.NotContains(t, body, `ui-disclosure-chevron`)
	assertPublicShareIsolation(t, body)
}

func assertSlipShareMarkup(t *testing.T, body, shareURL string) string {
	t.Helper()

	assert.Contains(t, body, `data-share-open`)
	assert.Contains(t, body, fmt.Sprintf(`data-share-url="%s"`, shareURL))
	assert.Contains(t, body, `aria-controls="slip-share-dialog"`)
	assert.Contains(t, body, `<dialog id="slip-share-dialog"`)
	assert.Contains(t, body, `data-share-copy-link`)
	assert.Contains(t, body, `data-share-card-image`)

	cardStart := strings.Index(body, `id="slip-share-card"`)
	require.NotEqual(t, -1, cardStart, "expected #slip-share-card in response")
	cardEnd := strings.Index(body[cardStart:], `</dialog>`)
	require.NotEqual(t, -1, cardEnd, "expected closing </dialog> after #slip-share-card")
	card := body[cardStart : cardStart+cardEnd]
	assert.Contains(t, card, `Sunday Parlay Club`)
	assert.Contains(t, card, `hx-trigger="slip-updated from:body"`)
	assert.Contains(t, card, `hx-swap="outerHTML"`)
	assert.NotContains(t, card, `<form`)
	assert.NotContains(t, card, `hx-post=`)
	return card
}

func TestAuthenticatedSlipShareUI(t *testing.T) {
	t.Parallel()

	t.Run("open", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 11, 15, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
		ctx := t.Context()

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:       "2026-w6-buf-kc-open",
			WeekID:   fixture.week.ID,
			HomeTeam: "BUF",
			AwayTeam: "KC",
			Kickoff:  now.Add(2 * time.Hour),
			Status:   db.GameScheduled,
		})
		require.NoError(t, err)

		_, err = fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Selection:  "BUF ML",
			Team:       new("BUF"),
			Odds:       -110,
		})
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		token, err := fixture.store.EnsureSlipShareToken(ctx, fixture.slip.ID)
		require.NoError(t, err)
		require.Len(t, token, 32)
		shareURL := "/s/" + token

		card := assertSlipShareMarkup(t, rec.Body.String(), shareURL)
		assert.Contains(t, card, fixture.slip.Name)
		assert.Contains(t, card, "BUF ML")
		assert.Contains(t, card, "1/1 picks")
		assert.Contains(t, card, "OPEN")
		assert.Contains(t, card, `data-mode-badge`)
		assert.Contains(t, card, `data-share-leg=`)
		assert.Contains(t, card, `data-price-chance`)
		assert.NotContains(t, card, `<details`)
		assert.NotContains(t, card, `<button`)
		assert.NotContains(t, card, `data-help-bubble`)
		assert.NotContains(t, card, `PENDING`)
		assert.NotContains(t, card, `Research`)
		assert.NotContains(t, card, `Live updates`)

		// Token remains stable across repeated renders.
		recAgain := httptest.NewRecorder()
		reqAgain := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
		fixture.handler.ServeHTTP(recAgain, reqAgain)
		require.Equal(t, http.StatusOK, recAgain.Code)
		assert.Contains(t, recAgain.Body.String(), fmt.Sprintf(`data-share-url="%s"`, shareURL))
	})

	t.Run("live", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 11, 18, 30, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
		ctx := t.Context()

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-kc-live",
			WeekID:    fixture.week.ID,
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

		_, err = fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Selection:  "BUF ML",
			Team:       new("BUF"),
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetSlipStatus(ctx, fixture.slip.ID, db.SlipLocked))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		token, err := fixture.store.EnsureSlipShareToken(ctx, fixture.slip.ID)
		require.NoError(t, err)
		shareURL := "/s/" + token

		body := rec.Body.String()
		assert.Contains(t, body, `data-live-header`)
		card := assertSlipShareMarkup(t, body, shareURL)
		assert.Contains(t, card, `data-live-header`)
		assert.Contains(t, card, `data-live-status`)
		assert.Contains(t, card, `data-mode-badge`)
		assert.Contains(t, card, `data-share-leg=`)
		assert.Contains(t, card, "10 - 14")
		assert.Contains(t, card, "BUF ML")
		assert.Contains(t, card, "Snapshot")
		assert.NotContains(t, card, "Live updates")
		assert.NotContains(t, card, `data-slip-chart=`)
		assert.NotContains(t, card, `data-chart-toggle-leg`)
		assert.NotContains(t, card, `Slip only`)
		assert.NotContains(t, card, `data-game-progress`)
		assert.NotContains(t, card, `data-notable-plays`)
		assert.NotContains(t, card, `slip-chart-pulse`)
		assert.NotContains(t, card, `data-help-bubble`)
		assert.NotContains(t, card, `PENDING`)
		assert.NotContains(t, card, `<details`)
		assert.NotContains(t, card, `<button`)
	})

	t.Run("live_with_chart_uses_unique_static_svg", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 11, 18, 30, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
		ctx := t.Context()

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-kc-live-chart",
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   now.Add(-45 * time.Minute),
			Status:    db.GameLive,
			Period:    new(2),
			Clock:     new("5:00"),
			HomeScore: new(17),
			AwayScore: new(10),
		})
		require.NoError(t, err)

		_, err = fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Selection:  "BUF ML",
			Team:       new("BUF"),
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetSlipStatus(ctx, fixture.slip.ID, db.SlipLocked))
		require.NoError(
			t,
			fixture.store.RecordLiveProbSnapshots(
				ctx,
				fixture.slip.ID,
				now.Add(-30*time.Minute),
				[]db.LiveProbSeriesSample{
					{
						PreGameProb: 0.52,
						AnchorAt:    now.Add(-45 * time.Minute),
						Prob:        0.58,
						State:       "LIVE",
						ClockLabel:  "Q1 3:00",
					},
				},
			),
		)
		require.NoError(
			t,
			fixture.store.RecordLiveProbSnapshots(
				ctx,
				fixture.slip.ID,
				now.Add(-10*time.Minute),
				[]db.LiveProbSeriesSample{
					{
						PreGameProb: 0.52,
						AnchorAt:    now.Add(-45 * time.Minute),
						Prob:        0.72,
						State:       "LIVE",
						ClockLabel:  "Q2 5:00",
					},
				},
			),
		)

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/slips/%d/share-card", fixture.slip.ID), nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		card := rec.Body.String()

		assert.Contains(t, card, fmt.Sprintf(`id="slip-share-grad-%d"`, fixture.slip.ID))
		assert.NotContains(t, card, fmt.Sprintf(`id="slip-chart-grad-%d"`, fixture.slip.ID))
		assert.NotContains(t, card, `data-slip-chart=`)
		assert.NotContains(t, card, `data-chart-toggle-leg`)
		assert.NotContains(t, card, `Slip only`)
		assert.NotContains(t, card, `slip-chart-pulse`)
		assert.NotContains(t, card, `<button`)
		assert.NotContains(t, card, `<details`)
		assert.NotContains(t, card, "Live updates")
		assert.Contains(t, card, "Snapshot")

		token, err := fixture.store.EnsureSlipShareToken(ctx, fixture.slip.ID)
		require.NoError(t, err)
		pubRec := httptest.NewRecorder()
		pubMux := http.NewServeMux()
		renderer, err := sharedTestRenderer()
		require.NoError(t, err)
		pubMux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
			Store:    fixture.store,
			Renderer: renderer,
			Now:      func() time.Time { return now },
		}))
		pubMux.ServeHTTP(pubRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil))
		require.Equal(t, http.StatusOK, pubRec.Code)
		pubBody := pubRec.Body.String()
		assert.Contains(t, pubBody, fmt.Sprintf(`id="slip-share-view-grad-%d"`, fixture.slip.ID))
		assert.NotContains(t, pubBody, fmt.Sprintf(`id="slip-chart-grad-%d"`, fixture.slip.ID))
		assert.NotContains(t, pubBody, `data-slip-chart=`)
		assert.NotContains(t, pubBody, `data-chart-toggle-leg`)
		assert.NotContains(t, pubBody, `Slip only`)
		assert.NotContains(t, pubBody, `slip-chart-pulse`)
		assert.NotContains(t, pubBody, `data-help-bubble`)
		assert.NotContains(t, pubBody, "Live updates")
		assert.Contains(t, pubBody, "Snapshot")
	})

	t.Run("settled", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
		ctx := t.Context()

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-kc-final",
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   now.Add(-18 * time.Hour),
			Status:    db.GameFinal,
			HomeScore: new(27),
			AwayScore: new(20),
		})
		require.NoError(t, err)

		leg, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Selection:  "BUF ML",
			Team:       new("BUF"),
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetLegResult(ctx, leg.ID, parlay.Won, "auto"))
		require.NoError(t, fixture.store.SetSlipGrade(ctx, fixture.slip.ID, parlay.Won, db.SlipGraded))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		token, err := fixture.store.EnsureSlipShareToken(ctx, fixture.slip.ID)
		require.NoError(t, err)
		shareURL := "/s/" + token

		card := assertSlipShareMarkup(t, rec.Body.String(), shareURL)
		assert.Contains(t, card, `data-mode-badge`)
		assert.Contains(t, card, "WON")
		assert.Contains(t, card, `data-process-outcome=`)
		assert.Contains(t, card, `data-slip-review`)
		assert.Contains(t, card, "BUF ML")
		assert.NotContains(t, card, `<details`)
		assert.NotContains(t, card, `<button`)
		assert.NotContains(t, card, `data-help-bubble`)
	})
}

func TestAuthenticatedSlipShareCardPartial(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 11, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	ctx := t.Context()

	game, err := fixture.store.UpsertGame(ctx, db.Game{
		ID:       "2026-w6-buf-kc-partial",
		WeekID:   fixture.week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	shareCardURL := fmt.Sprintf("/slips/%d/share-card", fixture.slip.ID)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), fmt.Sprintf(`hx-get="%s"`, shareCardURL))

	initialRec := httptest.NewRecorder()
	initialReq := httptest.NewRequestWithContext(ctx, http.MethodGet, shareCardURL, nil)
	fixture.handler.ServeHTTP(initialRec, initialReq)
	require.Equal(t, http.StatusOK, initialRec.Code)
	initialBody := initialRec.Body.String()
	assert.Contains(t, initialBody, `id="slip-share-card"`)
	assert.Contains(t, initialBody, fmt.Sprintf(`hx-get="%s"`, shareCardURL))
	assert.Contains(t, initialBody, `hx-trigger="slip-updated from:body"`)
	assert.Contains(t, initialBody, `hx-swap="outerHTML"`)
	assert.Contains(t, initialBody, "OPEN")
	assert.NotContains(t, initialBody, "BUF ML")

	_, err = fixture.store.CreateLeg(ctx, db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetSlipStatus(ctx, fixture.slip.ID, db.SlipLocked))

	updatedRec := httptest.NewRecorder()
	updatedReq := httptest.NewRequestWithContext(ctx, http.MethodGet, shareCardURL, nil)
	fixture.handler.ServeHTTP(updatedRec, updatedReq)
	require.Equal(t, http.StatusOK, updatedRec.Code)
	updatedBody := updatedRec.Body.String()
	assert.Contains(t, updatedBody, `id="slip-share-card"`)
	assert.Contains(t, updatedBody, "BUF ML")
	assert.Contains(t, updatedBody, `LOCKED`)
	assert.Contains(t, updatedBody, `-110`)
	assert.NotContains(t, updatedBody, `OPEN`)
}

func TestSweatAutopsyOnSettledAndSharedSlips(t *testing.T) {
	t.Parallel()

	t.Run("lost_with_snapshots_and_sole_killer_hides_wager", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 11, 23, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		ctx := t.Context()

		friend, err := fixture.store.CreateUserWithIdentity(ctx, "Sam", "sam@example.com", "google-sam", "")
		require.NoError(t, err)
		_, err = fixture.store.JoinByToken(ctx, friend.ID, fixture.group.InviteToken)
		require.NoError(t, err)
		require.NoError(t, fixture.store.AddSlipMember(ctx, fixture.slip.ID, friend.ID))

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-kc-autopsy-lost",
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   now.Add(-4 * time.Hour),
			Status:    db.GameFinal,
			HomeScore: new(20),
			AwayScore: new(24),
		})
		require.NoError(t, err)

		leg1, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "TOTAL",
			Selection:  "KC@BUF Over 41.5",
			Side:       new("OVER"),
			Line:       new(41.5),
			Odds:       -110,
		})
		require.NoError(t, err)
		leg2, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     friend.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Selection:  "BUF ML",
			Team:       new("BUF"),
			Odds:       +140,
		})
		require.NoError(t, err)

		require.NoError(t, fixture.store.SetLegResult(ctx, leg1.ID, parlay.Won, "auto"))
		require.NoError(t, fixture.store.SetLegResult(ctx, leg2.ID, parlay.Lost, "auto"))
		require.NoError(t, fixture.store.SetSlipGrade(ctx, fixture.slip.ID, parlay.Lost, db.SlipGraded))

		// Private wager that must never leak into autopsy or share cards.
		_, err = fixture.store.UpsertWager(ctx, db.Wager{
			SlipID: fixture.slip.ID,
			UserID: fixture.user.ID,
			Stake:  123.45,
			Odds:   358,
		})
		require.NoError(t, err)

		require.NoError(
			t,
			fixture.store.RecordLiveProbSnapshots(
				ctx,
				fixture.slip.ID,
				now.Add(-30*time.Minute),
				[]db.LiveProbSeriesSample{
					{
						PreGameProb: 0.22,
						AnchorAt:    now.Add(-4 * time.Hour),
						Prob:        0.84,
						State:       "LIVE",
						ClockLabel:  "Q4 2:10",
					},
				},
			),
		)
		require.NoError(
			t,
			fixture.store.RecordLiveProbSnapshots(
				ctx,
				fixture.slip.ID,
				now.Add(-20*time.Minute),
				[]db.LiveProbSeriesSample{
					{
						PreGameProb: 0.22,
						AnchorAt:    now.Add(-4 * time.Hour),
						Prob:        0.23,
						State:       "LIVE",
						ClockLabel:  "Q4 0:42",
						EventNote:   "3rd & 8 sack pushed BUF out of FG range",
					},
				},
			),
		)
		require.NoError(
			t,
			fixture.store.RecordLiveProbSnapshots(
				ctx,
				fixture.slip.ID,
				now.Add(-10*time.Minute),
				[]db.LiveProbSeriesSample{
					{
						PreGameProb: 0.22,
						AnchorAt:    now.Add(-4 * time.Hour),
						Prob:        0,
						State:       "BUSTED",
						ClockLabel:  "Final",
					},
				},
			),
		)

		token, err := fixture.store.EnsureSlipShareToken(ctx, fixture.slip.ID)
		require.NoError(t, err)
		shareURL := "/s/" + token

		// 1. Authenticated slip page renders #slip-autopsy and #slip-share-card.
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		assert.Equal(
			t,
			1,
			strings.Count(body, `id="slip-autopsy"`),
			"expected exactly one #slip-autopsy ID on /slips/{id}",
		)
		assert.Contains(t, body, `Sweat Autopsy`)
		assert.Contains(t, body, `Peak live chance`)
		assert.Contains(t, body, `84%`)
		assert.Contains(t, body, `-61 pts`)
		assert.Contains(t, body, `3rd &amp; 8 sack pushed BUF out of FG range`)
		assert.Contains(t, body, `Sole killer:`)
		assert.Contains(t, body, `BUF ML`)
		assert.Contains(t, body, friend.Name)
		assert.Contains(t, body, `42% implied pre-game`)
		assert.Contains(t, body, `data-price-chance`)

		// Verify #slip-autopsy-share-card and Share Autopsy button.
		assert.Contains(t, body, `data-share-target="#slip-autopsy-share-card"`)
		assert.Contains(t, body, fmt.Sprintf(`data-share-filename="autopsy-slip-%d.png"`, fixture.slip.ID))
		assert.Contains(t, body, `data-share-feedback="#slip-autopsy-share-feedback"`)
		assert.Contains(t, body, `id="slip-autopsy-share-feedback"`)
		assert.Contains(t, body, `Share Autopsy`)

		autopsyStart := strings.Index(body, `id="slip-autopsy-share-card"`)
		require.NotEqual(t, -1, autopsyStart, "expected #slip-autopsy-share-card in response")
		autopsyEnd := strings.Index(body[autopsyStart:], `id="slip-autopsy-share-feedback"`)
		require.NotEqual(t, -1, autopsyEnd, "expected #slip-autopsy-share-feedback after #slip-autopsy-share-card")
		autopsyCard := body[autopsyStart : autopsyStart+autopsyEnd]
		assert.Contains(t, autopsyCard, `Sweat Autopsy`)
		assert.Contains(t, autopsyCard, fixture.slip.Name)
		assert.Contains(t, autopsyCard, `Sunday Parlay Club`)
		assert.Contains(t, autopsyCard, `Peak live chance`)
		assert.Contains(t, autopsyCard, `84%`)
		assert.Contains(t, autopsyCard, `Sole killer:`)
		assert.Contains(t, autopsyCard, `42% implied pre-game`)
		assert.NotContains(t, autopsyCard, `123.45`, "personal wagers must not appear in #slip-autopsy-share-card")
		assert.NotContains(t, autopsyCard, `$123`, "personal wagers must not appear in #slip-autopsy-share-card")
		assert.NotContains(t, autopsyCard, `<form`, "admin/edit forms must not appear in #slip-autopsy-share-card")
		assert.NotContains(t, autopsyCard, `/manage`, "admin links must not appear in #slip-autopsy-share-card")
		assert.NotContains(
			t,
			autopsyCard,
			`Reopen to edit`,
			"admin controls must not appear in #slip-autopsy-share-card",
		)
		assert.NotContains(t, autopsyCard, `hx-post=`, "mutation controls must not appear in #slip-autopsy-share-card")
		assert.NotContains(
			t,
			autopsyCard,
			`data-share-card-image`,
			"capture button must sit outside #slip-autopsy-share-card",
		)

		card := assertSlipShareMarkup(t, body, shareURL)
		assert.Contains(t, card, `data-slip-autopsy`)
		assert.Contains(t, card, `Peak live chance`)
		assert.Contains(t, card, `84%`)
		assert.Contains(t, card, `Sole killer:`)
		assert.NotContains(t, card, `123.45`)

		// 2. Public /s/{token} renders autopsy with no private wager or admin controls.
		renderer, err := sharedTestRenderer()
		require.NoError(t, err)
		pubMux := http.NewServeMux()
		pubMux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
			Store:    fixture.store,
			Renderer: renderer,
			Now:      func() time.Time { return now },
		}))
		pubRec := httptest.NewRecorder()
		pubReq := httptest.NewRequestWithContext(ctx, http.MethodGet, shareURL, nil)
		pubMux.ServeHTTP(pubRec, pubReq)
		require.Equal(t, http.StatusOK, pubRec.Code)
		pubBody := pubRec.Body.String()

		assert.Contains(t, pubBody, `data-slip-autopsy`)
		assert.Contains(t, pubBody, `Sweat Autopsy`)
		assert.Contains(t, pubBody, `Peak live chance`)
		assert.Contains(t, pubBody, `84%`)
		assert.Contains(t, pubBody, `-61 pts`)
		assert.Contains(t, pubBody, `Sole killer:`)
		assert.Contains(t, pubBody, friend.Name)
		assert.Contains(t, pubBody, `42% implied pre-game`)
		assert.NotContains(t, pubBody, `123.45`)
		assertPublicShareIsolation(t, pubBody)
	})

	t.Run("won_without_snapshots_degrades_cleanly", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 11, 23, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
		ctx := t.Context()

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-kc-autopsy-won",
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   now.Add(-4 * time.Hour),
			Status:    db.GameFinal,
			HomeScore: new(27),
			AwayScore: new(20),
		})
		require.NoError(t, err)

		leg, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "ML",
			Selection:  "BUF ML",
			Team:       new("BUF"),
			Odds:       +135,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetLegResult(ctx, leg.ID, parlay.Won, "auto"))
		require.NoError(t, fixture.store.SetSlipGrade(ctx, fixture.slip.ID, parlay.Won, db.SlipGraded))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()

		assert.Contains(t, body, `id="slip-autopsy"`)
		assert.Contains(t, body, `Clean cash.`)
		assert.Contains(t, body, `Clutch leg:`)
		assert.Contains(t, body, `BUF ML`)
		assert.Contains(t, body, `43% implied pre-game`)
		assert.NotContains(t, body, `data-autopsy-extreme`)
		assert.NotContains(t, body, `data-autopsy-swing`)
	})

	t.Run("push_omits_autopsy", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 11, 23, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
		ctx := t.Context()

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-kc-autopsy-push",
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   now.Add(-4 * time.Hour),
			Status:    db.GameFinal,
			HomeScore: new(24),
			AwayScore: new(20),
		})
		require.NoError(t, err)

		leg, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "SPREAD",
			Selection:  "BUF -4",
			Team:       new("BUF"),
			Line:       new(-4.0),
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetLegResult(ctx, leg.ID, parlay.Push, "auto"))
		require.NoError(t, fixture.store.SetSlipGrade(ctx, fixture.slip.ID, parlay.Push, db.SlipGraded))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `data-slip-autopsy`)
	})
}

func TestSharePosterPolish(t *testing.T) {
	t.Parallel()

	t.Run("live_poster_brand_scope_no_movement_wrap_and_settled_mark", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 11, 18, 30, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		ctx := t.Context()

		friend, err := fixture.store.CreateUserWithIdentity(ctx, "Sam", "sam@example.com", "google-sam", "")
		require.NoError(t, err)
		_, err = fixture.store.JoinByToken(ctx, friend.ID, fixture.group.InviteToken)
		require.NoError(t, err)
		require.NoError(t, fixture.store.AddSlipMember(ctx, fixture.slip.ID, friend.ID))

		// Seed spread movement before kickoff so we prove live poster suppresses pre-game drift.
		gameLive, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-mia-live-polish",
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "MIA",
			Kickoff:   now.Add(-30 * time.Minute),
			Status:    db.GameLive,
			Period:    new(2),
			Clock:     new("7:00"),
			HomeScore: new(14),
			AwayScore: new(10),
		})
		require.NoError(t, err)
		seedMovementSpread(t, fixture.store, gameLive.ID, now.Add(-3*time.Hour), -1.5)
		seedMovementSpread(t, fixture.store, gameLive.ID, now.Add(-2*time.Hour), -2.5)

		_, err = fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &gameLive.ID,
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Selection:  "Jonathon Brooks Over 16.5 Rush Yds",
			Side:       new("TEAM"),
			Line:       new(-2.5),
			Odds:       -110,
		})
		require.NoError(t, err)
		seedMovementSpread(t, fixture.store, gameLive.ID, now.Add(-time.Hour), -3.5)

		gameFinal, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-kc-bal-final-polish",
			WeekID:    fixture.week.ID,
			HomeTeam:  "KC",
			AwayTeam:  "BAL",
			Kickoff:   now.Add(-4 * time.Hour),
			Status:    db.GameFinal,
			HomeScore: new(24),
			AwayScore: new(20),
		})
		require.NoError(t, err)
		wonLeg, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     friend.ID,
			GameID:     &gameFinal.ID,
			MarketType: "ML",
			Team:       new("KC"),
			Selection:  "KC ML",
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetLegResult(ctx, wonLeg.ID, parlay.Won, "auto"))
		require.NoError(t, fixture.store.SetSlipStatus(ctx, fixture.slip.ID, db.SlipLocked))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/slips/%d/share-card", fixture.slip.ID), nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		card := rec.Body.String()

		// Brand eyebrow never truncates; ScopeBadge moves off top bar onto subtitle line.
		assert.Contains(t, card, `PARLAY CLUB`)
		assert.NotContains(
			t,
			card,
			`truncate text-2xs font-semibold uppercase tracking-wide text-surface-ink-muted">Sunday Parlay Club`,
		)
		headerStart := strings.Index(card, `<header`)
		require.NotEqual(t, -1, headerStart)
		topBar := card[:headerStart]
		assert.NotContains(t, topBar, `Full Week`)
		headerEnd := strings.Index(card[headerStart:], `</header>`)
		require.NotEqual(t, -1, headerEnd)
		assert.Contains(t, card[headerStart:headerStart+headerEnd], `Full Week`)
		assert.Contains(t, card[headerStart:headerStart+headerEnd], `Snapshot`)

		// Footer keeps subtle brand signature + snapshot without duplicating eyebrow copy.
		assert.Contains(t, card, `data-share-footer`)
		assert.Contains(t, card, `Sunday Parlay Club`)

		// Live poster omits pre-game line movement noise.
		assert.NotContains(t, card, `data-line-movement`)

		// Long leg selections wrap cleanly instead of truncating mid-word.
		assert.Contains(t, card, `Jonathon Brooks Over 16.5 Rush Yds`)
		assert.Contains(t, card, `ui-identity-wrap text-xs font-medium leading-tight`)
		assert.NotContains(t, card, `<span class="truncate text-xs font-medium text-surface-ink">Jonathon Brooks`)

		// Decided leg uses compact outcome mark and settled row styling.
		assert.Contains(t, card, `ui-settled-row`)
		assert.Contains(t, card, `data-leg-result="WON"`)
		assert.Contains(t, card, `data-leg-outcome="WON"`)
		assert.NotContains(t, card, `WON · Auto`)

		// Public /s/{token} live view also uses settled row + compact outcome mark.
		token, err := fixture.store.EnsureSlipShareToken(ctx, fixture.slip.ID)
		require.NoError(t, err)
		renderer, err := sharedTestRenderer()
		require.NoError(t, err)
		pubMux := http.NewServeMux()
		pubMux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
			Store:    fixture.store,
			Renderer: renderer,
			Now:      func() time.Time { return now },
		}))
		pubRec := httptest.NewRecorder()
		pubMux.ServeHTTP(pubRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil))
		require.Equal(t, http.StatusOK, pubRec.Code)
		pubBody := pubRec.Body.String()
		assert.Contains(t, pubBody, `ui-settled-row`)
		assert.Contains(t, pubBody, `data-leg-result="WON"`)
		assert.Contains(t, pubBody, `data-leg-outcome="WON"`)
		assert.NotContains(t, pubBody, `WON · Auto`)
	})

	t.Run("settled_poster_omits_line_movement_and_uses_outcome_mark", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
		ctx := t.Context()

		game, err := fixture.store.UpsertGame(ctx, db.Game{
			ID:        "2026-w6-buf-mia-settled-polish",
			WeekID:    fixture.week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "MIA",
			Kickoff:   now.Add(-18 * time.Hour),
			Status:    db.GameFinal,
			HomeScore: new(27),
			AwayScore: new(20),
		})
		require.NoError(t, err)
		seedMovementSpread(t, fixture.store, game.ID, now.Add(-21*time.Hour), -1.5)
		seedMovementSpread(t, fixture.store, game.ID, now.Add(-20*time.Hour), -2.5)

		leg, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID:     fixture.slip.ID,
			UserID:     fixture.user.ID,
			GameID:     &game.ID,
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Selection:  "BUF -2.5",
			Side:       new("TEAM"),
			Line:       new(-2.5),
			Odds:       -110,
		})
		require.NoError(t, err)
		seedMovementSpread(t, fixture.store, game.ID, now.Add(-19*time.Hour), -3.5)
		require.NoError(t, fixture.store.SetLegResult(ctx, leg.ID, parlay.Lost, "auto"))
		require.NoError(t, fixture.store.SetSlipGrade(ctx, fixture.slip.ID, parlay.Lost, db.SlipGraded))

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			ctx, http.MethodGet, fmt.Sprintf("/slips/%d/share-card", fixture.slip.ID), nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		card := rec.Body.String()

		assert.Contains(t, card, `PARLAY CLUB`)
		assert.NotContains(t, card, `data-line-movement`)
		assert.Contains(t, card, `ui-settled-row`)
		assert.Contains(t, card, `data-leg-result="LOST"`)
		assert.Contains(t, card, `data-leg-outcome="LOST"`)
		assert.NotContains(t, card, `LOST · Auto`)
	})
}
