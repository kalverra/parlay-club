package refresh

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

// weekTestStore builds week 9 with the one stored game the refresh tests use.
func weekTestStore(t *testing.T, now time.Time) (*db.Store, db.Week, db.Game) {
	t.Helper()

	store := openTestStore(t)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(t.Context(), storedGame(week.ID, now))
	require.NoError(t, err)
	return store, week, game
}
