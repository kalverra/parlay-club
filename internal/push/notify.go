package push

import (
	"context"
	"fmt"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// The push service is the slip notifier cmd/server wires when a key pair is
// set.
var _ slips.Notifier = (*Service)(nil)

// Notify sends a slip event to the people who should hear about it. It
// satisfies slips.Notifier.
//
// The send runs inside the request that caused the event, because Cloud Run
// throttles CPU once the response goes out. Every message goes to active
// members of the slip only, so one group's picks never reach an outsider.
func (s *Service) Notify(ctx context.Context, e slips.Event) {
	if !s.Enabled() {
		return
	}
	switch e.Kind {
	case slips.EventLegsAdded:
		s.notifyLegsAdded(ctx, e)
	case slips.EventSlipLocked:
		s.notifySlipLocked(ctx, e)
	case slips.EventSlipChangedAfterPlaced:
		s.notifySlipChangedAfterPlaced(ctx, e)
	case slips.EventLegGraded:
		s.notifyLegGraded(ctx, e)
	case slips.EventSlipGraded:
		s.notifySlipGraded(ctx, e)
	}
}

// notifyLegsAdded tells the other members what the actor picked. Versus slips
// suppress this event so opponent picks never leak before kickoff.
func (s *Service) notifyLegsAdded(ctx context.Context, e slips.Event) {
	if e.Count <= 0 {
		return
	}
	slip, actor, ok := s.loadSlipAndActor(ctx, e.SlipID, e.ActorID)
	if !ok || slip.Mode.IsVersus() {
		return
	}
	m := legsAddedMessage(slip, actor.Name, e.Count, e.Selection)
	s.SendToUsers(ctx, s.slipRecipients(ctx, e.SlipID, e.ActorID), m)
}

// notifySlipLocked tells the other members that the slip is finalized and ready
// to place.
func (s *Service) notifySlipLocked(ctx context.Context, e slips.Event) {
	slip, actor, ok := s.loadSlipAndActor(ctx, e.SlipID, e.ActorID)
	if !ok {
		return
	}
	s.SendToUsers(ctx, s.slipRecipients(ctx, e.SlipID, e.ActorID), slipLockedMessage(slip, actor.Name))
}

// notifySlipChangedAfterPlaced warns members who had already marked the slip
// placed that a pick changed. Versus slips suppress cross-member alerts so
// opponent edits stay private before kickoff.
func (s *Service) notifySlipChangedAfterPlaced(ctx context.Context, e slips.Event) {
	recipients := make([]int64, 0, len(e.RecipientIDs))
	for _, id := range e.RecipientIDs {
		if id != 0 && id != e.ActorID {
			recipients = append(recipients, id)
		}
	}
	if len(recipients) == 0 {
		return
	}
	slip, actor, ok := s.loadSlipAndActor(ctx, e.SlipID, e.ActorID)
	if !ok || slip.Mode.IsVersus() {
		return
	}
	s.SendToUsers(ctx, recipients, slipChangedAfterPlacedMessage(slip, actor.Name))
}

func (s *Service) loadSlipAndActor(ctx context.Context, slipID, actorID int64) (db.Slip, db.User, bool) {
	slip, err := s.store.SlipByID(ctx, slipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", slipID).Msg("push: load slip")
		return db.Slip{}, db.User{}, false
	}
	actor, err := s.store.UserByID(ctx, actorID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("user", actorID).Msg("push: load actor")
		return db.Slip{}, db.User{}, false
	}
	return slip, actor, true
}

// notifyLegGraded tells each leg's owner when their legs settle and the other
// members when a friend's legs settle. Each leg outcome is reserved in
// push_log so retries and repeated identical grades stay quiet, while a manual
// flip still notifies once. A manual grader gets no alert, as before.
func (s *Service) notifyLegGraded(ctx context.Context, e slips.Event) {
	fresh := make([]slips.LegGradeEvent, 0, len(e.LegGrades))
	for _, lg := range e.LegGrades {
		if lg.Result != parlay.Won && lg.Result != parlay.Lost {
			continue
		}
		key := fmt.Sprintf("%d:%s", lg.LegID, lg.Result)
		reserved, err := s.store.ReservePushLog(ctx, db.PushLogLegGraded, e.SlipID, 0, key)
		if err != nil {
			s.logger.Warn().Err(err).Int64("slip", e.SlipID).Int64("leg", lg.LegID).Msg("push: reserve leg grade")
			continue
		}
		if reserved {
			fresh = append(fresh, lg)
		}
	}
	if len(fresh) == 0 {
		return
	}
	slip, err := s.store.SlipByID(ctx, e.SlipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", e.SlipID).Msg("push: load slip")
		return
	}
	members, err := s.store.SlipMembers(ctx, e.SlipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", e.SlipID).Msg("push: load members")
		return
	}

	memberIDs := make([]int64, 0, len(members))
	names := make(map[int64]string, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.User.ID)
		names[member.User.ID] = member.User.Name
	}

	ownerOrder := make([]int64, 0, len(fresh))
	byOwner := make(map[int64][]slips.LegGradeEvent)
	for _, lg := range fresh {
		if _, ok := byOwner[lg.UserID]; !ok {
			ownerOrder = append(ownerOrder, lg.UserID)
		}
		byOwner[lg.UserID] = append(byOwner[lg.UserID], lg)
	}

	for _, ownerID := range ownerOrder {
		grades := byOwner[ownerID]
		if ownerID != 0 && ownerID != e.ActorID {
			if m, ok := legGradedMessage(slip, grades, ""); ok {
				s.SendToUsers(ctx, []int64{ownerID}, m)
			}
		}
		recipients := make([]int64, 0, len(memberIDs))
		for _, id := range memberIDs {
			if id != e.ActorID && id != ownerID {
				recipients = append(recipients, id)
			}
		}
		if len(recipients) == 0 {
			continue
		}
		ownerName := names[ownerID]
		if ownerName == "" {
			if owner, err := s.store.UserByID(ctx, ownerID); err == nil {
				ownerName = owner.Name
			} else {
				ownerName = "A friend"
			}
		}
		if m, ok := legGradedMessage(slip, grades, ownerName); ok {
			s.SendToUsers(ctx, recipients, m)
		}
	}
}

