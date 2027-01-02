package web_test

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

var (
	starterCardRe   = regexp.MustCompile(`(?s)<article[^>]*data-quick-pick="([^"]*)"[^>]*>(.*?)</article>`)
	starterChanceRe = regexp.MustCompile(`aria-label="(\d+)%`)
)

func assertStarterCardsIncludeSlipChance(t *testing.T, body string) {
	t.Helper()
	cards := starterCardRe.FindAllStringSubmatch(body, -1)
	require.NotEmpty(t, cards, "Quick Pick cards render")
	for _, card := range cards {
		chances := starterChanceRe.FindAllStringSubmatch(card[2], -1)
		require.GreaterOrEqual(t, len(chances), 3,
			"card %s shows a combined chance and at least two leg chances", card[1])
		combined, err := strconv.Atoi(chances[0][1])
		require.NoError(t, err)
		ownProb := 1.0
		for _, chance := range chances[1:] {
			pct, err := strconv.Atoi(chance[1])
			require.NoError(t, err)
			ownProb *= float64(pct) / 100
		}
		ownPct := int(math.Round(ownProb * 100))
		assert.Less(t, combined, ownPct,
			"card %s combined chance must include visible slip legs beyond the suggested legs", card[1])
	}
}

func seedStarterHubLineOdds(t *testing.T, fixture *slipFixture, game db.Game) {
	t.Helper()

	now := time.Now().UTC()
	row := func(book, market, team, side string, line *float64, price int) db.Odds {
		return db.Odds{
			GameID:     game.ID,
			Book:       book,
			MarketType: market,
			Team:       team,
			Side:       side,
			Line:       line,
			Price:      price,
			FetchedAt:  now,
		}
	}
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		row("pinnacle", "SPREAD", game.HomeTeam, "TEAM", new(-3.0), -110),
		row("pinnacle", "SPREAD", game.AwayTeam, "TEAM", new(3.0), -110),
		row("pinnacle", "TOTAL", "", "OVER", new(47.5), -110),
		row("pinnacle", "TOTAL", "", "UNDER", new(47.5), -110),
		row("pinnacle", "ML", game.HomeTeam, "TEAM", nil, -150),
		row("pinnacle", "ML", game.AwayTeam, "TEAM", nil, 130),
		row("draftkings", "SPREAD", game.HomeTeam, "TEAM", new(-3.0), -105),
		row("draftkings", "SPREAD", game.AwayTeam, "TEAM", new(3.0), -115),
		row("draftkings", "TOTAL", "", "OVER", new(47.5), -108),
		row("draftkings", "TOTAL", "", "UNDER", new(47.5), -112),
		row("draftkings", "ML", game.HomeTeam, "TEAM", nil, -145),
		row("draftkings", "ML", game.AwayTeam, "TEAM", nil, 125),
		row("fanduel", "SPREAD", game.HomeTeam, "TEAM", new(-2.5), -112),
		row("fanduel", "SPREAD", game.AwayTeam, "TEAM", new(2.5), -108),
		row("fanduel", "TOTAL", "", "OVER", new(48.5), -110),
		row("fanduel", "TOTAL", "", "UNDER", new(48.5), -110),
		row("fanduel", "ML", game.HomeTeam, "TEAM", nil, -155),
		row("fanduel", "ML", game.AwayTeam, "TEAM", nil, 135),
	})
	require.NoError(t, err)
}

func starterBatchForms(body string, slipID int64) []url.Values {
	path := fmt.Sprintf("/slips/%d/legs/batch", slipID)
	var forms []url.Values
	for _, match := range formBlockRe.FindAllStringSubmatch(body, -1) {
		attrs := htmlAttrs(match[1])
		if attrs["hx-post"] != path {
			continue
		}
		values := url.Values{}
		addInputs(values, match[2])
		forms = append(forms, values)
	}
	return forms
}

func starterBatchLegCount(values url.Values) int {
	seen := make(map[string]bool)
	for key := range values {
		if !strings.HasPrefix(key, "legs[") {
			continue
		}
		rest := key[len("legs["):]
		end := strings.IndexByte(rest, ']')
		if end <= 0 {
			continue
		}
		seen[rest[:end]] = true
	}
	return len(seen)
}

func starterBatchLegOdds(values url.Values) []string {
	var odds []string
	for key, vals := range values {
		if strings.HasPrefix(key, "legs[") && strings.HasSuffix(key, "[odds]") {
			odds = append(odds, vals...)
		}
	}
	return odds
}

