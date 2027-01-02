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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func fairValuePill() webui.ValuePillView {
	return webui.ValuePillView{
		Has:     true,
		Badge:   false,
		Tag:     "Fair Price",
		Slug:    "fair",
		Class:   "price-fair",
		Score:   90,
		Verdict: "No market read yet. Nothing was measured against this price.",
		Rows: []webui.ExplanationView{{
			Code:       "price_thin",
			Label:      "Price vs. market",
			Detail:     "No book has a two-way price on this one yet.",
			Impact:     0,
			ImpactText: "0",
		}},
	}
}

func testHitChance() webui.HitChanceView {
	return webui.HitChanceView{
		Has:             true,
		Percent:         "52%",
		Band:            2,
		Summary:         "About a coin flip. The payout carries the upside.",
		SourceLabel:     "Implied from the price",
		PayoutShareText: "Carries 100% of the ticket's payout.",
		PayoutMultText:  "Pays 1.91×.",
	}
}

func TestFairPriceBadgeHiddenAndFactsMoveIntoChanceReceipt(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	render := func(name string, view webui.LegReviewView) string {
		t.Helper()
		raw, renderErr := renderer.RenderPartial(name, view)
		require.NoError(t, renderErr)
		return html.UnescapeString(string(raw))
	}

	fair := testHitChance()
	fairValue := fairValuePill()
	fairReview := webui.LegReviewView{From: "/slips/7", Hit: fair, Value: fairValue}

	pill := render("leg-value-pill", fairReview)
	assert.NotContains(t, pill, "data-value-pill=", "a Fair Price leg wears no pill")
	assert.NotContains(t, pill, "data-value-receipt")
	assert.NotContains(t, pill, "Fair Price")

	live := render("leg-live-review-pills", fairReview)
	assert.NotContains(t, live, "data-leg-review", "Live has no Hit chance receipt so a fair leg shows nothing")
	assert.NotContains(t, live, "Fair Price")

	both := render("leg-review-pills", fairReview)
	assert.Contains(t, both, "data-chance-receipt")
	assert.Contains(t, both, "data-price-part", "fair facts sit inside the Hit chance receipt")
	assert.Contains(t, both, "data-value-receipt")
	assert.Regexp(t, `data-price-part>\s*<p[^>]*>\s*Price\b`, both)
	assert.Contains(t, both, `href="/docs/grading#value-grade"`, "the Price heading keeps the guide link")
	assert.Contains(t, both, fairValue.Verdict)
	assert.Contains(t, both, `data-explanation="price_thin"`)
	assert.Contains(t, both, "No book has a two-way price on this one yet.")
	assert.NotContains(t, both, "data-value-pill=")
	assert.NotContains(t, both, ">Fair Price<")

	for _, tc := range []struct {
		tag  string
		slug string
	}{
		{tag: "Good Price", slug: "good"},
		{tag: "Rip Off", slug: "rip_off"},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			t.Parallel()
			value := fairValuePill()
			value.Badge = true
			value.Tag = tc.tag
			value.Slug = tc.slug
			value.Class = "price-" + tc.slug
			review := webui.LegReviewView{From: "/slips/7", Hit: fair, Value: value}

			badge := render("leg-value-pill", review)
			assert.Contains(t, badge, `data-value-pill="`+tc.slug+`"`)
			assert.Contains(t, badge, "data-value-receipt")
			assert.Contains(t, badge, tc.tag)

			leg := render("leg-review-pills", review)
			assert.Contains(t, leg, `data-value-pill="`+tc.slug+`"`)
			assert.NotContains(t, leg, "data-price-part", "a badge leg keeps its own receipt")
			assert.Contains(t, leg, value.Verdict)
			assert.Contains(t, leg, `data-explanation="price_thin"`)

			liveBadge := render("leg-live-review-pills", review)
			assert.Contains(t, liveBadge, `data-value-pill="`+tc.slug+`"`)
			assert.Contains(t, liveBadge, tc.tag)
		})
	}

	ungraded := render("leg-review-pills", webui.LegReviewView{From: "/slips/7", Hit: fair})
	assert.Contains(t, ungraded, "data-chance-receipt")
	assert.NotContains(t, ungraded, "data-price-part", "an ungraded leg must not look checked")
	assert.NotContains(t, ungraded, "data-value-receipt")
	ungradedPill := render("leg-value-pill", webui.LegReviewView{From: "/slips/7"})
	assert.NotContains(t, ungradedPill, "data-value-pill=")
	assert.NotContains(t, ungradedPill, "data-value-receipt")
}

