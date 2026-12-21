package web_test

import (
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	assets "github.com/kalverra/parlay-club/web"
)

// TestSlipPanelBannerNamesBothOwners gives one person the spread and another
// the passing over so the banner has to name both.
func TestSlipPanelBannerNamesBothOwners(t *testing.T) {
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
	addStoredLeg(t, fixture, db.Leg{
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

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	text := html.UnescapeString(body)
	assert.Contains(t, body, `data-slip-review-tags`)
	assert.Contains(t, body, `open:basis-full`)
	assert.Contains(t, body, `data-lint="blowout_passing"`)
	assert.Contains(t, body, `data-lint-severity="red"`)
	assert.Contains(t, body, `href="/docs/grading#lint-blowout_passing"`)
	assert.NotContains(
		t,
		body,
		`<article`,
		"construction findings render as expandable details pills, not stacked articles",
	)
	assert.Contains(t, text, "Ada's BUF -10.5")
	assert.Contains(t, text, "Sam's Josh Allen Over 245.5 Pass Yds")
	assert.Contains(t, text, "Ada · BUF -10.5", "each banner chip lists the legs with their owners")
	assert.Contains(t, text, "Sam · Josh Allen Over 245.5 Pass Yds")
	assert.Contains(t, body, `href="#slip-leg-`)
	assert.Contains(t, body, `ui-ticket-rows`)
	assert.Contains(t, body, `ui-ticket-row`)
	assert.NotContains(t, body, "Looks clean")
}

// TestSlipPanelRendersReviewPillsParlayGradeAndLintBanners covers the cleaned
// slip panel: two receipts on each leg, a Parlay grade card, pacing, and the
// construction banners, with none of the old grade chips or warning cards.
func TestSlipPanelRendersReviewPillsParlayGradeAndLintBanners(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())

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
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Selection:  "Under 47.5",
		Side:       new("UNDER"),
		Line:       new(47.5),
		Odds:       -110,
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)

	body := html.UnescapeString(recorder.Body.String())
	for _, marker := range []string{
		"data-leg-review",
		`data-chance-pill="`,
		"data-chance-receipt",
		`data-value-pill="`,
		"data-value-receipt",
		`data-slip-review-tags`,
		`data-parlay-grade="`,
		"data-parlay-receipt",
		`data-parlay-row="`,
		"data-pacing",
		"data-pacing-line",
		"data-construction-review",
		`data-lint="`,
		`href="#construction-review"`,
		`id="slip-leg-`,
		`href="#slip-leg-`,
	} {
		assert.Contains(t, body, marker)
	}
	for _, old := range []string{
		"data-grade-scope",
		"data-leg-grade",
		"data-slip-grade",
		"data-grade-drawer",
		"data-build-descriptor",
		"data-leg-role",
		"data-reach-chip",
		"data-on-pace-chip",
		"data-signal-pill",
		"data-rule=",
		"Looks clean",
	} {
		assert.NotContains(t, body, old)
	}
}

func TestSlipPanelConstructionReviewStaysQuietWithNoFindings(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.NotContains(t, body, "data-slip-review")
	assert.NotContains(t, body, "data-slip-review-tags")
	assert.NotContains(t, body, "data-construction-review")
	assert.NotContains(t, body, "data-lint=")
	assert.NotContains(t, body, "data-rule=")
	assert.NotContains(t, body, "Looks clean")
}

// addStoredLeg writes one leg straight through the store so a test can give
// legs to more than one person without switching the signed-in user.
func addStoredLeg(t *testing.T, fixture *slipFixture, leg db.Leg) db.Leg {
	t.Helper()

	leg.SlipID = fixture.slip.ID
	created, err := fixture.store.CreateLeg(t.Context(), leg)
	require.NoError(t, err)
	return created
}

