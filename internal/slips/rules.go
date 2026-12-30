package slips

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// Errors a handler can map to a 422 with a short message.
var (
	// ErrNotMember is returned when the acting user is not on the slip.
	ErrNotMember = errors.New("you're not on this slip")
	// ErrNotOwner is returned when a member touches someone else's leg.
	ErrNotOwner = errors.New("that leg belongs to someone else")
	// ErrLegLimit is returned when a member already has legs_per_member legs.
	ErrLegLimit = errors.New("you've already added all your legs")
	// ErrLegsPerMemberTooLow is returned when a lower limit would leave someone
	// with too many legs.
	ErrLegsPerMemberTooLow = errors.New("a member already has more legs than that")
	// ErrKickoffLocked is returned once a leg's game has kicked off.
	ErrKickoffLocked = errors.New("that game already kicked off")
	// ErrGameOutsideScope is returned when a leg's game does not belong to the slip's slate scope.
	ErrGameOutsideScope = errors.New("that game is outside this slip's slate")
	// ErrLegsNotReady is returned when finalizing without every member having
	// legs_per_member legs.
	ErrLegsNotReady = errors.New("everyone needs all their legs before finalizing")
	// ErrSlipNotOpen is returned when a slip setting or pick changes after the slip is finalized.
	ErrSlipNotOpen = errors.New("the slip is locked")
	// ErrNotLocked is returned when reopening or marking placed on an OPEN slip.
	ErrNotLocked = errors.New("the slip is not finalized")
	// ErrMemberHasLegs is returned when a member with legs is removed.
	ErrMemberHasLegs = errors.New("delete their legs first")
	// ErrOwnVote is returned when a member votes on their own leg.
	ErrOwnVote = errors.New("you can't vote on your own pick")
	// ErrVotesClosed is returned when the slip is no longer OPEN.
	ErrVotesClosed = errors.New("votes closed once the slip was finalized")
	// ErrVoteInvalid is returned when a vote is not up, down, or clear.
	ErrVoteInvalid = errors.New("vote must be up, down, or clear")
	// ErrScopeDropsLegs is returned when a slate scope or custom game change would
	// exclude a game that already has legs on the slip.
	ErrScopeDropsLegs = errors.New("remove legs from dropped games first")
	// ErrDeleteConfirmMismatch is returned when a high-friction delete does not
	// match the slip's name.
	ErrDeleteConfirmMismatch = errors.New("type the slip name to confirm deletion")
	// ErrVersusLocked is returned when a Versus slip is mutated at or after its
	// kickoff reveal time (or once it has left OPEN).
	ErrVersusLocked = errors.New("kickoff reveal has happened; edits are locked")
	// ErrVersusNoManualLock is returned when Finalize or Reopen is called on a
	// Versus slip.
	ErrVersusNoManualLock = errors.New("versus slips lock automatically at kickoff")
	// ErrVersusNoVotes is returned when Vote is called on a Versus slip.
	ErrVersusNoVotes = errors.New("voting is disabled on Versus slips")
	// ErrVersusNotReady is returned when a player marks Ready or placed on an
	// open Versus slip without a complete, rule-valid entry.
	ErrVersusNotReady = errors.New("finish all your valid picks before marking Ready")
	// ErrVersusOnly is returned when SetReady is called on a non-Versus slip.
	ErrVersusOnly = errors.New("only Versus slips have a Ready toggle")
	// ErrDraftNotCommitted is returned when a non-draft action targets a DRAFT slip.
	ErrDraftNotCommitted = errors.New("save this draft as a slip first")
	// ErrDraftEmpty is returned when committing a DRAFT slip with no legs.
	ErrDraftEmpty = errors.New("add at least one pick before saving this slip")
	// ErrNotDraft is returned when a draft-only action targets a committed slip.
	ErrNotDraft = errors.New("this slip is already saved")
)

// MaxDraftLegs is the maximum number of picks a user can add to an uncommitted
// Single-Player draft slip.
const MaxDraftLegs = 20

// Publisher tells live listeners that a slip changed. *live.Hub implements it.
type Publisher interface {
	Publish(topic string)
}

// EventKind names a slip change worth telling people about.
type EventKind string

// The events a Notifier can receive.
const (
	// EventLegsAdded fires after AddLeg or AddLegs inserted at least one leg.
	EventLegsAdded EventKind = "legs_added"
	// EventSlipLocked fires when the slip is finalized and becomes LOCKED.
	EventSlipLocked EventKind = "slip_locked"
	// EventSlipChangedAfterPlaced fires when a member changes a pick after
	// other members had already marked the slip as placed.
	EventSlipChangedAfterPlaced EventKind = "slip_changed_after_placed"
	// EventLegGraded fires when a manual or automatic grade settles one or more
	// legs as WON or LOST.
	EventLegGraded EventKind = "leg_graded"
	// EventSlipGraded fires when a manual or automatic grade moves the slip
	// to GRADED.
	EventSlipGraded EventKind = "slip_graded"
	// EventSlipsOpened fires after one or more slips are created for a group.
	EventSlipsOpened EventKind = "slips_opened"
	// EventPicksComplete fires after an add gives every member their full leg
	// quota, replacing legs_added for that moment.
	EventPicksComplete EventKind = "picks_complete"
)

// LegGradeEvent describes one leg that transitioned to WON or LOST.
type LegGradeEvent struct {
	LegID     int64
	UserID    int64
	Selection string
	Result    parlay.Result
}

// Event is one slip change, raised after its transaction commits. It carries
// no message text: the notifier decides who hears about it and what to say.
type Event struct {
	Kind         EventKind
	SlipID       int64
	GroupID      int64           // EventSlipsOpened
	ActorID      int64           // 0 for the automatic grader
	Count        int             // legs added
	Selection    string          // the leg, when Count == 1
	RecipientIDs []int64         // EventSlipChangedAfterPlaced
	LegGrades    []LegGradeEvent // EventLegGraded (WON or LOST only)
	OpenedSlips  []db.Slip       // EventSlipsOpened, all in GroupID
	SlipResult   parlay.Result   // EventLegGraded: new slip result when this grade settles it
}

// Notifier hears about slip changes after they commit. It runs inside the
// request that caused the change, so a send finishes while CPU is available.
type Notifier interface {
	Notify(ctx context.Context, e Event)
}

// Service enforces docs/concepts/slips.md "Editing and locking". Every mutation
// checks the rules, writes the change and one activity entry in a transaction,
// updates the slip's status, then publishes slip:{id} and raises an Event. now
// is injected so the kickoff and locking rules stay testable.
type Service struct {
	store         *db.Store
	publish       Publisher
	notifier      Notifier
	now           func() time.Time
	onGradeChange func(groupID int64)
}

// New builds a Service over store. A nil publisher skips live updates, and a
// nil now uses the wall clock.
func New(store *db.Store, publish Publisher, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{store: store, publish: publish, now: now}
}

