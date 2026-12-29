package slips_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestDraftLegMutationsAllowUpToMaxDraftLegsWithNoPush(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	notifier := &recordingNotifier{}
	f.service.SetNotifier(notifier)
	ctx := t.Context()

	draft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, draft.LegsPerMember)

	// Add 18 legs one by one via AddLeg.
	var lastLeg db.Leg
	for i := 1; i <= 18; i++ {
		player := fmt.Sprintf("Player %d", i)
		leg, err := f.service.AddLeg(ctx, f.ada.ID, db.Leg{
			SlipID:     draft.ID,
			GameID:     &f.upcoming,
			MarketType: "OTHER",
			PlayerName: &player,
			Selection:  fmt.Sprintf("Pick %d", i),
			Odds:       -110,
		})
		require.NoError(t, err)
		lastLeg = leg
	}

	// Add 2 more legs via AddLegs to hit MaxDraftLegs (20).
	p19, p20, p21 := "Player 19", "Player 20", "Player 21"
	batch, err := f.service.AddLegs(ctx, f.ada.ID, draft.ID, []db.Leg{
		{GameID: &f.upcoming, MarketType: "OTHER", PlayerName: &p19, Selection: "Pick 19", Odds: -110},
		{GameID: &f.upcoming, MarketType: "OTHER", PlayerName: &p20, Selection: "Pick 20", Odds: -110},
	})
	require.NoError(t, err)
	require.Len(t, batch, 2)

	// 21st leg fails via both AddLeg and AddLegs.
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &f.upcoming,
		MarketType: "OTHER",
		PlayerName: &p21,
		Selection:  "Pick 21",
		Odds:       -110,
	})
	require.ErrorIs(t, err, slips.ErrLegLimit)

	_, err = f.service.AddLegs(ctx, f.ada.ID, draft.ID, []db.Leg{
		{GameID: &f.upcoming, MarketType: "OTHER", PlayerName: &p21, Selection: "Pick 21", Odds: -110},
	})
	require.ErrorIs(t, err, slips.ErrLegLimit)

	// Update a leg on the draft.
	lastLeg.Selection = "Pick 18 updated"
	lastLeg.Odds = 120
	updated, err := f.service.UpdateLeg(ctx, f.ada.ID, lastLeg)
	require.NoError(t, err)
	assert.Equal(t, "Pick 18 updated", updated.Selection)
	assert.Equal(t, 120, updated.Odds)

	// Delete a leg on the draft, then confirm we have room for one more.
	require.NoError(t, f.service.DeleteLeg(ctx, f.ada.ID, batch[1].ID))
	p20Rep := "Player 20 replacement"
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &f.upcoming,
		MarketType: "OTHER",
		PlayerName: &p20Rep,
		Selection:  "Pick 20 replacement",
		Odds:       -110,
	})
	require.NoError(t, err)

	// Draft mutations write no activity and emit zero push notifications,
	// while still publishing live updates on slip:{id}.
	assert.Empty(t, notifier.events)
	activity, err := f.store.ActivityForSlip(ctx, draft.ID)
	require.NoError(t, err)
	assert.Empty(t, activity)
	assert.NotEmpty(t, f.published.topics)
	for _, topic := range f.published.topics {
		assert.Equal(t, fmt.Sprintf("slip:%d", draft.ID), topic)
	}
}

