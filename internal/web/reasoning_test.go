package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func getPath(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	handler.ServeHTTP(rec, req)
	return rec
}

func TestLegReasoningSheetSavesAndShowsOnSlipAndTray(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -110,
	})
	sheetPath := fmt.Sprintf("/legs/%d/reasoning", leg.ID)

	sheet := getPath(t, fixture.handler, sheetPath)
	require.Equal(t, http.StatusOK, sheet.Code, sheet.Body.String())
	sheetBody := html.UnescapeString(sheet.Body.String())
	for _, want := range []string{
		`tabindex="-1" data-modal-focus>BUF ML</h2>`,
		"One-line take",
		`maxlength="140"`,
		"data-reasoning-take-count",
		"Your read",
		"Vegas Hit chance:",
		"Vibes",
		"-5%",
		"+5%",
		"+10%",
		"Custom",
		"Why?",
		"data-reasoning-tag-count",
		"Biggest risk?",
		"Save",
	} {
		assert.Contains(t, sheetBody, want)
	}
	assert.NotContains(t, sheetBody, `name="action"`, "empty take hides Clear button")
	assert.NotContains(
		t,
		sheetBody,
		`value="vibes" class="sr-only" data-reasoning-tag`,
		"Why? omits duplicate Vibes tag",
	)
	assert.Contains(t, sheetBody, fmt.Sprintf(`hx-put="/legs/%d/reasoning"`, leg.ID))

	saved := putForm(t, fixture.handler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionStrong},
		"reason_tags":     {slips.ReasonMatchup, slips.ReasonInjury},
		"risk_tag":        {slips.RiskBlowout},
		"take":            {"Trust the matchup."},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	assert.Equal(t, "slip-updated, tray-updated", saved.Header().Get("Hx-Trigger"))

	stored, err := fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.EstHitPct)
	require.NotNil(t, stored.VegasHitPct)
	assert.Equal(t, slips.ConvictionStrong, stored.ConvictionTier)
	assert.Equal(t, *stored.VegasHitPct+10, *stored.EstHitPct)
	assert.Equal(t, "matchup,injury", stored.ReasonTags)
	assert.Equal(t, slips.RiskBlowout, stored.RiskTag)
	assert.Equal(t, "Trust the matchup.", stored.Take)

	panel := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panel.Code, panel.Body.String())
	panelBody := html.UnescapeString(panel.Body.String())
	for _, want := range []string{
		fmt.Sprintf("You: %d%%", *stored.EstHitPct),
		"+10 pts vs Vegas",
		"Matchup",
		"Injury",
		"Risk: Blowout",
		"Trust the matchup.",
		"Edit take",
		fmt.Sprintf(`hx-get="/legs/%d/reasoning"`, leg.ID),
		"data-compounding-player-estimate",
		"Your estimates:",
		" vs. Vegas ",
	} {
		assert.Contains(t, panelBody, want)
	}

	tray := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID))
	require.Equal(t, http.StatusOK, tray.Code, tray.Body.String())
	trayBody := html.UnescapeString(tray.Body.String())
	for _, want := range []string{
		fmt.Sprintf("You: %d%%", *stored.EstHitPct),
		"Risk: Blowout",
		"Trust the matchup.",
		"Edit take",
		fmt.Sprintf(`hx-get="/legs/%d/reasoning?from=tray"`, leg.ID),
	} {
		assert.Contains(t, trayBody, want)
	}

	cleared := putForm(t, fixture.handler, sheetPath, url.Values{"action": {"clear"}})
	require.Equal(t, http.StatusOK, cleared.Code, cleared.Body.String())
	stored, err = fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, db.LegReasoning{}, stored.Reasoning())
}

func TestLegReasoningSheetEditsOnPreKickoffLockedSlip(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	locked := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/finalize", fixture.slip.ID), url.Values{})
	require.Equal(t, http.StatusOK, locked.Code, locked.Body.String())

	sheetPath := fmt.Sprintf("/legs/%d/reasoning", leg.ID)
	sheet := getPath(t, fixture.handler, sheetPath)
	require.Equal(t, http.StatusOK, sheet.Code, sheet.Body.String())

	saved := putForm(t, fixture.handler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionVibes},
		"take":            {"Locked but still taking notes."},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())

	panel := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panel.Code, panel.Body.String())
	panelBody := html.UnescapeString(panel.Body.String())
	assert.Contains(t, panelBody, "Vibes")
	assert.Contains(t, panelBody, "Locked but still taking notes.")
	assert.Contains(t, panelBody, "Edit take")
	assert.Contains(t, panelBody, fmt.Sprintf(`hx-get="/legs/%d/reasoning"`, leg.ID))
}

