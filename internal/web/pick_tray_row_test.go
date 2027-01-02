package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

var detailTagRE = regexp.MustCompile(`(?i)<\s*/?\s*([a-z][a-z0-9:-]*)\b`)

// legRowParts returns the inner HTML of one leg's summary and its detail body.
func legRowParts(t *testing.T, body string, legID int64) (summary, detail string) {
	t.Helper()

	startMarker := fmt.Sprintf(`id="slip-leg-%d"`, legID)
	idx := strings.Index(body, startMarker)
	require.NotEqual(t, -1, idx, "leg %d renders in the tray", legID)
	liStart := strings.LastIndex(body[:idx], "<li")
	require.GreaterOrEqual(t, liStart, 0)
	after := body[idx+len(startMarker):]
	end := strings.Index(after, "data-tray-progress")
	require.NotEqual(t, -1, end)
	if next := strings.Index(after, `id="slip-leg-`); next != -1 && next < end {
		end = next
	}
	block := body[liStart : idx+len(startMarker)+end]

	detailsStart := strings.Index(block, "<details")
	require.NotEqual(t, -1, detailsStart, "leg %d is a details disclosure", legID)
	assert.Contains(t, block[detailsStart:strings.Index(block[detailsStart:], ">")+detailsStart], `data-leg-row`)

	summaryStart := strings.Index(block[detailsStart:], "<summary")
	require.NotEqual(t, -1, summaryStart)
	summaryStart += detailsStart
	summaryOpenEnd := strings.Index(block[summaryStart:], ">")
	require.Positive(t, summaryOpenEnd)
	summaryBodyStart := summaryStart + summaryOpenEnd + 1
	summaryEnd := strings.Index(block[summaryBodyStart:], "</summary>")
	require.NotEqual(t, -1, summaryEnd)

	summary = block[summaryBodyStart : summaryBodyStart+summaryEnd]
	detail = block[summaryBodyStart+summaryEnd+len("</summary>"):]
	return summary, detail
}

