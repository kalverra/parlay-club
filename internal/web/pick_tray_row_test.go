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
