// Package slips holds the shared-slip rules from docs/concepts/slips.md
// "Editing and locking". It reads and writes through a Store, so the rules stay
// in one place and the database stays a thin query layer.
package slips

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// DefaultLegsPerMember is the create-slip default when the group has no earlier
// slip to copy.
const DefaultLegsPerMember = 2

// TargetLegs is the slip's full leg count: every member's quota, or the legs
// already on the slip when that is larger. The "x/y Picks" label and the
// analyzer's on-pace projection both read it so they agree on y.
func TargetLegs(members, legsPerMember, legsOnSlip int) int {
	return max(members*legsPerMember, legsOnSlip)
}

// Store is the slice of storage the slip rules need. *db.Store implements it.
type Store interface {
	PreviousSlip(ctx context.Context, groupID, weekID int64) (db.Slip, error)
	SlipMemberIDs(ctx context.Context, slipID int64) ([]int64, error)
	ActiveGroupSlipSchedules(ctx context.Context, groupID int64) ([]db.GroupSlipSchedule, error)
	SkippedScheduleIDsForWeek(ctx context.Context, groupID, weekID int64) (map[int64]bool, error)
	SlipsForWeek(ctx context.Context, groupID, weekID int64) ([]db.Slip, error)
	GamesForWeek(ctx context.Context, weekID int64) ([]db.Game, error)
	Members(ctx context.Context, groupID int64) ([]db.User, error)
	CreateSlipWithOptions(
		ctx context.Context,
		groupID, weekID int64,
		scheduleID *int64,
		name string,
		slateScope db.SlateScope,
		legsPerMember int,
		memberIDs []int64,
		opts db.SlipCreateOptions,
	) (db.Slip, error)
}

var _ Store = (*db.Store)(nil)

// Defaults are the create-slip form values a group copies from its previous
// slip.
type Defaults struct {
	LegsPerMember int
	MemberIDs     []int64
}

// CreateDefaults returns the legs-per-member and members to start a new slip
// with, copied from the group's previous slip: the latest slip in weekID or any
// earlier week. With no previous slip it returns DefaultLegsPerMember and no
// members.
func CreateDefaults(ctx context.Context, store Store, groupID, weekID int64) (Defaults, error) {
	previous, err := store.PreviousSlip(ctx, groupID, weekID)
	if errors.Is(err, db.ErrSlipNotFound) {
		return Defaults{LegsPerMember: DefaultLegsPerMember, MemberIDs: []int64{}}, nil
	}
	if err != nil {
		return Defaults{}, fmt.Errorf("create-slip defaults for group %d in week %d: %w", groupID, weekID, err)
	}

	memberIDs, err := store.SlipMemberIDs(ctx, previous.ID)
	if err != nil {
		return Defaults{}, fmt.Errorf("create-slip defaults for group %d in week %d: %w", groupID, weekID, err)
	}
	return Defaults{LegsPerMember: previous.LegsPerMember, MemberIDs: memberIDs}, nil
}

// EnsureWeekSlips checks for slips matching each active schedule for groupID.
// For any active schedule without a slip in weekID, it creates one with the
// schedule's name, slate scope, legs-per-member, and all active group members.
// When weekID already has stored games, schedules without any upcoming game
// matching their slate scope are skipped so playoff or completed weeks do not
// gain empty or dead slips. Existing slips are never removed or modified. It
// returns all slips for the group in weekID and the slips this call created.
func EnsureWeekSlips(
	ctx context.Context,
	store Store,
	groupID, weekID int64,
	now time.Time,
) ([]db.Slip, []db.Slip, error) {
	schedules, err := store.ActiveGroupSlipSchedules(ctx, groupID)
	if err != nil {
		return nil, nil, fmt.Errorf("ensure week slips for group %d in week %d: %w", groupID, weekID, err)
	}

	existingSlips, err := store.SlipsForWeek(ctx, groupID, weekID)
	if err != nil {
		return nil, nil, fmt.Errorf("ensure week slips for group %d in week %d: %w", groupID, weekID, err)
	}
	if existingSlips == nil {
		existingSlips = []db.Slip{}
	}

	skipped, err := store.SkippedScheduleIDsForWeek(ctx, groupID, weekID)
	if err != nil {
		return nil, nil, fmt.Errorf("ensure week slips for group %d in week %d: %w", groupID, weekID, err)
	}

	var missing []db.GroupSlipSchedule
	for _, sched := range schedules {
		if skipped[sched.ID] {
			continue
		}
		found := false
		for _, slip := range existingSlips {
			if slip.ScheduleID != nil && *slip.ScheduleID == sched.ID {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, sched)
		}
	}

	created := []db.Slip{}
	if len(missing) == 0 {
		return existingSlips, created, nil
	}

	games, err := store.GamesForWeek(ctx, weekID)
	if err != nil {
		return nil, nil, fmt.Errorf("ensure week slips for group %d in week %d: %w", groupID, weekID, err)
	}
	if len(games) > 0 {
		filtered := missing[:0]
		for _, sched := range missing {
			if hasUpcomingMatchingGame(games, sched.SlateScope, now) {
				filtered = append(filtered, sched)
			}
		}
		missing = filtered
		if len(missing) == 0 {
			return existingSlips, created, nil
		}
	}

	members, err := store.Members(ctx, groupID)
	if err != nil {
		return nil, nil, fmt.Errorf("ensure week slips for group %d in week %d: %w", groupID, weekID, err)
	}
	if len(members) == 0 {
		return nil, nil, fmt.Errorf(
			"ensure week slips for group %d in week %d: %w",
			groupID,
			weekID,
			db.ErrSlipMembersRequired,
		)
	}

	memberIDs := make([]int64, len(members))
	for i, m := range members {
		memberIDs[i] = m.ID
	}

	for _, sched := range missing {
		schedID := sched.ID
		createdSlip, err := store.CreateSlipWithOptions(
			ctx,
			groupID,
			weekID,
			&schedID,
			sched.Name,
			sched.SlateScope,
			sched.LegsPerMember,
			memberIDs,
			db.SlipCreateOptions{
				Mode:  sched.Mode,
				Rules: sched.Rules,
			},
		)
		if errors.Is(err, db.ErrSlipNameTaken) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("ensure week slips for group %d in week %d: %w", groupID, weekID, err)
		}
		created = append(created, createdSlip)
	}

	all, err := store.SlipsForWeek(ctx, groupID, weekID)
	if err != nil {
		return nil, nil, err
	}
	return all, created, nil
}

// hasUpcomingMatchingGame reports whether games contains at least one
// non-final game matching scope whose kickoff is still after now.
func hasUpcomingMatchingGame(games []db.Game, scope db.SlateScope, now time.Time) bool {
	for _, g := range FilterGamesByScope(games, scope) {
		if g.Status != db.GameFinal && now.Before(g.Kickoff) {
			return true
		}
	}
	return false
}
