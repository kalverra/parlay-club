package slips

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// ImpactTier classifies the confirmation friction required for a slip
// management action.
type ImpactTier string

const (
	// TierLow allows direct edits or a single confirmation prompt.
	TierLow ImpactTier = "low"
	// TierHigh requires explicit warning acknowledgment or typed-name confirmation.
	TierHigh ImpactTier = "high"
)

// SlipImpact summarizes the blast radius and confirmation tier for editing or
// deleting a slip from viewerID's perspective.
type SlipImpact struct {
	CanEditSettings      bool
	EditTier             ImpactTier
	DeleteTier           ImpactTier
	IsRecurring          bool
	IsRecurringGroup     bool
	IsClosed             bool
	IsLive               bool
	TotalLegCount        int
	ViewerLegCount       int
	OtherMembersLegCount int
	MemberCount          int
	PlacedCount          int
	WagerCount           int
}

// UpdateSettingsInput describes a full structural edit to an OPEN slip.
type UpdateSettingsInput struct {
	Name          string
	LegsPerMember int
	MemberIDs     []int64
	SlateScope    db.SlateScope
	GameIDs       []string
}

// DeleteSlipInput carries the confirmation payload for DeleteSlip.
type DeleteSlipInput struct {
	ConfirmName string
}

// EvaluateManageImpact classifies edit and delete friction for slip using its
// current members, legs, wagers, week games, group member count, viewer, and
// clock. It is pure so the Manage slip page and DeleteSlip enforce the same
// rules.
func EvaluateManageImpact(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	wagers []db.Wager,
	games []db.Game,
	groupCount int,
	viewerID int64,
	now time.Time,
) SlipImpact {
	scopedGames := FilterGamesForSlip(games, slip)
	isRecurring := slip.ScheduleID != nil
	isRecurringGroup := isRecurring && groupCount > 1
	isClosed := slip.Status == db.SlipOpen &&
		len(membersShort(members, legs, slip.LegsPerMember)) > 0 &&
		noGamesLeft(scopedGames, now)
	isLive := slip.Status == db.SlipLocked && legGamesStarted(legs, scopedGames, now)

	var viewerLegs, otherLegs int
	for _, leg := range legs {
		if leg.UserID == viewerID {
			viewerLegs++
		} else {
			otherLegs++
		}
	}

	placedCount := 0
	for _, member := range members {
		if member.PlacedAt != nil {
			placedCount++
		}
	}
	wagerCount := len(wagers)

	canEditSettings := slip.Status == db.SlipOpen
	editTier := TierLow
	if canEditSettings && isRecurringGroup && !isClosed {
		editTier = TierHigh
	}

	deleteTier := TierHigh
	switch {
	case isClosed && placedCount == 0 && wagerCount == 0:
		deleteTier = TierLow
	case slip.Status == db.SlipOpen && !isRecurringGroup && otherLegs == 0 && placedCount == 0 && wagerCount == 0:
		deleteTier = TierLow
	}

	return SlipImpact{
		CanEditSettings:      canEditSettings,
		EditTier:             editTier,
		DeleteTier:           deleteTier,
		IsRecurring:          isRecurring,
		IsRecurringGroup:     isRecurringGroup,
		IsClosed:             isClosed,
		IsLive:               isLive,
		TotalLegCount:        len(legs),
		ViewerLegCount:       viewerLegs,
		OtherMembersLegCount: otherLegs,
		MemberCount:          len(members),
		PlacedCount:          placedCount,
		WagerCount:           wagerCount,
	}
}

// RenameSlip changes a committed slip's name for any group member regardless of
// slip status. Unchanged names are a no-op with no activity entry.
func (s *Service) RenameSlip(ctx context.Context, actorID, slipID int64, name string) (db.Slip, error) {
	var (
		updated db.Slip
		changed bool
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, err := tx.SlipByID(ctx, slipID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		isMember, err := tx.IsMember(ctx, slip.GroupID, actorID)
		if err != nil {
			return err
		}
		if !isMember {
			return ErrNotMember
		}

		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			return db.ErrSlipNameRequired
		}
		if trimmed == slip.Name {
			updated = slip
			return nil
		}

		updated, err = tx.UpdateSlipName(ctx, slipID, trimmed)
		if err != nil {
			return err
		}
		actor, err := tx.UserByID(ctx, actorID)
		if err != nil {
			return err
		}
		if _, err := tx.AddActivity(
			ctx,
			slipID,
			&actorID,
			fmt.Sprintf("%s renamed the slip to %q", actor.Name, updated.Name),
		); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return db.Slip{}, fmt.Errorf("rename slip %d: %w", slipID, err)
	}
	if changed {
		s.notify(slipID)
	}
	return updated, nil
}

