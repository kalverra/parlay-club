package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func getWebBody(t *testing.T, handler http.Handler, path string) string {
	t.Helper()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	require.Equalf(t, http.StatusOK, rec.Code, "GET %s: %s", path, rec.Body.String())
	return html.UnescapeString(rec.Body.String())
}

func TestTicketCheckCleanSlipShowsCutAndNoCallout(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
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

	for _, path := range []string{
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
	} {
		body := getWebBody(t, fixture.handler, path)
		assert.Contains(t, body, "data-ticket-check")
		assert.Contains(t, body, `data-book-cut="`)
		assert.Contains(t, body, "data-book-cut-short")
		assert.Contains(t, body, "data-book-cut-receipt")
		assert.Contains(t, body, "data-book-cut-bar")
		assert.Contains(t, body, `role="img"`)
		assert.Contains(t, body, `aria-label="Book keeps `)
		assert.Contains(t, body, "data-book-cut-headline")
		assert.Contains(t, body, "data-book-cut-compare")
		assert.Contains(t, body, "A single -110 bet: about $5")
		assert.Contains(t, body, `href="/docs/grading#ticket-cost"`)
		assert.NotContains(t, body, `data-callout=`)
		assert.NotContains(t, body, "data-parlay-grade")
		assert.NotContains(t, body, "Looks clean")
	}
}

func TestTicketCheckFlaggedSlipShowsCalloutAndDropsRedTag(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -10.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-10.5),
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

	for _, path := range []string{
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
	} {
		body := getWebBody(t, fixture.handler, path)
		assert.Contains(t, body, `data-callout="callout_conflict"`)
		assert.Contains(t, body, `data-callout-detail`)
		assert.Contains(t, body, "Blowout and passing volume")
		assert.Contains(t, body, `href="/docs/grading#ticket-cost"`,
			"the cut and callout help bubbles point at the new guide section")
		assert.NotContains(t, body, `href="/docs/grading#lint-rules"`,
			"the callout help bubble moved to the ticket-cost section")
		assert.NotContains(t, body, `data-lint="blowout_passing"`,
			"the Red finding shown as the callout leaves the finding rows")
		assert.NotContains(t, body, `data-leg-note=`,
			"the callout replaces the repeated Red leg note")
	}

	panel := getWebBody(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	calloutStart := strings.Index(panel, `data-callout="callout_conflict"`)
	require.NotEqual(t, -1, calloutStart)
	summaryEnd := strings.Index(panel[calloutStart:], "</summary>")
	require.NotEqual(t, -1, summaryEnd)
	summary := panel[calloutStart : calloutStart+summaryEnd]
	assert.Contains(t, summary, "Blowout cuts passing",
		"the callout's short label is visible without a tap")
	assert.NotContains(t, summary, "run the clock",
		"the full sentence stays in the opened detail")
	detail := panel[calloutStart+summaryEnd:]
	assert.Contains(t, detail, "A blowout makes teams run the clock, which cuts passing volume.")
	assert.Contains(t, detail, "Blowout and passing volume")
}

func TestVersusTicketCheckScopesToViewerTicket(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 1)

	adaLeg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Line:       new(-10.5),
		Selection:  "Ada Secret BUF -10.5",
		Odds:       -110,
	})
	require.NoError(t, err)
	benLeg, err := f.svc.AddLeg(t.Context(), f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ben.ID,
		GameID:     new(f.game1.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Ben Secret"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Selection:  "Ben Secret Over 245.5 Pass Yds",
		Odds:       -500,
	})
	require.NoError(t, err)

	adaHandler := f.handlerAs(f.ada)
	panelPath := fmt.Sprintf("/slips/%d", slip.ID)
	trayPath := fmt.Sprintf("/slips/%d/tray", slip.ID)

	// Before reveal, the lobby ticket check and tray show only Ada's cut and
	// never Ben's leg, callout, or cut.
	page := getWebBody(t, adaHandler, panelPath)
	assert.Contains(t, page, `data-versus-lobby`)
	assert.Contains(t, page, `data-book-cut="4"`)
	assert.Contains(t, page, "Cut ~$4")
	assert.NotContains(t, page, "Ben Secret Over 245.5 Pass Yds")
	assert.NotContains(t, page, fmt.Sprintf(`data-book-cut-leg="%d"`, benLeg.ID))
	assert.NotContains(t, page, fmt.Sprintf(`slip-leg-%d`, benLeg.ID))
	assert.NotContains(t, page, "Cut ~$7")
	assert.NotContains(t, page, "Book keeps about $7")
	assert.NotContains(t, page, `data-callout=`)

	tray := getWebBody(t, adaHandler, trayPath)
	assert.Contains(t, tray, `data-book-cut="4"`)
	assert.Contains(t, tray, "Ada Secret BUF -10.5")
	assert.Contains(t, tray, fmt.Sprintf(`slip-leg-%d`, adaLeg.ID))
	assert.NotContains(t, tray, "Ben Secret Over 245.5 Pass Yds")
	assert.NotContains(t, tray, fmt.Sprintf(`slip-leg-%d`, benLeg.ID))
	assert.NotContains(t, tray, fmt.Sprintf(`data-book-cut-leg="%d"`, benLeg.ID))
	assert.NotContains(t, tray, "Cut ~$7")
	assert.NotContains(t, tray, `data-callout=`)

	// A Versus member with no legs sees neither cut nor callout.
	cal, err := f.store.CreateUserWithIdentity(
		t.Context(), "Cal", "cal@example.com", "google-cal", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(t.Context(), cal.ID, f.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, f.store.AddSlipMember(t.Context(), slip.ID, cal.ID))
	calBody := getWebBody(t, f.handlerAs(cal), panelPath)
	assert.NotContains(t, calBody, "data-book-cut")
	assert.NotContains(t, calBody, `data-callout=`)

	// After reveal, a cross-ticket finding must not become Ada's callout and
	// the tray still scopes the cut to Ada's ticket.
	f.now = f.game1.Kickoff.Add(time.Minute)
	trayAfter := getWebBody(t, adaHandler, trayPath)
	assert.Contains(t, trayAfter, "Ada Secret BUF -10.5")
	assert.Contains(t, trayAfter, `data-book-cut="4"`)
	assert.NotContains(t, trayAfter, "Ben Secret Over 245.5 Pass Yds")
	assert.NotContains(t, trayAfter, fmt.Sprintf(`slip-leg-%d`, benLeg.ID))
	assert.NotContains(t, trayAfter, fmt.Sprintf(`data-book-cut-leg="%d"`, benLeg.ID))
	assert.NotContains(t, trayAfter, "Cut ~$7")
	assert.NotContains(t, trayAfter, "Book keeps about $7")
	assert.NotContains(t, trayAfter, `data-callout=`)
}
