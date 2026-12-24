package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestResultChecksAreKeyedByKickoff(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	at := kickoff.Add(3*time.Hour + 15*time.Minute)
	require.NoError(t, store.UpsertResultCheck(t.Context(), db.ResultCheck{
		Kickoff:     kickoff,
		ScheduledAt: at,
	}))

	checks, err := store.ResultChecks(t.Context())
	require.NoError(t, err)
	require.Len(t, checks, 1)
	got, ok := checks[kickoff.Unix()]
	require.True(t, ok)
	assert.True(t, kickoff.Equal(got.Kickoff))
	assert.True(t, at.Equal(got.ScheduledAt))

	// A moved kickoff adds a row and leaves the old one in place.
	moved := kickoff.Add(3 * time.Hour)
	movedAt := moved.Add(3*time.Hour + 15*time.Minute)
	require.NoError(t, store.UpsertResultCheck(t.Context(), db.ResultCheck{
		Kickoff:     moved,
		ScheduledAt: movedAt,
	}))
	checks, err = store.ResultChecks(t.Context())
	require.NoError(t, err)
	require.Len(t, checks, 2)
	assert.True(t, at.Equal(checks[kickoff.Unix()].ScheduledAt))
	assert.True(t, movedAt.Equal(checks[moved.Unix()].ScheduledAt))

	// Upserting the same kickoff replaces its schedule time in place.
	updatedAt := at.Add(time.Hour)
	require.NoError(t, store.UpsertResultCheck(t.Context(), db.ResultCheck{
		Kickoff:     kickoff,
		ScheduledAt: updatedAt,
	}))
	checks, err = store.ResultChecks(t.Context())
	require.NoError(t, err)
	assert.Len(t, checks, 2)
	assert.True(t, updatedAt.Equal(checks[kickoff.Unix()].ScheduledAt))
}
