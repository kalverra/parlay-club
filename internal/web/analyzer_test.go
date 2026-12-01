package web_test

import (
	"context"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/slips"
	webui "github.com/kalverra/parlay-club/internal/web"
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
		Selection:  "BUF -7.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-7.5),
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
	assert.Contains(t, body, `data-lint="blowout_passing"`)
	assert.Contains(t, body, `data-lint-severity="red"`)
	assert.Contains(t, text, "Ada's BUF -7.5")
	assert.Contains(t, text, "Sam's Josh Allen Over 245.5 Pass Yds")
	assert.Contains(t, text, "Ada · BUF -7.5", "each banner chip lists the legs with their owners")
	assert.Contains(t, text, "Sam · Josh Allen Over 245.5 Pass Yds")
	assert.Contains(t, body, `href="#slip-leg-`)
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
		Selection:  "BUF -7.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-7.5),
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
		`data-parlay-grade="`,
		"data-parlay-receipt",
		`data-parlay-row="`,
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
	assert.NotContains(t, body, "data-construction-review")
	assert.NotContains(t, body, "data-lint=")
	assert.NotContains(t, body, "data-rule=")
	assert.NotContains(t, body, "Looks clean")
}

// TestSlipPanelUsesNfeloOnlyWhenFreshAndScheduled checks the two guards that
// keep an old model or a game already underway out of the banner and the leg
// row. The slip is the week-9 style pair: BUF -7.5 and Josh Allen's passing
// over.
func TestSlipPanelUsesNfeloOnlyWhenFreshAndScheduled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		fetchedAt time.Time
		status    db.GameStatus
		wantModel bool
	}{
		{name: "fresh and scheduled", fetchedAt: time.Now().UTC(), status: db.GameScheduled, wantModel: true},
		{name: "four days old", fetchedAt: time.Now().UTC().Add(-96 * time.Hour), status: db.GameScheduled},
		{name: "live game", fetchedAt: time.Now().UTC(), status: db.GameLive},
		{name: "final game", fetchedAt: time.Now().UTC(), status: db.GameFinal},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := newSlipFixture(t, 2)
			game := addGame(t, fixture, gameKickoff())
			if test.status != db.GameScheduled {
				game.Status = test.status
				updated, err := fixture.store.UpsertGame(t.Context(), game)
				require.NoError(t, err)
				game = updated
			}

			changed, err := fixture.store.UpsertNfeloGames(t.Context(), []db.NfeloGame{{
				GameID:      game.ID,
				HomeSpread:  -10,
				HomeWinProb: 0.76,
				HomeQB:      "Josh Allen",
				AwayQB:      "Tua Tagovailoa",
				HomeQBAdj:   5,
				AwayQBAdj:   -5,
				UpdatedAt:   test.fetchedAt,
			}})
			require.NoError(t, err)
			require.True(t, changed)
			require.NoError(t, fixture.store.RecordSync(
				t.Context(), "nfelo:projections", test.fetchedAt, nil))

			addStoredLeg(t, fixture, db.Leg{
				UserID:     fixture.user.ID,
				GameID:     new(game.ID),
				MarketType: "SPREAD",
				Selection:  "BUF -7.5",
				Team:       new("BUF"),
				Side:       new("TEAM"),
				Line:       new(-7.5),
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
			require.Contains(t, body, `data-lint="blowout_passing"`)

			if test.wantModel {
				assert.Contains(t, body, "nfelo -10.0", "the spread leg carries the model chip")
				return
			}
			assert.NotContains(t, body, "nfelo -10.0", "a stale or live game shows no chip")
		})
	}
}

// TestSlipLegRowShowsModelOnlyForSpreadAndMoneyline covers the chip's two
// formats and its quiet cases. The chip shares the row's wrapping flex line
// with the odds, so at 360 px it moves under the price instead of widening the
// card; no rule here adds a fixed width.
func TestNfeloFreshnessUsesTheScenarioClock(t *testing.T) {
	t.Parallel()

	fetchedAt := time.Now().UTC().Add(-96 * time.Hour)
	scenarioNow := fetchedAt.Add(time.Hour)
	fixture := newSlipFixtureAt(t, 2, func() time.Time { return scenarioNow })
	game := addGame(t, fixture, gameKickoff())

	changed, err := fixture.store.UpsertNfeloGames(t.Context(), []db.NfeloGame{{
		GameID:      game.ID,
		HomeSpread:  -10,
		HomeWinProb: 0.76,
		UpdatedAt:   fetchedAt,
	}})
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, fixture.store.RecordSync(
		t.Context(), "nfelo:projections", fetchedAt, nil))

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -7.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-7.5),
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
	assert.Contains(t, recorder.Body.String(), "nfelo -10.0",
		"a model that is fresh at scenario time still shows")
}