func TestSlipPanelAndTrayRenderReviewPacing(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "OVER", Line: new(255.5), Price: -115, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "PASS_YDS", Team: "BUF",
			PlayerName: "Josh Allen", Side: "UNDER", Line: new(255.5), Price: -105, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "OVER", Line: new(52.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "REC_YDS", Team: "BUF",
			PlayerName: "Khalil Shakir", Side: "UNDER", Line: new(52.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "TOTAL", Side: "OVER",
			Line: new(47.5), Price: -110, FetchedAt: now,
		},
		{
			GameID: game.ID, Book: "pinnacle", MarketType: "TOTAL", Side: "UNDER",
			Line: new(47.5), Price: -110, FetchedAt: now,
		},
	})
	require.NoError(t, err)

	sam, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Sam", "sam@example.com", "google-sam", "")
	require.NoError(t, err)
	require.NoError(t, fixture.store.AddSlipMember(t.Context(), fixture.slip.ID, sam.ID))

	// Two members at two legs each target four legs; three are on the slip.
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 255.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(255.5),
		Odds:       -115,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     sam.ID,
		GameID:     new(game.ID),
		MarketType: "REC_YDS",
		Selection:  "Khalil Shakir Over 52.5 Rec Yds",
		Team:       new("BUF"),
		PlayerName: new("Khalil Shakir"),
		Side:       new("OVER"),
		Line:       new(52.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     sam.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Selection:  "Under 47.5",
		Side:       new("UNDER"),
		Line:       new(47.5),
		Odds:       -110,
	})

	panelRec := httptest.NewRecorder()
	panelReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(panelRec, panelReq)
	require.Equal(t, http.StatusOK, panelRec.Code)
	panelBody := panelRec.Body.String()
	assert.Contains(t, panelBody, "data-leg-review")
	assert.Contains(t, panelBody, `data-parlay-grade="`)
	assert.Contains(t, panelBody, "data-pacing-line")
	assert.NotContains(t, panelBody, "data-on-pace-chip", "the slip panel no longer projects a pace chip")

	trayRec := httptest.NewRecorder()
	trayReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(trayRec, trayReq)
	require.Equal(t, http.StatusOK, trayRec.Code)
	trayBody := trayRec.Body.String()
	trayText := html.UnescapeString(trayBody)
	assert.Contains(t, trayBody, "data-leg-review")
	assert.Contains(t, trayBody, `data-parlay-grade="`)
	assert.Contains(t, trayBody, "data-pacing-line")
	assert.NotContains(t, trayBody, "data-on-pace-chip", "the tray no longer projects a pace chip")
	assert.NotContains(t, trayBody, "data-on-pace-line")
	assert.NotContains(t, trayText, "at 4 legs.")
	assert.NotContains(t, trayText, "1 in")

	// Locking the slip ends the projection: nobody can add the missing legs.
	require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
	path := fmt.Sprintf("/slips/%d", fixture.slip.ID)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, path)

	body := rec.Body.String()
	assert.Contains(t, body, "data-leg-review", "a locked slip still grades")
	assert.NotContains(t, body, "data-on-pace-chip", path, "a locked slip has no on-pace chip")
	assert.NotContains(t, body, "data-on-pace-line", path, "a locked slip has no on-pace drawer line")
}

func TestTemplatesContainNoAlreadyInLineOrLikelyPricedIn(t *testing.T) {
	t.Parallel()

	var checked int
	err := fs.WalkDir(assets.Templates, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return walkErr
		}
		data, err := assets.Templates.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		content := string(data)
		assert.NotContains(t, content, "Already in the line", path)
		assert.NotContains(t, content, "Likely Priced In", path)
		return nil
	})
	require.NoError(t, err)
	assert.Positive(t, checked)
}

func TestTemplatesContainNoOneInCopy(t *testing.T) {
	t.Parallel()

	oneIn := regexp.MustCompile(`\b1 in\b`)
	var checked int
	err := fs.WalkDir(assets.Templates, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return walkErr
		}
		data, err := assets.Templates.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		assert.NotRegexp(t, oneIn, string(data), "%s still shows 1-in-X copy", path)
		return nil
	})
	require.NoError(t, err)
	assert.Positive(t, checked)
}

func TestDocsGradingRendersPriceTagsAndValueAnchor(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/docs/grading", nil)
	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	assert.Contains(t, body, `id="value-grade"`)
	assert.Contains(t, body, "Price tag")
	assert.Contains(t, body, "Good Price")
	assert.Contains(t, body, "Fair Price")
	assert.Contains(t, body, "Rip Off")
}
