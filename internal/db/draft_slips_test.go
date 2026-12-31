package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestSlipDraftStatusHelpers(t *testing.T) {
	t.Parallel()

	assert.True(t, db.SlipDraft.Valid())
	assert.True(t, db.SlipOpen.Valid())
	assert.True(t, db.SlipLocked.Valid())
	assert.True(t, db.SlipGraded.Valid())
	assert.False(t, db.SlipStatus("UNKNOWN").Valid())

	assert.True(t, db.SlipDraft.IsEditable())
	assert.True(t, db.SlipOpen.IsEditable())
	assert.False(t, db.SlipLocked.IsEditable())
	assert.False(t, db.SlipGraded.IsEditable())
}

func TestFindOrCreateDraftSlipAndCommit(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ctx := t.Context()
	ada := createUser(t, store, "Ada")
	ben := createUser(t, store, "Ben")
	group := createTestGroup(t, store, ada)
	_, err := store.JoinByToken(ctx, ben.ID, group.InviteToken)
	require.NoError(t, err)

	week := createTestWeek(t, store, 10)
	game1 := createTestGame(t, database, week, "g1")
	game2 := createTestGame(t, database, week, "g2")

	// Initially no draft exists.
	_, found, err := store.DraftSlipForWeek(ctx, group.ID, week.ID, ada.ID)
	require.NoError(t, err)
	assert.False(t, found)

	// FindOrCreateDraftSlip creates one idempotently.
	draft1, err := store.FindOrCreateDraftSlip(ctx, group.ID, week.ID, ada.ID)
	require.NoError(t, err)
	assert.Equal(t, db.SlipDraft, draft1.Status)
	assert.Equal(t, db.SlateScopeFullWeek, draft1.SlateScope)
	assert.Equal(t, db.SlipModeCoOp, draft1.Mode)
	assert.Equal(t, 1, draft1.LegsPerMember)
	assert.Equal(t, db.DraftSlipName(ada.ID), draft1.Name)

	memberIDs, err := store.SlipMemberIDs(ctx, draft1.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID}, memberIDs)

	draft1Again, err := store.FindOrCreateDraftSlip(ctx, group.ID, week.ID, ada.ID)
	require.NoError(t, err)
	assert.Equal(t, draft1.ID, draft1Again.ID)

	foundDraft, found, err := store.DraftSlipForWeek(ctx, group.ID, week.ID, ada.ID)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, draft1.ID, foundDraft.ID)

	// Another user in the same group/week gets their own draft slip.
	draftBen, err := store.FindOrCreateDraftSlip(ctx, group.ID, week.ID, ben.ID)
	require.NoError(t, err)
	assert.NotEqual(t, draft1.ID, draftBen.ID)

	// Validation errors on CommitDraftSlip.
	_, err = store.CommitDraftSlip(ctx, draft1.ID, "   ", db.SlateScopeFullWeek, nil, 2, db.SlipOpen)
	require.ErrorIs(t, err, db.ErrSlipNameRequired)

	_, err = store.CommitDraftSlip(ctx, draft1.ID, "Bad Scope", "bogus", nil, 2, db.SlipOpen)
	require.ErrorIs(t, err, db.ErrSlateScopeInvalid)

	_, err = store.CommitDraftSlip(ctx, draft1.ID, "Too Few", db.SlateScopeFullWeek, nil, 0, db.SlipOpen)
	require.ErrorIs(t, err, db.ErrLegsPerMemberRange)

	_, err = store.CommitDraftSlip(ctx, draft1.ID, "Too Many", db.SlateScopeFullWeek, nil, 21, db.SlipOpen)
	require.ErrorIs(t, err, db.ErrLegsPerMemberRange)

	_, err = store.CommitDraftSlip(ctx, draft1.ID, "Bad Status", db.SlateScopeFullWeek, nil, 2, db.SlipGraded)
	require.ErrorIs(t, err, db.ErrSlipStatusInvalid)

	_, err = store.CommitDraftSlip(ctx, draft1.ID, "No Games", db.SlateScopeCustom, nil, 2, db.SlipOpen)
	require.ErrorIs(t, err, db.ErrSlipGamesRequired)

	// Commit Ada's draft as OPEN with 10 legs and custom games.
	committed, err := store.CommitDraftSlip(
		ctx, draft1.ID, "Week 10 Bomb", db.SlateScopeCustom,
		[]string{game2, game1, game1}, 10, db.SlipOpen,
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlipOpen, committed.Status)
	assert.Equal(t, "Week 10 Bomb", committed.Name)
	assert.Equal(t, db.SlateScopeCustom, committed.SlateScope)
	assert.Equal(t, 10, committed.LegsPerMember)
	assert.Equal(t, []string{game1, game2}, committed.GameIDs)

	// Duplicate name on Ben's draft is rejected.
	_, err = store.CommitDraftSlip(ctx, draftBen.ID, "Week 10 Bomb", db.SlateScopeFullWeek, nil, 3, db.SlipLocked)
	require.ErrorIs(t, err, db.ErrSlipNameTaken)

	// Re-committing an already OPEN slip is rejected.
	_, err = store.CommitDraftSlip(ctx, committed.ID, "Again", db.SlateScopeFullWeek, nil, 3, db.SlipLocked)
	require.ErrorIs(t, err, db.ErrSlipStatusInvalid)

	// Commit Ben's draft as LOCKED with full_week scope.
	committedBen, err := store.CommitDraftSlip(
		ctx, draftBen.ID, "Ben Locked", db.SlateScopeFullWeek, nil, 6, db.SlipLocked,
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, committedBen.Status)
	assert.Equal(t, 6, committedBen.LegsPerMember)
	assert.Equal(t, db.SlateScopeFullWeek, committedBen.SlateScope)
	assert.Empty(t, committedBen.GameIDs)
}