// notifySlipGraded tells every member how the slip ended. One reservation in
// push_log makes a later manual correction stay quiet: a missed nudge is fine,
// a doubled one is not.
func (s *Service) notifySlipGraded(ctx context.Context, e slips.Event) {
	slip, err := s.store.SlipByID(ctx, e.SlipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", e.SlipID).Msg("push: load slip")
		return
	}
	m, ok := slipGradedMessage(slip)
	if !ok {
		return
	}
	reserved, err := s.store.ReservePushLog(ctx, db.PushLogGraded, e.SlipID, 0, "")
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", e.SlipID).Msg("push: reserve grade")
		return
	}
	if !reserved {
		return
	}
	s.SendToUsers(ctx, s.slipRecipients(ctx, e.SlipID, 0), m)
}

// slipRecipients returns the slip's members, minus actorID when it is set.
// Inactive people are dropped by the send itself, which joins users.active.
func (s *Service) slipRecipients(ctx context.Context, slipID, actorID int64) []int64 {
	memberIDs, err := s.store.SlipMemberIDs(ctx, slipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", slipID).Msg("push: load members")
		return nil
	}
	recipients := make([]int64, 0, len(memberIDs))
	for _, id := range memberIDs {
		if id != actorID {
			recipients = append(recipients, id)
		}
	}
	return recipients
}

// legsAddedMessage describes what was added. One leg names the pick; a batch
// counts them.
func legsAddedMessage(slip db.Slip, actorName string, count int, selection string) Message {
	var body string
	switch {
	case count > 1:
		body = fmt.Sprintf("%s added %d legs", actorName, count)
	case selection != "":
		body = fmt.Sprintf("%s added %s", actorName, selection)
	default:
		body = actorName + " added a leg"
	}
	m := slipMessage(slip, body)
	m.Kind = AlertFriendPick
	return m
}