// UpdateSlipSettings atomically validates and applies name, legs per member,
// membership, and slate scope changes to an OPEN slip without dropping existing
// legs.
func (s *Service) UpdateSlipSettings(
	ctx context.Context,
	actorID, slipID int64,
	input UpdateSettingsInput,
) (db.Slip, error) {
	var (
		updated db.Slip
		changed bool
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, members, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if slip.Status != db.SlipOpen {
			return ErrSlipNotOpen
		}

		name := strings.TrimSpace(input.Name)
		if name == "" {
			return db.ErrSlipNameRequired
		}
		if input.LegsPerMember < 1 || input.LegsPerMember > 5 {
			return db.ErrLegsPerMemberRange
		}
		if !input.SlateScope.Valid() {
			return db.ErrSlateScopeInvalid
		}

		var dedupedGames []string
		if input.SlateScope == db.SlateScopeCustom {
			dedupedGames = dedupeStrings(input.GameIDs)
			if len(dedupedGames) == 0 {
				return db.ErrSlipGamesRequired
			}
		}

		memberIDs := dedupeIDs(input.MemberIDs)
		if len(memberIDs) == 0 {
			return db.ErrSlipMembersRequired
		}
		if err := verifyGroupMembers(ctx, tx, slip.GroupID, memberIDs); err != nil {
			return err
		}

		legs, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		legCounts := countLegsByUser(legs)
		for _, count := range legCounts {
			if count > input.LegsPerMember {
				return ErrLegsPerMemberTooLow
			}
		}

		addedIDs, removedIDs, err := diffSlipMembers(members, memberIDs, legCounts)
		if err != nil {
			return err
		}

		scopeChanged := input.SlateScope != slip.SlateScope ||
			(input.SlateScope == db.SlateScopeCustom && !sameStringSet(dedupedGames, slip.GameIDs))
		if scopeChanged {
			if err := checkLegsInScope(ctx, tx, slip.WeekID, legs, input.SlateScope, dedupedGames); err != nil {
				return err
			}
		}

		nameChanged := name != slip.Name
		legsChanged := input.LegsPerMember != slip.LegsPerMember
		membersChanged := len(addedIDs) > 0 || len(removedIDs) > 0
		if !nameChanged && !legsChanged && !membersChanged && !scopeChanged {
			updated = slip
			return nil
		}

		updated, err = applySlipSettings(
			ctx, tx, slipID, name, input.LegsPerMember, input.SlateScope, dedupedGames,
			nameChanged || legsChanged, scopeChanged, addedIDs, removedIDs,
		)
		if err != nil {
			return err
		}

		msg := settingsChangeMessage(actor.User.Name, nameChanged, legsChanged, membersChanged, scopeChanged)
		if _, err := tx.AddActivity(ctx, slipID, &actorID, msg); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return db.Slip{}, fmt.Errorf("update settings on slip %d: %w", slipID, err)
	}
	if changed {
		s.notify(slipID)
	}
	return updated, nil
}

// DeleteSlip hard-deletes a slip after verifying group membership and
// recomputing EvaluateManageImpact inside the transaction. High-friction deletes
// require ConfirmName to match the slip's name (case-insensitive, trimmed).
func (s *Service) DeleteSlip(ctx context.Context, actorID, slipID int64, input DeleteSlipInput) error {
	now := s.now()
	var deletedSlip db.Slip

	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, err := tx.SlipByID(ctx, slipID)
		if err != nil {
			return err
		}
		isMember, err := tx.IsMember(ctx, slip.GroupID, actorID)
		if err != nil {
			return err
		}
		if !isMember {
			return ErrNotMember
		}

		members, err := tx.SlipMembers(ctx, slipID)
		if err != nil {
			return err
		}
		legs, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		wagers, err := tx.WagersForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		games, err := tx.GamesForWeek(ctx, slip.WeekID)
		if err != nil {
			return err
		}
		groupMembers, err := tx.Members(ctx, slip.GroupID)
		if err != nil {
			return err
		}

		impact := EvaluateManageImpact(slip, members, legs, wagers, games, len(groupMembers), actorID, now)
		if impact.DeleteTier == TierHigh {
			if !strings.EqualFold(strings.TrimSpace(input.ConfirmName), strings.TrimSpace(slip.Name)) {
				return ErrDeleteConfirmMismatch
			}
		}

		if err := tx.DeleteSlip(ctx, slipID); err != nil {
			return err
		}
		deletedSlip = slip
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete slip %d: %w", slipID, err)
	}

	s.notify(slipID)
	if deletedSlip.Status == db.SlipGraded && s.onGradeChange != nil {
		s.onGradeChange(deletedSlip.GroupID)
	}
	return nil
}

