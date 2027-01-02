package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

func TestSlipUXOverhaulLiveHeaderHeroGamesAndLegs(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
	ctx := t.Context()

	// Create a second sibling slip so the sibling switcher renders on the live slip.
	_, err := fixture.store.CreateSlip(
		ctx, fixture.group.ID, fixture.week.ID, nil, "Second Sunday Slip",
		db.SlateScopeFullWeek, 1, []int64{fixture.user.ID},
	)
	require.NoError(t, err)

	liveGame, err := fixture.store.UpsertGame(ctx, db.Game{
		ID:        "ux-live-g1",
		WeekID:    fixture.week.ID,
		AwayTeam:  "MIA",
		HomeTeam:  "BUF",
		Kickoff:   now.Add(-time.Hour),
		Status:    db.GameLive,
		AwayScore: new(14),
		HomeScore: new(21),
		Period:    new(3),
		Clock:     new("8:42"),
	})
	require.NoError(t, err)

	upcomingGame, err := fixture.store.UpsertGame(ctx, db.Game{
		ID:       "ux-sched-g2",
		WeekID:   fixture.week.ID,
		AwayTeam: "KC",
		HomeTeam: "BAL",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	leg1 := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(liveGame.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(47.5),
		Selection:  "MIA@BUF Over 47.5",
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(upcomingGame.ID),
		MarketType: "ML",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Selection:  "KC ML",
		Odds:       120,
	})
	lockSlip(t, fixture)

	// Record live probability snapshots so the SVG chart renders with gradient IDs.
	require.NoError(t, fixture.store.RecordLiveProbSnapshots(ctx, fixture.slip.ID, now, []db.LiveProbSeriesSample{
		{
			LegID:       nil,
			PreGameProb: 0.30,
			AnchorAt:    now.Add(-10 * time.Minute),
			Prob:        0.42,
			State:       "LIVE",
			ClockLabel:  "Q3 8:42",
		},
		{
			LegID:       new(leg1.ID),
			PreGameProb: 0.52,
			AnchorAt:    now.Add(-10 * time.Minute),
			Prob:        0.64,
			State:       "LIVE",
			ClockLabel:  "Q3 8:42",
		},
	}))

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/slips/%d", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	// 1. Sibling switcher sits ABOVE the live header card.
	assert.Contains(t, body, `data-sibling-switcher`)
	assert.Contains(t, body, `ui-strip--fade`)
	switcherIdx := strings.Index(body, `data-sibling-switcher`)
	headerIdx := strings.Index(body, `data-live-header`)
	require.Positive(t, switcherIdx)
	require.Positive(t, headerIdx)
	assert.Less(t, switcherIdx, headerIdx, "sibling switcher must sit above the live header card")

	// 2. Live header gives h1 its own full-width row below LIVE/mode/actions, and stacks wager trigger on meta row.
	headerEnd := strings.Index(body[headerIdx:], "</header>")
	require.Positive(t, headerEnd)
	headerHTML := body[headerIdx : headerIdx+headerEnd]
	assert.Contains(t, headerHTML, `<h1 class="ui-page-title ui-identity-wrap mt-1">`)
	assert.Contains(t, headerHTML, `data-live-header-meta`)
	assert.Contains(t, headerHTML, `data-wager-trigger`)
	assert.Contains(t, headerHTML, `data-slip-combined-odds`)

	// Chart leg filter chips carry full label in title/data-leg-label and compact display text.
	assert.Contains(t, body, fmt.Sprintf(`data-chart-toggle-leg="%d"`, leg1.ID))
	assert.Contains(t, body, `title="MIA@BUF Over 47.5"`)
	assert.Contains(t, body, `MIA@BUF O47.5`)

	// Live leg stat subline hides duplicate clock inside a game card header.
	legStatKey := fmt.Sprintf(`data-live-key="leg-stat:%d"`, leg1.ID)
	statStart := strings.Index(body, legStatKey)
	require.Positive(t, statStart)
	statEnd := strings.Index(body[statStart:], "</span>")
	require.Positive(t, statEnd)
	assert.NotContains(t, body[statStart:statStart+statEnd], "Q3 8:42")

	// Live Research disclosure sits inline inside the leg meta strip (before live progress block).
	legRowStart := strings.Index(body, fmt.Sprintf(`data-live-leg="%d"`, leg1.ID))
	require.Positive(t, legRowStart)
	researchIdx := strings.Index(body[legRowStart:], fmt.Sprintf(`data-live-leg-research="%d"`, leg1.ID))
	progressIdx := strings.Index(body[legRowStart:], `data-leg-live-progress`)
	if researchIdx >= 0 && progressIdx >= 0 {
		assert.Less(t, researchIdx, progressIdx, "Research disclosure should be inline above live progress bar")
	}

	// Logging a wager drops duplicate combined odds in live header meta.
	book := "FanDuel"
	_, err = fixture.store.UpsertWager(ctx, db.Wager{
		SlipID:      fixture.slip.ID,
		UserID:      fixture.user.ID,
		Stake:       10.00,
		Odds:        320,
		Book:        &book,
		BoostPct:    0,
		PriceSource: db.WagerPriceBook,
	})
	require.NoError(t, err)
	wagerRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(wagerRec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, wagerRec.Code)
	wagerBody := html.UnescapeString(wagerRec.Body.String())
	wHeaderStart := strings.Index(wagerBody, `data-live-header`)
	require.Positive(t, wHeaderStart)
	wHeaderEnd := strings.Index(wagerBody[wHeaderStart:], "</header>")
	require.Positive(t, wHeaderEnd)
	wHeaderHTML := wagerBody[wHeaderStart : wHeaderStart+wHeaderEnd]
	assert.NotContains(t, wHeaderHTML, `data-slip-combined-odds`)
	assert.Contains(t, wHeaderHTML, `data-wager-trigger`)

	// 3. Unique gradient ID in #slip-panel (no duplicate slip-chart-grad IDs in the DOM).
	gradID := fmt.Sprintf(`id="slip-chart-grad-%d"`, fixture.slip.ID)
	assert.Equal(t, 1, strings.Count(body, gradID), "slip-chart-grad ID must be unique in the DOM")

	// 4. Compact live hero avoids a duplicate Live status pill on non-share view.
	heroStart := strings.Index(body, `data-live-hero`)
	require.Positive(t, heroStart)
	heroEnd := strings.Index(body[heroStart:], "</section>")
	require.Positive(t, heroEnd)
	heroHTML := body[heroStart : heroStart+heroEnd]
	assert.Contains(t, heroHTML, fmt.Sprintf(`data-live-key="parlay-prob:%d"`, fixture.slip.ID))
	assert.Contains(t, heroHTML, "Before")
	assert.Contains(t, heroHTML, "Now")
	assert.NotContains(
		t,
		heroHTML,
		`rounded-full border px-2 py-0.5 text-xs font-semibold border-positive`,
		"should not repeat a second Live pill inside the non-share hero card",
	)

	// 5. Quarter progress bar hidden on SCHEDULED games, shown on LIVE games.
	liveCardStart := strings.Index(body, `data-live-game="ux-live-g1"`)
	schedCardStart := strings.Index(body, `data-live-game="ux-sched-g2"`)
	require.Positive(t, liveCardStart)
	require.Positive(t, schedCardStart)
	liveCardEnd := strings.Index(body[liveCardStart:], "</section>")
	schedCardEnd := strings.Index(body[schedCardStart:], "</section>")
	assert.Contains(t, body[liveCardStart:liveCardStart+liveCardEnd], `data-game-quarter="Q1"`)
	assert.NotContains(t, body[schedCardStart:schedCardStart+schedCardEnd], `data-game-quarter="Q1"`)

	// 6. Grade menu carries data-leg-grade-menu and side badge stays inline (no flex-wrap above name).
	assert.Contains(t, body, `data-leg-grade-menu`)
	assert.Contains(t, body, `class="flex items-start gap-1.5"`)

	// 7. Public share view hides PENDING badge on in-play legs.
	token, err := fixture.store.EnsureSlipShareToken(ctx, fixture.slip.ID)
	require.NoError(t, err)
	shareRenderer, err := webui.NewRenderer(assets.Templates, false)
	require.NoError(t, err)
	shareMux := http.NewServeMux()
	shareMux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: shareRenderer,
		Store:    fixture.store,
		Now:      func() time.Time { return now },
	}))
	shareRec := httptest.NewRecorder()
	shareMux.ServeHTTP(shareRec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, "/s/"+token, nil,
	))
	require.Equal(t, http.StatusOK, shareRec.Code)
	shareBody := html.UnescapeString(shareRec.Body.String())
	assert.NotContains(t, shareBody, ">PENDING<")
}