// SetNotifier registers the notifier that hears about event-worthy changes. A
// nil notifier disables events. Callers must pass an untyped nil when push is
// off: a typed nil pointer inside the interface is not nil.
func (s *Service) SetNotifier(notifier Notifier) {
	s.notifier = notifier
}

// SetOnGradeChange registers a callback invoked after a transaction commits
// leg or slip grade changes for a group. A nil fn disables the callback.
func (s *Service) SetOnGradeChange(fn func(groupID int64)) {
	s.onGradeChange = fn
}

// NotifySlipsOpened raises one slips_opened event per group for the slips just
// created. Creation paths call it after the write commits, passing only the
// slips their call created so a concurrent visit that lost the insert stays
// quiet.
func (s *Service) NotifySlipsOpened(ctx context.Context, actorID int64, opened []db.Slip) {
	if len(opened) == 0 {
		return
	}
	var order []int64
	byGroup := make(map[int64][]db.Slip)
	for _, slip := range opened {
		if _, seen := byGroup[slip.GroupID]; !seen {
			order = append(order, slip.GroupID)
		}
		byGroup[slip.GroupID] = append(byGroup[slip.GroupID], slip)
	}
	for _, groupID := range order {
		s.notifyEvent(ctx, Event{
			Kind:        EventSlipsOpened,
			GroupID:     groupID,
			ActorID:     actorID,
			OpenedSlips: byGroup[groupID],
		})
	}
}

// AddMember puts userID on the slip. Members can change only while the slip is
// OPEN, adding someone already there changes nothing, and a slip member or
// group member adding themselves is allowed. Everyone else gets ErrNotMember.
func (s *Service) AddMember(ctx context.Context, actorID, slipID, userID int64) error {
	now := s.now()
	changed := false
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, members, err := loadSlip(ctx, tx, slipID, actorID)
		if errors.Is(err, ErrNotMember) && actorID == userID {
			// A group member off the slip may join it themselves.
			slip, actor, members, err = loadJoin(ctx, tx, slipID, actorID)
		}
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if slip.Mode.IsVersus() {
			if err := checkVersusOpen(ctx, tx, slip, now); err != nil {
				return err
			}
		} else if slip.Status != db.SlipOpen {
			return ErrSlipNotOpen
		}
		for _, member := range members {
			if member.User.ID == userID {
				return nil
			}
		}

		added, err := tx.UserByID(ctx, userID)
		if err != nil {
			return err
		}
		if err := tx.AddSlipMember(ctx, slipID, userID); err != nil {
			return err
		}
		message := fmt.Sprintf("%s added %s", actor.User.Name, added.Name)
		if actorID == userID {
			message = actor.User.Name + " joined"
		}
		if _, err := tx.AddActivity(ctx, slipID, &actorID, message); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return fmt.Errorf("add user %d to slip %d: %w", userID, slipID, err)
	}
	if changed {
		s.notify(slipID)
	}
	return nil
}

// RemoveMember takes userID off the slip. Members can change only while the
// slip is OPEN, and a member who still has legs must have them deleted first.
func (s *Service) RemoveMember(ctx context.Context, actorID, slipID, userID int64) error {
	now := s.now()
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, members, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if slip.Mode.IsVersus() {
			if err := checkVersusOpen(ctx, tx, slip, now); err != nil {
				return err
			}
		} else if slip.Status != db.SlipOpen {
			return ErrSlipNotOpen
		}

		var removed *db.SlipMember
		for i := range members {
			if members[i].User.ID == userID {
				removed = &members[i]
				break
			}
		}
		if removed == nil {
			return db.ErrSlipMemberNotFound
		}

		legs, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		for _, leg := range legs {
			if leg.UserID == userID {
				return ErrMemberHasLegs
			}
		}
		if err := tx.DeleteUserVotesForSlip(ctx, slipID, userID); err != nil {
			return err
		}
		if err := tx.RemoveSlipMember(ctx, slipID, userID); err != nil {
			return err
		}
		if err := tx.DeleteLegPlacementSnapshots(ctx, slipID, userID); err != nil {
			return err
		}
		_, err = tx.AddActivity(ctx, slipID, &actorID,
			fmt.Sprintf("%s removed %s", actor.User.Name, removed.User.Name))
		return err
	})
	if err != nil {
		return fmt.Errorf("remove user %d from slip %d: %w", userID, slipID, err)
	}
	s.notify(slipID)
	return nil
}

// UpdateSlip changes a slip's name and legs per member. Both can change only
// while the slip is OPEN, and the limit cannot drop below a member's current
// leg count. One activity entry records what changed; a no-op writes none.
func (s *Service) UpdateSlip(
	ctx context.Context,
	actorID, slipID int64,
	name string,
	legsPerMember int,
) (db.Slip, error) {
	now := s.now()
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
		if slip.Mode.IsVersus() {
			if err := checkVersusOpen(ctx, tx, slip, now); err != nil {
				return err
			}
		} else if slip.Status != db.SlipOpen {
			return ErrSlipNotOpen
		}
		if legsPerMember < slip.LegsPerMember {
			legs, err := tx.LegsForSlip(ctx, slipID)
			if err != nil {
				return err
			}
			counts := make(map[int64]int, len(legs))
			for _, leg := range legs {
				counts[leg.UserID]++
			}
			for _, count := range counts {
				if count > legsPerMember {
					return ErrLegsPerMemberTooLow
				}
			}
		}

		updated, err = tx.UpdateSlip(ctx, slipID, name, legsPerMember)
		if err != nil {
			return err
		}
		if slip.Mode.IsVersus() && updated.LegsPerMember > slip.LegsPerMember {
			for _, m := range members {
				if m.ReadyAt == nil {
					continue
				}
				if err := tx.SetSlipMemberReady(ctx, slipID, m.User.ID, nil); err != nil {
					return err
				}
			}
		}
		message := slipChange(actor.User.Name, slip, updated)
		if message == "" {
			return nil
		}
		if _, err := tx.AddActivity(ctx, slipID, &actorID, message); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return db.Slip{}, fmt.Errorf("update slip %d: %w", slipID, err)
	}
	if changed {
		s.notify(slipID)
	}
	return updated, nil
}

