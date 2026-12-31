package web_test

import (
	"fmt"
	"html"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func addScreenshotSlip(t *testing.T, fixture *slipFixture) {
	t.Helper()

	game := addGame(t, fixture, gameKickoff())
	addSecondGame(t, fixture)
	addGameOdds(t, fixture.store, game.ID)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Spencer Rattler Over 232.5 Pass Yds",
		Team:       new("NO"),
		PlayerName: new("Spencer Rattler"),
		Side:       new("OVER"),
		Line:       new(232.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "REC_YDS",
		Selection:  "Chris Olave Over 62.5 Rec Yds",
		Team:       new("NO"),
		PlayerName: new("Chris Olave"),
		Side:       new("OVER"),
		Line:       new(62.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "RUSH_YDS",
		Selection:  "Travis Etienne Over 55.5 Rush Yds",
		Team:       new("NO"),
		PlayerName: new("Travis Etienne"),
		Side:       new("OVER"),
		Line:       new(55.5),
		Odds:       -110,
	})
}

// legLinkParts returns one row's closed summary and opened body.
func legLinkParts(t *testing.T, body, code string) (summary, detail string) {
	t.Helper()

	marker := `data-leg-link="` + code + `"`
	idx := strings.Index(body, marker)
	require.NotEqual(t, -1, idx, "row %q renders", code)
	openEnd := strings.Index(body[idx:], ">")
	require.NotEqual(t, -1, openEnd)
	openEnd += idx
	summaryEnd := strings.Index(body[openEnd:], "</summary>")
	require.NotEqual(t, -1, summaryEnd)
	summaryEnd += openEnd
	detailEnd := strings.Index(body[summaryEnd:], "</details>")
	require.NotEqual(t, -1, detailEnd)
	detailEnd += summaryEnd
	return body[openEnd+1 : summaryEnd], body[summaryEnd+len("</summary>") : detailEnd]
}

func TestScreenshotSlipRendersOneNoteChipTwoRowsAndLegSymbols(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	addScreenshotSlip(t, fixture)

	for _, path := range []string{
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
	} {
		body := getWebBody(t, fixture.handler, path)

		assert.Equal(t, 1, strings.Count(body, `data-note-chip="one_game_pile"`),
			"the one-game pile renders as one note chip on %s", path)
		assert.Contains(t, body, "3 in one game")
		assert.Equal(t, 1, strings.Count(body, `data-leg-link="pass_catch_stack"`), path)
		assert.Equal(t, 1, strings.Count(body, `data-leg-link="pass_vs_rush"`), path)
		assert.NotContains(t, body, `data-leg-link="one_game_pile"`,
			"a Note stays a chip, not a row")
		assert.Contains(t, body, "Rise together")
		assert.Contains(t, body, "Share the ball")
		assert.Contains(t, body, "data-leg-visual-compact")

		for _, tc := range []struct {
			code, short, detail string
		}{
			{
				code:   "pass_catch_stack",
				short:  "Rise together",
				detail: "These legs feed each other, so a big day lifts them all.",
			},
			{
				code:   "pass_vs_rush",
				short:  "Share the ball",
				detail: "Both need a busy offense, but they share the same touches.",
			},
		} {
			summary, opened := legLinkParts(t, body, tc.code)
			assert.Contains(t, summary, `data-lint-kind="`, "the kind symbol shows")
			assert.Contains(t, summary, `data-leg-visual-compact`, "compact pictures show")
			assert.NotContains(t, summary, `data-player-jersey`, "compact pictures drop the jersey number")
			assert.Contains(t, summary, tc.short, "the short label shows without a tap")
			assert.NotContains(t, summary, tc.detail, "no full sentence shows until tapped")
			assert.Contains(t, opened, tc.detail, "the opened row carries the sentence")
			assert.Contains(t, opened, "Ada ·", "the opened row names each leg's owner")
			assert.Contains(t, opened, `data-leg-link-leg=`)
			assert.Contains(t, opened, "href=\"/docs/grading#lint-"+tc.code+"\"",
				"the opened row links to its guide entry")
		}

		// Every named leg gets one symbol after its name, and missing photos
		// fall back to compact initials.
		assert.Equal(t, 3, strings.Count(body, "data-leg-symbol"), path)
		for _, initials := range []string{">SR<", ">CO<", ">TE<"} {
			assert.Contains(t, body, initials, "missing photo falls back to initials")
		}
		assert.NotContains(t, body, `data-slip-note=`)
		assert.NotContains(t, body, `data-leg-note=`)
		assert.NotContains(t, body, `data-sgp-straight-math-note`)
	}
}

func TestTicketCheckHidesRowsPastThreeBehindMore(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	row := func(code, short string) webui.LegLinkView {
		return webui.LegLinkView{
			Code:          code,
			Kind:          "apart",
			KindLabel:     "Apart",
			Symbol:        "≠",
			SeverityLabel: "Yellow",
			SeverityKey:   "yellow",
			Class:         "lint-yellow",
			Short:         short,
			Detail:        "A single sentence for " + short + ".",
			From:          "/slips/1",
			Legs: []webui.AnalyzerLegView{{
				LegID:     1,
				Owner:     "Ada",
				Selection: "BUF -3",
			}},
			GuideHref:  "/docs/grading#lint-" + code,
			GuideLabel: "What this finding means",
		}
	}
	rendered, err := renderer.RenderPartial("slip-review-tags", webui.SlipReviewView{
		From: "/slips/1",
		Rows: []webui.LegLinkView{
			row("red_one", "First row"),
			row("yellow_one", "Second row"),
			row("green_one", "Third row"),
		},
		MoreRows: []webui.LegLinkView{row("more_one", "Fourth row")},
	})
	require.NoError(t, err)
	body := html.UnescapeString(string(rendered))

	assert.Equal(t, 4, strings.Count(body, `data-leg-link="`))
	more := strings.Index(body, "data-leg-link-more>")
	require.NotEqual(t, -1, more)
	assert.Contains(t, body, "+1 more")
	for _, code := range []string{"red_one", "yellow_one", "green_one"} {
		assert.Less(t, strings.Index(body, `data-leg-link="`+code+`"`), more,
			"the first three rows show before the more control")
	}
	assert.Greater(t, strings.Index(body, `data-leg-link="more_one"`), more,
		"the fourth row sits behind the more control")
}

func TestCoOpFindingNamesTeammateLegAndOwnerWhenOpened(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	sam, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))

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
	samLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     sam.ID,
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
		assert.Equal(t, 1, strings.Count(body, `data-callout="callout_conflict"`), path)
		summary, opened := legLinkParts(t, body, "callout_conflict")
		assert.Contains(t, summary, "Blowout cuts passing")
		assert.NotContains(t, summary, "A blowout makes teams run the clock")
		assert.Contains(t, opened, "Ada · BUF -10.5")
		assert.Contains(t, opened, "Sam · Josh Allen Over 245.5 Pass Yds",
			"a teammate's leg shows its owner when the row opens")
		assert.Contains(t, opened, fmt.Sprintf(`data-leg-link-leg="%d"`, samLeg.ID))
	}
}