func TestLegReasoningBelowVegasWarningAndDrop(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	sheetPath := fmt.Sprintf("/legs/%d/reasoning", leg.ID)

	saved := putForm(t, fixture.handler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionLess},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	stored, err := fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.EstHitPct)
	require.NotNil(t, stored.VegasHitPct)
	warning := fmt.Sprintf(
		"Heads up: you give this %d%%. Vegas says %d%%. You're betting against yourself.",
		*stored.EstHitPct,
		*stored.VegasHitPct,
	)

	sheet := getPath(t, fixture.handler, sheetPath)
	require.Equal(t, http.StatusOK, sheet.Code, sheet.Body.String())
	sheetBody := html.UnescapeString(sheet.Body.String())
	assert.Contains(t, sheetBody, warning)
	assert.Contains(t, sheetBody, "Drop this leg")
	assert.Contains(t, sheetBody, fmt.Sprintf(`hx-delete="/legs/%d"`, leg.ID))

	panel := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panel.Code, panel.Body.String())
	assert.NotContains(t, html.UnescapeString(panel.Body.String()), "betting against yourself",
		"the heads-up stays in the owner's sheet")

	same := putForm(t, fixture.handler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionSame},
	})
	require.Equal(t, http.StatusOK, same.Code, same.Body.String())
	sameSheet := getPath(t, fixture.handler, sheetPath)
	require.Equal(t, http.StatusOK, sameSheet.Code, sameSheet.Body.String())
	sameBody := html.UnescapeString(sameSheet.Body.String())
	assert.NotContains(t, sameBody, warning)
	warnStart := strings.Index(sameBody, `data-reasoning-warning`)
	require.Positive(t, warnStart)
	warnDivStart := strings.LastIndex(sameBody[:warnStart], "<div")
	require.NotEqual(t, -1, warnDivStart)
	warnDivEnd := strings.Index(sameBody[warnDivStart:], "</div>")
	require.Positive(t, warnDivEnd)
	warnBlock := sameBody[warnDivStart : warnDivStart+warnDivEnd]
	assert.Contains(t, warnBlock, `hidden`, "warning container starts hidden when estimate matches Vegas")
	assert.Contains(t, warnBlock, "Drop this leg", "drop button stays inside warning container so it toggles with it")

	lessAgain := putForm(t, fixture.handler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionLess},
	})
	require.Equal(t, http.StatusOK, lessAgain.Code, lessAgain.Body.String())
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	lockedSheet := getPath(t, fixture.handler, sheetPath)
	require.Equal(t, http.StatusOK, lockedSheet.Code, lockedSheet.Body.String())
	lockedBody := html.UnescapeString(lockedSheet.Body.String())
	assert.Contains(t, lockedBody, warning)
	assert.NotContains(t, lockedBody, "Drop this leg", "a locked slip cannot drop the leg")
}

func TestLegReasoningCustomBelowVegasWarnsAndClampsLowAnchor(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "OTHER",
		Selection:  "Long shot",
		Odds:       3300,
	})
	sheetPath := fmt.Sprintf("/legs/%d/reasoning", leg.ID)

	custom := putForm(t, fixture.handler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionCustom},
		"est_hit_pct":     {"2"},
		"reason_tags":     {slips.ReasonVolume},
		"take":            {"Just a hunch."},
	})
	require.Equal(t, http.StatusOK, custom.Code, custom.Body.String())
	sheet := getPath(t, fixture.handler, sheetPath)
	require.Equal(t, http.StatusOK, sheet.Code, sheet.Body.String())
	sheetBody := html.UnescapeString(sheet.Body.String())
	assert.Contains(t, sheetBody, "Implied from the price: 3%")
	assert.NotContains(t, sheetBody, "Vegas Hit chance:")
	assert.Contains(t, sheetBody, "betting against yourself")

	less := putForm(t, fixture.handler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionLess},
	})
	require.Equal(t, http.StatusOK, less.Code, less.Body.String())
	stored, err := fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.EstHitPct)
	require.NotNil(t, stored.VegasHitPct)
	assert.Equal(t, 3, *stored.VegasHitPct)
	assert.Equal(t, 1, *stored.EstHitPct, "Less likely floors at 1%")
	reopened := getPath(t, fixture.handler, sheetPath)
	require.Equal(t, http.StatusOK, reopened.Code, reopened.Body.String())
	assert.Contains(t, html.UnescapeString(reopened.Body.String()), "Less -5% (1%)")
}