func TestSlipLegRowShowsModelOnlyForSpreadAndMoneyline(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 3)
	game := addGame(t, fixture, gameKickoff())
	changed, err := fixture.store.UpsertNfeloGames(t.Context(), []db.NfeloGame{{
		GameID:      game.ID,
		HomeSpread:  -10,
		HomeWinProb: 0.76,
		HomeQB:      "Josh Allen",
		AwayQB:      "Tua Tagovailoa",
		HomeQBAdj:   5,
		AwayQBAdj:   -5,
		UpdatedAt:   time.Now().UTC(),
	}})
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, fixture.store.RecordSync(
		t.Context(), "nfelo:projections", time.Now().UTC(), nil))

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "MIA +7.5",
		Team:       new("MIA"),
		Side:       new("TEAM"),
		Line:       new(7.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "TOTAL",
		Selection:  "BUF@MIA Over 47.5",
		Side:       new("OVER"),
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
	assert.Contains(t, body, "nfelo 76%", "a moneyline shows the model's win probability")
	assert.Contains(t, body, "nfelo +10.0", "an away spread flips to the away team's side")
	assert.Equal(t, 2, strings.Count(body, "nfelo "), "a total gets no chip")
	assert.Contains(t, body, `class="mt-1 flex flex-wrap items-center gap-2 text-xs text-ink-muted"`,
		"the chip shares the wrapping row beside the odds")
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

func TestAnalyzerGuideRendersAllRulesAndAnchors(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/analyzer/guide?from=/slips/42",
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.Contains(t, body, `href="/slips/42"`)
	assert.Contains(t, body, `id="build-grades"`)
	assert.Contains(t, body, `data-guide-model-card`)
	assert.Contains(t, body, `id="pillars"`)
	assert.Contains(t, body, `id="leg-grades"`)
	assert.Contains(t, body, `id="slip-grade"`)
	assert.Contains(t, body, `id="suggestions"`)
	assert.Contains(t, body, `data-guide-pillar="price_efficiency"`)
	assert.Contains(t, body, `data-guide-pillar="script"`)
	assert.Contains(t, body, `data-guide-pillar="reach"`)
	assert.Contains(t, body, `data-guide-pillar="cap"`)
	assert.NotContains(t, body, `data-guide-pillar="context_traps"`)
	assert.Contains(t, body, `data-guide-uncertainty`)
	assert.Contains(t, body, "Active engine: v2")
	assert.Contains(t, body, "border-grade-clean bg-grade-clean-soft text-grade-clean-ink")
	assert.Contains(t, body, "Market-grounded grades:")
	assert.Contains(t, body, "Price efficiency stays leg-count neutral:")
	assert.Contains(t, body, "100% deterministic")
	assert.Contains(t, body, "Grade A")
	assert.Contains(t, body, "Grade F")
	assert.Contains(t, body, "grade-a")
	assert.Contains(t, body, "grade-b")
	assert.Contains(t, body, "grade-c")
	assert.Contains(t, body, "grade-d")
	assert.Contains(t, body, "grade-f")
	assert.Contains(t, body, "sev-warn")
	for _, ruleID := range analyzer.RuleIDs() {
		assert.Contains(t, body, fmt.Sprintf(`id="rule-%s"`, ruleID))
	}
}

func TestAnalyzerGuideRejectsUnsafeBackURL(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	for _, raw := range []string{"//evil.com/phish", "https://evil.com/phish", `/\evil.com`} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/analyzer/guide?from="+raw,
			nil,
		)
		fixture.handler.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		assert.NotContains(t, recorder.Body.String(), raw)
	}
}