func TestSlipHubEmptyStarterBasesLoadAndSwitchToBestFits(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 4)
	kickoff := gameKickoff()
	game1 := addGame(t, fixture, kickoff)
	game2 := addSecondGameAt(
		t, fixture, "401772002", "KC", "DEN", "Kansas City Chiefs", "Denver Broncos", kickoff.Add(time.Hour),
	)
	game3 := addSecondGameAt(
		t, fixture, "401772003", "PHI", "DAL", "Philadelphia Eagles", "Dallas Cowboys", kickoff.Add(2*time.Hour),
	)
	for _, game := range []db.Game{game1, game2, game3} {
		seedStarterHubLineOdds(t, fixture, game)
	}

	highlightsPath := fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID)
	getHighlights := func() string {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, highlightsPath, nil)
		fixture.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return rec.Body.String()
	}

	body := getHighlights()
	assert.Contains(t, body, "data-quick-picks")
	assert.Contains(t, body, "Quick Picks")
	assert.Contains(t, body, "data-quick-pick")
	assert.Contains(t, body, "data-quick-pick-leg")
	assert.Contains(t, body, "data-book-cut-short")
	assert.Contains(t, body, "Cut ")
	assert.NotContains(t, body, "data-parlay-grade")
	assert.NotContains(t, body, "data-book-cut-receipt")
	assert.Contains(t, body, "data-price-chance")
	assert.Contains(t, body, "data-quick-pick-profit-preview")
	assert.Contains(t, body, "$10 profits $")
	assert.Contains(t, body, "+ Add")
	assert.Contains(t, body, `data-track="quick-pick-add"`)
	assert.NotContains(t, body, "data-legs-toggle")
	assert.NotContains(t, body, `aria-label="Target legs"`)
	assert.NotContains(t, body, "data-risk-active")

	forms := starterBatchForms(body, fixture.slip.ID)
	require.NotEmpty(t, forms, "shelf cards should submit batch-add forms")
	first := forms[0]
	added := starterBatchLegCount(first)
	require.GreaterOrEqual(t, added, 2)
	require.LessOrEqual(t, added, 3)

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	assert.Equal(t, "slip-updated", submitted.Header().Get("Hx-Trigger"))

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	require.Len(t, legs, added, "+ Add adds exactly the Quick Pick legs to open slots")

	after := getHighlights()
	assert.Contains(t, after, "Best fits for this slip")
	assert.NotContains(t, after, "data-quick-picks")
}

func TestSlipHubCoOpStarterBasesRespectTeammateLegsAndOpenSlots(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	kickoff := gameKickoff()
	game1 := addGame(t, fixture, kickoff)
	game2 := addSecondGameAt(
		t, fixture, "401772002", "KC", "DEN", "Kansas City Chiefs", "Denver Broncos", kickoff.Add(time.Hour),
	)
	seedStarterHubLineOdds(t, fixture, game1)
	seedStarterHubLineOdds(t, fixture, game2)
	seedAGradeBoardForHubTest(t, fixture, game1)

	teammate, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "",
	)
	require.NoError(t, err)
	_, err = fixture.store.JoinByToken(t.Context(), teammate.ID, fixture.group.InviteToken)
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, teammate.ID))

	teammateLeg, err := fixture.store.CreateLeg(t.Context(), db.Leg{
		SlipID:     fixture.slip.ID,
		UserID:     teammate.ID,
		GameID:     new(game1.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerID:   new("p-allen"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -105,
		Selection:  "Josh Allen Over 245.5 Pass Yds",
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-quick-picks")
	assert.NotContains(t, body, "Best fits for this slip", "an empty viewer still starts from Quick Picks")
	assert.NotContains(t, body, `value="PASS_YDS"`, "teammate leg never appears in a viewer base")
	assertStarterCardsIncludeSlipChance(t, body)

	forms := starterBatchForms(body, fixture.slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.LessOrEqual(t, starterBatchLegCount(values), 2, "Co-Op remaining slots cap base length")
	}
	assert.NotContains(t, body, `name="legs[2]`)

	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID))
	added := starterBatchLegCount(form.values)
	submitted := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())

	legs, err := fixture.store.LegsForSlip(t.Context(), fixture.slip.ID)
	require.NoError(t, err)
	var teammateLegs, viewerLegs int
	for _, leg := range legs {
		switch leg.UserID {
		case teammate.ID:
			teammateLegs++
			assert.Equal(t, teammateLeg.ID, leg.ID)
		case fixture.user.ID:
			viewerLegs++
		}
	}
	assert.Equal(t, 1, teammateLegs, "teammate picks are never overwritten or removed")
	assert.Equal(t, added, viewerLegs, "+ Add fills only the viewer's own open slots")
}

func TestSlipHubGameDetailFullSlateBoostUsesLegacyHighlights(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedStarterHubLineOdds(t, fixture, game)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf(
			"/slips/%d/highlights?game=%s&bb=draftkings&bp=25&bt=sgp_plus&bl=3&bo=300",
			fixture.slip.ID,
			url.QueryEscape(game.ID),
		),
		nil,
	)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.NotContains(t, body, "data-quick-picks")
	assert.Contains(t, body, "data-highlights-wrap")
	assert.Contains(t, body, "Cleanest builds in this game")
}

