package slips_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestEvaluateManageImpact(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	sunUpcoming := db.Game{
		ID:      "sun-upcoming",
		Kickoff: time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC), // Sunday 1pm ET
		Status:  db.GameScheduled,
	}
	sunPast := db.Game{
		ID:      "sun-past",
		Kickoff: time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC),
		Status:  db.GameLive,
	}
	schedID := int64(42)

	ada := db.SlipMember{User: db.User{ID: 1, Name: "Ada"}}
	sam := db.SlipMember{User: db.User{ID: 2, Name: "Sam"}}
	placedAt := now.Add(-10 * time.Minute)
	adaPlaced := db.SlipMember{User: db.User{ID: 1, Name: "Ada"}, PlacedAt: &placedAt}

	adaLeg := db.Leg{ID: 10, UserID: 1, GameID: &sunUpcoming.ID}
	samLeg := db.Leg{ID: 11, UserID: 2, GameID: &sunUpcoming.ID}
	samPastLeg := db.Leg{ID: 12, UserID: 2, GameID: &sunPast.ID}

	t.Run("unused closed recurring slip is low delete tier even for non-slip group member", func(t *testing.T) {
		t.Parallel()
		slip := db.Slip{
			ID:            1,
			ScheduleID:    &schedID,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 2,
			Status:        db.SlipOpen,
		}
		// Sam has 1 of 2 legs, all scoped games are past, viewer (ID 99) is not on the slip.
		impact := slips.EvaluateManageImpact(
			slip,
			[]db.SlipMember{sam},
			[]db.Leg{samPastLeg},
			nil,
			[]db.Game{sunPast},
			3,
			99,
			now,
		)
		assert.True(t, impact.CanEditSettings)
		assert.Equal(t, slips.TierLow, impact.EditTier)
		assert.Equal(t, slips.TierLow, impact.DeleteTier)
		assert.True(t, impact.IsClosed)
		assert.True(t, impact.IsRecurring)
		assert.True(t, impact.IsRecurringGroup)
		assert.Equal(t, 1, impact.OtherMembersLegCount)
	})

	t.Run("open one-off throwaway with viewer own leg is low tier", func(t *testing.T) {
		t.Parallel()
		slip := db.Slip{
			ID:            2,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 1,
			Status:        db.SlipOpen,
		}
		impact := slips.EvaluateManageImpact(
			slip,
			[]db.SlipMember{ada, sam},
			[]db.Leg{adaLeg},
			nil,
			[]db.Game{sunUpcoming},
			2,
			1,
			now,
		)
		assert.True(t, impact.CanEditSettings)
		assert.Equal(t, slips.TierLow, impact.EditTier)
		assert.Equal(t, slips.TierLow, impact.DeleteTier)
		assert.Equal(t, 1, impact.ViewerLegCount)
		assert.Equal(t, 0, impact.OtherMembersLegCount)
	})

	t.Run("solo recurring open slip is low tier", func(t *testing.T) {
		t.Parallel()
		slip := db.Slip{
			ID:            3,
			ScheduleID:    &schedID,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 1,
			Status:        db.SlipOpen,
		}
		impact := slips.EvaluateManageImpact(
			slip,
			[]db.SlipMember{ada},
			nil,
			nil,
			[]db.Game{sunUpcoming},
			1,
			1,
			now,
		)
		assert.True(t, impact.IsRecurring)
		assert.False(t, impact.IsRecurringGroup)
		assert.Equal(t, slips.TierLow, impact.EditTier)
		assert.Equal(t, slips.TierLow, impact.DeleteTier)
	})

	t.Run("active recurring group slip is high edit and high delete tier", func(t *testing.T) {
		t.Parallel()
		slip := db.Slip{
			ID:            4,
			ScheduleID:    &schedID,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 1,
			Status:        db.SlipOpen,
		}
		impact := slips.EvaluateManageImpact(
			slip,
			[]db.SlipMember{ada, sam},
			nil,
			nil,
			[]db.Game{sunUpcoming},
			2,
			1,
			now,
		)
		assert.True(t, impact.CanEditSettings)
		assert.Equal(t, slips.TierHigh, impact.EditTier)
		assert.Equal(t, slips.TierHigh, impact.DeleteTier)
		assert.True(t, impact.IsRecurringGroup)
		assert.False(t, impact.IsClosed)
	})

	t.Run("shared open slip with other members legs is low edit and high delete", func(t *testing.T) {
		t.Parallel()
		slip := db.Slip{
			ID:            5,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 1,
			Status:        db.SlipOpen,
		}
		impact := slips.EvaluateManageImpact(
			slip,
			[]db.SlipMember{ada, sam},
			[]db.Leg{samLeg},
			nil,
			[]db.Game{sunUpcoming},
			2,
			1,
			now,
		)
		assert.True(t, impact.CanEditSettings)
		assert.Equal(t, slips.TierLow, impact.EditTier)
		assert.Equal(t, slips.TierHigh, impact.DeleteTier)
		assert.Equal(t, 1, impact.OtherMembersLegCount)
	})

	t.Run("open slip with placed bet or logged wager is high delete tier", func(t *testing.T) {
		t.Parallel()
		slip := db.Slip{
			ID:            6,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 1,
			Status:        db.SlipOpen,
		}
		withPlaced := slips.EvaluateManageImpact(
			slip,
			[]db.SlipMember{adaPlaced},
			nil,
			nil,
			[]db.Game{sunUpcoming},
			1,
			1,
			now,
		)
		assert.Equal(t, slips.TierHigh, withPlaced.DeleteTier)
		assert.Equal(t, 1, withPlaced.PlacedCount)

		withWager := slips.EvaluateManageImpact(
			slip,
			[]db.SlipMember{ada},
			nil,
			[]db.Wager{{SlipID: 6, UserID: 1, Stake: 10, Odds: 200}},
			[]db.Game{sunUpcoming},
			1,
			1,
			now,
		)
		assert.Equal(t, slips.TierHigh, withWager.DeleteTier)
		assert.Equal(t, 1, withWager.WagerCount)
	})

	t.Run("locked live and graded slips disable structural edits and require high delete tier", func(t *testing.T) {
		t.Parallel()
		locked := db.Slip{
			ID:            7,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 1,
			Status:        db.SlipLocked,
		}
		exportImpact := slips.EvaluateManageImpact(
			locked,
			[]db.SlipMember{ada},
			[]db.Leg{adaLeg},
			nil,
			[]db.Game{sunUpcoming},
			1,
			1,
			now,
		)
		assert.False(t, exportImpact.CanEditSettings)
		assert.False(t, exportImpact.IsLive)
		assert.Equal(t, slips.TierHigh, exportImpact.DeleteTier)

		liveImpact := slips.EvaluateManageImpact(
			locked,
			[]db.SlipMember{ada, sam},
			[]db.Leg{samPastLeg},
			nil,
			[]db.Game{sunPast},
			2,
			1,
			now,
		)
		assert.False(t, liveImpact.CanEditSettings)
		assert.True(t, liveImpact.IsLive)
		assert.Equal(t, slips.TierHigh, liveImpact.DeleteTier)

		graded := db.Slip{
			ID:            8,
			SlateScope:    db.SlateScopeSundayMain,
			LegsPerMember: 1,
			Status:        db.SlipGraded,
			Result:        parlay.Won,
		}
		gradedImpact := slips.EvaluateManageImpact(
			graded,
			[]db.SlipMember{ada},
			[]db.Leg{adaLeg},
			nil,
			[]db.Game{sunUpcoming},
			1,
			1,
			now,
		)
		assert.False(t, gradedImpact.CanEditSettings)
		assert.Equal(t, slips.TierHigh, gradedImpact.DeleteTier)
	})
}