// AddLeg adds one pick for the acting member. Membership, the leg limit,
// kickoff locks, and slip status all apply. The leg's owner is the acting user.
func (s *Service) AddLeg(ctx context.Context, actorID int64, leg db.Leg) (db.Leg, error) {
	now := s.now()
	var (
		created        db.Leg
		placedNotifyID []int64
		isDraft        bool
		isVersus       bool
		picksComplete  bool
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, members, err := loadSlip(ctx, tx, leg.SlipID, actorID)
		if err != nil {
			return err
		}
		isDraft = slip.Status == db.SlipDraft
		isVersus = slip.Mode.IsVersus() && !isDraft
		if err := checkLegEditable(ctx, tx, slip, now, false); err != nil {
			return err
		}

		legs, err := tx.LegsForSlip(ctx, leg.SlipID)
		if err != nil {
			return err
		}
		mine := legsForUser(legs, actorID)
		if len(mine) >= legLimit(slip) {
			return ErrLegLimit
		}
		if err := checkKickoff(ctx, tx, slip, leg.GameID, now); err != nil {
			return err
		}

		if isVersus {
			resolver, err := loadVersusFairProbResolver(ctx, tx, append(slices.Clone(mine), leg))
			if err != nil {
				return err
			}
			pcts, err := ValidateVersusLegs(slip, mine, []db.Leg{leg}, resolver)
			if err != nil {
				return err
			}
			leg.PickHitPct = pcts[0]
		}

		leg.UserID = actorID
		created, err = tx.CreateLeg(ctx, leg)
		if err != nil {
			return err
		}
		if isDraft {
			return nil
		}
		placedNotifyID, err = clearPlacedForEdit(ctx, tx, slip, actorID)
		if err != nil {
			return err
		}
		_, err = tx.AddActivity(ctx, leg.SlipID, &actorID,
			fmt.Sprintf("%s added %s", actor.User.Name, created.Selection))
		if err != nil {
			return err
		}
		picksComplete = slipFilled(slip, members, append(slices.Clone(legs), created))
		return nil
	})
	if err != nil {
		return db.Leg{}, fmt.Errorf("add leg to slip %d: %w", leg.SlipID, err)
	}
	s.notify(leg.SlipID)
	if isDraft {
		return created, nil
	}
	if !isVersus {
		kind := EventLegsAdded
		if picksComplete {
			kind = EventPicksComplete
		}
		s.notifyEvent(ctx, Event{
			Kind:      kind,
			SlipID:    leg.SlipID,
			ActorID:   actorID,
			Count:     1,
			Selection: created.Selection,
		})
	}
	if len(placedNotifyID) > 0 {
		s.notifyEvent(ctx, Event{
			Kind:         EventSlipChangedAfterPlaced,
			SlipID:       leg.SlipID,
			ActorID:      actorID,
			RecipientIDs: placedNotifyID,
		})
	}
	return created, nil
}

// AddLegs atomically adds a batch of picks for the acting member. It requires
// the slip to be OPEN, skips selections already on the
// member's slip (and duplicates within the batch), checks remaining capacity,
// validates kickoff/scope for each new leg, and publishes one slip-updated
// notification if any legs were inserted.
func (s *Service) AddLegs(
	ctx context.Context,
	actorID, slipID int64,
	legs []db.Leg,
) ([]db.Leg, error) {
	if len(legs) == 0 {
		return nil, nil
	}
	now := s.now()
	var (
		created        []db.Leg
		placedNotifyID []int64
		isDraft        bool
		isVersus       bool
		picksComplete  bool
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, members, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		isDraft = slip.Status == db.SlipDraft
		isVersus = slip.Mode.IsVersus() && !isDraft
		if err := checkLegEditable(ctx, tx, slip, now, true); err != nil {
			return err
		}

		existing, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		mine := legsForUser(existing, actorID)

		toInsert := make([]db.Leg, 0, len(legs))
		for _, candidate := range legs {
			if hasSameLegPick(mine, candidate) || hasSameLegPick(toInsert, candidate) {
				continue
			}
			toInsert = append(toInsert, candidate)
		}
		if len(toInsert) == 0 {
			return nil
		}
		if len(mine)+len(toInsert) > legLimit(slip) {
			return ErrLegLimit
		}

		for _, leg := range toInsert {
			if err := checkKickoff(ctx, tx, slip, leg.GameID, now); err != nil {
				return err
			}
		}
		if isVersus {
			allLegs := append(slices.Clone(mine), toInsert...)
			resolver, err := loadVersusFairProbResolver(ctx, tx, allLegs)
			if err != nil {
				return err
			}
			pcts, err := ValidateVersusLegs(slip, mine, toInsert, resolver)
			if err != nil {
				return err
			}
			for i := range toInsert {
				toInsert[i].PickHitPct = pcts[i]
			}
		}

		created = make([]db.Leg, 0, len(toInsert))
		for _, leg := range toInsert {
			leg.SlipID = slipID
			leg.UserID = actorID
			inserted, err := tx.CreateLeg(ctx, leg)
			if err != nil {
				return err
			}
			created = append(created, inserted)
			if !isDraft {
				if _, err := tx.AddActivity(ctx, slipID, &actorID,
					fmt.Sprintf("%s added %s", actor.User.Name, inserted.Selection)); err != nil {
					return err
				}
			}
		}
		if isDraft {
			return nil
		}
		placedNotifyID, err = clearPlacedForEdit(ctx, tx, slip, actorID)
		if err != nil {
			return err
		}
		picksComplete = slipFilled(slip, members, append(slices.Clone(existing), created...))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("add legs to slip %d: %w", slipID, err)
	}
	if len(created) > 0 {
		s.notify(slipID)
		if isDraft {
			return created, nil
		}
		if !isVersus {
			kind := EventLegsAdded
			if picksComplete {
				kind = EventPicksComplete
			}
			event := Event{
				Kind:    kind,
				SlipID:  slipID,
				ActorID: actorID,
				Count:   len(created),
			}
			if len(created) == 1 {
				event.Selection = created[0].Selection
			}
			s.notifyEvent(ctx, event)
		}
		if len(placedNotifyID) > 0 {
			s.notifyEvent(ctx, Event{
				Kind:         EventSlipChangedAfterPlaced,
				SlipID:       slipID,
				ActorID:      actorID,
				RecipientIDs: placedNotifyID,
			})
		}
	}
	return created, nil
}

func hasSameLegPick(existing []db.Leg, candidate db.Leg) bool {
	for _, leg := range existing {
		if sameLegPick(leg, candidate) {
			return true
		}
	}
	return false
}

func sameLegPick(a, b db.Leg) bool {
	if db.StringValue(a.GameID) != "" || db.StringValue(b.GameID) != "" {
		return db.SameSelection(db.LegSelection(a), db.LegSelection(b))
	}
	return a.MarketType == b.MarketType &&
		strings.EqualFold(strings.TrimSpace(a.Selection), strings.TrimSpace(b.Selection))
}

