package sandbox_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/sandbox"
)

func TestClearDeletesEvalSnapshots(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	database, err := db.Open(":memory:")
	require.NoError(t, err)
	defer func() { _ = database.Close() }()
	require.NoError(t, db.Migrate(ctx, database))

	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	require.NoError(t, store.UpsertEvalSnapshot(ctx, db.EvalSnapshotRow{
		ScopeKey:    "market:all",
		Watermark:   "wm-1",
		Version:     "v1",
		PayloadJSON: `{}`,
		ComputedAt:  time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC),
	}))

	require.NoError(t, sandbox.Clear(ctx, database))

	_, err = store.EvalSnapshot(ctx, "market:all")
	require.ErrorIs(t, err, db.ErrEvalSnapshotNotFound)
}