func TestDraftRejectsNonDraftMutations(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	_, err := f.store.JoinByToken(ctx, f.sam.ID, f.group.InviteToken)
	require.NoError(t, err)

	draft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)

	leg, err := f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	require.ErrorIs(t, f.service.Finalize(ctx, f.ada.ID, draft.ID), slips.ErrDraftNotCommitted)
	require.ErrorIs(t, f.service.Reopen(ctx, f.ada.ID, draft.ID), slips.ErrDraftNotCommitted)
	require.ErrorIs(t, f.service.SetPlaced(ctx, f.ada.ID, draft.ID, true), slips.ErrDraftNotCommitted)
	require.ErrorIs(t, f.service.SetReady(ctx, f.ada.ID, draft.ID, true), slips.ErrDraftNotCommitted)
	require.ErrorIs(t, f.service.Vote(ctx, f.ada.ID, leg.ID, 1), slips.ErrDraftNotCommitted)
	_, err = f.service.SetLegResult(ctx, f.ada.ID, leg.ID, parlay.Won)
	require.ErrorIs(t, err, slips.ErrDraftNotCommitted)
	require.ErrorIs(t, f.service.AddMember(ctx, f.ada.ID, draft.ID, f.sam.ID), slips.ErrDraftNotCommitted)
	require.ErrorIs(t, f.service.AddMember(ctx, f.sam.ID, draft.ID, f.sam.ID), slips.ErrDraftNotCommitted)
	require.ErrorIs(t, f.service.RemoveMember(ctx, f.ada.ID, draft.ID, f.ada.ID), slips.ErrDraftNotCommitted)
	_, err = f.service.UpdateSlip(ctx, f.ada.ID, draft.ID, "Renamed", 2)
	require.ErrorIs(t, err, slips.ErrDraftNotCommitted)
	_, err = f.service.RenameSlip(ctx, f.ada.ID, draft.ID, "Renamed")
	require.ErrorIs(t, err, slips.ErrDraftNotCommitted)
	_, err = f.service.UpdateSlipSettings(ctx, f.ada.ID, draft.ID, slips.UpdateSettingsInput{
		Name:          "Renamed",
		LegsPerMember: 2,
		MemberIDs:     []int64{f.ada.ID},
		SlateScope:    db.SlateScopeFullWeek,
	})
	require.ErrorIs(t, err, slips.ErrDraftNotCommitted)
}

func TestDraftKickoffAndOwnershipGuards(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	draft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)

	// Cannot add a kicked-off game to a draft.
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &f.started,
		MarketType: "ML",
		Selection:  "KC ML",
		Odds:       -110,
	})
	require.ErrorIs(t, err, slips.ErrKickoffLocked)

	leg, err := f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	// Non-member cannot mutate the draft leg.
	leg.Selection = "Hijack"
	_, err = f.service.UpdateLeg(ctx, f.sam.ID, leg)
	require.ErrorIs(t, err, slips.ErrNotMember)
	require.ErrorIs(t, f.service.DeleteLeg(ctx, f.sam.ID, leg.ID), slips.ErrNotMember)
}

func TestDraftDeleteKickedOffLegAndCommitRemaining(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	laterGame := createGame(t, f.database, f.week, "later-game", "2026-11-08T22:00:00Z")

	draft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)

	kickedLeg, err := f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &laterGame,
		MarketType: "ML",
		Selection:  "SF ML",
		Odds:       -120,
	})
	require.NoError(t, err)

	// Advance time past f.upcoming kickoff while laterGame is still upcoming.
	laterService := slips.New(f.store, f.published, fixedClock{at: testNow.Add(7 * time.Hour)}.Now)

	// Commit fails because kickedLeg's game has started.
	_, err = laterService.CommitDraft(ctx, f.ada.ID, draft.ID, "Recovered Draft", false)
	require.ErrorIs(t, err, slips.ErrKickoffLocked)

	// Draft owner can still delete the kicked-off leg and commit the rest.
	require.NoError(t, laterService.DeleteLeg(ctx, f.ada.ID, kickedLeg.ID))

	committed, err := laterService.CommitDraft(ctx, f.ada.ID, draft.ID, "Recovered Draft", false)
	require.NoError(t, err)
	assert.Equal(t, db.SlipOpen, committed.Status)
	assert.Equal(t, 1, committed.LegsPerMember)
	assert.Equal(t, db.SlateScopeCustom, committed.SlateScope)
	assert.Equal(t, []string{laterGame}, committed.GameIDs)
}