func TestSlipUXOverhaulLocked1PExportAndOverflow(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	exportRows(t, fixture.store, game.ID)
	// Also seed DraftKings link for TOTAL Over 47.5 so both DraftKings and FanDuel render combined links.
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{{
		GameID:     game.ID,
		Book:       "draftkings",
		MarketType: "TOTAL",
		Side:       "OVER",
		Line:       new(47.5),
		Price:      -110,
		Link:       new("https://sportsbook.draftkings.com/?outcomes=dk-over"),
		Sid:        new("dk-over"),
		FetchedAt:  exportFetched,
	}})
	require.NoError(t, err)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(47.5),
		Selection:  "BUF@MIA Over 47.5",
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -110,
	})
	lockSlip(t, fixture)

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	// 1P locked slip hides repetitive owner badge on every leg.
	assert.NotContains(t, body, `data-owner-badge`)

	// Sportsbook export buttons use crisp grid-cols-2 with concise labels and Copy slip as text below.
	assert.Contains(t, body, `class="grid grid-cols-2 gap-2"`)
	assert.Contains(t, body, `aria-label="Open in DraftKings"`)
	assert.Contains(t, body, `aria-label="Open in FanDuel"`)
	dkIdx := strings.Index(body, `aria-label="Open in DraftKings"`)
	copyIdx := strings.Index(body, `Copy slip as text`)
	require.Positive(t, dkIdx)
	require.Positive(t, copyIdx)
	assert.Less(t, dkIdx, copyIdx)

	// 1P placed bar omits redundant "Placed 0 of 1" counter.
	assert.NotContains(t, body, "Placed 0 of 1")
	assert.Contains(t, body, "I placed it")

	// Protection advice renders BELOW sportsbook buttons when present.
	if protIdx := strings.Index(body, `data-protection-advice`); protIdx >= 0 {
		assert.Greater(t, protIdx, dkIdx, "protection advice should appear below sportsbook links")
	}

	// Leg rows collapse into accordions that auto-load inline research previews on tap.
	assert.Contains(t, body, `data-leg-accordion`)
	assert.Contains(t, body, `data-load-once`)
	assert.Contains(t, body, `data-bet-preview-body`)

	// Leg grade menu on decided leg carries data-leg-grade-menu.
	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.NoError(t, fixture.store.SetLegResult(t.Context(), legs[0].ID, parlay.Won, fixture.user.Name))
	gradedRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(gradedRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, gradedRec.Code)
	assert.Contains(t, gradedRec.Body.String(), `data-leg-grade-menu`)
}