func TestLegReasoningWarningIsOwnerOnly(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	sam, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), sam.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))

	saved := putForm(t, fixture.handler, fmt.Sprintf("/legs/%d/reasoning", leg.ID), url.Values{
		"conviction_tier": {slips.ConvictionLess},
		"reason_tags":     {slips.ReasonMatchup},
		"take":            {"Trust the matchup."},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	stored, err := fixture.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.EstHitPct)

	fixture.as(sam)
	opponentSheet := getPath(t, fixture.handler, fmt.Sprintf("/legs/%d/reasoning", leg.ID))
	assert.Equal(t, http.StatusNotFound, opponentSheet.Code)
	assert.NotContains(t, opponentSheet.Body.String(), "betting against yourself")
	assert.NotContains(t, opponentSheet.Body.String(), "Trust the matchup.")

	panel := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panel.Code, panel.Body.String())
	panelBody := html.UnescapeString(panel.Body.String())
	assert.Contains(t, panelBody, fmt.Sprintf("Ada: %d%%", *stored.EstHitPct))
	assert.NotContains(t, panelBody, "betting against yourself")
}

func TestVersusHiddenLegReasoningIsNotFoundAndShareOmitsIt(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	slip := f.createVersusSlip(t, 1)
	const secretTake = "Secret tuna take"
	leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     &f.game1.ID,
		MarketType: "MONEYLINE",
		Team:       new("BUF"),
		Selection:  "Ada Secret Pick",
		Odds:       -110,
	})
	require.NoError(t, err)

	sheetPath := fmt.Sprintf("/legs/%d/reasoning", leg.ID)
	adaHandler := f.handlerAs(f.ada)
	saved := putForm(t, adaHandler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionStrong},
		"reason_tags":     {slips.ReasonMatchup},
		"risk_tag":        {slips.RiskScript},
		"take":            {secretTake},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())

	benHandler := f.handlerAs(f.ben)
	opponentSheet := getPath(t, benHandler, sheetPath)
	assert.Equal(t, http.StatusNotFound, opponentSheet.Code)
	assert.NotContains(t, opponentSheet.Body.String(), secretTake)

	opponentSave := putForm(t, benHandler, sheetPath, url.Values{
		"conviction_tier": {slips.ConvictionSame},
		"take":            {"Ben overwrote it"},
	})
	assert.Equal(t, http.StatusNotFound, opponentSave.Code)
	stored, err := f.store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, secretTake, stored.Take, "an opponent cannot overwrite the take")

	for _, path := range []string{
		fmt.Sprintf("/slips/%d/panel", slip.ID),
		fmt.Sprintf("/slips/%d/tray", slip.ID),
		fmt.Sprintf("/slips/%d/pick", slip.ID),
	} {
		rec := getPath(t, benHandler, path)
		require.Equal(t, http.StatusOK, rec.Code, path)
		assert.NotContains(t, html.UnescapeString(rec.Body.String()), secretTake,
			"hidden opponent reasoning leaked on %s", path)
	}

	// Once the slip reveals, the take is part of the club's slip view.
	f.now = f.game1.Kickoff.Add(time.Minute)
	revealed := getPath(t, benHandler, fmt.Sprintf("/slips/%d/panel", slip.ID))
	require.Equal(t, http.StatusOK, revealed.Code, revealed.Body.String())
	revealedBody := html.UnescapeString(revealed.Body.String())
	assert.Contains(t, revealedBody, "Ada Secret Pick")
	assert.Contains(t, revealedBody, secretTake)

	// Public share cards stay uncluttered and omit player reasoning.
	token, err := f.store.EnsureSlipShareToken(t.Context(), slip.ID)
	require.NoError(t, err)
	shareMux := http.NewServeMux()
	shareMux.Handle("GET /s/{token}", webui.NewShareHandler(webui.Dependencies{
		Logger:   zerolog.Nop(),
		Renderer: f.renderer,
		Store:    f.store,
		Now:      func() time.Time { return f.now },
	}))
	share := getPath(t, shareMux, "/s/"+token)
	require.Equal(t, http.StatusOK, share.Code, share.Body.String())
	shareBody := html.UnescapeString(share.Body.String())
	assert.Contains(t, shareBody, "Ada Secret Pick")
	assert.NotContains(t, shareBody, secretTake)
	assert.NotContains(t, shareBody, "data-leg-reasoning")
	assert.NotContains(t, shareBody, "data-compounding-player-estimate")
	assert.NotContains(t, shareBody, "Ada: ", "share card omits player estimates")
}