// SetLegResult records one leg's result by hand. Any slip member can grade any
// leg, including one that was already graded. The leg records the acting member
// as its grader, the slip's result and status are recomputed from every leg,
// and one activity entry says what changed.
func (s *Service) SetLegResult(
	ctx context.Context,
	actorID, legID int64,
	result parlay.Result,
) (db.Slip, error) {
	var (
		updated       db.Slip
		slipID        int64
		changed       bool
		gradedNow     bool
		newSlipResult parlay.Result
		legGrade      *LegGradeEvent
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		leg, err := tx.LegByID(ctx, legID)
		if err != nil {
			return err
		}
		slipID = leg.SlipID
		slip, actor, members, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}

		already := leg.Result == result && leg.GradedBy != nil && *leg.GradedBy == actor.User.Name
		if already {
			updated = slip
			return nil
		}
		if err := tx.SetLegResult(ctx, leg.ID, result, actor.User.Name); err != nil {
			return err
		}
		if leg.Result != result && (result == parlay.Won || result == parlay.Lost) {
			legGrade = &LegGradeEvent{
				LegID:     leg.ID,
				UserID:    leg.UserID,
				Selection: leg.Selection,
				Result:    result,
			}
		}

		legs, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		slipResult, status := gradeSlip(slip, legs, members)
		message := fmt.Sprintf("%s set %s to %s", actor.User.Name, leg.Selection, result)
		if _, err := tx.AddActivity(ctx, slipID, &actorID, message); err != nil {
			return err
		}
		if err := tx.SetSlipGrade(ctx, slipID, slipResult, status); err != nil {
			return err
		}
		gradedNow = slip.Status != db.SlipGraded && status == db.SlipGraded
		newSlipResult = slipResult
		updated, err = tx.SlipByID(ctx, slipID)
		changed = true
		return err
	})
	if err != nil {
		return db.Slip{}, fmt.Errorf("set result on leg %d: %w", legID, err)
	}
	if changed {
		s.notify(slipID)
		if legGrade != nil {
			event := Event{
				Kind:      EventLegGraded,
				SlipID:    slipID,
				ActorID:   actorID,
				LegGrades: []LegGradeEvent{*legGrade},
			}
			if gradedNow {
				event.SlipResult = newSlipResult
			}
			s.notifyEvent(ctx, event)
		}
		if gradedNow {
			s.notifyEvent(ctx, Event{Kind: EventSlipGraded, SlipID: slipID, ActorID: actorID})
		}
		if s.onGradeChange != nil {
			s.onGradeChange(updated.GroupID)
		}
	}
	return updated, nil
}

// AutoGraderName is the graded_by value recorded when the automatic grader
// settles a leg.
const AutoGraderName = "auto"

// AutoGrade is one leg outcome produced by the automatic grader.
type AutoGrade struct {
	LegID  int64
	Result parlay.Result
}