// slipLockedMessage announces who finalized the slip.
func slipLockedMessage(slip db.Slip, actorName string) Message {
	m := slipMessage(slip, actorName+" finalized the slip. Time to place it.")
	m.Kind = AlertReady
	return m
}

// slipChangedAfterPlacedMessage warns placed members that a pick changed.
func slipChangedAfterPlacedMessage(slip db.Slip, actorName string) Message {
	m := slipMessage(slip, actorName+" changed a pick after you placed it. Check the slip.")
	m.Kind = AlertReady
	m.Tag = fmt.Sprintf("slip-%d-changed", slip.ID)
	return m
}

// legGradedMessage announces one settled leg or collapses a multi-leg batch on
// the same slip into one summary. An empty ownerName addresses the leg owner
// ("Your ..."); otherwise it names the friend ("Sam's ..."). It reports false
// when no WON/LOST legs are present.
func legGradedMessage(slip db.Slip, legGrades []slips.LegGradeEvent, ownerName string) (Message, bool) {
	if len(legGrades) == 0 {
		return Message{}, false
	}
	kind := AlertMyResult
	subject := "Your"
	if ownerName != "" {
		kind = AlertFriendLeg
		subject = ownerName + "'s"
	}
	if len(legGrades) == 1 {
		lg := legGrades[0]
		var verb string
		switch lg.Result {
		case parlay.Won:
			verb = "hit"
		case parlay.Lost:
			verb = "missed"
		default:
			return Message{}, false
		}
		m := slipMessage(slip, fmt.Sprintf("%s %s %s.", subject, lg.Selection, verb))
		m.Kind = kind
		m.Tag = fmt.Sprintf("slip-%d-leg-%d", slip.ID, lg.LegID)
		return m, true
	}

	var won, lost int
	for _, lg := range legGrades {
		switch lg.Result {
		case parlay.Won:
			won++
		case parlay.Lost:
			lost++
		}
	}
	var body string
	switch {
	case won > 0 && lost > 0:
		body = fmt.Sprintf("%s %s hit, %d missed.", subject, legCountLabel(won), lost)
	case won > 0:
		body = fmt.Sprintf("%s %s hit.", subject, legCountLabel(won))
	case lost > 0:
		body = fmt.Sprintf("%s %s missed.", subject, legCountLabel(lost))
	default:
		return Message{}, false
	}
	m := slipMessage(slip, body)
	m.Kind = kind
	if ownerName == "" {
		m.Tag = fmt.Sprintf("slip-%d-legs", slip.ID)
	} else {
		m.Tag = fmt.Sprintf("slip-%d-friends-legs", slip.ID)
	}
	return m, true
}

func legCountLabel(n int) string {
	if n == 1 {
		return "1 leg"
	}
	return fmt.Sprintf("%d legs", n)
}

// slipGradedMessage announces the slip's final result. It reports false for a
// slip that has not been graded.
func slipGradedMessage(slip db.Slip) (Message, bool) {
	if slip.Result != parlay.Won && slip.Result != parlay.Lost &&
		slip.Result != parlay.Push && slip.Result != parlay.Void {
		return Message{}, false
	}
	var body string
	if slip.Mode.IsVersus() {
		body = "Results are in for " + slip.Name
	} else {
		switch slip.Result {
		case parlay.Won:
			body = slip.Name + " cashed!"
		case parlay.Lost:
			body = slip.Name + " came up short."
		case parlay.Push, parlay.Void:
			body = slip.Name + " pushed. Stakes back."
		}
	}
	m := slipMessage(slip, body)
	m.Kind = AlertMyResult
	m.Tag = fmt.Sprintf("slip-%d-graded", slip.ID)
	return m, true
}

// slipMessage titles a notification with the slip's name and points it at the
// slip. One tag per slip replaces an older notification on the device.
func slipMessage(slip db.Slip, body string) Message {
	return Message{
		Title: slip.Name,
		Body:  body,
		URL:   fmt.Sprintf("/slips/%d", slip.ID),
		Tag:   fmt.Sprintf("slip-%d", slip.ID),
	}
}
