package slips_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func loadAddTargetGame(t *testing.T, store *db.Store, gameID string) db.Game {
	t.Helper()
	game, err := store.GameByID(t.Context(), gameID)
	require.NoError(t, err)
	return game
}

func createNamedSlip(
	t *testing.T,
	store *db.Store,
	groupID, weekID int64,
	name string,
	legsPerMember int,
	owner db.User,
) db.Slip {
	t.Helper()
	slip, err := store.CreateSlip(
		t.Context(),
		groupID,
		weekID,
		nil,
		name,
		db.SlateScopeSundayMain,
		legsPerMember,
		[]int64{owner.ID},
	)
	require.NoError(t, err)
	return slip
}

func TestLoadAddTargetsOrdersRequestedSlipOpenSlipsAndDraft(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	game := loadAddTargetGame(t, f.store, f.upcoming)

	// Give the requested slip one of Ada's picks so its summary proves it
	// counts only the viewer's legs.
	addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")

	// Create a newer open slip so SlipsForWeek would rank it first on its own.
	newer := createNamedSlip(t, f.store, f.group.ID, f.week.ID, "Newer Open Slip", 2, f.ada)

	targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
		ViewerID:        f.ada.ID,
		GroupID:         f.group.ID,
		Game:            game,
		RequestedSlipID: f.slip.ID,
		Now:             testNow,
	})
	require.NoError(t, err)
	require.Empty(t, targets.Reason)
	require.Len(t, targets.Targets, 3)

	first, second, draft := targets.Targets[0], targets.Targets[1], targets.Targets[2]
	assert.Equal(t, slips.AddTargetSlip, first.Kind)
	assert.Equal(t, f.slip.ID, first.SlipID)
	assert.Equal(t, f.slip.Name, first.Name)
	assert.Equal(t, "1/2 picked", first.Summary)
	assert.Equal(t, fmt.Sprintf("/slips/%d/legs", f.slip.ID), first.PostURL)

	assert.Equal(t, slips.AddTargetSlip, second.Kind)
	assert.Equal(t, newer.ID, second.SlipID)
	assert.Equal(t, "Newer Open Slip", second.Name)
	assert.Equal(t, "0/2 picked", second.Summary)

	assert.Equal(t, slips.AddTargetDraft, draft.Kind)
	assert.Zero(t, draft.SlipID)
	assert.Empty(t, draft.Name)
	assert.Empty(t, draft.Summary)
	assert.Equal(t, "/slips/draft/legs", draft.PostURL)

	_, found, err := f.store.DraftSlipForWeek(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	assert.False(t, found, "reading targets must not create a draft")

	// An existing requested draft appears once as the draft target, not as a
	// slip target too.
	draftSlip, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	_, err = f.store.CreateLeg(ctx, db.Leg{
		SlipID:     draftSlip.ID,
		UserID:     f.ada.ID,
		GameID:     &f.upcoming,
		MarketType: "ML",
		Selection:  "Draft pick 1",
		Odds:       -110,
	})
	require.NoError(t, err)

	targets, err = slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
		ViewerID:        f.ada.ID,
		GroupID:         f.group.ID,
		Game:            game,
		RequestedSlipID: draftSlip.ID,
		Now:             testNow,
	})
	require.NoError(t, err)
	require.Empty(t, targets.Reason)
	require.Len(t, targets.Targets, 3)

	draftCount := 0
	for _, target := range targets.Targets {
		if target.Kind == slips.AddTargetDraft {
			draftCount++
			assert.Equal(t, draftSlip.ID, target.SlipID)
			assert.Equal(t, draftSlip.Name, target.Name)
			assert.Equal(t, "1 pick", target.Summary)
			assert.Equal(t, "/slips/draft/legs", target.PostURL)
		} else {
			assert.NotEqual(t, draftSlip.ID, target.SlipID, "a draft must never render as a slip target")
		}
	}
	assert.Equal(t, 1, draftCount)
	assert.Equal(t, slips.AddTargetDraft, targets.Targets[2].Kind)
}

