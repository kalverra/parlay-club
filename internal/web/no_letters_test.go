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
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/parlay"
)

var legacyParlayLetterPattern = regexp.MustCompile(`\b(?:Parlay|Grade) [A-F]\b`)

func assertNoLegacyParlayLetters(t *testing.T, surface, body string) {
	t.Helper()

	text := html.UnescapeString(body)
	assert.NotRegexp(t, legacyParlayLetterPattern, text, "%s still shows a Parlay grade letter", surface)
	assert.NotContains(t, text, "Parlay grade", surface)
	assert.NotContains(t, text, "Let it ride", surface)
}

func TestNoLegacyParlayLettersOnRenderedPages(t *testing.T) {
	t.Parallel()

	t.Run("slip and tray", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 3)
		addScreenshotSlip(t, fixture)
		for _, path := range []string{
			fmt.Sprintf("/slips/%d", fixture.slip.ID),
			fmt.Sprintf("/slips/%d/panel", fixture.slip.ID),
			fmt.Sprintf("/slips/%d/tray", fixture.slip.ID),
		} {
			assertNoLegacyParlayLetters(t, path, getWebBody(t, fixture.handler, path))
		}
	})

	t.Run("Build", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		seedStarterPickGames(t, fixture)
		assertNoLegacyParlayLetters(t, "/build", getWebBody(t, fixture.handler, "/build"))
	})

	t.Run("research", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addGame(t, fixture, gameKickoff())
		seedBetResearchPlayer(t, fixture, game)
		handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
		for _, path := range []string{
			"/build/games/" + game.ID,
			"/build/players/3918298",
		} {
			assertNoLegacyParlayLetters(t, path, getWebBody(t, handler, path))
		}
	})

	t.Run("Record Book", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		week, err := fixture.store.UpsertWeek(t.Context(), 2025, 2, 1)
		require.NoError(t, err)
		gameID := seedRecordChanceGame(t, fixture, week)
		seedWebGradedSlip(t, fixture, week.ID, "Win +150", parlay.Won, []db.Leg{{
			UserID:     fixture.user.ID,
			GameID:     &gameID,
			MarketType: "ML",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Selection:  "BUF ML",
			Odds:       150,
			Result:     parlay.Won,
		}})
		seedWebGradedSlip(t, fixture, week.ID, "Loss -120", parlay.Lost, []db.Leg{{
			UserID:     fixture.user.ID,
			GameID:     &gameID,
			MarketType: "ML",
			Team:       new("MIA"),
			Side:       new("TEAM"),
			Selection:  "MIA ML",
			Odds:       -120,
			Result:     parlay.Lost,
		}})
		fixture.warmRecordGrades(t, 2025)
		for _, path := range []string{
			"/record?season=2025",
			"/record/parts/report?season=2025",
			"/record/parts/history?season=2025",
			fmt.Sprintf("/record/members/%d?season=2025", fixture.user.ID),
			fmt.Sprintf("/record/members/%d/parts/history?season=2025", fixture.user.ID),
		} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			if strings.Contains(path, "/parts/") {
				req.Header.Set("Hx-Request", "true")
			}
			fixture.handler.ServeHTTP(rec, req)
			require.Equalf(t, http.StatusOK, rec.Code, "GET %s: %s", path, rec.Body.String())
			assertNoLegacyParlayLetters(t, path, rec.Body.String())
		}
	})

	t.Run("recap", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		ctx := t.Context()
		t0 := time.Date(2026, 9, 20, 17, 0, 0, 0, time.UTC)
		bob, err := fixture.store.CreateUserWithIdentity(
			t.Context(), "Bob", "bob-letters@example.com", "google-bob-letters", "")
		require.NoError(t, err)
		_, err = fixture.store.JoinByToken(ctx, bob.ID, fixture.group.InviteToken)
		require.NoError(t, err)
		week, err := fixture.store.UpsertWeek(ctx, 2026, 2, 2)
		require.NoError(t, err)
		slip, err := fixture.store.CreateSlip(
			ctx, fixture.group.ID, week.ID, nil, "Week 2 Sunday Sweat",
			db.SlateScopeFullWeek, 1, []int64{fixture.user.ID, bob.ID},
		)
		require.NoError(t, err)
		leg1, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: fixture.user.ID, MarketType: "ML",
			Selection: "BUF ML", Odds: 130,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetLegResult(ctx, leg1.ID, parlay.Won, fixture.user.Name))
		leg2, err := fixture.store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: bob.ID, MarketType: "ML",
			Selection: "NYJ ML", Odds: 110,
		})
		require.NoError(t, err)
		require.NoError(t, fixture.store.SetLegResult(ctx, leg2.ID, parlay.Lost, bob.Name))
		require.NoError(t, fixture.store.SetSlipGrade(ctx, slip.ID, parlay.Lost, db.SlipGraded))
		handler := pickEmHandler(
			t, fixture.store, fixture.user, &fixture.group, t0.Add(24*time.Hour),
			&spyOddsRefresher{},
		)
		assertNoLegacyParlayLetters(t, "/recap", getWebBody(t, handler, "/recap"))
	})

	t.Run("grading guide", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		for _, path := range []string{"/docs/grading", "/analyzer/guide"} {
			assertNoLegacyParlayLetters(t, path, getWebBody(t, fixture.handler, path))
		}
	})

	t.Run("market report", func(t *testing.T) {
		t.Parallel()

		evalCache, _ := newReportCacheForSnapshot(t, &eval.Snapshot{
			Report:     sampleMarketEvalReport(),
			Version:    eval.SnapshotVersion,
			ComputedAt: time.Date(2026, 11, 22, 20, 30, 0, 0, time.UTC),
		})
		handler := newMarketEvalHandler(t, evalCache)
		assertNoLegacyParlayLetters(t, "/docs/market-eval", getWebBody(t, handler, "/docs/market-eval"))
	})
}