// AutoGradeLegs applies automatic grades inside one transaction, updating only
// legs that are still PENDING (so manual grades and prior NEEDS_GRADING marks
// are never overwritten). Each slip with at least one updated leg has its
// result and status recomputed, receives one system activity entry, and is
// published on slip:{id}.
func (s *Service) AutoGradeLegs(ctx context.Context, grades []AutoGrade) error {
	if len(grades) == 0 {
		return nil
	}
	for _, g := range grades {
		if !g.Result.IsLegResult() {
			return fmt.Errorf("auto-grade leg %d: %w", g.LegID, db.ErrLegResultInvalid)
		}
	}

	var (
		slipOrder     []int64
		gradedSlips   []int64
		gradedResults = make(map[int64]parlay.Result)
		groupIDs      []int64
		seenGroups    = make(map[int64]struct{})
		slipLegGrades = make(map[int64][]LegGradeEvent)
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slipChanges := make(map[int64][]string)
		for _, g := range grades {
			if g.Result == parlay.Pending {
				continue
			}
			leg, err := tx.LegByID(ctx, g.LegID)
			if errors.Is(err, db.ErrLegNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			updated, err := tx.SetLegResultIfPending(ctx, g.LegID, g.Result, AutoGraderName)
			if err != nil {
				return err
			}
			if !updated {
				continue
			}
			if _, seen := slipChanges[leg.SlipID]; !seen {
				slipOrder = append(slipOrder, leg.SlipID)
			}
			slipChanges[leg.SlipID] = append(
				slipChanges[leg.SlipID],
				fmt.Sprintf("%s to %s", leg.Selection, g.Result),
			)
			if g.Result == parlay.Won || g.Result == parlay.Lost {
				slipLegGrades[leg.SlipID] = append(slipLegGrades[leg.SlipID], LegGradeEvent{
					LegID:     leg.ID,
					UserID:    leg.UserID,
					Selection: leg.Selection,
					Result:    g.Result,
				})
			}
		}

		for _, slipID := range slipOrder {
			slip, err := tx.SlipByID(ctx, slipID)
			if err != nil {
				return err
			}
			if _, seen := seenGroups[slip.GroupID]; !seen {
				seenGroups[slip.GroupID] = struct{}{}
				groupIDs = append(groupIDs, slip.GroupID)
			}

			legs, err := tx.LegsForSlip(ctx, slipID)
			if err != nil {
				return err
			}
			members, err := tx.SlipMembers(ctx, slipID)
			if err != nil {
				return err
			}
			slipResult, status := gradeSlip(slip, legs, members)
			if err := tx.SetSlipGrade(ctx, slipID, slipResult, status); err != nil {
				return err
			}
			if slip.Status != db.SlipGraded && status == db.SlipGraded {
				gradedSlips = append(gradedSlips, slipID)
				gradedResults[slipID] = slipResult
			}

			changes := slipChanges[slipID]
			message := "Auto-graded " + changes[0]
			if len(changes) > 1 {
				message = fmt.Sprintf("Auto-graded %d legs: %s", len(changes), strings.Join(changes, ", "))
			}
			if _, err := tx.AddActivity(ctx, slipID, nil, message); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("auto-grade legs: %w", err)
	}

	for _, slipID := range slipOrder {
		s.notify(slipID)
		if legGrades := slipLegGrades[slipID]; len(legGrades) > 0 {
			event := Event{
				Kind:      EventLegGraded,
				SlipID:    slipID,
				LegGrades: legGrades,
			}
			if result, ok := gradedResults[slipID]; ok {
				event.SlipResult = result
			}
			s.notifyEvent(ctx, event)
		}
	}
	for _, slipID := range gradedSlips {
		s.notifyEvent(ctx, Event{Kind: EventSlipGraded, SlipID: slipID})
	}
	if s.onGradeChange != nil {
		for _, groupID := range groupIDs {
			s.onGradeChange(groupID)
		}
	}
	return nil
}

// slipFilled reports whether every member has at least their legs-per-member
// quota. The add path uses it to tell when one more pick completes the slip.
func slipFilled(slip db.Slip, members []db.SlipMember, legs []db.Leg) bool {
	if len(members) == 0 {
		return false
	}
	counts := make(map[int64]int, len(members))
	for _, leg := range legs {
		counts[leg.UserID]++
	}
	for _, member := range members {
		if counts[member.User.ID] < slip.LegsPerMember {
			return false
		}
	}
	return true
}

// gradeSlip recomputes a slip's result and status from its legs and members.
func gradeSlip(slip db.Slip, legs []db.Leg, members []db.SlipMember) (parlay.Result, db.SlipStatus) {
	if slip.Mode.IsVersus() {
		return gradeVersusSlip(slip, legs, members)
	}
	result := slipResult(legs)
	if result != parlay.Pending {
		return result, db.SlipGraded
	}
	if slip.Status == db.SlipOpen {
		return result, db.SlipOpen
	}
	if len(membersShort(members, legs, slip.LegsPerMember)) > 0 {
		return result, db.SlipOpen
	}
	return result, db.SlipLocked
}

// gradeVersusSlip waits until every leg of every entered player (complete and
// rule-valid) has a decided result so busted players keep accumulating legs hit
// for podium tiebreaks. Incomplete (DNS) members are ignored.
// Once settled: WON if any player cashed, PUSH if every entered player pushed,
// and LOST if nobody cashed (The House won).
func gradeVersusSlip(slip db.Slip, legs []db.Leg, members []db.SlipMember) (parlay.Result, db.SlipStatus) {
	legsByUser := make(map[int64][]db.Leg, len(members))
	for _, leg := range legs {
		legsByUser[leg.UserID] = append(legsByUser[leg.UserID], leg)
	}

	var (
		entered  int
		anyWon   bool
		anyLost  bool
		anyUndec bool
	)
	for _, member := range members {
		mLegs := legsByUser[member.User.ID]
		if !IsVersusEntryValid(slip, mLegs) {
			continue
		}
		entered++
		for _, leg := range mLegs {
			if leg.Result == parlay.Pending || leg.Result == parlay.NeedsGrading {
				anyUndec = true
			}
		}
		switch slipResult(mLegs) {
		case parlay.Won:
			anyWon = true
		case parlay.Lost:
			anyLost = true
		}
	}

	if entered == 0 {
		return parlay.Pending, db.SlipOpen
	}
	if anyUndec {
		if slip.Status == db.SlipOpen {
			return parlay.Pending, db.SlipOpen
		}
		return parlay.Pending, db.SlipLocked
	}
	if anyWon {
		return parlay.Won, db.SlipGraded
	}
	if !anyLost {
		return parlay.Push, db.SlipGraded
	}
	return parlay.Lost, db.SlipGraded
}

// slipResult grades a slip from its legs: any LOST busts it, a PENDING or
// NEEDS_GRADING leg holds it open, all PUSH or VOID legs make it a push, and
// anything else wins.
func slipResult(legs []db.Leg) parlay.Result {
	pending := false
	counted := false
	for _, leg := range legs {
		switch leg.Result {
		case parlay.Lost:
			return parlay.Lost
		case parlay.Pending, parlay.NeedsGrading:
			pending = true
		}
		counted = counted || leg.Result.Counts()
	}
	if pending {
		return parlay.Pending
	}
	if !counted {
		return parlay.Push
	}
	return parlay.Won
}

// UpdateLeg changes a leg's pick fields. Only the owner can edit it, and the
// slip must be OPEN and the game not kickoff-locked. The owner, slip, result, and
// grader stay put.
func (s *Service) UpdateLeg(ctx context.Context, actorID int64, leg db.Leg) (db.Leg, error) {
	now := s.now()
	var (
		updated        db.Leg
		placedNotifyID []int64
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		existing, err := tx.LegByID(ctx, leg.ID)
		if err != nil {
			return err
		}
		slip, actor, _, err := loadSlip(ctx, tx, existing.SlipID, actorID)
		if err != nil {
			return err
		}
		if existing.UserID != actorID {
			return ErrNotOwner
		}
		isDraft := slip.Status == db.SlipDraft
		if err := checkLegEditable(ctx, tx, slip, now, false); err != nil {
			return err
		}
		if err := checkKickoff(ctx, tx, slip, existing.GameID, now); err != nil {
			return err
		}
		if err := checkKickoff(ctx, tx, slip, leg.GameID, now); err != nil {
			return err
		}

		if !isDraft && slip.Mode.IsVersus() {
			allLegs, err := tx.LegsForSlip(ctx, existing.SlipID)
			if err != nil {
				return err
			}
			others := make([]db.Leg, 0, slip.LegsPerMember)
			for _, candidate := range allLegs {
				if candidate.UserID == actorID && candidate.ID != existing.ID {
					others = append(others, candidate)
				}
			}
			resolver, err := loadVersusFairProbResolver(ctx, tx, append(slices.Clone(others), leg))
			if err != nil {
				return err
			}
			pcts, err := ValidateVersusLegs(slip, others, []db.Leg{leg}, resolver)
			if err != nil {
				return err
			}
			leg.PickHitPct = pcts[0]
		}

		leg.ID = existing.ID
		leg.SlipID = existing.SlipID
		leg.UserID = existing.UserID
		updated, err = tx.UpdateLeg(ctx, leg)
		if err != nil {
			return err
		}
		if isDraft {
			return nil
		}
		// A different pick is a different question, so its votes do not carry
		// over. An odds-only edit keeps them: it is the same pick at a new price.
		if pickChanged(existing, updated) {
			if err := tx.DeleteLegVotes(ctx, updated.ID); err != nil {
				return err
			}
			placedNotifyID, err = clearPlacedForEdit(ctx, tx, slip, actorID)
			if err != nil {
				return err
			}
			// A different pick is a different question, so its reasoning starts clean.
			if _, err := tx.UpdateLegReasoning(ctx, updated.ID, db.LegReasoning{}); err != nil {
				return err
			}
			updated, err = tx.LegByID(ctx, updated.ID)
			if err != nil {
				return err
			}
		}
		message := fmt.Sprintf("%s edited %s", actor.User.Name, updated.Selection)
		if updated.Selection != existing.Selection {
			message = fmt.Sprintf(
				"%s changed %s to %s", actor.User.Name, existing.Selection, updated.Selection)
		}
		_, err = tx.AddActivity(ctx, leg.SlipID, &actorID, message)
		return err
	})
	if err != nil {
		return db.Leg{}, fmt.Errorf("update leg %d: %w", leg.ID, err)
	}
	s.notify(updated.SlipID)
	if len(placedNotifyID) > 0 {
		s.notifyEvent(ctx, Event{
			Kind:         EventSlipChangedAfterPlaced,
			SlipID:       updated.SlipID,
			ActorID:      actorID,
			RecipientIDs: placedNotifyID,
		})
	}
	return updated, nil
}

// Vote records the acting member's vote on someone else's leg: 1 for up, -1
// for down, and 0 to clear it. Only slip members can vote, they cannot vote on
// their own pick, and votes stop once the slip leaves OPEN. Voting writes no
// activity entry, and the same vote again changes nothing.
func (s *Service) Vote(ctx context.Context, actorID, legID int64, value int) error {
	if value != -1 && value != 0 && value != 1 {
		return fmt.Errorf("vote on leg %d: %w", legID, ErrVoteInvalid)
	}
	now := s.now()
	var (
		slipID  int64
		changed bool
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		leg, err := tx.LegByID(ctx, legID)
		if err != nil {
			return err
		}
		slipID = leg.SlipID
		slip, _, _, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if slip.Mode.IsVersus() {
			return ErrVersusNoVotes
		}
		if leg.UserID == actorID {
			return ErrOwnVote
		}
		if slip.Status != db.SlipOpen {
			return ErrVotesClosed
		}

		current, err := tx.LegVoteValue(ctx, legID, actorID)
		if err != nil {
			return err
		}
		if current == value {
			return nil
		}
		if value == 0 {
			if err := tx.ClearLegVote(ctx, legID, actorID); err != nil {
				return err
			}
		} else if err := tx.SetLegVote(ctx, legID, actorID, value, now); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return fmt.Errorf("vote on leg %d: %w", legID, err)
	}
	if changed {
		s.notify(slipID)
	}
	return nil
}

// DeleteLeg removes one of the acting member's legs. A kickoff-locked leg or a
// finalized slip cannot delete it.
func (s *Service) DeleteLeg(ctx context.Context, actorID, legID int64) error {
	now := s.now()
	var (
		slipID         int64
		placedNotifyID []int64
	)
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		existing, err := tx.LegByID(ctx, legID)
		if err != nil {
			return err
		}
		slipID = existing.SlipID
		slip, actor, _, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if existing.UserID != actorID {
			return ErrNotOwner
		}
		isDraft := slip.Status == db.SlipDraft
		if err := checkLegEditable(ctx, tx, slip, now, false); err != nil {
			return err
		}
		if !isDraft {
			if err := checkKickoff(ctx, tx, slip, existing.GameID, now); err != nil {
				return err
			}
		}
		if err := tx.DeleteLeg(ctx, legID); err != nil {
			return err
		}
		if isDraft {
			return nil
		}
		if slip.Mode.IsVersus() && actor.ReadyAt != nil {
			if err := tx.SetSlipMemberReady(ctx, slipID, actorID, nil); err != nil {
				return err
			}
		}
		placedNotifyID, err = clearPlacedForEdit(ctx, tx, slip, actorID)
		if err != nil {
			return err
		}
		_, err = tx.AddActivity(ctx, slipID, &actorID,
			fmt.Sprintf("%s deleted %s", actor.User.Name, existing.Selection))
		return err
	})
	if err != nil {
		return fmt.Errorf("delete leg %d: %w", legID, err)
	}
	s.notify(slipID)
	if len(placedNotifyID) > 0 {
		s.notifyEvent(ctx, Event{
			Kind:         EventSlipChangedAfterPlaced,
			SlipID:       slipID,
			ActorID:      actorID,
			RecipientIDs: placedNotifyID,
		})
	}
	return nil
}

