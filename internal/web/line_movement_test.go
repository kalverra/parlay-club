package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func addMovementGame(t *testing.T, fixture *slipFixture, id string, kickoff time.Time) db.Game {
	t.Helper()

	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:        id,
		WeekID:    fixture.week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Kickoff:   kickoff,
		Status:    db.GameScheduled,
		UpdatedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	return game
}

func seedMovementSpread(t *testing.T, store *db.Store, gameID string, at time.Time, line float64) {
	t.Helper()

	_, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: gameID, Book: "fanduel", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: new(line), Price: -110, FetchedAt: at,
		},
		{
			GameID: gameID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: new(line), Price: -110, FetchedAt: at,
		},
	})
	require.NoError(t, err)
}

func seedMovementSpreadBook(
	t *testing.T, store *db.Store, gameID, book string, at time.Time, line float64,
) {
	t.Helper()

	_, err := store.UpsertOdds(t.Context(), []db.Odds{{
		GameID: gameID, Book: book, MarketType: "SPREAD", Team: "BUF",
		Side: "TEAM", Line: new(line), Price: -110, FetchedAt: at,
	}})
	require.NoError(t, err)
}

func TestOpenSlipShowsUnplacedMovementAndFirstSeenOpen(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-open-move", now.Add(24*time.Hour))
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-3*time.Hour), -1.5)
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-2*time.Hour), -2.5)

	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -2.5",
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-time.Hour), -3.5)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-line-movement="unfavorable"`)
	assert.Contains(t, body, `data-movement-perspective="unplaced"`)
	assert.Contains(t, body, "Worse now · -3.5")
	assert.Contains(t, body, "First seen:")
	assert.Contains(t, body, "BUF -1.5")
	assert.Contains(t, body, "Saved:")
	assert.Contains(t, body, "BUF -2.5")
	assert.Contains(t, body, "Now:")
	assert.Contains(t, body, "BUF -3.5")
	assert.Contains(t, body, "FD & DK ↓ -3.5")
	assert.Contains(t, body, "52% implied")
	assert.NotContains(t, body, `data-leg-drift`)
}

func TestLockedAndPlacedSlipMovementPerspectives(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-placed-move", now.Add(24*time.Hour))
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-2*time.Hour), -2.5)

	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -2.5",
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	lockSlip(t, fixture)
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-time.Hour), -3.5)

	getPanel := func(t *testing.T) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
		)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return html.UnescapeString(rec.Body.String())
	}

	unplacedBody := getPanel(t)
	assert.Contains(t, unplacedBody, `data-line-movement="unfavorable"`)
	assert.Contains(t, unplacedBody, `data-movement-perspective="unplaced"`)
	assert.Contains(t, unplacedBody, "Worse now · -3.5")

	placedRec := postForm(
		t, fixture.handler, fmt.Sprintf("/slips/%d/placed", fixture.slip.ID),
		url.Values{"placed": {"1"}},
	)
	require.Equal(t, http.StatusOK, placedRec.Code, placedRec.Body.String())
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-30*time.Minute), -4.5)

	placedBody := getPanel(t)
	assert.Contains(t, placedBody, `data-line-movement="favorable"`)
	assert.Contains(t, placedBody, `data-movement-perspective="placed"`)
	assert.Contains(t, placedBody, `data-movement-receipt="placed"`)
	assert.Contains(t, placedBody, "In your favor · now -4.5")
	assert.Contains(t, placedBody, "You locked BUF -3.5. Market moved to BUF -4.5, so you got the better number.")
	assert.Contains(t, placedBody, "Placed")
	assert.Contains(t, placedBody, "BUF -3.5")
	assert.Contains(t, placedBody, "Now")
	assert.Contains(t, placedBody, "BUF -4.5")
	assert.Contains(t, placedBody, "% implied")
	assert.NotContains(t, placedBody, "no-vig")
	assert.NotContains(t, placedBody, `data-movement-perspective="unplaced"`)
	assert.NotContains(t, placedBody, "Better now")
	assert.NotContains(t, placedBody, "Worse now")
}

func TestSyncedLegShowsNoPhantomMovement(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-synced-move", now.Add(24*time.Hour))
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-2*time.Hour), -2.5)

	leg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -2.5",
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-time.Hour), -3.5)
	require.NoError(t, fixture.store.SyncLegLine(
		t.Context(), leg.ID, -3.5, "BUF -3.5", -110, new(-2.5),
	))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.NotContains(t, body, `data-line-movement`)
	assert.NotContains(t, body, "Worse now")
	assert.NotContains(t, body, "sync to update your slip")
}

func TestSplitBookMoveShowsMovedBookOnly(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-split-move", now.Add(24*time.Hour))
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-2*time.Hour), -2.5)

	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -2.5",
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	seedMovementSpreadBook(t, fixture.store, game.ID, "draftkings", now.Add(-time.Hour), -3.5)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-line-movement="unfavorable"`)
	assert.Contains(t, body, "Worse now · -3.5")
	assert.Contains(t, body, "DK ↓ -3.5")
	assert.NotContains(t, body, "FD ↓")
}

