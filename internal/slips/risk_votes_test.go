package slips_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func riskVotesOn(t *testing.T, f *fixture) []db.SlipRiskVote {
	t.Helper()

	votes, err := f.store.RiskVotesForSlip(t.Context(), f.slip.ID)
	require.NoError(t, err)
	return votes
}

func TestSetRiskVoteSetReplaceAndClear(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "safe"))
	votes := riskVotesOn(t, f)
	require.Len(t, votes, 1)
	assert.Equal(t, f.sam.ID, votes[0].UserID)
	assert.Equal(t, "safe", votes[0].RiskMode)
	assert.Equal(t, []string{"slip:1"}, f.published.topics)
	assert.Empty(t, activity(t, f.store, f.slip.ID), "a risk vote writes no activity entry")

	f.clearHistory(t)
	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "longshot"))
	votes = riskVotesOn(t, f)
	require.Len(t, votes, 1)
	assert.Equal(t, "longshot", votes[0].RiskMode)
	assert.Equal(t, []string{"slip:1"}, f.published.topics)
	assert.Empty(t, activity(t, f.store, f.slip.ID))

	f.clearHistory(t)
	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, ""))
	assert.Empty(t, riskVotesOn(t, f))
	assert.Equal(t, []string{"slip:1"}, f.published.topics)
	assert.Empty(t, activity(t, f.store, f.slip.ID))
}

func TestSetRiskVoteNoOpDoesNotNotify(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, ""))
	assert.Empty(t, f.published.topics, "clearing without an existing vote publishes nothing")

	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "balanced"))
	f.clearHistory(t)

	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "balanced"))
	assert.Empty(t, f.published.topics, "repeating the same risk vote publishes nothing")
	assert.Empty(t, activity(t, f.store, f.slip.ID))
	require.Len(t, riskVotesOn(t, f), 1)
}

func TestSetRiskVoteRefusesNonMemberAndInvalidMode(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	assertRefused(t, f, f.service.SetRiskVote(t.Context(), f.kim.ID, f.slip.ID, "safe"), slips.ErrNotMember)
	assertRefused(t, f, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "yolo"), slips.ErrInvalidRiskMode)
	assertRefused(t, f, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "SAFE"), slips.ErrInvalidRiskMode)
}

func TestSetRiskVoteClosesWhenFinalizedAndReopensOnReopen(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")
	addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "MIA ML")
	addLeg(t, f.store, f.slip, f.sam, &f.upcoming, "MIA ML")
	addLeg(t, f.store, f.slip, f.sam, &f.upcoming, "BUF ML")
	require.NoError(t, f.service.Finalize(t.Context(), f.ada.ID, f.slip.ID))
	require.Equal(t, db.SlipLocked, reload(t, f.store, f.slip.ID).Status)
	f.clearHistory(t)

	assertRefused(t, f, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "safe"), slips.ErrVotesClosed)

	require.NoError(t, f.service.Reopen(t.Context(), f.ada.ID, f.slip.ID))
	f.clearHistory(t)
	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "safe"))
	assert.Len(t, riskVotesOn(t, f), 1)
	assert.Equal(t, []string{"slip:1"}, f.published.topics)
}

func TestRemoveMemberClearsTheirRiskVote(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	require.NoError(t, f.service.SetRiskVote(t.Context(), f.sam.ID, f.slip.ID, "longshot"))
	require.Len(t, riskVotesOn(t, f), 1)

	require.NoError(t, f.service.RemoveMember(t.Context(), f.ada.ID, f.slip.ID, f.sam.ID))
	assert.Empty(t, riskVotesOn(t, f), "removing a member clears their risk vote")

	require.NoError(t, f.service.AddMember(t.Context(), f.ada.ID, f.slip.ID, f.sam.ID))
	assert.Empty(t, riskVotesOn(t, f), "rejoining does not revive the old risk vote")
}

func TestResolveRiskPosture(t *testing.T) {
	t.Parallel()

	votes := func(modes ...string) []db.SlipRiskVote {
		out := make([]db.SlipRiskVote, len(modes))
		for i, m := range modes {
			out[i] = db.SlipRiskVote{UserID: int64(i + 1), RiskMode: m}
		}
		return out
	}

	tests := []struct {
		name  string
		votes []db.SlipRiskVote
		want  slips.RiskPosture
	}{
		{
			name:  "zero votes defaults to balanced",
			votes: nil,
			want:  slips.RiskPosture{Mode: board.RiskBalanced, Voted: false},
		},
		{
			name:  "safe majority",
			votes: votes("safe", "safe", "longshot"),
			want:  slips.RiskPosture{Mode: board.RiskSafe, Voted: true, Safe: 2, Longshot: 1},
		},
		{
			name:  "balanced majority",
			votes: votes("balanced", "balanced", "safe"),
			want:  slips.RiskPosture{Mode: board.RiskBalanced, Voted: true, Safe: 1, Balanced: 2},
		},
		{
			name:  "longshot majority",
			votes: votes("longshot", "longshot", "balanced"),
			want:  slips.RiskPosture{Mode: board.RiskLongshot, Voted: true, Balanced: 1, Longshot: 2},
		},
		{
			name:  "safe and balanced tie breaks toward balanced",
			votes: votes("safe", "balanced"),
			want:  slips.RiskPosture{Mode: board.RiskBalanced, Voted: true, Safe: 1, Balanced: 1},
		},
		{
			name:  "balanced and longshot tie breaks toward balanced",
			votes: votes("balanced", "longshot"),
			want:  slips.RiskPosture{Mode: board.RiskBalanced, Voted: true, Balanced: 1, Longshot: 1},
		},
		{
			name:  "safe and longshot tie breaks toward safe",
			votes: votes("safe", "longshot"),
			want:  slips.RiskPosture{Mode: board.RiskSafe, Voted: true, Safe: 1, Longshot: 1},
		},
		{
			name:  "three-way tie breaks toward balanced",
			votes: votes("safe", "balanced", "longshot"),
			want:  slips.RiskPosture{Mode: board.RiskBalanced, Voted: true, Safe: 1, Balanced: 1, Longshot: 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, slips.ResolveRiskPosture(tc.votes))
		})
	}
}