// TestDocsGradingServesGuideUnderTheDocsTab covers both URLs that land on the
// guide. The docs alias and the legacy analyzer path must render the same
// rubric, mark the Docs tab, and highlight the Grading & Rules switcher while
// forwarding a safe back link.
func TestDocsGradingServesGuideUnderTheDocsTab(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	for _, path := range []string{"/docs/grading?from=/slips/42", "/analyzer/guide?from=/slips/42"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		fixture.handler.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code, path)
		body := recorder.Body.String()

		assert.Regexp(t, `<a\s+href="/docs"\s+class="flex flex-col[^>]*aria-current="page"`, body, path)
		assert.Contains(t, body, `aria-current="page">Grading &amp; Rules</a`, path)
		assert.Contains(t, body, `href="/slips/42"`, path)
		assert.Contains(t, body, `href="/docs?from=%2Fslips%2F42"`, path)
		assert.Contains(t, body, `href="/docs/glossary?from=%2Fslips%2F42"`, path)
		assert.Contains(t, body, `href="/docs/evals?from=%2Fslips%2F42"`, path)
		assert.Contains(t, body, `id="leg-grades"`, path)
		assert.Contains(t, body, `id="slip-grade"`, path)
		for _, ruleID := range analyzer.RuleIDs() {
			assert.Contains(t, body, fmt.Sprintf(`id="rule-%s"`, ruleID), path)
		}
	}
}

// TestDocsGradingStripsUnsafeBackURL keeps the docs alias on the same
// open-redirect guard as the analyzer path.
func TestDocsGradingStripsUnsafeBackURL(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/docs/grading?from=https://evil.example/phish",
		nil,
	)
	fixture.handler.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.NotContains(t, body, "evil.example")
	assert.NotContains(t, body, "&larr; Back")
	assert.NotContains(t, body, "from=", "no switcher link forwards a stripped back link")
}

func TestSlipPanelAndTrayWireNFLverseGradesAndRuleLinks(t *testing.T) {
	t.Parallel()

	seedNFLverse := func(t *testing.T, fixture *slipFixture, syncedAt time.Time) {
		t.Helper()
		game := addGame(t, fixture, gameKickoff())

		require.NoError(t, fixture.store.RecordSync(t.Context(), "nflverse:season:2026", syncedAt, nil))

		// Make MIA rank #1 toughest pass defense (lowest DefPassEPAAllowed) across 6 teams.
		teamWeeks := []db.NFLverseTeamWeek{
			{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              "MIA",
				DefPassEPAAllowed: -0.25,
				PlaysPerGame:      62,
				PassRate:          0.55,
				UpdatedAt:         syncedAt,
			},
			{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              "BUF",
				DefPassEPAAllowed: 0.02,
				PlaysPerGame:      64,
				PassRate:          0.58,
				UpdatedAt:         syncedAt,
			},
			{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              "KC",
				DefPassEPAAllowed: 0.05,
				PlaysPerGame:      65,
				PassRate:          0.60,
				UpdatedAt:         syncedAt,
			},
			{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              "BAL",
				DefPassEPAAllowed: 0.08,
				PlaysPerGame:      63,
				PassRate:          0.50,
				UpdatedAt:         syncedAt,
			},
			{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              "SF",
				DefPassEPAAllowed: 0.12,
				PlaysPerGame:      61,
				PassRate:          0.52,
				UpdatedAt:         syncedAt,
			},
			{
				Season:            2026,
				SeasonType:        2,
				WeekNum:           1,
				Team:              "NYJ",
				DefPassEPAAllowed: 0.18,
				PlaysPerGame:      59,
				PassRate:          0.54,
				UpdatedAt:         syncedAt,
			},
		}
		_, err := fixture.store.UpsertNFLverseTeamWeeks(t.Context(), teamWeeks)
		require.NoError(t, err)

		// Player with 4 weeks where last-2 snap share dropped >= 15 pp below season average.
		playerWeeks := []db.NFLversePlayerWeek{
			{
				ESPNID:      "4362628",
				Season:      2026,
				SeasonType:  2,
				WeekNum:     1,
				Team:        "BUF",
				OffensePct:  0.90,
				TargetShare: 0.25,
				UpdatedAt:   syncedAt,
			},
			{
				ESPNID:      "4362628",
				Season:      2026,
				SeasonType:  2,
				WeekNum:     2,
				Team:        "BUF",
				OffensePct:  0.90,
				TargetShare: 0.25,
				UpdatedAt:   syncedAt,
			},
			{
				ESPNID:      "4362628",
				Season:      2026,
				SeasonType:  2,
				WeekNum:     3,
				Team:        "BUF",
				OffensePct:  0.50,
				TargetShare: 0.15,
				UpdatedAt:   syncedAt,
			},
			{
				ESPNID:      "4362628",
				Season:      2026,
				SeasonType:  2,
				WeekNum:     4,
				Team:        "BUF",
				OffensePct:  0.50,
				TargetShare: 0.15,
				UpdatedAt:   syncedAt,
			},
		}
		_, err = fixture.store.UpsertNFLversePlayerWeeks(t.Context(), playerWeeks)
		require.NoError(t, err)

		_, err = fixture.store.UpsertOdds(t.Context(), []db.Odds{
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "REC_YDS",
				Team:       "BUF",
				PlayerName: "Khalil Shakir",
				Side:       "OVER",
				Line:       new(55.5),
				Price:      -110,
				FetchedAt:  time.Now().UTC(),
			},
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "REC_YDS",
				Team:       "BUF",
				PlayerName: "Khalil Shakir",
				Side:       "UNDER",
				Line:       new(55.5),
				Price:      -110,
				FetchedAt:  time.Now().UTC(),
			},
		})
		require.NoError(t, err)

		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "REC_YDS",
			Selection:  "Khalil Shakir Over 55.5 Rec Yds",
			Team:       new("BUF"),
			PlayerID:   new("4362628"),
			PlayerName: new("Khalil Shakir"),
			Side:       new("OVER"),
			Line:       new(55.5),
			Odds:       -110,
		})
	}

	t.Run("fresh nflverse triggers rules, grades, and guide links", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		seedNFLverse(t, fixture, time.Now().UTC())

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
		assert.Contains(t, panelBody, `data-leg-review`)
		assert.Contains(t, panelBody, `data-chance-pill=`)
		assert.Contains(t, panelBody, `data-value-pill=`)
		assert.Contains(t, panelBody, `data-parlay-grade=`)
		assert.NotContains(t, panelBody, `data-rule="tough_matchup"`)
		assert.NotContains(t, panelBody, `data-rule="shrinking_role"`)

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
		assert.Contains(t, trayBody, `data-leg-review`)
		assert.Contains(t, trayBody, `data-chance-pill=`)
		assert.Contains(t, trayBody, `data-value-pill=`)
		assert.Contains(t, trayBody, `data-parlay-grade=`)
		assert.NotContains(t, trayBody, `data-rule=`, "the tray renders construction findings, not warning cards")
	})

	t.Run("stale nflverse fails soft without rules", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		seedNFLverse(t, fixture, time.Now().UTC().Add(-8*24*time.Hour))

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
		assert.NotContains(t, panelBody, `data-rule="tough_matchup"`)
		assert.NotContains(t, panelBody, `data-rule="shrinking_role"`)
		assert.Contains(t, panelBody, `data-leg-review`)
		assert.Contains(t, panelBody, `data-parlay-grade=`)
	})
}