func TestRenameSlip(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	f := newFixture(t)
	_, err := f.store.JoinByToken(ctx, f.sam.ID, f.group.InviteToken)
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, f.kim.ID, f.group.InviteToken)
	require.NoError(t, err)
	f.clearHistory(t)

	// Any group member (even kim, who is not on f.slip) can rename an OPEN slip.
	renamed, err := f.service.RenameSlip(ctx, f.kim.ID, f.slip.ID, "  Sunday Heater  ")
	require.NoError(t, err)
	assert.Equal(t, "Sunday Heater", renamed.Name)
	assert.Equal(t, []string{fmtTopic(f.slip.ID)}, f.published.topics)

	acts, err := f.store.ActivityForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	require.Len(t, acts, 1)
	assert.Equal(t, `Kim renamed the slip to "Sunday Heater"`, acts[0].Message)

	// No-op rename writes no activity and publishes nothing.
	f.clearHistory(t)
	same, err := f.service.RenameSlip(ctx, f.ada.ID, f.slip.ID, "Sunday Heater")
	require.NoError(t, err)
	assert.Equal(t, "Sunday Heater", same.Name)
	assert.Empty(t, f.published.topics)
	acts, err = f.store.ActivityForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, acts)

	// Blank name and duplicate name are rejected.
	_, err = f.service.RenameSlip(ctx, f.ada.ID, f.slip.ID, "   ")
	require.ErrorIs(t, err, db.ErrSlipNameRequired)

	other, err := f.store.CreateSlip(
		ctx, f.group.ID, f.week.ID, nil, "Backup Slip", db.SlateScopeSundayMain, 1, []int64{f.ada.ID},
	)
	require.NoError(t, err)
	_, err = f.service.RenameSlip(ctx, f.ada.ID, f.slip.ID, other.Name)
	require.ErrorIs(t, err, db.ErrSlipNameTaken)

	// Outsider outside the group is rejected.
	outsider := createUser(t, f.store, "Outsider")
	_, err = f.service.RenameSlip(ctx, outsider.ID, f.slip.ID, "Hijacked")
	require.ErrorIs(t, err, slips.ErrNotMember)

	// LOCKED and GRADED slips can still be renamed.
	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))
	renamed, err = f.service.RenameSlip(ctx, f.ada.ID, f.slip.ID, "Locked Heater")
	require.NoError(t, err)
	assert.Equal(t, "Locked Heater", renamed.Name)

	require.NoError(t, f.store.SetSlipGrade(ctx, f.slip.ID, parlay.Won, db.SlipGraded))
	renamed, err = f.service.RenameSlip(ctx, f.sam.ID, f.slip.ID, "Winning Ticket")
	require.NoError(t, err)
	assert.Equal(t, "Winning Ticket", renamed.Name)
}