func TestCoOpPanelPlayerEstimateCountsOnlyViewerLegs(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	sam, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), sam.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))

	adaLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -110,
	})
	samLeg := addStoredLeg(t, fixture, db.Leg{
		UserID:     sam.ID,
		GameID:     &game.ID,
		MarketType: "TOTAL",
		Selection:  "Over 47.5",
		Side:       new("OVER"),
		Odds:       -110,
	})

	_, err = fixture.store.UpdateLegReasoning(t.Context(), adaLeg.ID, db.LegReasoning{
		ConvictionTier: slips.ConvictionCustom,
		EstHitPct:      new(99),
		VegasHitPct:    new(50),
	})
	require.NoError(t, err)
	_, err = fixture.store.UpdateLegReasoning(t.Context(), samLeg.ID, db.LegReasoning{
		ConvictionTier: slips.ConvictionCustom,
		EstHitPct:      new(1),
		VegasHitPct:    new(50),
	})
	require.NoError(t, err)

	oddsRows, err := fixture.store.OddsForGames(t.Context(), []string{game.ID})
	require.NoError(t, err)
	resolver := analyzer.NewFairProbResolver(oddsRows)
	adaMarket := resolver.HitChance(adaLeg).Prob
	samMarket := resolver.HitChance(samLeg).Prob
	wantPlayer := 0.99 * samMarket
	wantVegas := adaMarket * samMarket
	wantLine := fmt.Sprintf(
		"Your estimates: %s vs. Vegas %s",
		parlay.FormatChance(wantPlayer),
		parlay.FormatChance(wantVegas),
	)

	panel := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panel.Code, panel.Body.String())
	panelBody := html.UnescapeString(panel.Body.String())
	assert.Contains(t, panelBody, "Sam: 1%")
	assert.Contains(t, panelBody, wantLine)
}

func TestSlipPanelMarksAddTakeForOwnPreKickoffLeg(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	panel := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panel.Code, panel.Body.String())
	body := html.UnescapeString(panel.Body.String())
	assert.Contains(t, body, "Add take")
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/legs/%d/reasoning"`, leg.ID))
}

func TestLegReasoningSheetDefaultsToVibesAndSupportsSaveNextAndCompactSignals(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)
	leg1 := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -110,
	})
	leg2 := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     &game.ID,
		MarketType: "TOTAL",
		Selection:  "Over 47.5",
		Side:       new("OVER"),
		Odds:       -110,
	})

	sheet1 := getPath(t, fixture.handler, fmt.Sprintf("/legs/%d/reasoning", leg1.ID))
	require.Equal(t, http.StatusOK, sheet1.Code, sheet1.Body.String())
	body1 := html.UnescapeString(sheet1.Body.String())
	assert.Contains(t, body1, `data-reasoning-tier="vibes"`)
	assert.Contains(t, body1, fmt.Sprintf(`data-reasoning-next-url="/legs/%d/reasoning"`, leg2.ID))
	assert.Contains(t, body1, "Save & next")
	assert.Contains(t, body1, "data-reasoning-ticket-prob=")
	assert.Contains(t, body1, "data-reasoning-leg-prob=")

	// Save a below-Vegas read on leg1 without prose take: negative delta shows on card,
	// Clear now appears in sheet, and collapsed locked row shows compact signal instead of "Take added".
	saved := putForm(t, fixture.handler, fmt.Sprintf("/legs/%d/reasoning", leg1.ID), url.Values{
		"conviction_tier": {slips.ConvictionLess},
		"reason_tags":     {slips.ReasonMatchup},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())

	sheet1After := getPath(t, fixture.handler, fmt.Sprintf("/legs/%d/reasoning", leg1.ID))
	require.Equal(t, http.StatusOK, sheet1After.Code, sheet1After.Body.String())
	assert.Contains(t, html.UnescapeString(sheet1After.Body.String()), `value="clear"`)

	panelOpen := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panelOpen.Code, panelOpen.Body.String())
	assert.Contains(t, html.UnescapeString(panelOpen.Body.String()), "-5 pts vs Vegas")

	locked := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/finalize", fixture.slip.ID), url.Values{})
	require.Equal(t, http.StatusOK, locked.Code, locked.Body.String())

	panelLocked := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panelLocked.Code, panelLocked.Body.String())
	lockedBody := html.UnescapeString(panelLocked.Body.String())
	assert.NotContains(t, lockedBody, "Take added")
	assert.Contains(t, lockedBody, "Matchup")
}

func TestSlipPitchSavesAndRendersOnPanelAndShare(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 1)
	pitchPath := fmt.Sprintf("/slips/%d/pitch", fixture.slip.ID)

	tooLong := putForm(t, fixture.handler, pitchPath, url.Values{
		"pitch": {strings.Repeat("a", slips.MaxReasoningTakeRunes+1)},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, tooLong.Code)

	saved := putForm(t, fixture.handler, pitchPath, url.Values{
		"pitch": {"  All-dome shootout stack.  "},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	assert.Equal(t, "slip-updated", saved.Header().Get("Hx-Trigger"))

	panel := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID))
	require.Equal(t, http.StatusOK, panel.Code, panel.Body.String())
	assert.Contains(t, html.UnescapeString(panel.Body.String()), "All-dome shootout stack.")

	share := getPath(t, fixture.handler, fmt.Sprintf("/slips/%d/share-card", fixture.slip.ID))
	require.Equal(t, http.StatusOK, share.Code, share.Body.String())
	assert.Contains(t, html.UnescapeString(share.Body.String()), "All-dome shootout stack.")
}