func TestSlipPanelTrayAndGuideRenderSharpFactors(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "lowvig",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "lowvig",
			MarketType: "SPREAD",
			Team:       "MIA",
			Side:       "TEAM",
			Line:       new(3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(265.5),
			Price:      -120,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(265.5),
			Price:      100,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -2.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 265.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(265.5),
		Odds:       -135,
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
	panelBody := html.UnescapeString(panelRec.Body.String())
	assert.Contains(t, panelBody, "data-leg-review")
	assert.Contains(t, panelBody, "data-value-receipt")
	assert.Contains(t, panelBody, `data-explanation="key_good_side"`)
	assert.Contains(t, panelBody, "Key number")
	assert.Contains(t, panelBody, "data-parlay-grade=")
	assert.Contains(t, panelBody, "Parlay grade")
	assert.NotContains(t, panelBody, "data-grade-pillars")

	trayRec := httptest.NewRecorder()
	trayReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(trayRec, trayReq)
	require.Equal(t, http.StatusOK, trayRec.Code)
	trayBody := html.UnescapeString(trayRec.Body.String())
	assert.Contains(t, trayBody, "data-leg-review")
	assert.Contains(t, trayBody, "data-value-receipt")
	assert.Contains(t, trayBody, `data-explanation="key_good_side"`)
	assert.Contains(t, trayBody, "Key number")
	assert.Contains(t, trayBody, "data-parlay-grade=")
	assert.Contains(t, trayBody, "Parlay grade")
	assert.NotContains(t, trayBody, "data-grade-pillars")

	guideRec := httptest.NewRecorder()
	guideReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/analyzer/guide",
		nil,
	)
	fixture.handler.ServeHTTP(guideRec, guideReq)
	require.Equal(t, http.StatusOK, guideRec.Code)
	guideBody := html.UnescapeString(guideRec.Body.String())
	for _, label := range []string{
		"Sharp line edge",
		"Sharp line fade",
		"Sharp price edge",
		"Steep price vs. sharp",
		"+8 (+5 consensus)",
		"-8 (-5 consensus)",
		"+6 (+4 consensus)",
		"-6 (-4 consensus)",
	} {
		assert.Contains(t, guideBody, label)
	}
}