func TestPickTrayHeadsUpLinesCarryAnalyzerCopy(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "RUSH_YDS",
		Selection:  "James Cook Over 65.5 Rush Yds",
		Team:       new("BUF"),
		PlayerName: new("James Cook"),
		Side:       new("OVER"),
		Line:       new(65.5),
		Odds:       -110,
	})

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-leg-link="pass_vs_rush"`)
	assert.Contains(t, body, `data-lint="pass_vs_rush"`)
	assert.Contains(t, body, `data-lint-severity="yellow"`)
	assert.Contains(t, body, "Share the ball")
	assert.Contains(t, body, "Both need a busy offense, but they share the same touches.")
	assert.Contains(t, body, `data-leg-symbol`)
	assert.NotContains(t, body, `data-slip-note=`)
	assert.NotContains(t, body, `data-sgp-straight-math-note`)
	assert.NotContains(t, body, `data-leg-note=`)
	assert.Contains(t, body, `data-slip-review-tags`)
	assert.NotContains(t, body, `data-slip-review>`, "the tray renders the tag row without the card wrapper")

	ripOffFixture := newSlipFixture(t, 2)
	ripGame := addGame(t, ripOffFixture, gameKickoff())
	ripLeg := addStoredLeg(t, ripOffFixture, db.Leg{
		UserID:     ripOffFixture.user.ID,
		GameID:     new(ripGame.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -500,
	})
	ripRec := httptest.NewRecorder()
	ripOffFixture.handler.ServeHTTP(ripRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", ripOffFixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, ripRec.Code, ripRec.Body.String())
	ripBody := html.UnescapeString(ripRec.Body.String())

	assert.Contains(t, ripBody, `data-callout="callout_rip_off"`)
	assert.Contains(t, ripBody, `data-leg-link="callout_rip_off"`)
	assert.Contains(t, ripBody, "Overpriced leg")
	assert.Contains(t, ripBody, "Expensive insurance. Pays almost nothing and can still sink you.")
	assert.NotContains(t, ripBody, `data-leg-note=`)
	ripSummary, _ := legRowParts(t, ripBody, ripLeg.ID)
	assert.NotContains(t, ripSummary, "Expensive insurance",
		"the Rip Off verdict sits in the callout, not inside the leg row")
	assert.Contains(t, ripSummary, `data-leg-symbol`)
}

func TestPickTrayRendersQuietNoteNeutral(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addSecondGame(t, fixture)
	addGameOdds(t, fixture.store, game.ID)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3.0",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.0),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})

	trayRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(trayRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, trayRec.Code, trayRec.Body.String())
	tray := html.UnescapeString(trayRec.Body.String())

	assert.Contains(t, tray, `data-note-chip="same_game_parlay"`)
	assert.Contains(t, tray, `data-lint="same_game_parlay"`)
	assert.Contains(t, tray, `data-lint-severity="note"`)
	assert.Contains(t, tray, "lint-note")
	assert.Contains(t, tray, "2 in one game")
	assert.NotContains(t, tray, `data-slip-note=`)
	assert.NotContains(t, tray, `data-leg-link="same_game_parlay"`)
	assert.NotContains(t, tray, "split across games")

	panelRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(panelRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, panelRec.Code, panelRec.Body.String())
	panel := html.UnescapeString(panelRec.Body.String())

	assert.Contains(t, panel, `data-note-chip="same_game_parlay"`)
	assert.Contains(t, panel, `data-lint="same_game_parlay"`)
	assert.Contains(t, panel, `data-lint-severity="note"`)
	assert.Contains(t, panel, "lint-note")
	assert.Contains(t, panel, "Note")
	assert.NotContains(t, panel, `data-leg-link="same_game_parlay"`)
}

func TestPickTrayLegRowsAreDisclosuresWithReceiptsInTheDetail(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	// A drifted prop leg with a take and a moved board line for Sync line.
	movedAt := game.Kickoff.Add(-time.Hour)
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(252.5), Price: -115, FetchedAt: movedAt,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(252.5), Price: -115, FetchedAt: movedAt,
		},
	})
	require.NoError(t, err)
	propLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 245.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -110,
	})
	_, err = fixture.store.UpdateLegReasoning(t.Context(), propLeg.ID, db.LegReasoning{
		Take: "Trust the matchup.",
	})
	require.NoError(t, err)

	// The spread's DK and FD quotes differ, so its row carries the split-line badge.
	spreadLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.0),
		Odds:       -110,
	})

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())

	propSummary, propDetail := legRowParts(t, body, propLeg.ID)
	for _, match := range detailTagRE.FindAllStringSubmatch(propSummary, -1) {
		assert.Equal(t, "span", strings.ToLower(match[1]), "the summary holds only spans")
	}
	for _, want := range []string{
		`data-side-badge="OVER"`,
		"Josh Allen",
		"245.5 Pass Yds",
		"-110",
		"chance-",
		"ui-disclosure-chevron",
	} {
		assert.Contains(t, propSummary, want)
	}
	assert.NotContains(t, propSummary, "Over 245.5", "summary does not repeat Over beside the OVER badge")
	assert.NotContains(t, propSummary, "ui-leg-price", "a Fair Price leg wears no badge on the closed row")
	// Quick one-tap remove button sits outside <details> so tapping × removes without opening the accordion.
	assert.Contains(t, body, `aria-label="Remove Josh Allen Over 245.5 Pass Yds"`)
	assert.Contains(t, body, `ui-leg-remove-btn`)
	assert.Contains(t, body, fmt.Sprintf(`hx-delete="/legs/%d?from=tray"`, propLeg.ID))
	for _, want := range []string{
		`hx-get="/build/bet/preview?`,
		`data-bet-preview-body`,
		"Research",
		"Trust the matchup.",
		fmt.Sprintf(`hx-get="/legs/%d/reasoning?from=tray"`, propLeg.ID),
		`data-track="reasoning-open"`,
		`data-line-movement="unfavorable"`,
		fmt.Sprintf(`hx-put="/legs/%d"`, propLeg.ID),
		"Sync line",
	} {
		assert.Contains(t, propDetail, want)
	}
	assert.NotContains(
		t,
		propDetail,
		`data-leg-review`,
		"tray leg detail does not repeat chance/price pills from summary",
	)
	assert.NotContains(
		t,
		propDetail,
		`data-leg-delete-btn`,
		"tray leg detail does not repeat the Remove link beside the × button",
	)

	spreadSummary, spreadDetail := legRowParts(t, body, spreadLeg.ID)
	for _, match := range detailTagRE.FindAllStringSubmatch(spreadSummary, -1) {
		assert.Equal(t, "span", strings.ToLower(match[1]), "the summary holds only spans")
	}
	for _, want := range []string{
		"BUF",
		"-3",
		"-110",
		"chance-",
	} {
		assert.Contains(t, spreadSummary, want)
	}
	assert.NotContains(t, spreadSummary, "ui-leg-price", "a Fair Price leg wears no badge on the closed row")
	for _, want := range []string{
		`hx-get="/build/bet/preview?`,
		`data-bet-preview-body`,
		"Research",
		`data-split-line`,
	} {
		assert.Contains(t, spreadDetail, want)
	}
	assert.NotContains(
		t,
		spreadDetail,
		`data-leg-review`,
		"tray leg detail does not repeat chance/price pills from summary",
	)
	assert.NotContains(
		t,
		spreadDetail,
		`data-leg-delete-btn`,
		"tray leg detail does not repeat the Remove link beside the × button",
	)
}