func TestVersusHubStarterBasesPerLegBoundsAndPrivacy(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"Coin-Flip Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.ada.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(40),
				MaxPct:     new(60),
			},
		},
	)
	require.NoError(t, err)
	require.NoError(t, f.svc.AddMember(t.Context(), f.ben.ID, slip.ID, f.ben.ID))
	_, err = f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Side:       new("SPREAD"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	handler := f.handlerAs(f.ben)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/highlights", slip.ID),
		nil,
	)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-quick-picks")
	assert.Contains(t, body, "+ Add")
	assert.NotContains(t, body, "Ada", "opponent name never leaks before reveal")
	assert.NotContains(t, body, "Best fits for this slip", "opponent leg must not trigger fit ranking")
	assert.NotContains(t, body, `value="-350"`)
	assert.NotContains(t, body, `value="300"`)

	forms := starterBatchForms(body, slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.Equal(t, 2, starterBatchLegCount(values))
		for _, odds := range starterBatchLegOdds(values) {
			assert.Equal(t, "-110", odds, "only 40-60%% per-leg picks qualify")
		}
	}
	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", slip.ID))
	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	legs, err := f.store.LegsForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	var benLegs int
	for _, leg := range legs {
		if leg.UserID == f.ben.ID {
			benLegs++
		}
	}
	assert.Equal(t, 2, benLegs, "a rule-compliant Quick Pick adds into the viewer's Versus entry")
}

func TestVersusHubStarterBasesTicketBounds(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"Longshot Shootout",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.ada.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRuleTicket,
				MinPct:     new(25),
				MaxPct:     new(30),
			},
		},
	)
	require.NoError(t, err)
	require.NoError(t, f.svc.AddMember(t.Context(), f.ben.ID, slip.ID, f.ben.ID))

	handler := f.handlerAs(f.ben)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/highlights", slip.ID),
		nil,
	)
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()

	assert.Contains(t, body, "data-quick-picks")
	assert.NotContains(t, body, "Ada")

	forms := starterBatchForms(body, slip.ID)
	require.NotEmpty(t, forms)
	for _, values := range forms {
		assert.Equal(t, 2, starterBatchLegCount(values))
		for _, odds := range starterBatchLegOdds(values) {
			assert.Equal(t, "-110", odds, "25-30%% tickets only fit two balanced 52%% legs")
		}
	}
	combinedRe := regexp.MustCompile(`aria-label="(\d+)%[^"]* at [^"]* combined"`)
	matches := combinedRe.FindAllStringSubmatch(body, -1)
	require.NotEmpty(t, matches, "cards show combined Hit chance")
	for _, match := range matches {
		var pct int
		_, err := fmt.Sscanf(match[1], "%d", &pct)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, pct, 25)
		assert.LessOrEqual(t, pct, 30)
	}
	form := findForm(t, body, "hx-post", fmt.Sprintf("/slips/%d/legs/batch", slip.ID))
	submitted := submitForm(t, handler, form)
	require.Equal(t, http.StatusOK, submitted.Code, submitted.Body.String())
	legs, err := f.store.LegsForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	var benLegs int
	for _, leg := range legs {
		if leg.UserID == f.ben.ID {
			benLegs++
		}
	}
	assert.Equal(t, 2, benLegs, "a ticket-rule Quick Pick adds into the viewer's Versus entry")
}

func TestHighlightsHidesLegCountBarWhenOneCoOpSlotRemains(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		legsPerCap int
		wantToggle bool
	}{
		{name: "one remaining slot hides leg count bar", legsPerCap: 2, wantToggle: false},
		{name: "two remaining slots keeps leg count bar", legsPerCap: 3, wantToggle: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := newSlipFixture(t, tc.legsPerCap)
			game := addGame(t, fixture, gameKickoff())
			seedAGradeBoardForHubTest(t, fixture, game)

			addResp := postForm(t, fixture.handler, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID), url.Values{
				"game_id":     {game.ID},
				"market_type": {"PASS_YDS"},
				"team":        {"BUF"},
				"player_name": {"Josh Allen"},
				"player_id":   {"p-allen"},
				"side":        {"OVER"},
				"line":        {"245.5"},
				"odds":        {"-105"},
			})
			require.Equal(t, http.StatusOK, addResp.Code, addResp.Body.String())

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				fmt.Sprintf("/slips/%d/highlights", fixture.slip.ID),
				nil,
			)
			fixture.handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			body := rec.Body.String()
			assert.Contains(t, body, "Best fits for this slip")
			if tc.wantToggle {
				assert.Contains(t, body, `data-legs-toggle`)
			} else {
				assert.NotContains(t, body, `data-legs-toggle`)
			}
		})
	}
}