func TestGradeViewSummaryFields(t *testing.T) {
	t.Parallel()

	t.Run("v2 leg computes hit chance and payout value", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name      string
			prob      float64
			price     int
			tone      string
			wantHit   string
			wantLabel string
			wantClass string
		}{
			{
				name:      "clean price",
				prob:      0.614,
				price:     88,
				tone:      analyzer.ToneGood,
				wantHit:   "~61%",
				wantLabel: "Clean price",
				wantClass: "text-grade-clean-ink",
			},
			{
				name:      "fair price",
				prob:      0.502,
				price:     75,
				tone:      analyzer.ToneNeutral,
				wantHit:   "~50%",
				wantLabel: "Fair price",
				wantClass: "text-ink-muted",
			},
			{
				name:      "slight juice",
				prob:      0.002,
				price:     62,
				tone:      analyzer.ToneWarn,
				wantHit:   "~0.2%",
				wantLabel: "Slight juice",
				wantClass: "text-warning-ink",
			},
			{
				name:      "steep vig",
				prob:      0.997,
				price:     45,
				tone:      analyzer.ToneBad,
				wantHit:   ">99%",
				wantLabel: "Steep vig",
				wantClass: "text-danger-ink",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				gv := webui.LegGradeView(analyzer.LegGrade{
					LegID:          1,
					Letter:         "B",
					Score:          78,
					CalibratedProb: tc.prob,
					Pillars: []analyzer.PillarScore{{
						Key:   analyzer.PillarPriceVig,
						Label: analyzer.PillarLabelPriceVig,
						Score: tc.price,
						Tone:  tc.tone,
					}},
				})
				assert.Equal(t, tc.wantHit, gv.HitChance)
				assert.Equal(t, tc.wantLabel, gv.PayoutLabel)
				assert.Contains(t, gv.PayoutToneClass, tc.wantClass)
				assert.NotContains(t, gv.PayoutLabel, "+EV")
			})
		}
	})

	t.Run("v2 multi-leg slip computes joint hit chance and payout value", func(t *testing.T) {
		t.Parallel()

		gv := webui.SlipGradeView(analyzer.SlipGrade{
			Letter:         "A",
			Score:          86,
			Summary:        "2-leg correlated ticket",
			CalibratedProb: 0.342,
			CorrMultiplier: 1.12,
			LegGrades:      []analyzer.LegGrade{{LegID: 1, Letter: "A"}, {LegID: 2, Letter: "B"}},
			Pillars: []analyzer.PillarScore{{
				Key:   analyzer.PillarPriceVig,
				Label: analyzer.PillarLabelPriceVig,
				Score: 86,
				Tone:  analyzer.ToneGood,
			}},
		})
		assert.Equal(t, "~34%", gv.HitChance)
		assert.Equal(t, "Clean price", gv.PayoutLabel)
		assert.Contains(t, gv.PayoutToneClass, "text-grade-clean-ink")
		assert.NotContains(t, gv.PayoutLabel, "+EV")
	})

	t.Run("v1 fallback leaves hit chance and payout value empty", func(t *testing.T) {
		t.Parallel()

		legV1 := webui.LegGradeView(analyzer.LegGrade{
			LegID:  1,
			Letter: "B",
			Score:  75,
			Factors: []analyzer.GradeFactor{{
				Rule:  "hit_rate",
				Label: "Hit rate",
				Delta: 5,
			}},
		})
		assert.Empty(t, legV1.HitChance)
		assert.Empty(t, legV1.PayoutLabel)
		assert.Empty(t, legV1.PayoutToneClass)

		slipV1 := webui.SlipGradeView(analyzer.SlipGrade{
			Letter:  "B",
			Score:   75,
			Summary: "1 graded leg",
		})
		assert.Empty(t, slipV1.HitChance)
		assert.Empty(t, slipV1.PayoutLabel)
		assert.Empty(t, slipV1.PayoutToneClass)
	})
}

