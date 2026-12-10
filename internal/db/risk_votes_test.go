package db_test

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

type riskVoteFixture struct {
	store    *db.Store
	database *sql.DB
	slip     db.Slip
	other    db.Slip
	ada      db.User
	sam      db.User
}

func newRiskVoteFixture(t *testing.T) riskVoteFixture {
	t.Helper()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, sam)
	other := createTestSlip(t, store, group, week, "Week 9 Alt", 2, ada, sam)
	return riskVoteFixture{store: store, database: database, slip: slip, other: other, ada: ada, sam: sam}
}

func TestSetSlipRiskVoteUpsertsAndOrders(t *testing.T) {
	t.Parallel()

	f := newRiskVoteFixture(t)

	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.slip.ID, f.sam.ID, "safe"))
	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.slip.ID, f.ada.ID, "longshot"))
	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.other.ID, f.ada.ID, "balanced"))

	// Voting again replaces the row for that (slip_id, user_id).
	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.slip.ID, f.sam.ID, "balanced"))

	votes, err := f.store.RiskVotesForSlip(t.Context(), f.slip.ID)
	require.NoError(t, err)
	require.Len(t, votes, 2)
	assert.Equal(t, f.ada.ID, votes[0].UserID)
	assert.Equal(t, "longshot", votes[0].RiskMode)
	assert.Equal(t, f.sam.ID, votes[1].UserID)
	assert.Equal(t, "balanced", votes[1].RiskMode)
	assert.False(t, votes[0].UpdatedAt.IsZero())
	assert.False(t, votes[1].UpdatedAt.IsZero())
}

func TestClearAndDeleteUserRiskVotesForSlip(t *testing.T) {
	t.Parallel()

	f := newRiskVoteFixture(t)

	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.slip.ID, f.ada.ID, "safe"))
	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.slip.ID, f.sam.ID, "longshot"))
	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.other.ID, f.sam.ID, "balanced"))

	require.NoError(t, f.store.ClearSlipRiskVote(t.Context(), f.slip.ID, f.ada.ID))
	// Clearing a non-existent vote is a no-op.
	require.NoError(t, f.store.ClearSlipRiskVote(t.Context(), f.slip.ID, f.ada.ID))

	votes, err := f.store.RiskVotesForSlip(t.Context(), f.slip.ID)
	require.NoError(t, err)
	require.Len(t, votes, 1)
	assert.Equal(t, f.sam.ID, votes[0].UserID)

	// DeleteUserRiskVotesForSlip removes only that slip's vote for the user.
	require.NoError(t, f.store.DeleteUserRiskVotesForSlip(t.Context(), f.slip.ID, f.sam.ID))

	votes, err = f.store.RiskVotesForSlip(t.Context(), f.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, votes)

	otherVotes, err := f.store.RiskVotesForSlip(t.Context(), f.other.ID)
	require.NoError(t, err)
	require.Len(t, otherVotes, 1)
	assert.Equal(t, f.sam.ID, otherVotes[0].UserID)
}

func TestSlipRiskVoteConstraintsAndCascade(t *testing.T) {
	t.Parallel()

	f := newRiskVoteFixture(t)

	// Invalid risk_mode violates CHECK constraint.
	err := f.store.SetSlipRiskVote(t.Context(), f.slip.ID, f.ada.ID, "yolo")
	require.Error(t, err)

	// Unknown slip or user violates FOREIGN KEY constraint.
	err = f.store.SetSlipRiskVote(t.Context(), 999999, f.ada.ID, "safe")
	require.Error(t, err)
	err = f.store.SetSlipRiskVote(t.Context(), f.slip.ID, 999999, "safe")
	require.Error(t, err)

	// Valid vote cascades when the slip is deleted.
	require.NoError(t, f.store.SetSlipRiskVote(t.Context(), f.slip.ID, f.ada.ID, "safe"))
	_, err = f.database.ExecContext(t.Context(), "DELETE FROM slips WHERE id = ?", f.slip.ID)
	require.NoError(t, err)

	votes, err := f.store.RiskVotesForSlip(t.Context(), f.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, votes)
}