// CommitDraft turns a non-empty DRAFT slip into a real OPEN or LOCKED
// Single-Player slip, inferring legs_per_member from the leg count and custom
// game scope from the legs' distinct games. When name is blank, it picks the
// next default week label ("Week N", "Week N #2", ...).
func (s *Service) CommitDraft(
	ctx context.Context,
	actorID, slipID int64,
	name string,
	lockNow bool,
) (db.Slip, error) {
	now := s.now()
	var updated db.Slip
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, members, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status != db.SlipDraft {
			return ErrNotDraft
		}
		if len(members) != 1 || members[0].User.ID != actorID {
			return ErrNotMember
		}

		legs, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		if len(legs) == 0 {
			return ErrDraftEmpty
		}
		if len(legs) > MaxDraftLegs {
			return ErrLegLimit
		}

		seenGames := make(map[string]struct{}, len(legs))
		gameIDs := make([]string, 0, len(legs))
		for _, leg := range legs {
			gameID := strings.TrimSpace(db.StringValue(leg.GameID))
			if gameID == "" {
				continue
			}
			if _, seen := seenGames[gameID]; seen {
				continue
			}
			seenGames[gameID] = struct{}{}
			gameIDs = append(gameIDs, gameID)
		}
		slices.Sort(gameIDs)

		for _, gameID := range gameIDs {
			game, err := tx.GameByID(ctx, gameID)
			if err != nil {
				return err
			}
			if !now.Before(game.Kickoff) {
				return fmt.Errorf("%s @ %s: %w", game.AwayTeam, game.HomeTeam, ErrKickoffLocked)
			}
		}

		scope := db.SlateScopeFullWeek
		if len(gameIDs) > 0 {
			scope = db.SlateScopeCustom
		}

		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			trimmed, err = nextDefaultSlipName(ctx, tx, slip.GroupID, slip.WeekID)
			if err != nil {
				return err
			}
		}

		status := db.SlipOpen
		message := actor.User.Name + " created this slip"
		if lockNow {
			status = db.SlipLocked
			message = actor.User.Name + " created and locked this slip"
		}

		updated, err = tx.CommitDraftSlip(ctx, slipID, trimmed, scope, gameIDs, len(legs), status)
		if err != nil {
			return err
		}
		_, err = tx.AddActivity(ctx, slipID, &actorID, message)
		return err
	})
	if err != nil {
		return db.Slip{}, fmt.Errorf("commit draft %d: %w", slipID, err)
	}
	s.notify(slipID)
	return updated, nil
}

// DiscardDraft deletes the acting member's DRAFT slip and its legs.
func (s *Service) DiscardDraft(ctx context.Context, actorID, slipID int64) error {
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, _, members, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status != db.SlipDraft {
			return ErrNotDraft
		}
		if len(members) != 1 || members[0].User.ID != actorID {
			return ErrNotMember
		}
		return tx.DeleteSlip(ctx, slipID)
	})
	if err != nil {
		return fmt.Errorf("discard draft %d: %w", slipID, err)
	}
	s.notify(slipID)
	return nil
}

// NextDefaultSlipName picks the first unused "Week N", "Week N #2", ... name
// in the group and week.
func NextDefaultSlipName(ctx context.Context, store *db.Store, groupID, weekID int64) (string, error) {
	return nextDefaultSlipName(ctx, store, groupID, weekID)
}

// nextDefaultSlipName picks the first unused "Week N", "Week N #2", ... name
// in the group and week.
func nextDefaultSlipName(ctx context.Context, tx *db.Store, groupID, weekID int64) (string, error) {
	week, err := tx.WeekByID(ctx, weekID)
	if err != nil {
		return "", err
	}
	existing, err := tx.SlipsForWeek(ctx, groupID, weekID)
	if err != nil {
		return "", err
	}
	used := make(map[string]bool, len(existing))
	for _, slip := range existing {
		used[slip.Name] = true
	}
	base := fmt.Sprintf("Week %d", week.WeekNum)
	if !used[base] {
		return base, nil
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s #%d", base, n)
		if !used[candidate] {
			return candidate, nil
		}
	}
}

// Finalize moves an OPEN slip to LOCKED once every member has exactly
// legs_per_member legs. Finalizing an already-LOCKED slip is a no-op.
func (s *Service) Finalize(ctx context.Context, actorID, slipID int64) error {
	var finalizedNow bool
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, members, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if slip.Mode.IsVersus() {
			return ErrVersusNoManualLock
		}
		if slip.Status == db.SlipLocked {
			return nil
		}
		if slip.Status != db.SlipOpen {
			return ErrSlipNotOpen
		}

		legs, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		counts := make(map[int64]int, len(members))
		for _, leg := range legs {
			counts[leg.UserID]++
		}
		for _, member := range members {
			if counts[member.User.ID] != slip.LegsPerMember {
				return ErrLegsNotReady
			}
		}

		if err := tx.SetSlipStatus(ctx, slipID, db.SlipLocked); err != nil {
			return err
		}
		if _, err := tx.AddActivity(ctx, slipID, &actorID,
			actor.User.Name+" finalized the slip"); err != nil {
			return err
		}
		finalizedNow = true
		return nil
	})
	if err != nil {
		return fmt.Errorf("finalize slip %d: %w", slipID, err)
	}
	if finalizedNow {
		s.notify(slipID)
		s.notifyEvent(ctx, Event{Kind: EventSlipLocked, SlipID: slipID, ActorID: actorID})
	}
	return nil
}