func TestSlipUXOverhaulOpenOverflowMiddotAndResearch(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	ctx := t.Context()
	// Create a second sibling slip so "+ New slip" moves to the sibling switcher
	// and the open slip header would only have "Manage slip" in overflow.
	_, err := fixture.store.CreateSlip(
		ctx, fixture.group.ID, fixture.week.ID, nil, "Sibling Slip",
		db.SlateScopeFullWeek, 2, []int64{fixture.user.ID},
	)
	require.NoError(t, err)

	game := addGame(t, fixture, gameKickoff())
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(47.5),
		Selection:  "BUF@MIA Over 47.5",
		Odds:       -110,
	})

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		ctx, http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	// Single-item overflow menu replaced with direct Manage link.
	assert.NotContains(t, body, `data-slip-overflow`)
	assert.Contains(t, body, fmt.Sprintf(`href="/slips/%d/manage"`, fixture.slip.ID))

	// Subtitle middot travels with pick count so it never orphans at line end.
	assert.Contains(t, body, `class="inline-flex items-center gap-1.5 whitespace-nowrap"`)

	// Side badge stays inline beside selection (no flex-wrap pushing it onto its own line).
	assert.Contains(t, body, `class="flex min-w-0 flex-1 items-start gap-1.5"`)

	// Leg rows collapse into accordions that auto-load inline research previews on tap.
	assert.Contains(t, body, `data-leg-accordion`)
	assert.Contains(t, body, `data-load-once`)
	assert.Contains(t, body, `data-bet-preview-body`)

	// Sibling switcher fades clipped chips and owner leg actions carry 44px tap helper class.
	assert.Contains(t, body, `ui-strip--fade`)
	assert.Contains(t, body, `ui-leg-action-link`)

	// Side badge stays intact while redundant "Over " prefix is removed from visible text.
	assert.Contains(t, body, `data-side-badge="OVER"`)
	assert.Contains(t, body, `>BUF@MIA 47.5</p>`)
}