func TestPickTrayLayoutPrioritizesPicksAndLintsWithoutDuplication(t *testing.T) {
	t.Parallel()

	setupDraft := func(t *testing.T, legCount int) (*slipFixture, db.Slip, db.Leg) {
		t.Helper()
		now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 4, func() time.Time { return now })
		seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))

		draft, err := fixture.store.FindOrCreateDraftSlip(
			t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID,
		)
		require.NoError(t, err)

		games, err := fixture.store.GamesForWeek(t.Context(), fixture.week.ID)
		require.NoError(t, err)
		require.NotEmpty(t, games)
		gameID := games[0].ID

		specs := []struct {
			market, player, side string
			line                 float64
		}{
			{"PASS_YDS", "Josh Allen", "OVER", 245.5},
			{"RUSH_YDS", "James Cook", "OVER", 65.5},
			{"REC_YDS", "Khalil Shakir", "OVER", 55.5},
		}
		var firstLeg db.Leg
		for i := range legCount {
			s := specs[i]
			leg, createErr := fixture.store.CreateLeg(t.Context(), db.Leg{
				SlipID:     draft.ID,
				UserID:     fixture.user.ID,
				GameID:     &gameID,
				MarketType: s.market,
				Selection:  fmt.Sprintf("%s %s %.1f %s", s.player, s.side, s.line, s.market),
				Team:       new("BUF"),
				PlayerName: new(s.player),
				Side:       new(s.side),
				Line:       new(s.line),
				Odds:       -110,
			})
			require.NoError(t, createErr)
			if i == 0 {
				firstLeg = leg
			}
		}
		return fixture, draft, firstLeg
	}

	t.Run("ineligible boost stays expanded while lints sit above picks and ladder sits below", func(t *testing.T) {
		t.Parallel()
		fixture, draft, leg1 := setupDraft(t, 2)

		query := "bb=fanduel&bp=30&bl=3&bo=300"
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray?%s", draft.ID, query), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		payoutIdx := strings.Index(body, `data-payout`)
		boostIdx := strings.Index(body, `data-tray-boost-checklist`)
		lintsIdx := strings.Index(body, `data-slip-review-tags`)
		picksIdx := strings.Index(body, `ui-ticket-rows`)
		ladderIdx := strings.Index(body, `data-tray-ladder`)
		progressIdx := strings.Index(body, `data-tray-progress`)

		require.NotEqual(t, -1, payoutIdx)
		require.NotEqual(t, -1, boostIdx)
		require.NotEqual(t, -1, lintsIdx)
		require.NotEqual(t, -1, picksIdx)
		require.NotEqual(t, -1, ladderIdx)
		require.NotEqual(t, -1, progressIdx)

		assert.Less(t, payoutIdx, picksIdx, "odds and payout stay above picks")
		assert.Less(t, boostIdx, picksIdx, "boost strip stays above picks")
		assert.Less(t, lintsIdx, picksIdx, "pick lint flags sit above picks, not buried in the footer")
		assert.Greater(t, ladderIdx, picksIdx, "How chance adds up moves below picks so picks start higher")
		assert.Less(t, picksIdx, progressIdx, "footer progress stays below picks")

		// Ineligible boost disclosure opens automatically so unmet rules are immediately visible.
		assert.Regexp(t, `<details[^>]*data-tray-boost-checklist[^>]*\bopen\b`, body)

		// Leg row uses compact two-line structure inside summary.
		summary, _ := legRowParts(t, body, leg1.ID)
		assert.Contains(t, summary, `ui-leg-top`)
		assert.Contains(t, summary, `ui-leg-sub`)

		// Draft footer keeps compact clear action instead of a full-width secondary button.
		assert.Contains(t, body, `data-draft-commit-form`)
		assert.Contains(t, body, `data-track="discard-draft"`)
		assert.NotContains(t, body, `ui-btn--ghost w-full`, "clear action is compact, not a full-width footer row")
	})

	t.Run("eligible boost collapses to a single-line summary strip", func(t *testing.T) {
		t.Parallel()
		fixture, draft, _ := setupDraft(t, 3)

		query := "bb=fanduel&bp=30&bl=3&bo=300"
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray?%s", draft.ID, query), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		assert.Contains(t, body, `data-boost-eligible="true"`)
		assert.Regexp(t, `<details[^>]*data-tray-boost-checklist`, body,
			"boost strip uses a disclosure element")
		assert.NotRegexp(t, `<details[^>]*data-tray-boost-checklist[^>]*\bopen\b`, body,
			"eligible boost collapses its rule details and SGP note to keep picks above the fold")
	})

	t.Run("header boost trigger avoids repeating the full boost rule summary", func(t *testing.T) {
		t.Parallel()
		fixture, draft, _ := setupDraft(t, 2)

		query := "bb=fanduel&bp=30&bl=3&bo=300"
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/pick?%s", draft.ID, query), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		body := html.UnescapeString(rec.Body.String())

		triggerStart := strings.Index(body, `id="pick-tray-boost-trigger"`)
		require.NotEqual(t, -1, triggerStart)
		triggerEnd := strings.Index(body[triggerStart:], `</button>`)
		require.NotEqual(t, -1, triggerEnd)
		triggerHTML := body[triggerStart : triggerStart+triggerEnd]

		assert.Contains(t, triggerHTML, "Edit boost")
		assert.NotContains(
			t,
			triggerHTML,
			"+300 min",
			"header trigger does not repeat boost rule criteria shown in the tray",
		)
	})
}