func TestUpdateSlipSettings(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	f := newFixture(t)
	_, err := f.store.JoinByToken(ctx, f.sam.ID, f.group.InviteToken)
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, f.kim.ID, f.group.InviteToken)
	require.NoError(t, err)

	// Add a Thursday game for scope-drop tests.
	thuGame := createGame(t, f.database, f.week, "thu-game", "2026-11-05T20:15:00Z")

	// Ada adds one leg on f.upcoming (Sunday).
	adaLeg := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "Bills -3.5")

	// Sam votes on Ada's leg and sets a risk vote before being removed.
	require.NoError(t, f.service.Vote(ctx, f.sam.ID, adaLeg.ID, 1))
	require.NoError(t, f.service.SetRiskVote(ctx, f.sam.ID, f.slip.ID, "safe"))
	f.clearHistory(t)

	// Add a second leg for Ada to test ErrLegsPerMemberTooLow when lowering from 2 to 1.
	addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "Bills Over 47.5")
	f.clearHistory(t)

	_, err = f.service.UpdateSlipSettings(ctx, f.ada.ID, f.slip.ID, slips.UpdateSettingsInput{
		Name:          f.slip.Name,
		LegsPerMember: 1,
		MemberIDs:     []int64{f.ada.ID, f.sam.ID},
		SlateScope:    db.SlateScopeSundayMain,
	})
	require.ErrorIs(t, err, slips.ErrLegsPerMemberTooLow)

	// Safety: cannot remove Ada while she has legs.
	_, err = f.service.UpdateSlipSettings(ctx, f.sam.ID, f.slip.ID, slips.UpdateSettingsInput{
		Name:          f.slip.Name,
		LegsPerMember: 2,
		MemberIDs:     []int64{f.sam.ID},
		SlateScope:    db.SlateScopeSundayMain,
	})
	require.ErrorIs(t, err, slips.ErrMemberHasLegs)

	// Safety: cannot switch to Thursday scope or custom games excluding f.upcoming.
	_, err = f.service.UpdateSlipSettings(ctx, f.ada.ID, f.slip.ID, slips.UpdateSettingsInput{
		Name:          f.slip.Name,
		LegsPerMember: 2,
		MemberIDs:     []int64{f.ada.ID, f.sam.ID},
		SlateScope:    db.SlateScopeThursday,
	})
	require.ErrorIs(t, err, slips.ErrScopeDropsLegs)

	_, err = f.service.UpdateSlipSettings(ctx, f.ada.ID, f.slip.ID, slips.UpdateSettingsInput{
		Name:          f.slip.Name,
		LegsPerMember: 2,
		MemberIDs:     []int64{f.ada.ID, f.sam.ID},
		SlateScope:    db.SlateScopeCustom,
		GameIDs:       []string{thuGame},
	})
	require.ErrorIs(t, err, slips.ErrScopeDropsLegs)

	// Safety: cannot add an outsider who is not in the group.
	outsider := createUser(t, f.store, "Outsider")
	_, err = f.service.UpdateSlipSettings(ctx, f.ada.ID, f.slip.ID, slips.UpdateSettingsInput{
		Name:          f.slip.Name,
		LegsPerMember: 2,
		MemberIDs:     []int64{f.ada.ID, outsider.ID},
		SlateScope:    db.SlateScopeSundayMain,
	})
	require.ErrorIs(t, err, slips.ErrNotMember)

	// Valid update: rename, bump legsPerMember to 3, replace Sam with Kim, switch to Custom keeping f.upcoming.
	updated, err := f.service.UpdateSlipSettings(ctx, f.ada.ID, f.slip.ID, slips.UpdateSettingsInput{
		Name:          "Edited Custom Slip",
		LegsPerMember: 3,
		MemberIDs:     []int64{f.ada.ID, f.kim.ID},
		SlateScope:    db.SlateScopeCustom,
		GameIDs:       []string{f.upcoming, thuGame},
	})
	require.NoError(t, err)
	assert.Equal(t, "Edited Custom Slip", updated.Name)
	assert.Equal(t, 3, updated.LegsPerMember)
	assert.Equal(t, db.SlateScopeCustom, updated.SlateScope)
	assert.ElementsMatch(t, []string{f.upcoming, thuGame}, updated.GameIDs)
	assert.Equal(t, []string{fmtTopic(f.slip.ID)}, f.published.topics)

	// Existing legs are preserved.
	legs, err := f.store.LegsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	assert.Len(t, legs, 2)

	// Sam's votes were cleared when Sam was removed.
	members, err := f.store.SlipMembers(ctx, f.slip.ID)
	require.NoError(t, err)
	require.Len(t, members, 2)
	assert.Equal(t, f.ada.ID, members[0].User.ID)
	assert.Equal(t, f.kim.ID, members[1].User.ID)

	riskSummary, err := f.store.RiskVotesForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, riskSummary)

	// Locked slip rejects UpdateSlipSettings.
	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))
	_, err = f.service.UpdateSlipSettings(ctx, f.ada.ID, f.slip.ID, slips.UpdateSettingsInput{
		Name:          "Nope",
		LegsPerMember: 3,
		MemberIDs:     []int64{f.ada.ID, f.kim.ID},
		SlateScope:    db.SlateScopeFullWeek,
	})
	require.ErrorIs(t, err, slips.ErrSlipNotOpen)
}