func TestSlipPanelTrayAndGuideWithEngineV2Handler(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixtureWithEngine(t, analyzer.EngineV2)
	game := addGame(t, fixture, gameKickoff())
	now := time.Now().UTC()

	_, err := fixture.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(255.5),
			Price:      -105,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       new(52.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Khalil Shakir",
			Side:       "UNDER",
			Line:       new(52.5),
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	injuriesJSON := `[
		{
			"team": {"id": "2", "displayName": "Buffalo Bills", "abbreviation": "BUF"},
			"injuries": [
				{
					"status": "Questionable",
					"athlete": {"id": "4430755", "fullName": "Khalil Shakir", "position": {"abbreviation": "WR"}},
					"details": {"type": "Ankle"}
				}
			]
		}
	]`
	_, err = fixture.store.SetGameInjuries(t.Context(), game.ID, injuriesJSON)
	require.NoError(t, err)
	require.NoError(t, fixture.store.RecordSync(t.Context(), "espn:injuries:"+game.ID, now, nil))

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 255.5 Pass Yds",
		Team:       new("BUF"),
		PlayerID:   new("3918298"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(255.5),
		Odds:       -110,
	})
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "REC_YDS",
		Selection:  "Khalil Shakir Over 52.5 Rec Yds",
		Team:       new("BUF"),
		PlayerID:   new("4430755"),
		PlayerName: new("Khalil Shakir"),
		Side:       new("OVER"),
		Line:       new(52.5),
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

	panelBody := html.UnescapeString(panelRec.Body.String())
	assert.Contains(t, panelBody, "data-leg-review")
	assert.Contains(t, panelBody, "data-chance-receipt")
	assert.Contains(t, panelBody, "data-value-receipt")
	assert.Contains(t, panelBody, "data-parlay-grade=")
	assert.Contains(t, panelBody, "data-parlay-receipt")
	assert.Contains(t, panelBody, "data-pacing-line")
	assert.Contains(t, panelBody, `data-lint="pass_catch_stack"`)
	assert.NotContains(t, panelBody, "+EV")
	assert.NotContains(t, panelBody, "data-grade-drawer")
	assert.NotContains(t, panelBody, "data-market-reality")
	assert.NotContains(t, panelBody, "data-slip-diagnostics")
	assert.NotContains(t, panelBody, "data-signal-pill")
	assert.NotContains(t, panelBody, "data-rule=")

	trayRec := httptest.NewRecorder()
	trayReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(trayRec, trayReq)
	require.Equal(t, http.StatusOK, trayRec.Code)

	body := html.UnescapeString(trayRec.Body.String())
	assert.Contains(t, body, "data-leg-review")
	assert.Contains(t, body, "data-chance-receipt")
	assert.Contains(t, body, "data-value-receipt")
	assert.Contains(t, body, "data-parlay-grade=")
	assert.Contains(t, body, "data-parlay-receipt")
	assert.Contains(t, body, "data-pacing-line")
	assert.Contains(t, body, `data-lint="pass_catch_stack"`)
	assert.Contains(t, body, `id="slip-leg-`)
	assert.NotContains(t, body, "+EV")
	assert.NotContains(t, body, "data-grade-drawer")
	assert.NotContains(t, body, "data-market-reality")
	assert.NotContains(t, body, "data-slip-diagnostics")
	assert.NotContains(t, body, "data-signal-pill")
	assert.NotContains(t, body, "data-rule=")
	assert.NotContains(t, body, "data-grade-pillars")

	guideRec := httptest.NewRecorder()
	guideReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/analyzer/guide?from=/slips/%d", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(guideRec, guideReq)
	require.Equal(t, http.StatusOK, guideRec.Code)

	guideBody := html.UnescapeString(guideRec.Body.String())
	assert.Contains(t, guideBody, "Active engine: v2")
	assert.Contains(t, guideBody, "Build Grades & Market Reality")
	assert.Contains(t, guideBody, "How the Score Breaks Down (v2)")
	assert.Contains(t, guideBody, "Power de-vigging")
	assert.Contains(t, guideBody, "Gaussian copula")
	assert.Contains(t, guideBody, "SGP correlation tax")
	assert.Contains(t, guideBody, "Wishful Build")
	assert.Contains(t, guideBody, "Scratch-Off")
	assert.Contains(t, guideBody, "High uncertainty badge")
	assert.Contains(t, guideBody, "Why the line is here")
	assert.NotContains(t, guideBody, "Already in the line")
	assert.NotContains(t, guideBody, "Likely Priced In")
}