// Reopen moves a LOCKED slip back to OPEN so members can edit picks. Existing
// placed_at timestamps stay intact until a leg actually changes.
func (s *Service) Reopen(ctx context.Context, actorID, slipID int64) error {
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, _, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if slip.Mode.IsVersus() {
			return ErrVersusNoManualLock
		}
		if slip.Status != db.SlipLocked {
			return ErrNotLocked
		}
		if err := tx.SetSlipStatus(ctx, slipID, db.SlipOpen); err != nil {
			return err
		}
		_, err = tx.AddActivity(ctx, slipID, &actorID,
			"reopened by "+actor.User.Name)
		return err
	})
	if err != nil {
		return fmt.Errorf("reopen slip %d: %w", slipID, err)
	}
	s.notify(slipID)
	return nil
}

// SetPlaced marks or unmarks actorID as having placed the slip. Co-Op slips
// must be non-OPEN. Versus slips allow a member to mark placed before kickoff
// once their own entry is complete and rule-valid. It no-ops when the state is
// unchanged and publishes slip:{id} without writing an activity entry.
func (s *Service) SetPlaced(ctx context.Context, actorID, slipID int64, placed bool) error {
	now := s.now()
	var changed bool
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, _, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if slip.Mode.IsVersus() {
			if slip.Status == db.SlipOpen && placed {
				legs, err := tx.LegsForSlip(ctx, slipID)
				if err != nil {
					return err
				}
				if !IsVersusEntryValid(slip, legsForUser(legs, actorID)) {
					return ErrVersusNotReady
				}
			}
		} else if slip.Status == db.SlipOpen {
			return ErrNotLocked
		}
		if (actor.PlacedAt != nil) == placed {
			return nil
		}
		var at *time.Time
		if placed {
			at = &now
		}
		if err := tx.SetSlipMemberPlaced(ctx, slipID, actorID, at); err != nil {
			return err
		}
		if placed {
			if err := capturePlacementSnapshots(ctx, tx, slip, actorID, now); err != nil {
				return err
			}
		} else if err := tx.DeleteLegPlacementSnapshots(ctx, slipID, actorID); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return fmt.Errorf("set placed on slip %d: %w", slipID, err)
	}
	if changed {
		s.notify(slipID)
	}
	return nil
}

// SetReady toggles actorID's ready_at state on an unrevealed Versus slip.
// Marking Ready requires a complete, rule-valid entry; un-readying is always
// allowed before the kickoff reveal.
func (s *Service) SetReady(ctx context.Context, actorID, slipID int64, ready bool) error {
	now := s.now()
	var changed bool
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, actor, _, err := loadSlip(ctx, tx, slipID, actorID)
		if err != nil {
			return err
		}
		if slip.Status == db.SlipDraft {
			return ErrDraftNotCommitted
		}
		if !slip.Mode.IsVersus() {
			return ErrVersusOnly
		}
		if err := checkVersusOpen(ctx, tx, slip, now); err != nil {
			return err
		}
		if (actor.ReadyAt != nil) == ready {
			return nil
		}
		if ready {
			legs, err := tx.LegsForSlip(ctx, slipID)
			if err != nil {
				return err
			}
			if !IsVersusEntryValid(slip, legsForUser(legs, actorID)) {
				return ErrVersusNotReady
			}
		}
		var at *time.Time
		if ready {
			at = &now
		}
		if err := tx.SetSlipMemberReady(ctx, slipID, actorID, at); err != nil {
			return err
		}
		message := actor.User.Name + " is still picking"
		if ready {
			message = actor.User.Name + " is ready"
		}
		if _, err := tx.AddActivity(ctx, slipID, &actorID, message); err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return fmt.Errorf("set ready on slip %d: %w", slipID, err)
	}
	if changed {
		s.notify(slipID)
	}
	return nil
}

// AutoLockVersusIfDue transitions an OPEN Versus slip to LOCKED once its
// kickoff reveal time has passed and at least one member has a complete,
// rule-valid entry. It is idempotent and leaves zero-entry slips OPEN so
// NextStep shows StepClosed.
func (s *Service) AutoLockVersusIfDue(ctx context.Context, slipID int64) error {
	now := s.now()
	var locked bool
	err := s.store.Tx(ctx, func(tx *db.Store) error {
		slip, err := tx.SlipByID(ctx, slipID)
		if err != nil {
			return err
		}
		if !slip.Mode.IsVersus() || slip.Status != db.SlipOpen {
			return nil
		}
		games, err := tx.GamesForWeek(ctx, slip.WeekID)
		if err != nil {
			return err
		}
		if !IsVersusRevealed(slip, games, now) {
			return nil
		}
		members, err := tx.SlipMembers(ctx, slipID)
		if err != nil {
			return err
		}
		legs, err := tx.LegsForSlip(ctx, slipID)
		if err != nil {
			return err
		}
		legsByUser := make(map[int64][]db.Leg, len(members))
		for _, leg := range legs {
			legsByUser[leg.UserID] = append(legsByUser[leg.UserID], leg)
		}
		var validMembers []db.SlipMember
		for _, member := range members {
			if IsVersusEntryValid(slip, legsByUser[member.User.ID]) {
				validMembers = append(validMembers, member)
			}
		}
		if len(validMembers) == 0 {
			return nil
		}
		if err := tx.SetSlipStatus(ctx, slipID, db.SlipLocked); err != nil {
			return err
		}
		for _, member := range validMembers {
			if member.ReadyAt == nil {
				if err := tx.SetSlipMemberReady(ctx, slipID, member.User.ID, &now); err != nil {
					return err
				}
			}
		}
		message := fmt.Sprintf("Kickoff reveal: %d players locked in", len(validMembers))
		if len(validMembers) == 1 {
			message = "Kickoff reveal: 1 player locked in"
		}
		if _, err := tx.AddActivity(ctx, slipID, nil, message); err != nil {
			return err
		}
		locked = true
		return nil
	})
	if err != nil {
		return fmt.Errorf("auto-lock versus slip %d: %w", slipID, err)
	}
	if locked {
		s.notify(slipID)
	}
	return nil
}

func legLimit(slip db.Slip) int {
	if slip.Status == db.SlipDraft {
		return MaxDraftLegs
	}
	return slip.LegsPerMember
}

func checkLegEditable(ctx context.Context, tx *db.Store, slip db.Slip, now time.Time, requireOpen bool) error {
	if slip.Status == db.SlipDraft {
		return nil
	}
	if slip.Mode.IsVersus() {
		return checkVersusOpen(ctx, tx, slip, now)
	}
	if requireOpen && slip.Status != db.SlipOpen {
		return ErrSlipNotOpen
	}
	if slip.Status == db.SlipLocked {
		return ErrSlipNotOpen
	}
	return nil
}