func TestDraftSlipsExcludedFromNonDraftQueries(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ctx := t.Context()
	ada := createUser(t, store, "Ada")
	ben := createUser(t, store, "Ben")
	group := createTestGroup(t, store, ada)
	_, err := store.JoinByToken(ctx, ben.ID, group.InviteToken)
	require.NoError(t, err)

	week := createTestWeek(t, store, 11)
	liveGameID := createTestGame(t, database, week, "live-1")
	liveGame, err := store.GameByID(ctx, liveGameID)
	require.NoError(t, err)
	liveGame.Status = db.GameLive
	liveGame.UpdatedAt = liveGame.Kickoff.Add(time.Minute)
	_, err = store.UpsertGame(ctx, liveGame)
	require.NoError(t, err)

	draft, err := store.FindOrCreateDraftSlip(ctx, group.ID, week.ID, ada.ID)
	require.NoError(t, err)
	_, foundOther, err := store.DraftSlipForWeek(ctx, group.ID, week.ID, ben.ID)
	require.NoError(t, err)
	assert.False(t, foundOther, "a teammate must not see another member's draft")

	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     draft.ID,
		UserID:     ada.ID,
		GameID:     &liveGameID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -110,
	})
	require.NoError(t, err)

	// Listing queries exclude DRAFT slips.
	slips, err := store.SlipsForWeek(ctx, group.ID, week.ID)
	require.NoError(t, err)
	assert.Empty(t, slips)

	withLegs, err := store.SlipsWithLegsForWeek(ctx, week.ID, group.ID, "")
	require.NoError(t, err)
	assert.Empty(t, withLegs)

	draftsWithLegs, err := store.SlipsWithLegsForWeek(ctx, week.ID, group.ID, db.SlipDraft)
	require.NoError(t, err)
	require.Len(t, draftsWithLegs, 1)
	assert.Equal(t, draft.ID, draftsWithLegs[0].Slip.ID)
	assert.Len(t, draftsWithLegs[0].Legs, 1)

	ids, err := store.SlipIDsForWeek(ctx, week.ID)
	require.NoError(t, err)
	assert.Empty(t, ids)

	_, err = store.NewestSlipForWeek(ctx, group.ID, week.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound)

	recent, err := store.RecentSlipsForGroup(ctx, group.ID, 10)
	require.NoError(t, err)
	assert.Empty(t, recent)

	active, err := store.ActiveSlipsForUser(ctx, ada.ID)
	require.NoError(t, err)
	assert.Empty(t, active)

	_, err = store.PreviousSlip(ctx, group.ID, week.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound)

	// Reminders / results checks exclude DRAFT slips.
	openSlips, err := store.OpenSlips(ctx)
	require.NoError(t, err)
	assert.Empty(t, openSlips)

	openAndLocked, err := store.OpenAndLockedSlips(ctx)
	require.NoError(t, err)
	assert.Empty(t, openAndLocked)

	// Live game polling ignores legs that only sit on DRAFT slips.
	liveIDs, err := store.LiveGameIDsWithSlipLegs(ctx, week.ID)
	require.NoError(t, err)
	assert.Empty(t, liveIDs)

	// Grading and results-check pending-leg queries ignore DRAFT slips.
	finalGameID := createTestGame(t, database, week, "final-1")
	finalGame, err := store.GameByID(ctx, finalGameID)
	require.NoError(t, err)
	finalGame.Status = db.GameFinal
	finalGame.UpdatedAt = finalGame.Kickoff.Add(time.Minute)
	_, err = store.UpsertGame(ctx, finalGame)
	require.NoError(t, err)

	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     draft.ID,
		UserID:     ada.ID,
		GameID:     &finalGameID,
		MarketType: "ML",
		Selection:  "KC ML",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Odds:       -120,
	})
	require.NoError(t, err)

	pendingFinal, err := store.PendingLegsOnFinalGames(ctx)
	require.NoError(t, err)
	assert.Empty(t, pendingFinal)

	pendingKickoff, err := store.PendingLegsOnFinalGamesForKickoff(ctx, finalGame.Kickoff)
	require.NoError(t, err)
	assert.Empty(t, pendingKickoff)

	hasPending, err := store.HasPendingLegsForKickoff(ctx, finalGame.Kickoff)
	require.NoError(t, err)
	assert.False(t, hasPending)

	// Record Book queries exclude DRAFT slips.
	seasons, err := store.Seasons(ctx)
	require.NoError(t, err)
	assert.Empty(t, seasons)

	groupSeasons, err := store.SeasonsForGroup(ctx, group.ID)
	require.NoError(t, err)
	assert.Empty(t, groupSeasons)

	graded, err := store.GradedSlipsForGroupPeriod(ctx, group.ID, db.Period{})
	require.NoError(t, err)
	assert.Empty(t, graded)

	// Share tokens reject DRAFT slips, even if one is written directly.
	_, err = store.EnsureSlipShareToken(ctx, draft.ID)
	require.ErrorIs(t, err, db.ErrSlipStatusInvalid)
	_, err = database.ExecContext(ctx, `UPDATE slips SET share_token = ? WHERE id = ?`, "draft-secret-token", draft.ID)
	require.NoError(t, err)
	_, err = store.SlipByShareToken(ctx, "draft-secret-token")
	require.ErrorIs(t, err, db.ErrSlipNotFound)
}