// TestSlipPanelAndTrayRenderFitRolesOwnGradeAndReach gives one member a
// passing over that fights a friend's total under, so the tray must grade the
// viewer's leg against the whole shared slip while showing that one grade.
func TestSlipPanelAndTrayRenderFitRolesOwnGradeAndReach(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixtureWithEngine(t, analyzer.EngineV2)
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

	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Selection:  "Josh Allen Over 255.5 Pass Yds",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(255.5),
		Odds:       -110,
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
	panelText := html.UnescapeString(panelBody)
	assert.Contains(t, panelBody, "data-leg-review")
	assert.Contains(t, panelBody, `data-chance-pill="`)
	assert.Contains(t, panelBody, `data-value-pill="`)
	assert.Contains(t, panelBody, `data-parlay-grade="`)
	assert.Contains(t, panelBody, "data-pacing-line")
	assert.Contains(t, panelBody, "data-construction-review")
	assert.Contains(t, panelText, "Sam", "construction banners name the friend whose leg the pick fights")
	assert.NotContains(t, panelBody, "data-leg-fit=")
	assert.NotContains(t, panelBody, "data-leg-role=")
	assert.NotContains(t, panelBody, "data-reach-chip=")
	assert.NotContains(t, panelBody, "data-on-pace-chip=")
	assert.NotContains(t, panelBody, "data-signal-pill")
	assert.NotContains(t, panelBody, "data-grade-drawer")
	assert.NotContains(t, panelBody, "data-rule=")

	trayRec := httptest.NewRecorder()
	trayReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
		nil,
	)
	fixture.handler.ServeHTTP(trayRec, trayReq)
	require.Equal(t, http.StatusOK, trayRec.Code)
	body := trayRec.Body.String()
	text := html.UnescapeString(body)
	assert.Contains(t, body, "data-leg-review")
	assert.Contains(t, body, `data-chance-pill="`)
	assert.Contains(t, body, `data-value-pill="`)
	assert.Contains(t, body, `data-parlay-grade="`)
	assert.Contains(t, body, "data-pacing-line")
	assert.Contains(t, body, "data-construction-review")
	assert.Contains(t, text, "Sam", "construction banners name the friend whose leg the pick fights")
	assert.NotContains(t, body, "data-leg-fit=")
	assert.NotContains(t, body, "data-leg-role=")
	assert.NotContains(t, body, "data-reach-chip=")
	assert.NotContains(t, body, "data-on-pace-chip=")
	assert.NotContains(t, body, "data-signal-pill")
	assert.NotContains(t, body, "data-grade-drawer")
	assert.NotContains(t, body, "data-rule=")
	assert.NotContains(t, text, "1 in")
}