func TestNextStepForDraftSlip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	draft := db.Slip{
		ID:            1,
		Status:        db.SlipDraft,
		SlateScope:    db.SlateScopeFullWeek,
		LegsPerMember: 1,
		Mode:          db.SlipModeCoOp,
	}
	members := []db.SlipMember{{User: db.User{ID: 10, Name: "Ada"}}}
	upcoming := []db.Game{{ID: "g1", Kickoff: now.Add(2 * time.Hour)}}
	started := []db.Game{{ID: "g2", Kickoff: now.Add(-1 * time.Hour)}}

	// Non-member gets StepJoin.
	got := slips.NextStep(draft, members, nil, upcoming, 99, now)
	assert.Equal(t, slips.StepJoin, got.Step)

	// Member with upcoming games gets StepPick / Need 0 / "Build your slip".
	got = slips.NextStep(draft, members, nil, upcoming, 10, now)
	assert.Equal(t, slips.StepPick, got.Step)
	assert.Equal(t, 0, got.Need)
	assert.True(t, got.Draft)
	assert.Equal(t, "Build your slip", got.Label())
	require.NotNil(t, got.Deadline)

	// Member with empty week games still gets StepPick / "Build your slip".
	got = slips.NextStep(draft, members, nil, nil, 10, now)
	assert.Equal(t, slips.StepPick, got.Step)
	assert.Equal(t, 0, got.Need)
	assert.Equal(t, "Build your slip", got.Label())

	// Member with no upcoming games gets StepClosed.
	got = slips.NextStep(draft, members, nil, started, 10, now)
	assert.Equal(t, slips.StepClosed, got.Step)
	assert.Equal(t, 0, got.Need)
	assert.Equal(t, "Picks are closed", got.Label())
}

func TestCommitDraftOpenAndLockedWithInferredScopeAndDefaultNames(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	upcoming2 := createGame(t, f.database, f.week, "upcoming-2", "2026-11-08T21:00:00Z")

	// f.slip already uses "Week 9", so the first draft committed OPEN with blank
	// name gets "Week 9 #2" and custom scope of 2 sorted games.
	draft1, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	f.clearHistory(t)

	for i := 1; i <= 6; i++ {
		gameID := f.upcoming
		if i%2 == 0 {
			gameID = upcoming2
		}
		player := fmt.Sprintf("Player %d", i)
		_, err := f.service.AddLeg(ctx, f.ada.ID, db.Leg{
			SlipID:     draft1.ID,
			GameID:     &gameID,
			MarketType: "OTHER",
			PlayerName: &player,
			Selection:  fmt.Sprintf("Pick %d", i),
			Odds:       -110,
		})
		require.NoError(t, err)
	}
	f.published.topics = nil

	committed1, err := f.service.CommitDraft(ctx, f.ada.ID, draft1.ID, "   ", false)
	require.NoError(t, err)
	assert.Equal(t, db.SlipOpen, committed1.Status)
	assert.Equal(t, "Week 9 #2", committed1.Name)
	assert.Equal(t, 6, committed1.LegsPerMember)
	assert.Equal(t, db.SlateScopeCustom, committed1.SlateScope)
	assert.Equal(t, []string{f.upcoming, upcoming2}, committed1.GameIDs)
	assert.Equal(t, []string{fmt.Sprintf("slip:%d", draft1.ID)}, f.published.topics)

	activity, err := f.store.ActivityForSlip(ctx, committed1.ID)
	require.NoError(t, err)
	require.Len(t, activity, 1)
	assert.Equal(t, "Ada created this slip", activity[0].Message)

	// Second draft committed LOCKED with blank name -> "Week 9 #3", unlinked OTHER leg -> full_week.
	draft2, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	assert.NotEqual(t, draft1.ID, draft2.ID)
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft2.ID,
		MarketType: "OTHER",
		Selection:  "Anytime custom prop",
		Odds:       150,
	})
	require.NoError(t, err)

	committed2, err := f.service.CommitDraft(ctx, f.ada.ID, draft2.ID, "", true)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, committed2.Status)
	assert.Equal(t, "Week 9 #3", committed2.Name)
	assert.Equal(t, 1, committed2.LegsPerMember)
	assert.Equal(t, db.SlateScopeFullWeek, committed2.SlateScope)
	assert.Empty(t, committed2.GameIDs)

	activity2, err := f.store.ActivityForSlip(ctx, committed2.ID)
	require.NoError(t, err)
	require.Len(t, activity2, 1)
	assert.Equal(t, "Ada created and locked this slip", activity2[0].Message)

	// Fresh week with no existing slips gets bare "Week 10".
	week10 := createWeek(t, f.store, 10)
	draftWeek10, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, week10.ID, f.ada.ID)
	require.NoError(t, err)
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draftWeek10.ID,
		MarketType: "OTHER",
		Selection:  "Week 10 special",
		Odds:       120,
	})
	require.NoError(t, err)
	committedWeek10, err := f.service.CommitDraft(ctx, f.ada.ID, draftWeek10.ID, "", false)
	require.NoError(t, err)
	assert.Equal(t, "Week 10", committedWeek10.Name)

	// Third draft committed with explicit name.
	draft3, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft3.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	committed3, err := f.service.CommitDraft(ctx, f.ada.ID, draft3.ID, "  Sunday Longshot  ", true)
	require.NoError(t, err)
	assert.Equal(t, db.SlipLocked, committed3.Status)
	assert.Equal(t, "Sunday Longshot", committed3.Name)
	assert.Equal(t, 1, committed3.LegsPerMember)
	assert.Equal(t, db.SlateScopeCustom, committed3.SlateScope)
	assert.Equal(t, []string{f.upcoming}, committed3.GameIDs)
}