func TestShareCardPreviewHidesPlacementMovement(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-share-card-move", now.Add(24*time.Hour))
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-2*time.Hour), -2.5)

	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -2.5",
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	lockSlip(t, fixture)
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-time.Hour), -3.5)
	placedRec := postForm(
		t, fixture.handler, fmt.Sprintf("/slips/%d/placed", fixture.slip.ID),
		url.Values{"placed": {"1"}},
	)
	require.Equal(t, http.StatusOK, placedRec.Code, placedRec.Body.String())
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-30*time.Minute), -4.5)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/share-card", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `id="slip-share-card"`)
	assert.Contains(t, body, `data-line-movement="unfavorable"`)
	assert.Contains(t, body, `data-movement-perspective="unplaced"`)
	assert.Contains(t, body, "Worse now · -4.5")
	assert.Contains(t, body, "Saved:")
	assert.NotContains(t, body, `data-movement-perspective="placed"`)
	assert.NotContains(t, body, "In your favor")
	assert.NotContains(t, body, "Placed:")
}

func TestSharePageRedactsPlacementMovement(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-share-move", now.Add(24*time.Hour))
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-2*time.Hour), -2.5)

	_, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -2.5",
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	lockSlip(t, fixture)
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-time.Hour), -3.5)
	placedRec := postForm(
		t, fixture.handler, fmt.Sprintf("/slips/%d/placed", fixture.slip.ID),
		url.Values{"placed": {"1"}},
	)
	require.Equal(t, http.StatusOK, placedRec.Code, placedRec.Body.String())
	seedMovementSpread(t, fixture.store, game.ID, now.Add(-30*time.Minute), -4.5)

	token, err := fixture.store.EnsureSlipShareToken(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: renderer,
		Store:    fixture.store,
		Now:      func() time.Time { return now },
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/s/"+token, nil)
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-line-movement="unfavorable"`)
	assert.Contains(t, body, `data-movement-perspective="unplaced"`)
	assert.Contains(t, body, "Worse now · -4.5")
	assert.Contains(t, body, "Saved:")
	assert.NotContains(t, body, `data-movement-perspective="placed"`)
	assert.NotContains(t, body, "In your favor")
	assert.NotContains(t, body, "Against you")
	assert.NotContains(t, body, "Placed:")
}

func TestPlacedLegSuppressesNoOpPriceOnlyMovement(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-noop-price", now.Add(24*time.Hour))

	// Consensus fair probability is 50% (pinnacle -105 / -105), while FanDuel
	// starts at a higher-vig -118 and later trims vig to -108.
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "OVER",
			Line:       new(4.5),
			Price:      -105,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "UNDER",
			Line:       new(4.5),
			Price:      -105,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "OVER",
			Line:       new(4.5),
			Price:      -118,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
	})
	require.NoError(t, err)

	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "RECEPTIONS",
		PlayerName: new("Antonio Williams"),
		Selection:  "Antonio Williams Over 4.5 Receptions",
		Side:       new("OVER"),
		Line:       new(4.5),
		Odds:       -118,
	})
	require.NoError(t, err)
	lockSlip(t, fixture)

	placedRec := postForm(
		t, fixture.handler, fmt.Sprintf("/slips/%d/placed", fixture.slip.ID),
		url.Values{"placed": {"1"}},
	)
	require.Equal(t, http.StatusOK, placedRec.Code, placedRec.Body.String())

	// FanDuel trims vig from -118 to -108 while consensus fair Hit% stays 50%.
	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "OVER",
			Line:       new(4.5),
			Price:      -105,
			FetchedAt:  now.Add(-30 * time.Minute),
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "UNDER",
			Line:       new(4.5),
			Price:      -105,
			FetchedAt:  now.Add(-30 * time.Minute),
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "OVER",
			Line:       new(4.5),
			Price:      -108,
			FetchedAt:  now.Add(-30 * time.Minute),
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.NotContains(t, body, "50% → 50%")
	assert.NotContains(t, body, `data-line-movement`)
	assert.NotContains(t, body, "Against you")
}

func TestPlacedLegComparesSameBookNotOtherBook(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-same-book", now.Add(24*time.Hour))

	// FanDuel is at -118 (home/default book), DraftKings is at -102. Neither moves.
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "OVER",
			Line:       new(4.5),
			Price:      -118,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RECEPTIONS",
			PlayerName: "Antonio Williams",
			Side:       "OVER",
			Line:       new(4.5),
			Price:      -102,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
	})
	require.NoError(t, err)

	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "RECEPTIONS",
		PlayerName: new("Antonio Williams"),
		Selection:  "Antonio Williams Over 4.5 Receptions",
		Side:       new("OVER"),
		Line:       new(4.5),
		Odds:       -118,
	})
	require.NoError(t, err)
	lockSlip(t, fixture)

	placedRec := postForm(
		t, fixture.handler, fmt.Sprintf("/slips/%d/placed", fixture.slip.ID),
		url.Values{"placed": {"1"}},
	)
	require.Equal(t, http.StatusOK, placedRec.Code, placedRec.Body.String())

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.NotContains(t, body, `data-line-movement`)
	assert.NotContains(t, body, "Against you")
	assert.NotContains(t, body, "In your favor")
}

func TestPlacedUnderLineMoveShowsNowPillAndPlainCaption(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 1, func() time.Time { return now })
	game := addMovementGame(t, fixture, "g-under-move", now.Add(24*time.Hour))

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RUSH_YDS",
			PlayerName: "Jacory Croskey-Merritt",
			Side:       "UNDER",
			Line:       new(46.5),
			Price:      -113,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
	})
	require.NoError(t, err)

	_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "RUSH_YDS",
		PlayerName: new("Jacory Croskey-Merritt"),
		Selection:  "Jacory Croskey-Merritt Under 46.5 Rush Yds",
		Side:       new("UNDER"),
		Line:       new(46.5),
		Odds:       -113,
	})
	require.NoError(t, err)
	lockSlip(t, fixture)

	placedRec := postForm(
		t, fixture.handler, fmt.Sprintf("/slips/%d/placed", fixture.slip.ID),
		url.Values{"placed": {"1"}},
	)
	require.Equal(t, http.StatusOK, placedRec.Code, placedRec.Body.String())

	_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "RUSH_YDS",
			PlayerName: "Jacory Croskey-Merritt",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -113,
			FetchedAt:  now.Add(-30 * time.Minute),
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-line-movement="unfavorable"`)
	assert.Contains(t, body, `data-movement-perspective="placed"`)
	assert.Contains(t, body, "Against you · now 47.5")
	assert.NotContains(t, body, "46.5 → 47.5")
	assert.Contains(t, body, "You locked Under 46.5. Market moved up to 47.5 (expects higher), which hurts your Under.")
	assert.Contains(t, body, `text-danger-ink" data-leg-signal="movement"`)
}
