package sandbox_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/sandbox"
)

func TestClearDeletesDisposableRows(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	database, err := db.Open(":memory:")
	require.NoError(t, err)
	defer func() { _ = database.Close() }()
	require.NoError(t, db.Migrate(ctx, database))

	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	_, err = database.ExecContext(ctx,
		"INSERT INTO users (name, avatar_color) VALUES ('Ada', 'sky')")
	require.NoError(t, err)
	require.NoError(t, store.RecordSync(ctx, "espn:scoreboard", time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC), nil))

	require.NoError(t, sandbox.Clear(ctx, database))

	var users, syncRows int
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&users))
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM sync_state").Scan(&syncRows))
	assert.Zero(t, users)
	assert.Zero(t, syncRows)

	for _, table := range []string{"eval_game_cache", "eval_snapshots"} {
		var count int
		require.NoError(t, database.QueryRowContext(ctx,
			"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count))
		assert.Zero(t, count, "%s must be dropped", table)
	}
}

func TestClearDeletesLineMovementRows(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	database, err := db.Open(":memory:")
	require.NoError(t, err)
	defer func() { _ = database.Close() }()
	require.NoError(t, db.Migrate(ctx, database))

	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "", "", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID: "game-1", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC), Status: db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID: game.ID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
		Side: "TEAM", Line: new(-2.5), Price: -110,
		FetchedAt: time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC),
	}})
	require.NoError(t, err)

	slip, err := store.CreateSlip(ctx, group.ID, week.ID, nil, "Sunday", db.SlateScopeSundayMain, 1, []int64{user.ID})
	require.NoError(t, err)
	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new(game.ID), MarketType: "SPREAD",
		Selection: "BUF -2.5", Team: new("BUF"), Side: new("TEAM"),
		Line: new(-2.5), Odds: -110,
	})
	require.NoError(t, err)
	hit := 52
	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, user.ID, []db.LegPlacementSnapshot{{
		LegID: leg.ID, Book: "draftkings", Line: new(-2.5), Price: -110, HitPct: &hit,
		PlacedAt: time.Date(2026, 11, 7, 16, 0, 0, 0, time.UTC),
	}}))

	var before int
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM odds_history").Scan(&before))
	require.Positive(t, before)
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM leg_placement_snapshots").Scan(&before))
	require.Positive(t, before)

	require.NoError(t, sandbox.Clear(ctx, database))

	for _, table := range []string{"odds_history", "leg_placement_snapshots"} {
		var count int
		require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count))
		assert.Zero(t, count, "%s must be cleared", table)
	}
}