func TestFairPriceHiddenWhileGoodAndRipOffBadgesShowOnSlipAndTray(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game1 := addGame(t, fixture, gameKickoff())
	game2 := addSecondGameAt(
		t, fixture, "401772098", "DEN", "KC", "Denver Broncos", "Kansas City Chiefs",
		gameKickoff().Add(3*time.Hour),
	)
	now := time.Now().UTC()
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		// Tight two-way moneyline market where BUF -160 is a Good Price.
		{GameID: game1.ID, Book: "fanduel", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: game1.ID, Book: "fanduel", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 145, FetchedAt: now},
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -162,
			FetchedAt:  now,
		},
		{GameID: game1.ID, Book: "draftkings", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 144, FetchedAt: now},
		{GameID: game1.ID, Book: "betmgm", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -175, FetchedAt: now},
		{GameID: game1.ID, Book: "betmgm", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 134, FetchedAt: now},
		{GameID: game1.ID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -175, FetchedAt: now},
		{GameID: game1.ID, Book: "pinnacle", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 134, FetchedAt: now},
		// Heavy chalk is a Rip Off.
		{GameID: game2.ID, Book: "fanduel", MarketType: "ML", Team: "KC", Side: "TEAM", Price: -450, FetchedAt: now},
		{GameID: game2.ID, Book: "fanduel", MarketType: "ML", Team: "DEN", Side: "TEAM", Price: 340, FetchedAt: now},
	})
	require.NoError(t, err)

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game1.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -160,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game2.ID),
		MarketType: "ML",
		Selection:  "KC ML",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Odds:       -450,
	})
	// No spread odds were seeded for game2, so this leg is Fair Price.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game2.ID),
		MarketType: "SPREAD",
		Selection:  "KC -3",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Line:       new(-3.0),
		Odds:       -110,
	})

	panelPath := fmt.Sprintf("/slips/%d/panel", fixture.slip.ID)
	panelBody := getWebBody(t, fixture.handler, panelPath)
	assert.Contains(t, panelBody, `data-value-pill="good"`, panelPath)
	assert.Contains(t, panelBody, `data-value-pill="rip_off"`, panelPath)
	assert.NotContains(t, panelBody, `data-value-pill="fair"`, panelPath)
	assert.Equal(
		t,
		1,
		strings.Count(panelBody, "data-price-part"),
		"only the Fair Price leg moves its facts into chance",
		panelPath,
	)
	panelVisible := visibleText(panelBody)
	assert.NotContains(t, panelVisible, "Fair Price", panelPath)
	assert.Contains(t, panelVisible, "Good Price", panelPath)
	assert.Contains(t, panelVisible, "Rip Off", panelPath)
	assert.Contains(t, panelBody, "No market read yet", "the Fair Price verdict stays one tap away", panelPath)

	trayPath := fmt.Sprintf("/slips/%d/tray", fixture.slip.ID)
	trayBody := getWebBody(t, fixture.handler, trayPath)
	trayVisible := visibleText(trayBody)
	assert.NotContains(t, trayVisible, "Fair Price", trayPath)
	assert.Contains(t, trayVisible, "Good Price", trayPath)
	assert.Contains(t, trayVisible, "Rip Off", trayPath)
}