func checkVersusOpen(ctx context.Context, tx *db.Store, slip db.Slip, now time.Time) error {
	if slip.Status != db.SlipOpen {
		return ErrVersusLocked
	}
	games, err := tx.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return err
	}
	if IsVersusRevealed(slip, games, now) {
		return ErrVersusLocked
	}
	return nil
}

func loadVersusFairProbResolver(
	ctx context.Context,
	tx *db.Store,
	legs []db.Leg,
) (*analyzer.FairProbResolver, error) {
	seen := make(map[string]struct{}, len(legs))
	gameIDs := make([]string, 0, len(legs))
	for _, leg := range legs {
		id := db.StringValue(leg.GameID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		gameIDs = append(gameIDs, id)
	}
	if len(gameIDs) == 0 {
		return nil, nil
	}
	odds, err := tx.OddsForGames(ctx, gameIDs)
	if err != nil {
		return nil, err
	}
	return analyzer.NewFairProbResolver(odds), nil
}

func clearPlacedForEdit(ctx context.Context, tx *db.Store, slip db.Slip, actorID int64) ([]int64, error) {
	if slip.Mode.IsVersus() {
		if _, err := tx.ClearSlipMemberPlaced(ctx, slip.ID, actorID); err != nil {
			return nil, err
		}
		if err := tx.DeleteLegPlacementSnapshots(ctx, slip.ID, actorID); err != nil {
			return nil, err
		}
		return nil, nil
	}
	cleared, err := tx.ClearSlipPlaced(ctx, slip.ID)
	if err != nil {
		return nil, err
	}
	if err := tx.DeleteLegPlacementSnapshotsForSlip(ctx, slip.ID); err != nil {
		return nil, err
	}
	var recipients []int64
	for _, id := range cleared {
		if id != actorID {
			recipients = append(recipients, id)
		}
	}
	return recipients, nil
}

// loadSlip reads a slip and its members and finds the acting member.
func loadSlip(
	ctx context.Context,
	store *db.Store,
	slipID, actorID int64,
) (db.Slip, db.SlipMember, []db.SlipMember, error) {
	slip, err := store.SlipByID(ctx, slipID)
	if err != nil {
		return db.Slip{}, db.SlipMember{}, nil, err
	}
	members, err := store.SlipMembers(ctx, slipID)
	if err != nil {
		return db.Slip{}, db.SlipMember{}, nil, err
	}
	for _, member := range members {
		if member.User.ID == actorID {
			return slip, member, members, nil
		}
	}
	return db.Slip{}, db.SlipMember{}, nil, ErrNotMember
}

// loadJoin reads a slip for a group member who is not on it, so a person can
// add themselves. A person outside the group still gets ErrNotMember.
func loadJoin(
	ctx context.Context,
	store *db.Store,
	slipID, actorID int64,
) (db.Slip, db.SlipMember, []db.SlipMember, error) {
	slip, err := store.SlipByID(ctx, slipID)
	if err != nil {
		return db.Slip{}, db.SlipMember{}, nil, err
	}
	member, err := store.IsMember(ctx, slip.GroupID, actorID)
	if err != nil {
		return db.Slip{}, db.SlipMember{}, nil, err
	}
	if !member {
		return db.Slip{}, db.SlipMember{}, nil, ErrNotMember
	}
	actor, err := store.UserByID(ctx, actorID)
	if err != nil {
		return db.Slip{}, db.SlipMember{}, nil, err
	}
	members, err := store.SlipMembers(ctx, slipID)
	if err != nil {
		return db.Slip{}, db.SlipMember{}, nil, err
	}
	return slip, db.SlipMember{User: actor}, members, nil
}

// checkKickoff refuses a game that has kicked off or does not belong to the
// slip's slate scope, unless the slip is for a past week, where history can
// be entered.
func checkKickoff(
	ctx context.Context,
	store *db.Store,
	slip db.Slip,
	gameID *string,
	now time.Time,
) error {
	if gameID == nil {
		return nil
	}
	past, err := store.WeekPast(ctx, slip.WeekID, now)
	if err != nil {
		return err
	}
	if past {
		return nil
	}

	kickoff, err := store.GameKickoff(ctx, *gameID)
	if err != nil {
		return err
	}
	if !now.Before(kickoff) {
		return ErrKickoffLocked
	}
	if slip.SlateScope == db.SlateScopeCustom {
		if !slices.Contains(slip.GameIDs, *gameID) {
			return ErrGameOutsideScope
		}
		return nil
	}
	if !slip.SlateScope.Matches(kickoff) {
		return ErrGameOutsideScope
	}
	return nil
}

// pickChanged reports whether an edit changed the pick itself. Odds-only edits
// and board-synced line/price updates on the same canonical selection preserve
// votes; changing the player, team, market, side, is_alt flag, alt rung, or
// custom OTHER pick clears them.
func pickChanged(before, after db.Leg) bool {
	if before.IsAlt != after.IsAlt {
		return true
	}
	if (before.IsAlt || after.IsAlt) && !db.SameLine(before.Line, after.Line) {
		return true
	}
	exactSamePick := sameText(before.GameID, after.GameID) &&
		before.MarketType == after.MarketType &&
		before.Selection == after.Selection &&
		sameText(before.Team, after.Team) &&
		sameText(before.PlayerName, after.PlayerName) &&
		sameText(before.Side, after.Side) &&
		db.SameLine(before.Line, after.Line)
	if exactSamePick {
		return false
	}
	if before.MarketType != "OTHER" && after.MarketType != "OTHER" &&
		db.SameSelection(db.LegSelection(before), db.LegSelection(after)) {
		return false
	}
	return true
}

// sameText compares two optional leg fields.
func sameText(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// slipChange describes a name or legs-per-member change for the activity feed.
func slipChange(actor string, before, after db.Slip) string {
	nameChanged := before.Name != after.Name
	legsChanged := before.LegsPerMember != after.LegsPerMember
	switch {
	case nameChanged && legsChanged:
		return fmt.Sprintf("%s renamed the slip to %q and set %d legs per member",
			actor, after.Name, after.LegsPerMember)
	case nameChanged:
		return fmt.Sprintf("%s renamed the slip to %q", actor, after.Name)
	case legsChanged:
		return fmt.Sprintf("%s set %d legs per member", actor, after.LegsPerMember)
	default:
		return ""
	}
}

// notify publishes one signal for the slip. The live hub coalesces bursts, so
// a slow reader cannot block a mutation.
func (s *Service) notify(slipID int64) {
	if s.publish == nil {
		return
	}
	s.publish.Publish(fmt.Sprintf("slip:%d", slipID))
}

// notifyEvent hands one committed change to the notifier. A nil notifier
// skips it.
func (s *Service) notifyEvent(ctx context.Context, e Event) {
	if s.notifier == nil {
		return
	}
	s.notifier.Notify(ctx, e)
}