func TestLoadAddTargetsSkipsRequestedSlipFromAnotherGroupAndAnotherPersonsDraft(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	game := loadAddTargetGame(t, f.store, f.upcoming)

	_, err := f.store.JoinByToken(ctx, f.sam.ID, f.group.InviteToken)
	require.NoError(t, err)
	samDraft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.sam.ID)
	require.NoError(t, err)

	otherGroup, err := f.store.Create(ctx, f.kim.ID, "Other Club")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, f.ada.ID, otherGroup.InviteToken)
	require.NoError(t, err)
	otherSlip := createNamedSlip(t, f.store, otherGroup.ID, f.week.ID, "Secret Other Slip", 2, f.kim)

	for _, requestedID := range []int64{otherSlip.ID, samDraft.ID} {
		targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
			ViewerID:        f.ada.ID,
			GroupID:         f.group.ID,
			Game:            game,
			RequestedSlipID: requestedID,
			Now:             testNow,
		})
		require.NoError(t, err)
		require.Len(t, targets.Targets, 2, "only Ada's open slip and her own draft are offered")

		names := make([]string, 0, len(targets.Targets))
		for _, target := range targets.Targets {
			names = append(names, target.Name)
			if target.Kind == slips.AddTargetDraft {
				assert.Zero(t, target.SlipID, "Sam's draft is not Ada's draft")
			}
		}
		assert.NotContains(t, names, "Secret Other Slip")
		assert.NotContains(t, names, samDraft.Name)
		assert.Equal(t, []string{f.slip.Name, ""}, names)
		assert.Equal(t, f.slip.ID, targets.Targets[0].SlipID)
		assert.Equal(t, slips.AddTargetDraft, targets.Targets[1].Kind)
	}

	_, found, err := f.store.DraftSlipForWeek(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestLoadAddTargetsSkipsIneligibleRequestedSlip(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	game := loadAddTargetGame(t, f.store, f.upcoming)
	backup := createNamedSlip(t, f.store, f.group.ID, f.week.ID, "Backup Open Slip", 2, f.ada)
	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))

	targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
		ViewerID:        f.ada.ID,
		GroupID:         f.group.ID,
		Game:            game,
		RequestedSlipID: f.slip.ID,
		Now:             testNow,
	})
	require.NoError(t, err)
	require.Len(t, targets.Targets, 2)
	assert.Equal(t, backup.ID, targets.Targets[0].SlipID)
	assert.Equal(t, slips.AddTargetDraft, targets.Targets[1].Kind)
	assert.NotEqual(t, f.slip.Name, targets.Targets[0].Name)
}