func TestPruneSettledWeeksDeletesDraftSlips(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ctx := t.Context()
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)

	oldWeek := createTestWeek(t, store, 1)
	curWeek := createTestWeek(t, store, 2)

	oldGameID := createTestGame(t, database, oldWeek, "old-g1")
	oldGame, err := store.GameByID(ctx, oldGameID)
	require.NoError(t, err)
	oldGame.Status = db.GameFinal
	oldGame.UpdatedAt = oldGame.Kickoff.Add(time.Minute)
	_, err = store.UpsertGame(ctx, oldGame)
	require.NoError(t, err)

	createTestGame(t, database, curWeek, "cur-g1")

	oldDraft, err := store.FindOrCreateDraftSlip(ctx, group.ID, oldWeek.ID, ada.ID)
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     oldDraft.ID,
		UserID:     ada.ID,
		GameID:     &oldGameID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -110,
	})
	require.NoError(t, err)

	oldOpen, err := store.CreateSlip(
		ctx, group.ID, oldWeek.ID, nil, "Kept Slip", db.SlateScopeFullWeek, 1, []int64{ada.ID},
	)
	require.NoError(t, err)

	curDraft, err := store.FindOrCreateDraftSlip(ctx, group.ID, curWeek.ID, ada.ID)
	require.NoError(t, err)

	changed, err := store.PruneSettledWeeks(ctx, curWeek.ID)
	require.NoError(t, err)
	assert.True(t, changed)

	_, err = store.SlipByID(ctx, oldDraft.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound)

	_, err = store.SlipByID(ctx, oldOpen.ID)
	require.NoError(t, err)

	_, err = store.SlipByID(ctx, curDraft.ID)
	require.NoError(t, err)
}