func TestDeleteSlip(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	t.Run("low-tier throwaway open one-off deletes without typed name", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		var gradeChanges []int64
		f.service.SetOnGradeChange(func(groupID int64) {
			gradeChanges = append(gradeChanges, groupID)
		})

		// Ada's own leg on a one-off slip is still TierLow for Ada.
		addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "Bills -3.5")
		f.clearHistory(t)

		err := f.service.DeleteSlip(ctx, f.ada.ID, f.slip.ID, slips.DeleteSlipInput{})
		require.NoError(t, err)
		assert.Equal(t, []string{fmtTopic(f.slip.ID)}, f.published.topics)
		assert.Empty(t, gradeChanges)

		_, err = f.store.SlipByID(ctx, f.slip.ID)
		require.ErrorIs(t, err, db.ErrSlipNotFound)
	})

	t.Run("stale-tier race rejects empty confirm after another member adds a leg", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		_, err := f.store.JoinByToken(ctx, f.sam.ID, f.group.InviteToken)
		require.NoError(t, err)

		// Sam adds a leg while Ada's page was stale.
		addLeg(t, f.store, f.slip, f.sam, &f.upcoming, "Chiefs -2.5")

		err = f.service.DeleteSlip(ctx, f.ada.ID, f.slip.ID, slips.DeleteSlipInput{ConfirmName: ""})
		require.ErrorIs(t, err, slips.ErrDeleteConfirmMismatch)

		// Slip still exists.
		_, err = f.store.SlipByID(ctx, f.slip.ID)
		require.NoError(t, err)

		// Matching case-insensitive trimmed name succeeds.
		err = f.service.DeleteSlip(ctx, f.ada.ID, f.slip.ID, slips.DeleteSlipInput{
			ConfirmName: "  " + strings.ToLower(f.slip.Name) + "  ",
		})
		require.NoError(t, err)
		_, err = f.store.SlipByID(ctx, f.slip.ID)
		require.ErrorIs(t, err, db.ErrSlipNotFound)
	})

	t.Run("unused closed recurring slip deletes in low tier and stays skipped for week", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		_, err := f.store.JoinByToken(ctx, f.sam.ID, f.group.InviteToken)
		require.NoError(t, err)

		sched, err := f.store.CreateGroupSlipSchedule(ctx, f.group.ID, "Weekly Main", db.SlateScopeSundayMain, 2)
		require.NoError(t, err)
		// Only started game in a dedicated week so the slip is closed.
		closedWeek := createWeek(t, f.store, 10)
		createGame(t, f.database, closedWeek, "closed-game", "2026-11-08T10:00:00Z")

		created, err := slips.EnsureWeekSlips(ctx, f.store, f.group.ID, closedWeek.ID, testNow.Add(-4*time.Hour))
		require.NoError(t, err)
		var targetID int64
		for _, s := range created {
			if s.ScheduleID != nil && *s.ScheduleID == sched.ID {
				targetID = s.ID
				break
			}
		}
		require.NotZero(t, targetID)

		err = f.service.DeleteSlip(ctx, f.ada.ID, targetID, slips.DeleteSlipInput{})
		require.NoError(t, err)

		after, err := slips.EnsureWeekSlips(ctx, f.store, f.group.ID, closedWeek.ID, testNow.Add(-4*time.Hour))
		require.NoError(t, err)
		for _, s := range after {
			if s.ScheduleID != nil {
				assert.NotEqual(t, sched.ID, *s.ScheduleID)
			}
		}
	})

	t.Run("graded delete requires confirm name and triggers onGradeChange", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		var gradeChanges []int64
		f.service.SetOnGradeChange(func(groupID int64) {
			gradeChanges = append(gradeChanges, groupID)
		})

		require.NoError(t, f.store.SetSlipGrade(ctx, f.slip.ID, parlay.Won, db.SlipGraded))

		err := f.service.DeleteSlip(ctx, f.ada.ID, f.slip.ID, slips.DeleteSlipInput{ConfirmName: "wrong"})
		require.ErrorIs(t, err, slips.ErrDeleteConfirmMismatch)
		assert.Empty(t, gradeChanges)

		err = f.service.DeleteSlip(ctx, f.ada.ID, f.slip.ID, slips.DeleteSlipInput{ConfirmName: f.slip.Name})
		require.NoError(t, err)
		assert.Equal(t, []int64{f.group.ID}, gradeChanges)
	})

	t.Run("non-group member cannot delete slip", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		outsider := createUser(t, f.store, "Outsider")
		err := f.service.DeleteSlip(ctx, outsider.ID, f.slip.ID, slips.DeleteSlipInput{ConfirmName: f.slip.Name})
		require.ErrorIs(t, err, slips.ErrNotMember)
	})
}

func fmtTopic(slipID int64) string {
	return fmt.Sprintf("slip:%d", slipID)
}
