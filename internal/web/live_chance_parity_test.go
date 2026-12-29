package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestLiveChanceParityAcrossPages(t *testing.T) {
	t.Parallel()

	slipChanceRe := regexp.MustCompile(`data-live-key="parlay-prob:\d+">\s*(\d+%)`)
	weekChanceRe := regexp.MustCompile(`Live (\d+%)`)
	liveChanceRe := regexp.MustCompile(`data-live-key="parlay-prob:\d+">\s*(\d+%)`)

	readPageChance := func(t *testing.T, env *liveTestEnv, path string, re *regexp.Regexp) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		env.handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, "GET %s", path)
		matches := re.FindStringSubmatch(rec.Body.String())
		require.Len(t, matches, 2, "GET %s missing chance match for %s", path, re.String())
		return matches[1]
	}

	seedParityFixture := func(t *testing.T, withOdds bool) (*liveTestEnv, db.Group, db.Slip, db.Game) {
		t.Helper()
		now := time.Date(2026, 11, 8, 18, 30, 0, 0, time.UTC)
		env := newLiveTestEnv(t, now)
		ctx := t.Context()

		group, err := env.store.Create(ctx, env.user.ID, "Parity Club")
		require.NoError(t, err)
		env.group = &group

		week, err := env.store.UpsertWeek(ctx, 2026, 2, 10)
		require.NoError(t, err)

		game := seedLiveGame(
			t, env.store, week.ID, "2026-w10-buf-kc", "KC", "BUF",
			db.GameLive, now.Add(-30*time.Minute), 0, 0, "Q1 15:00", "",
		)
		period := 1
		clock := "15:00"
		game.Period = &period
		game.Clock = &clock
		game, err = env.store.UpsertGame(ctx, game)
		require.NoError(t, err)

		if withOdds {
			_, err = env.store.UpsertOdds(ctx, []db.Odds{
				{
					GameID: game.ID, Book: "pinnacle", MarketType: "SPREAD",
					Team: "BUF", Side: "TEAM", Line: new(-3.5), Price: -110, FetchedAt: now.Add(-time.Hour),
				},
				{
					GameID: game.ID, Book: "pinnacle", MarketType: "SPREAD",
					Team: "KC", Side: "TEAM", Line: new(3.5), Price: -110, FetchedAt: now.Add(-time.Hour),
				},
			})
			require.NoError(t, err)
		}

		slip, err := env.store.CreateSlipWithOptions(
			ctx, group.ID, week.ID, nil, "Parity Slip", db.SlateScopeSundayMain, 1,
			[]int64{env.user.ID},
			db.SlipCreateOptions{Mode: db.SlipModeCoOp},
		)
		require.NoError(t, err)

		_, err = env.store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     env.user.ID,
			GameID:     new(game.ID),
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Line:       new(-3.5),
			Selection:  "BUF -3.5",
			Odds:       -150,
			Result:     parlay.Pending,
		})
		require.NoError(t, err)
		require.NoError(t, env.store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))

		return env, group, slip, game
	}

	t.Run("with 50/50 market and -150 leg price", func(t *testing.T) {
		t.Parallel()
		env, group, slip, game := seedParityFixture(t, true)
		slipPath := fmt.Sprintf("/slips/%d", slip.ID)
		weekPath := fmt.Sprintf("/groups/%d/week", group.ID)

		assert.Equal(t, "50%", readPageChance(t, env, slipPath, slipChanceRe))
		assert.Equal(t, "50%", readPageChance(t, env, weekPath, weekChanceRe))
		assert.Equal(t, "50%", readPageChance(t, env, "/live", liveChanceRe))

		// Update the live score and verify all three pages move together.
		homeScore := 14
		awayScore := 0
		period := 2
		clock := "05:00"
		game.HomeScore = &homeScore
		game.AwayScore = &awayScore
		game.Period = &period
		game.Clock = &clock
		_, err := env.store.UpsertGame(t.Context(), game)
		require.NoError(t, err)

		slipAfter := readPageChance(t, env, slipPath, slipChanceRe)
		weekAfter := readPageChance(t, env, weekPath, weekChanceRe)
		liveAfter := readPageChance(t, env, "/live", liveChanceRe)
		assert.NotEqual(t, "50%", slipAfter)
		assert.Equal(t, slipAfter, weekAfter)
		assert.Equal(t, slipAfter, liveAfter)
	})

	t.Run("with no odds falls back to implied 60%", func(t *testing.T) {
		t.Parallel()
		env, group, slip, _ := seedParityFixture(t, false)
		slipPath := fmt.Sprintf("/slips/%d", slip.ID)
		weekPath := fmt.Sprintf("/groups/%d/week", group.ID)

		assert.Equal(t, "60%", readPageChance(t, env, slipPath, slipChanceRe))
		assert.Equal(t, "60%", readPageChance(t, env, weekPath, weekChanceRe))
		assert.Equal(t, "60%", readPageChance(t, env, "/live", liveChanceRe))
	})
}