func verifyGroupMembers(ctx context.Context, tx *db.Store, groupID int64, memberIDs []int64) error {
	groupMembers, err := tx.Members(ctx, groupID)
	if err != nil {
		return err
	}
	allowed := make(map[int64]bool, len(groupMembers))
	for _, m := range groupMembers {
		allowed[m.ID] = true
	}
	for _, id := range memberIDs {
		if !allowed[id] {
			return ErrNotMember
		}
	}
	return nil
}

func countLegsByUser(legs []db.Leg) map[int64]int {
	counts := make(map[int64]int, len(legs))
	for _, leg := range legs {
		counts[leg.UserID]++
	}
	return counts
}

func diffSlipMembers(
	existing []db.SlipMember,
	targetIDs []int64,
	legCounts map[int64]int,
) (addedIDs, removedIDs []int64, err error) {
	newSet := make(map[int64]bool, len(targetIDs))
	for _, id := range targetIDs {
		newSet[id] = true
	}
	oldSet := make(map[int64]bool, len(existing))
	for _, m := range existing {
		oldSet[m.User.ID] = true
		if !newSet[m.User.ID] {
			if legCounts[m.User.ID] > 0 {
				return nil, nil, ErrMemberHasLegs
			}
			removedIDs = append(removedIDs, m.User.ID)
		}
	}
	for _, id := range targetIDs {
		if !oldSet[id] {
			addedIDs = append(addedIDs, id)
		}
	}
	return addedIDs, removedIDs, nil
}

func checkLegsInScope(
	ctx context.Context,
	tx *db.Store,
	weekID int64,
	legs []db.Leg,
	scope db.SlateScope,
	customGames []string,
) error {
	if len(legs) == 0 {
		return nil
	}
	if scope == db.SlateScopeCustom {
		allowed := make(map[string]bool, len(customGames))
		for _, id := range customGames {
			allowed[id] = true
		}
		for _, leg := range legs {
			if leg.GameID == nil || *leg.GameID == "" {
				continue
			}
			if !allowed[*leg.GameID] {
				return ErrScopeDropsLegs
			}
		}
		return nil
	}

	games, err := tx.GamesForWeek(ctx, weekID)
	if err != nil {
		return err
	}
	byID := make(map[string]db.Game, len(games))
	for _, g := range games {
		byID[g.ID] = g
	}
	for _, leg := range legs {
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		var kickoff time.Time
		if g, ok := byID[*leg.GameID]; ok {
			kickoff = g.Kickoff
		} else {
			kickoff, err = tx.GameKickoff(ctx, *leg.GameID)
			if err != nil {
				return err
			}
		}
		if !scope.Matches(kickoff) {
			return ErrScopeDropsLegs
		}
	}
	return nil
}

func applySlipSettings(
	ctx context.Context,
	tx *db.Store,
	slipID int64,
	name string,
	legsPerMember int,
	scope db.SlateScope,
	customGames []string,
	updateCore, updateScope bool,
	addedIDs, removedIDs []int64,
) (db.Slip, error) {
	var (
		updated db.Slip
		err     error
	)
	if updateCore {
		updated, err = tx.UpdateSlip(ctx, slipID, name, legsPerMember)
		if err != nil {
			return db.Slip{}, err
		}
	}
	if updateScope {
		updated, err = tx.UpdateSlipScope(ctx, slipID, scope, customGames)
		if err != nil {
			return db.Slip{}, err
		}
	}
	for _, userID := range removedIDs {
		if err := tx.DeleteUserVotesForSlip(ctx, slipID, userID); err != nil {
			return db.Slip{}, err
		}
		if err := tx.RemoveSlipMember(ctx, slipID, userID); err != nil {
			return db.Slip{}, err
		}
	}
	for _, userID := range addedIDs {
		if err := tx.AddSlipMember(ctx, slipID, userID); err != nil {
			return db.Slip{}, err
		}
	}
	if updated.ID == 0 {
		updated, err = tx.SlipByID(ctx, slipID)
		if err != nil {
			return db.Slip{}, err
		}
	}
	return updated, nil
}

func settingsChangeMessage(actor string, nameChanged, legsChanged, membersChanged, scopeChanged bool) string {
	var parts []string
	if nameChanged {
		parts = append(parts, "name")
	}
	if legsChanged {
		parts = append(parts, "legs per member")
	}
	if membersChanged {
		parts = append(parts, "members")
	}
	if scopeChanged {
		parts = append(parts, "slate")
	}
	return fmt.Sprintf("%s updated slip settings (%s)", actor, strings.Join(parts, ", "))
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func dedupeIDs(values []int64) []int64 {
	seen := make(map[int64]bool, len(values))
	out := make([]int64, 0, len(values))
	for _, v := range values {
		if v <= 0 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, s := range a {
		set[s] = true
	}
	for _, s := range b {
		if !set[s] {
			return false
		}
	}
	return true
}