func TestSlipPanelAndTrayRenderReviewPacing(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixtureWithEngine(t, analyzer.EngineV2)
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

func TestBuildGradeViewCapsSignalPillsAndInterpolatesLivePopovers(t *testing.T) {
	t.Parallel()

	gv := webui.SlipGradeView(analyzer.SlipGrade{
		Letter:           "D",
		Score:            52,
		CalibratedProb:   0.08,
		Reach:            analyzer.ReachFor(0.08),
		VegasImpliedProb: 0.13,
		FairNoVigProb:    0.11,
		CorrMultiplier:   1.18,
		LegGrades:        []analyzer.LegGrade{{LegID: 1, Letter: "C"}, {LegID: 2, Letter: "D"}},
		Diagnostics: analyzer.BuildDiagnostics{
			DisplayGrade:     "D",
			Descriptor:       "Vig Trap",
			VegasImpliedProb: 0.13,
			FairNoVigProb:    0.11,
			HoldPct:          15.4,
			CorrTaxPct:       15.3,
			SignalPills: []analyzer.SignalPill{
				{Key: "p1", Label: "Heavy SGP Tax", Tone: analyzer.ToneBad, Target: analyzer.TargetBookCut},
				{Key: "p2", Label: "Longshot Odds", Tone: analyzer.ToneWarn, Target: analyzer.TargetHitRate},
				{Key: "p3", Label: "Leg Bloat", Tone: analyzer.ToneWarn, Target: analyzer.TargetHitRate},
				{Key: "p4", Label: "Extra Fourth", Tone: "info", Target: analyzer.TargetContext},
			},
			ContextRadar: []analyzer.ContextNote{
				{
					Label:    "High 51.5 game total",
					Explains: "Shootout scoring expectations are reflected in the lines.",
					Against:  true,
				},
			},
			CleanupNudge: "Dropping the -450 leg cuts your payout by 18% but removes an extra way to lose.",
		},
		Pillars: []analyzer.PillarScore{
			{Key: analyzer.PillarPriceVig, Label: analyzer.PillarLabelPriceVig, Score: 42, Tone: analyzer.ToneBad},
		},
	})

	assert.Equal(t, "D", gv.DisplayGrade)
	assert.Equal(t, "Vig Trap", gv.Descriptor)
	assert.Contains(t, gv.VegasImplied, "13% implied")
	assert.NotRegexp(t, `\b1 in\b`, gv.VegasImplied)
	assert.Contains(t, gv.FairNoVig, "11% fair")
	assert.NotRegexp(t, `\b1 in\b`, gv.FairNoVig)
	assert.Len(t, gv.SignalPills, 3, "Layer 1 caps Signal Pills at 3")
	assert.Equal(t, "Long shot", gv.ReachLabel)
	assert.Equal(t, "Shootout scoring expectations are reflected in the lines.", gv.HeadsUp)
	assert.Len(t, gv.ModelCard, 4)
	require.Len(t, gv.WhyPopovers, 3)
	assert.Contains(t, gv.WhyPopovers[0].Body, "13% implied")
	assert.NotRegexp(t, `\b1 in\b`, gv.WhyPopovers[0].Body)
	assert.Contains(t, gv.WhyPopovers[1].Body, "15.4% vig")
	assert.Contains(t, gv.WhyPopovers[2].Body, "15.3% off the payout")

	// Even on an A grade, the strongest Against note surfaces as HeadsUp on the glance card.
	aGrade := webui.LegGradeView(analyzer.LegGrade{
		Letter: "A",
		Score:  90,
		Diagnostics: analyzer.BuildDiagnostics{
			DisplayGrade: "A",
			Descriptor:   "Clean Build",
			ContextRadar: []analyzer.ContextNote{
				{
					Label:    "Wind headwind",
					Explains: "22 mph winds in Buffalo; that's why this over is priced low.",
					Against:  true,
				},
				{Label: "Soft matchup", Explains: "Defense rank is why the line is high.", Against: false},
			},
		},
	})
	assert.Equal(t, "22 mph winds in Buffalo; that's why this over is priced low.", aGrade.HeadsUp)
}

func TestSlipGradeViewPrefersAnalyzerReach(t *testing.T) {
	t.Parallel()

	gv := webui.SlipGradeView(analyzer.SlipGrade{
		Letter:           "B",
		Score:            79,
		CalibratedProb:   0.42,
		Reach:            analyzer.ReachFor(0.18),
		VegasImpliedProb: 0.22,
		LegGrades:        []analyzer.LegGrade{{LegID: 1, Letter: "B"}, {LegID: 2, Letter: "B"}},
	})
	assert.Equal(t, "Fun shot", gv.ReachLabel)
	assert.Positive(t, gv.ReachBarPct)
	assert.LessOrEqual(t, gv.ReachBarPct, 98)
}

func newSlipFixtureWithEngine(t *testing.T, engine analyzer.GradingEngine) *slipFixture {
	t.Helper()

	database, err := db.Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	require.NoError(t, db.Migrate(t.Context(), database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Week 9",
		db.SlateScopeFullWeek,
		2,
		[]int64{user.ID},
	)
	require.NoError(t, err)

	renderer, err := webui.NewRenderer(assets.Templates, false)
	require.NoError(t, err)

	hub := &live.Hub{}
	service := slips.New(store, hub, nil)
	stream := live.NewStream(hub, func(int64) bool { return false })

	handler := webui.NewWithDeps(webui.Dependencies{
		Logger:        zerolog.Nop(),
		Renderer:      renderer,
		GradingEngine: engine,
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupsFrom: func(context.Context) []webui.GroupOption {
			return []webui.GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		Store:  store,
		Slips:  service,
		Stream: stream,
	})

	return &slipFixture{
		handler: handler,
		store:   store,
		hub:     hub,
		user:    user,
		group:   group,
		week:    week,
		slip:    slip,
	}
}