func TestLoadAddTargetsSkipsMissingRequestedSlip(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	game := loadAddTargetGame(t, f.store, f.upcoming)

	targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
		ViewerID:        f.ada.ID,
		GroupID:         f.group.ID,
		Game:            game,
		RequestedSlipID: 999999,
		Now:             testNow,
	})
	require.NoError(t, err)
	require.Empty(t, targets.Reason)
	require.Len(t, targets.Targets, 2)
	assert.Equal(t, slips.AddTargetSlip, targets.Targets[0].Kind)
	assert.Equal(t, f.slip.ID, targets.Targets[0].SlipID)
	assert.Equal(t, slips.AddTargetDraft, targets.Targets[1].Kind)
	assert.Zero(t, targets.Targets[1].SlipID)

	_, found, err := f.store.DraftSlipForWeek(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestLoadAddTargetsReasonsKickedOffAndDraftFull(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	for _, gameID := range []string{f.started, f.atNow} {
		game := loadAddTargetGame(t, f.store, gameID)
		targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
			ViewerID: f.ada.ID,
			GroupID:  f.group.ID,
			Game:     game,
			Now:      testNow,
		})
		require.NoError(t, err)
		assert.Empty(t, targets.Targets)
		assert.Equal(t, slips.AddTargetsReasonKickedOff, targets.Reason)
	}

	draft, err := f.store.FindOrCreateDraftSlip(ctx, f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	for i := 1; i <= slips.MaxDraftLegs; i++ {
		_, err := f.store.CreateLeg(ctx, db.Leg{
			SlipID:     draft.ID,
			UserID:     f.ada.ID,
			GameID:     &f.upcoming,
			MarketType: "ML",
			Selection:  fmt.Sprintf("Draft pick %d", i),
			Odds:       -110,
		})
		require.NoError(t, err)
	}
	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))

	game := loadAddTargetGame(t, f.store, f.upcoming)
	targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
		ViewerID: f.ada.ID,
		GroupID:  f.group.ID,
		Game:     game,
		Now:      testNow,
	})
	require.NoError(t, err)
	assert.Empty(t, targets.Targets)
	assert.Equal(t, slips.AddTargetsReasonDraftFull, targets.Reason)

	// When an open slip can take the leg, the full draft is skipped but the
	// slip stays available and no refusal reason is set.
	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipOpen))
	targets, err = slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
		ViewerID: f.ada.ID,
		GroupID:  f.group.ID,
		Game:     game,
		Now:      testNow,
	})
	require.NoError(t, err)
	require.Len(t, targets.Targets, 1)
	assert.Equal(t, slips.AddTargetSlip, targets.Targets[0].Kind)
	assert.Equal(t, f.slip.ID, targets.Targets[0].SlipID)
	assert.Empty(t, targets.Reason)
}

func TestLoadAddTargetsSkipsPerLegVersusSlipThatRejectsLeg(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	week := createWeek(t, f.store, 10)
	game := loadAddTargetGame(t, f.store, createGame(
		t, f.database, week, "versus-upcoming", "2026-11-15T18:00:00Z",
	))

	versus, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		week.ID,
		nil,
		"Coin-Flip Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.ada.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(40),
				MaxPct:     new(60),
			},
		},
	)
	require.NoError(t, err)

	for _, leg := range []*slips.AddTargetsLeg{
		{HitPct: 25, HasHitPct: true},
		{HasHitPct: false},
	} {
		targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
			ViewerID:        f.ada.ID,
			GroupID:         f.group.ID,
			Game:            game,
			RequestedSlipID: versus.ID,
			Now:             testNow,
			Leg:             leg,
		})
		require.NoError(t, err)
		require.Len(t, targets.Targets, 1)
		assert.Equal(t, slips.AddTargetDraft, targets.Targets[0].Kind,
			"a rejecting Versus slip is not offered even when requested")
	}

	targets, err := slips.LoadAddTargets(ctx, f.store, slips.AddTargetsRequest{
		ViewerID:        f.ada.ID,
		GroupID:         f.group.ID,
		Game:            game,
		RequestedSlipID: versus.ID,
		Now:             testNow,
		Leg:             &slips.AddTargetsLeg{HitPct: 52, HasHitPct: true},
	})
	require.NoError(t, err)
	require.Len(t, targets.Targets, 2)
	assert.Equal(t, slips.AddTargetSlip, targets.Targets[0].Kind)
	assert.Equal(t, versus.ID, targets.Targets[0].SlipID)
	assert.Equal(t, slips.AddTargetDraft, targets.Targets[1].Kind)
}

func TestLoadAddTargetsUsesNowAtKickoff(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	game := loadAddTargetGame(t, f.store, f.upcoming)
	now := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	assert.Equal(t, game.Kickoff, now)

	targets, err := slips.LoadAddTargets(t.Context(), f.store, slips.AddTargetsRequest{
		ViewerID: f.ada.ID,
		GroupID:  f.group.ID,
		Game:     game,
		Now:      now,
	})
	require.NoError(t, err)
	assert.Empty(t, targets.Targets)
	assert.Equal(t, slips.AddTargetsReasonKickedOff, targets.Reason)
}
