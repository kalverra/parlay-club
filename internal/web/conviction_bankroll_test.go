package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestWagerBankrollSuggestionUsesConviction(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       500,
	})

	rec := postForm(t, fixture.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	getWager := func() string {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/wagers/me", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return html.UnescapeString(rec.Body.String())
	}

	baseline := getWager()
	assert.Contains(t, baseline, `Suggested: $4.50 · 0.45u`)
	assert.Contains(t, baseline, `data-conviction-rated="0"`)
	assert.NotContains(t, baseline, `nudged for your read`)
	assert.NotContains(t, baseline, `Vibes pick`)

	reasoningPath := fmt.Sprintf("/legs/%d/reasoning", leg.ID)
	saved := putForm(t, fixture.handler, reasoningPath, url.Values{
		"conviction_tier": {slips.ConvictionCustom},
		"est_hit_pct":     {"99"},
	})
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())

	nudged := getWager()
	assert.Contains(t, nudged, `Suggested: $6 · market $4.50, nudged for your read`)
	assert.Contains(t, nudged, `Use $6`)
	assert.Contains(t, nudged, `data-conviction-rated="1"`)
	assert.Contains(t, nudged, `data-conviction-player-prob="`)

	cleared := putForm(t, fixture.handler, reasoningPath, url.Values{"action": {"clear"}})
	require.Equal(t, http.StatusOK, cleared.Code, cleared.Body.String())
	assert.Equal(t, baseline, getWager(), "clearing reasoning restores the unrated suggestion")

	vibes := putForm(t, fixture.handler, reasoningPath, url.Values{
		"conviction_tier": {slips.ConvictionVibes},
	})
	require.Equal(t, http.StatusOK, vibes.Code, vibes.Body.String())
	trimmed := getWager()
	assert.Contains(t, trimmed, `Suggested: $3.50 · 0.35u`)
	assert.Contains(t, trimmed, `Vibes pick — kept light at $3.50 (market-scaled $4.50).`)
	assert.Contains(t, trimmed, `data-conviction-vibes="1"`)
	assert.NotContains(t, trimmed, `nudged for your read`)
}

func TestCoOpWagerSuggestionIgnoresTeammateConviction(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	addGameOdds(t, fixture.store, game.ID)

	sam, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), sam.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))

	addStoredLeg(t, fixture, db.Leg{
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

	rec := postForm(t, fixture.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	getWager := func() string {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/wagers/me", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return rec.Body.String()
	}

	baseline := getWager()
	_, err = fixture.store.UpdateLegReasoning(t.Context(), samLeg.ID, db.LegReasoning{
		ConvictionTier: slips.ConvictionCustom,
		EstHitPct:      new(1),
		VegasHitPct:    new(50),
	})
	require.NoError(t, err)
	assert.Equal(t, baseline, getWager(),
		"a teammate's custom estimate must not bend the viewer's suggestion")

	_, err = fixture.store.UpdateLegReasoning(t.Context(), samLeg.ID, db.LegReasoning{
		ConvictionTier: slips.ConvictionVibes,
	})
	require.NoError(t, err)
	assert.Equal(t, baseline, getWager(),
		"a teammate's Pure vibes pick must not trim the viewer's suggestion")
}

func TestTrayBankrollSuggestionUsesConvictionAndHorizonTrim(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	leg := addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       264,
	})
	rec := postForm(t, fixture.handler, "/bankroll/entries", url.Values{
		"kind":   {"deposit"},
		"amount": {"200"},
		"note":   {"Opening balance"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	getTray := func() string {
		rec := httptest.NewRecorder()
		fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/tray", fixture.slip.ID), nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return html.UnescapeString(rec.Body.String())
	}

	baseline := getTray()
	assert.Contains(t, baseline, `Suggested: $6`)
	assert.Contains(t, baseline, `title="Suggested: $6 · 0.6u"`)
	assert.NotContains(t, baseline, `Vibes pick`)

	reasoningPath := fmt.Sprintf("/legs/%d/reasoning", leg.ID)
	vibes := putForm(t, fixture.handler, reasoningPath, url.Values{
		"conviction_tier": {slips.ConvictionVibes},
	})
	require.Equal(t, http.StatusOK, vibes.Code, vibes.Body.String())
	trimmed := getTray()
	assert.Contains(t, trimmed, `Suggested: $4.50`)
	assert.Contains(t, trimmed, `title="Suggested: $4.50 · 0.45u"`)
	assert.Contains(t, trimmed, `data-tray-suggestion-note`)
	assert.Contains(t, trimmed, `Vibes pick — kept light at $4.50 (market-scaled $6).`)

	rec = putForm(t, fixture.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"horizon"},
		"base_unit_pct":  {"5"},
		"horizon_period": {"week"},
		"bets_per_week":  {"2"},
		"limit_period":   {"none"},
		"limit_kind":     {"spend"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	horizonVibes := getTray()
	assert.Contains(t, horizonVibes, `Suggested: $75`)
	assert.Contains(t, horizonVibes, `title="Suggested: $75/bet · $200/wk to last 1 wk"`)
	assert.Contains(t, horizonVibes, `Vibes pick — kept light at $75 (market-scaled $100).`)

	custom := putForm(t, fixture.handler, reasoningPath, url.Values{
		"conviction_tier": {slips.ConvictionCustom},
		"est_hit_pct":     {"99"},
	})
	require.Equal(t, http.StatusOK, custom.Code, custom.Body.String())
	horizonRated := getTray()
	assert.Contains(t, horizonRated, `Suggested: $100`)
	assert.Contains(t, horizonRated, `title="Suggested: $100/bet · $200/wk to last 1 wk"`)
	assert.NotContains(t, horizonRated, `Vibes pick`)
	assert.NotContains(t, horizonRated, `nudged for your read`)

	rec = putForm(t, fixture.handler, "/bankroll/settings", url.Values{
		"sizing_mode":    {"kelly"},
		"base_unit_pct":  {"5"},
		"horizon_period": {"week"},
		"bets_per_week":  {"2"},
		"limit_period":   {"none"},
		"limit_kind":     {"spend"},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, getTray(), `title="Suggested: $8 · market $6, nudged for your read"`)
}
