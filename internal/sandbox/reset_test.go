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