func TestCommitDraftErrors(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	// Empty draft fails with ErrDraftEmpty.
	emptyDraft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	_, err = f.service.CommitDraft(ctx, f.ada.ID, emptyDraft.ID, "Empty", false)
	require.ErrorIs(t, err, slips.ErrDraftEmpty)

	// Non-member cannot commit.
	_, err = f.service.CommitDraft(ctx, f.sam.ID, emptyDraft.ID, "Hijack", false)
	require.ErrorIs(t, err, slips.ErrNotMember)

	// Committing a non-draft slip fails with ErrNotDraft.
	_, err = f.service.CommitDraft(ctx, f.ada.ID, f.slip.ID, "Not a draft", false)
	require.ErrorIs(t, err, slips.ErrNotDraft)

	// Add a leg, then test duplicate name conflict.
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     emptyDraft.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = f.service.CommitDraft(ctx, f.ada.ID, emptyDraft.ID, f.slip.Name, false)
	require.ErrorIs(t, err, db.ErrSlipNameTaken)

	// Add a leg on a game that kicks off before commit time -> ErrKickoffLocked naming the game.
	lateDraft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.sam.ID)
	require.NoError(t, err)
	_, err = f.service.AddLeg(ctx, f.sam.ID, db.Leg{
		SlipID:     lateDraft.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)

	lateService := slips.New(f.store, f.published, fixedClock{at: testNow.Add(7 * time.Hour)}.Now)
	_, err = lateService.CommitDraft(ctx, f.sam.ID, lateDraft.ID, "Too Late", false)
	require.ErrorIs(t, err, slips.ErrKickoffLocked)
	assert.Contains(t, err.Error(), "@")
}

func TestDiscardDraft(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	draft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	_, err = f.service.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     draft.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	f.published.topics = nil

	// Non-member cannot discard.
	require.ErrorIs(t, f.service.DiscardDraft(ctx, f.sam.ID, draft.ID), slips.ErrNotMember)

	// Committed slip cannot be discarded via DiscardDraft.
	require.ErrorIs(t, f.service.DiscardDraft(ctx, f.ada.ID, f.slip.ID), slips.ErrNotDraft)

	// Owner discards the draft.
	require.NoError(t, f.service.DiscardDraft(ctx, f.ada.ID, draft.ID))
	assert.Equal(t, []string{fmt.Sprintf("slip:%d", draft.ID)}, f.published.topics)

	_, err = f.store.SlipByID(ctx, draft.ID)
	require.ErrorIs(t, err, db.ErrSlipNotFound)
}