func TestVersusLegLinksNeverLeakOpponentLegs(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 2)

	_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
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
	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game1.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Ada Secret Passer"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Selection:  "Ada Secret Passer Over 245.5 Pass Yds",
		Odds:       -110,
	})
	require.NoError(t, err)
	benLeg, err := f.svc.AddLeg(t.Context(), f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ben.ID,
		GameID:     new(f.game1.ID),
		MarketType: "REC_YDS",
		Team:       new("KC"),
		PlayerName: new("Ben Secret Receiver"),
		Side:       new("OVER"),
		Line:       new(52.5),
		Selection:  "Ben Secret Over 52.5 Rec Yds",
		Odds:       -110,
	})
	require.NoError(t, err)

	adaHandler := f.handlerAs(f.ada)
	adaPath := fmt.Sprintf("/slips/%d", slip.ID)
	adaTrayPath := fmt.Sprintf("/slips/%d/tray", slip.ID)
	assertNoBen := func(t *testing.T, body string, expectCallout bool) {
		t.Helper()
		if expectCallout {
			assert.Contains(t, body, `data-callout="callout_conflict"`,
				"Ada's own conflict is her callout")
			assert.Equal(t, 1, strings.Count(body, `data-leg-link="callout_conflict"`))
		}
		assert.NotContains(t, body, "Ben Secret")
		assert.NotContains(t, body, fmt.Sprintf(`slip-leg-%d`, benLeg.ID))
		assert.NotContains(t, body, fmt.Sprintf(`data-leg-link-leg="%d"`, benLeg.ID))
		assert.NotContains(t, body, `data-leg-link="pass_catch_stack"`,
			"a cross-ticket finding must not become Ada's row")
		assert.NotContains(t, body, `data-note-chip="one_game_pile"`,
			"a note naming Ben's leg must not reach Ada")
	}

	// Before reveal, Ada sees only her callout and legs.
	assertNoBen(t, getWebBody(t, adaHandler, adaPath), true)
	assertNoBen(t, getWebBody(t, adaHandler, adaTrayPath), true)

	// After reveal, the tray's cut, callout, and rows still cover only Ada's
	// ticket.
	f.now = f.game1.Kickoff.Add(time.Minute)
	revealedTray := getWebBody(t, adaHandler, adaTrayPath)
	assertNoBen(t, revealedTray, true)
	assert.NotContains(t, revealedTray, "Cut ~$7")
	assert.NotContains(t, revealedTray, "Book keeps about $7")

	benHandler := f.handlerAs(f.ben)
	benBody := getWebBody(t, benHandler, adaTrayPath)
	assert.NotContains(t, benBody, `data-callout=`)
	assert.NotContains(t, benBody, "Ada Secret")
	assert.NotContains(t, benBody, `data-leg-link="pass_catch_stack"`)
	assert.NotContains(t, benBody, `data-note-chip="one_game_pile"`)
}
