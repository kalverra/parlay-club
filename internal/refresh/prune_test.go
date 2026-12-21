package refresh

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/oddsync"
)

func TestRunOncePrunesSettledPriorWeekData(t *testing.T) {
	t.Parallel()

	now := novemberTime(8, 11, 0)
	store := openTestStore(t)
	ctx := t.Context()

	prior, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)
	current, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	currentGame, err := store.UpsertGame(ctx, scheduledGame(current.ID, now))
	require.NoError(t, err)

	seed := func(id string, week db.Week, status db.GameStatus) {
		t.Helper()
		game, err := store.UpsertGame(ctx, db.Game{
			ID: id, WeekID: week.ID, HomeTeam: "KC", AwayTeam: "BAL",
			Kickoff: now.Add(-7 * 24 * time.Hour), Status: status, UpdatedAt: now,
		})
		require.NoError(t, err)
		_, err = store.SetGameInjuries(ctx, game.ID, `[{"team":"KC"}]`)
		require.NoError(t, err)
		_, err = store.UpsertOdds(ctx, []db.Odds{{
			GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "KC",
			Side: "TEAM", Price: -150, FetchedAt: now.Add(-7 * 24 * time.Hour),
		}})
		require.NoError(t, err)
	}
	// The prior week is settled, so its prices and injury block go.
	seed("prior-final", prior, db.GameFinal)
	// The current week stays whole even though its game is final.
	seed("current-final", current, db.GameFinal)
	seed("current-scheduled", current, db.GameScheduled)

	service := New(Deps{
		Store:      store,
		Scoreboard: fakeScoreboard{board: espnWeek()},
		PrimaryOdds: &oddsync.MemoryProvider{
			Credits: odds.Credits{Remaining: 397},
		},
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})
	require.NoError(t, service.RunOnce(ctx))

	priorGame, err := store.GameByID(ctx, "prior-final")
	require.NoError(t, err)
	assert.Nil(t, priorGame.InjuriesJSON, "the settled prior week loses its injury block")
	rows, err := store.OddsForGame(ctx, "prior-final")
	require.NoError(t, err)
	assert.Empty(t, rows, "the settled prior week loses its stored prices")

	for _, id := range []string{"current-final", "current-scheduled"} {
		game, err := store.GameByID(ctx, id)
		require.NoError(t, err)
		assert.NotNil(t, game.InjuriesJSON, id)
		rows, err := store.OddsForGame(ctx, id)
		require.NoError(t, err)
		assert.Len(t, rows, 1, id)
	}

	// The slate sync still owns the live game it refreshed.
	live, err := store.GameByID(ctx, currentGame.ID)
	require.NoError(t, err)
	assert.Equal(t, db.GameLive, live.Status)
}