func TestFairPriceHiddenOnResearchAndMemberHistory(t *testing.T) {
	t.Parallel()

	// Research: equal book prices leave the leg Fair Price, so no badge shows
	// and the verdict and rows move into its Hit chance receipt.
	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedBetResearchPlayer(t, fixture, game)
	now := time.Now().UTC()
	row := func(book, side string) db.Odds {
		return db.Odds{
			GameID:     game.ID,
			Book:       book,
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       side,
			Line:       new(265.5),
			Price:      -110,
			FetchedAt:  now,
		}
	}
	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		row("betmgm", "OVER"), row("betmgm", "UNDER"),
		row("draftkings", "OVER"), row("draftkings", "UNDER"),
		row("fanduel", "OVER"), row("fanduel", "UNDER"),
	})
	require.NoError(t, err)
	handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
	betURL := "/build/bet?" + url.Values{
		"game_id":   {game.ID},
		"market":    {"PASS_YDS"},
		"side":      {"OVER"},
		"team":      {"BUF"},
		"player_id": {"3918298"},
		"from":      {"/build?cat=passing"},
	}.Encode()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, betURL, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Josh Allen Over 265.5 Pass Yds")
	assert.Contains(t, body, "data-chance-receipt")
	assert.Contains(t, body, "data-price-part")
	assert.NotContains(t, body, `data-value-pill="fair"`)
	assert.NotContains(t, body, ">Fair Price<")

	// Record Book member history: a fair leg's Price tag stays out of the row.
	historyFixture := newSlipFixture(t, 2)
	seedReplayTagSlip(t, historyFixture)
	history := getRecordPart(
		t, historyFixture,
		fmt.Sprintf("/record/members/%d/parts/history?season=2025", historyFixture.user.ID),
	)
	require.Equal(t, http.StatusOK, history.Code, history.Body.String())
	historyBody := html.UnescapeString(history.Body.String())
	assert.Contains(t, historyBody, "BUF ML 1")
	assert.NotContains(t, historyBody, ">Fair Price<")

	// Member history partial keeps Good Price and Rip Off while hiding Fair.
	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	bet := func(selection, grade, class string, badge bool) webui.RecordMemberBetView {
		return webui.RecordMemberBetView{
			WeekLabel:       "Week 1",
			SlipName:        "Slip",
			SlipResult:      "WON",
			SlipResultClass: "result-won",
			Selection:       selection,
			Grade:           grade,
			GradeClass:      class,
			GradeBadge:      badge,
			Result:          "WON",
			ResultClass:     "result-won",
		}
	}
	raw, err := renderer.RenderPartial("record-member-history-coop", webui.RecordMemberPage{
		Bets: []webui.RecordMemberBetView{
			bet("Good pick", "Good Price", "price-good", true),
			bet("Rip pick", "Rip Off", "price-rip-off", true),
			bet("Fair pick", "Fair Price", "price-fair", false),
		},
	})
	require.NoError(t, err)
	memberBody := html.UnescapeString(string(raw))
	assert.Contains(t, memberBody, ">Good Price<")
	assert.Contains(t, memberBody, ">Rip Off<")
	assert.NotContains(t, memberBody, ">Fair Price<")
}

func TestFeaturedCardsNeverBadgeFairPrice(t *testing.T) {
	t.Parallel()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)
	goodValue := fairValuePill()
	goodValue.Badge = true
	goodValue.Tag = "Good Price"
	goodValue.Slug = "good"
	goodValue.Class = "price-good"
	raw, err := renderer.RenderPartial("featured-shelf", webui.FeaturedShelfView{
		Kind:  "week_best_fits",
		From:  "/slips/1",
		Title: "Best fits for this slip",
		BestFits: []webui.FeaturedFitCardView{
			{
				Selection:   "Fair pick",
				PriceChance: webui.PriceChanceView{Price: "-110", Chance: "52%"},
				Review:      webui.LegReviewView{From: "/slips/1", Hit: testHitChance(), Value: fairValuePill()},
			},
			{
				Selection:   "Good pick",
				Tag:         "Good Price",
				TagSlug:     "good-price",
				TagClass:    "border-grade-clean bg-grade-clean-soft text-grade-clean-ink",
				PriceChance: webui.PriceChanceView{Price: "-110", Chance: "52%"},
				Review:      webui.LegReviewView{From: "/slips/1", Hit: testHitChance(), Value: goodValue},
			},
		},
	})
	require.NoError(t, err)
	body := html.UnescapeString(string(raw))
	visible := visibleText(body)
	assert.Contains(t, visible, "Good pick")
	assert.Contains(t, visible, "Good Price")
	assert.NotContains(t, visible, "Fair Price")
	assert.NotContains(t, body, `data-value-pill="fair"`)
}
