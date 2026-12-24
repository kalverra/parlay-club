package push

import (
	"context"
	"fmt"
	"sync"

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
	case slips.EventSlipsOpened:
		s.notifySlipsOpened(ctx, e)
	case slips.EventPicksComplete:
		s.notifyPicksComplete(ctx, e)
	}
}

// notifySlipsOpened tells the other members that one or more slips just
// opened for their group. Each slip reserves a push_log row so a repeated
// event or a racing visit cannot announce it twice. One fresh slip opens that
// slip and names the creator; several collapse into one alert per group that
// opens the group's week.
func (s *Service) notifySlipsOpened(ctx context.Context, e slips.Event) {
	fresh := make([]db.Slip, 0, len(e.OpenedSlips))
	for _, slip := range e.OpenedSlips {
		reserved, err := s.store.ReservePushLog(ctx, db.PushLogNewSlip, slip.ID, 0, "")
		if err != nil {
			s.logger.Warn().Err(err).Int64("slip", slip.ID).Msg("push: reserve new slip")
			continue
		}
		if reserved {
			fresh = append(fresh, slip)
		}
	}
	if len(fresh) == 0 {
		return
	}

	groupOrder := make([]int64, 0)
	byGroup := make(map[int64][]db.Slip)
	for _, slip := range fresh {
		if _, seen := byGroup[slip.GroupID]; !seen {
			groupOrder = append(groupOrder, slip.GroupID)
		}
		byGroup[slip.GroupID] = append(byGroup[slip.GroupID], slip)
	}
	var wg sync.WaitGroup
	for _, groupID := range groupOrder {
		groupSlips := byGroup[groupID]
		wg.Go(func() {
			s.notifyGroupSlipsOpened(ctx, groupID, e.ActorID, groupSlips)
		})
	}
	wg.Wait()
}

// notifyGroupSlipsOpened sends the new-slip alert for one group's fresh slips.
func (s *Service) notifyGroupSlipsOpened(
	ctx context.Context,
	groupID, actorID int64,
	fresh []db.Slip,
) {
	if len(fresh) == 1 {
		slip := fresh[0]
		var actorName string
		if slip.ScheduleID == nil {
			actor, err := s.store.UserByID(ctx, actorID)
			if err != nil {
				s.logger.Warn().Err(err).Int64("user", actorID).Msg("push: load actor")
				return
			}
			actorName = actor.Name
		}
		recipients := s.slipRecipients(ctx, slip.ID, actorID)
		if len(recipients) == 0 {
			return
		}
		s.SendToUsers(ctx, recipients, newSlipOpenedMessage(slip, actorName))
		return
	}

	group, err := s.store.GroupByID(ctx, groupID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("group", groupID).Msg("push: load group")
		return
	}

	type delivery struct {
		recipients []int64
		message    Message
	}
	slipsByMember := make(map[int64][]db.Slip)
	memberOrder := make([]int64, 0)
	for _, slip := range fresh {
		ids, err := s.store.SlipMemberIDs(ctx, slip.ID)
		if err != nil {
			s.logger.Warn().Err(err).Int64("slip", slip.ID).Msg("push: load members")
			continue
		}
		for _, id := range ids {
			if _, seen := slipsByMember[id]; !seen {
				memberOrder = append(memberOrder, id)
			}
			slipsByMember[id] = append(slipsByMember[id], slip)
		}
	}

	type summaryKey struct {
		slips int
		legs  int
	}
	recipientsByKey := make(map[summaryKey][]int64)
	keyOrder := make([]summaryKey, 0)
	for _, id := range memberOrder {
		if id == actorID {
			continue
		}
		memberSlips := slipsByMember[id]
		if len(memberSlips) == 0 {
			continue
		}
		legs := 0
		for _, slip := range memberSlips {
			legs += slip.LegsPerMember
		}
		key := summaryKey{slips: len(memberSlips), legs: legs}
		if _, seen := recipientsByKey[key]; !seen {
			keyOrder = append(keyOrder, key)
		}
		recipientsByKey[key] = append(recipientsByKey[key], id)
	}

	sends := make([]delivery, 0, len(keyOrder))
	for _, key := range keyOrder {
		sends = append(sends, delivery{
			recipients: recipientsByKey[key],
			message:    newSlipsOpenedMessage(group, key.slips, key.legs),
		})
	}
	var wg sync.WaitGroup
	for _, send := range sends {
		wg.Go(func() { s.SendToUsers(ctx, send.recipients, send.message) })
	}
	wg.Wait()
}

// notifyPicksComplete handles the add that finishes the slip. A member with
// "Ready to place" on hears only "All picks are in"; anyone else with
// "Friends' picks" on hears the pick alert. The alert sends once per slip
// through push_log. Versus and single-player slips skip it entirely.
func (s *Service) notifyPicksComplete(ctx context.Context, e slips.Event) {
	slip, actor, ok := s.loadSlipAndActor(ctx, e.SlipID, e.ActorID)
	if !ok || slip.Mode.IsVersus() {
		return
	}
	memberIDs, err := s.store.SlipMemberIDs(ctx, e.SlipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", e.SlipID).Msg("push: load members")
		return
	}
	if len(memberIDs) <= 1 {
		return
	}
	recipients := make([]int64, 0, len(memberIDs)-1)
	for _, id := range memberIDs {
		if id != e.ActorID {
			recipients = append(recipients, id)
		}
	}
	if len(recipients) == 0 {
		return
	}

	reserved, err := s.store.ReservePushLog(ctx, db.PushLogAllPicksIn, e.SlipID, 0, "")
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", e.SlipID).Msg("push: reserve all picks in")
	}
	allPicksFresh := err == nil && reserved

	prefsByUser := s.notificationPrefs(ctx, recipients)
	readyRecipients := make([]int64, 0, len(recipients))
	pickRecipients := make([]int64, 0, len(recipients))
	for _, id := range recipients {
		if allPicksFresh && alertEnabled(AlertReady, prefsByUser[id]) {
			readyRecipients = append(readyRecipients, id)
		} else if alertEnabled(AlertFriendPick, prefsByUser[id]) {
			pickRecipients = append(pickRecipients, id)
		}
	}

	type delivery struct {
		recipients []int64
		message    Message
	}
	sends := make([]delivery, 0, 2)
	if len(readyRecipients) > 0 {
		sends = append(sends, delivery{
			recipients: readyRecipients,
			message:    allPicksInMessage(slip),
		})
	}
	if len(pickRecipients) > 0 {
		sends = append(sends, delivery{
			recipients: pickRecipients,
			message:    legsAddedMessage(slip, actor.Name, e.Count, e.Selection),
		})
	}
	var wg sync.WaitGroup
	for _, send := range sends {
		wg.Go(func() { s.SendToUsers(ctx, send.recipients, send.message) })
	}
	wg.Wait()
}

// notificationPrefs reads per-user alert overrides for recipients. A failed
// read logs and returns nil so every lookup falls back to the type's default.
func (s *Service) notificationPrefs(ctx context.Context, userIDs []int64) map[int64]map[string]bool {
	prefs, err := s.store.NotificationPrefsForUsers(ctx, userIDs)
	if err != nil {
		s.logger.Error().Err(err).Msg("push: load notification prefs")
		return nil
	}
	return prefs
}

// alertEnabled reports whether prefs allow kind, using its default when the
// person has no stored choice.
func alertEnabled(kind AlertKind, prefs map[string]bool) bool {
	alertType, ok := AlertTypeFor(kind)
	if !ok {
		return false
	}
	return alertType.Enabled(prefs)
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

// pushDelivery is one message and its recipient list, built before any send
// starts so a multi-message event shares one 3 second cap.
type pushDelivery struct {
	recipients []int64
	message    Message
}

// notifyLegGraded tells each leg's owner when their legs settle and the other
// members when a friend's legs settle, one summary per recipient per kind.
// Each leg outcome is reserved in push_log so retries and repeated identical
// grades stay quiet, while a manual flip still notifies once. A manual grader
// gets no alert, as before. When this grade settles the slip, members with
// "My results" on get only the slip alert (naming the deciding leg when there
// is one) instead of a separate leg alert. All messages are built first and
// sent concurrently so the whole event shares one send cap.
func (s *Service) notifyLegGraded(ctx context.Context, e slips.Event) {
	fresh := s.reserveLegGrades(ctx, e)
	if len(fresh) == 0 {
		return
	}
	slip, memberIDs, names, ok := s.loadSlipMembersForPush(ctx, e.SlipID)
	if !ok {
		return
	}
	valid := s.filterLegGrades(fresh, e.SlipID, names)
	if len(valid) == 0 {
		return
	}
	effectiveSlip, slipSettled := s.claimSlipSettlement(ctx, e, slip)
	allLegs := s.loadSlipLegs(ctx, e.SlipID)
	var prefsByUser map[int64]map[string]bool
	if slipSettled {
		prefsByUser = s.notificationPrefs(ctx, memberIDs)
	}
	deliveries := buildLegGradeDeliveries(legGradeBuild{
		slip:      effectiveSlip,
		event:     e,
		valid:     valid,
		memberIDs: memberIDs,
		names:     names,
		allLegs:   allLegs,
		prefs:     prefsByUser,
		settled:   slipSettled,
	})
	s.sendDeliveries(ctx, deliveries)
}

// reserveLegGrades records one push_log row per fresh WON/LOST leg outcome.
func (s *Service) reserveLegGrades(ctx context.Context, e slips.Event) []slips.LegGradeEvent {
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
	return fresh
}

// loadSlipMembersForPush reads the slip, its member IDs, and their names.
func (s *Service) loadSlipMembersForPush(
	ctx context.Context,
	slipID int64,
) (db.Slip, []int64, map[int64]string, bool) {
	slip, err := s.store.SlipByID(ctx, slipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", slipID).Msg("push: load slip")
		return db.Slip{}, nil, nil, false
	}
	members, err := s.store.SlipMembers(ctx, slipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", slipID).Msg("push: load members")
		return db.Slip{}, nil, nil, false
	}
	memberIDs := make([]int64, 0, len(members))
	names := make(map[int64]string, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.User.ID)
		names[member.User.ID] = member.User.Name
	}
	return slip, memberIDs, names, true
}

// filterLegGrades drops owners who are no longer members of the slip.
func (s *Service) filterLegGrades(
	fresh []slips.LegGradeEvent,
	slipID int64,
	names map[int64]string,
) []slips.LegGradeEvent {
	valid := make([]slips.LegGradeEvent, 0, len(fresh))
	for _, lg := range fresh {
		if _, ok := names[lg.UserID]; !ok {
			s.logger.Warn().
				Int64("slip", slipID).
				Int64("owner", lg.UserID).
				Int64("leg", lg.LegID).
				Msg("push: leg owner is not a slip member")
			continue
		}
		valid = append(valid, lg)
	}
	return valid
}

// claimSlipSettlement reserves the slip's grade row when this leg grade is
// what settled it, and reports whether this event owns the slip alert.
func (s *Service) claimSlipSettlement(
	ctx context.Context,
	e slips.Event,
	slip db.Slip,
) (db.Slip, bool) {
	if e.SlipResult == "" || e.SlipResult == parlay.Pending {
		return slip, false
	}
	reserved, err := s.store.ReservePushLog(ctx, db.PushLogGraded, e.SlipID, 0, "")
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", e.SlipID).Msg("push: reserve grade")
		return slip, false
	}
	if !reserved {
		return slip, false
	}
	slip.Result = e.SlipResult
	return slip, true
}

// loadSlipLegs reads every leg for home counts without failing the alert.
func (s *Service) loadSlipLegs(ctx context.Context, slipID int64) []db.Leg {
	legs, err := s.store.LegsForSlip(ctx, slipID)
	if err != nil {
		s.logger.Warn().Err(err).Int64("slip", slipID).Msg("push: load legs")
		return nil
	}
	return legs
}

// legGradeBuild is everything buildLegGradeDeliveries needs to word one event.
type legGradeBuild struct {
	slip      db.Slip
	event     slips.Event
	valid     []slips.LegGradeEvent
	memberIDs []int64
	names     map[int64]string
	allLegs   []db.Leg
	prefs     map[int64]map[string]bool
	settled   bool
}

// buildLegGradeDeliveries builds the slip alert and per-person leg summaries.
func buildLegGradeDeliveries(b legGradeBuild) []pushDelivery {
	sends := make([]pushDelivery, 0, len(b.memberIDs)+1)
	if b.settled {
		sends = append(sends, slipSettledDeliveries(b)...)
		sends = append(sends, friendLegDeliveries(b)...)
		return sends
	}
	sends = append(sends, ownLegDeliveries(b)...)
	sends = append(sends, friendLegDeliveries(b)...)
	return sends
}

// slipSettledDeliveries builds the single slip alert for everyone but a manual
// grader. The send filter drops people who muted my_result.
func slipSettledDeliveries(b legGradeBuild) []pushDelivery {
	deciding := decidingLeg(b.valid, b.event.SlipResult, b.slip.Mode)
	m, ok := slipGradedMessageWithDecidingLeg(b.slip, deciding, b.names)
	if !ok {
		return nil
	}
	recipients := make([]int64, 0, len(b.memberIDs))
	for _, id := range b.memberIDs {
		if id != b.event.ActorID {
			recipients = append(recipients, id)
		}
	}
	if len(recipients) == 0 {
		return nil
	}
	return []pushDelivery{{recipients: recipients, message: m}}
}

// ownLegDeliveries builds one summary per owner, including the home count
// while the slip and ticket are alive.
func ownLegDeliveries(b legGradeBuild) []pushDelivery {
	ownerOrder := make([]int64, 0, len(b.valid))
	byOwner := make(map[int64][]slips.LegGradeEvent)
	for _, lg := range b.valid {
		if _, ok := byOwner[lg.UserID]; !ok {
			ownerOrder = append(ownerOrder, lg.UserID)
		}
		byOwner[lg.UserID] = append(byOwner[lg.UserID], lg)
	}
	sends := make([]pushDelivery, 0, len(ownerOrder))
	for _, ownerID := range ownerOrder {
		if ownerID == b.event.ActorID {
			continue
		}
		home := ownerHome(b.slip, b.allLegs, ownerID)
		if m, ok := ownLegGradedMessage(b.slip, byOwner[ownerID], home); ok {
			sends = append(sends, pushDelivery{recipients: []int64{ownerID}, message: m})
		}
	}
	return sends
}

// friendLegDeliveries builds one summary per member of friends' settled legs.
// When the slip just settled, members with my_result on get only the slip alert.
func friendLegDeliveries(b legGradeBuild) []pushDelivery {
	sends := make([]pushDelivery, 0, len(b.memberIDs))
	for _, recipientID := range b.memberIDs {
		if recipientID == b.event.ActorID {
			continue
		}
		if b.settled && alertEnabled(AlertMyResult, b.prefs[recipientID]) {
			continue
		}
		friendLegs, owners := friendsLegsFor(b.valid, recipientID)
		if len(friendLegs) == 0 {
			continue
		}
		var ownerName string
		if len(owners) == 1 {
			for ownerID := range owners {
				ownerName = b.names[ownerID]
			}
		}
		if m, ok := friendsLegGradedMessage(b.slip, friendLegs, ownerName); ok {
			sends = append(sends, pushDelivery{recipients: []int64{recipientID}, message: m})
		}
	}
	return sends
}

// friendsLegsFor collects the settled legs recipientID does not own and their
// distinct owners.
func friendsLegsFor(
	valid []slips.LegGradeEvent,
	recipientID int64,
) ([]slips.LegGradeEvent, map[int64]struct{}) {
	friendLegs := make([]slips.LegGradeEvent, 0, len(valid))
	owners := make(map[int64]struct{})
	for _, lg := range valid {
		if lg.UserID == recipientID {
			continue
		}
		friendLegs = append(friendLegs, lg)
		owners[lg.UserID] = struct{}{}
	}
	return friendLegs, owners
}

// sendDeliveries sends all prebuilt messages concurrently under one event.
func (s *Service) sendDeliveries(ctx context.Context, deliveries []pushDelivery) {
	var wg sync.WaitGroup
	for _, send := range deliveries {
		wg.Go(func() { s.SendToUsers(ctx, send.recipients, send.message) })
	}
	wg.Wait()
}

// notifySlipGraded tells every member but a manual grader how the slip ended.
// One reservation in push_log makes a later manual correction stay quiet: a
// missed nudge is fine, a doubled one is not.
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
	s.SendToUsers(ctx, s.slipRecipients(ctx, e.SlipID, e.ActorID), m)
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

// newSlipOpenedMessage announces one newly opened slip. A scheduled slip uses
// the neutral wording; a hand-made one names who started it.
func newSlipOpenedMessage(slip db.Slip, actorName string) Message {
	need := legCountLabel(slip.LegsPerMember)
	body := "Picks are open. You need " + need + "."
	if slip.ScheduleID == nil {
		body = actorName + " started this one. You need " + need + "."
	}
	m := slipMessage(slip, body)
	m.Kind = AlertNewSlip
	return m
}

// newSlipsOpenedMessage collapses several newly opened slips for one group
// into a single alert that opens the group's week.
func newSlipsOpenedMessage(group db.Group, slipCount, legs int) Message {
	verb := "slips are"
	if slipCount == 1 {
		verb = "slip is"
	}
	return Message{
		Kind:  AlertNewSlip,
		Title: group.Name,
		Body:  fmt.Sprintf("%d %s open. You need %s.", slipCount, verb, legCountLabel(legs)),
		URL:   fmt.Sprintf("/groups/%d/week", group.ID),
		Tag:   fmt.Sprintf("group-%d-week", group.ID),
	}
}

// allPicksInMessage announces that every member has their full quota and the
// slip is ready to finalize.
func allPicksInMessage(slip db.Slip) Message {
	m := slipMessage(slip, "All picks are in. Finalize it when you're ready.")
	m.Kind = AlertReady
	return m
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

// homeCount is one leg owner's standing on a slip: how many of their legs are
// home, out of their quota, and whether the slip or their ticket has busted.
type homeCount struct {
	won    int
	total  int
	busted bool
}

// ownerHome counts ownerID's won legs toward their quota. A loss on the slip
// (Co-Op) or on the owner's own ticket (Versus) marks it busted so later leg
// alerts skip the count.
func ownerHome(slip db.Slip, legs []db.Leg, ownerID int64) homeCount {
	home := homeCount{total: slip.LegsPerMember}
	ownCount := 0
	for _, leg := range legs {
		if leg.UserID != ownerID {
			continue
		}
		ownCount++
		switch leg.Result {
		case parlay.Won:
			home.won++
		case parlay.Lost:
			home.busted = true
		}
	}
	if ownCount > home.total {
		home.total = ownCount
	}
	if slip.Result == parlay.Lost {
		home.busted = true
	}
	return home
}

// ownLegGradedMessage formats a leg owner's alert and appends the home count
// while the slip and ticket are still alive.
func ownLegGradedMessage(
	slip db.Slip,
	legGrades []slips.LegGradeEvent,
	home homeCount,
) (Message, bool) {
	m, ok := legGradedMessage(slip, legGrades, "")
	if !ok {
		return Message{}, false
	}
	for _, lg := range legGrades {
		if lg.Result == parlay.Lost {
			return m, true
		}
	}
	if home.busted || home.won <= 0 || home.total <= 0 {
		return m, true
	}
	m.Body = fmt.Sprintf("%s %d of %d home.", m.Body, home.won, home.total)
	return m, true
}

// decidingLeg picks the one leg that settled a Co-Op slip, when the batch
// names a single cause: the only settled leg, or the one losing leg that
// busted it. Versus slips and multi-leg wins have no single deciding leg.
func decidingLeg(
	legGrades []slips.LegGradeEvent,
	result parlay.Result,
	mode db.SlipMode,
) *slips.LegGradeEvent {
	if mode.IsVersus() || len(legGrades) == 0 {
		return nil
	}
	if len(legGrades) == 1 {
		return &legGrades[0]
	}
	if result != parlay.Lost {
		return nil
	}
	var lost *slips.LegGradeEvent
	for i := range legGrades {
		if legGrades[i].Result != parlay.Lost {
			continue
		}
		if lost != nil {
			return nil
		}
		lost = &legGrades[i]
	}
	return lost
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
	batchTag := fmt.Sprintf("slip-%d-legs", slip.ID)
	if ownerName != "" {
		kind = AlertFriendLeg
		subject = ownerName + "'s"
		batchTag = fmt.Sprintf("slip-%d-friends-legs", slip.ID)
	}
	return legSummaryMessage(slip, legGrades, kind, subject, batchTag)
}

// friendsLegGradedMessage summarizes all settled legs one recipient does not
// own in a single friend_leg message. One owner is named ("Sam's 2 legs
// missed."); legs from several owners use a neutral "Your friends'" summary.
func friendsLegGradedMessage(slip db.Slip, legGrades []slips.LegGradeEvent, ownerName string) (Message, bool) {
	if ownerName != "" {
		return legGradedMessage(slip, legGrades, ownerName)
	}
	if len(legGrades) == 0 {
		return Message{}, false
	}
	return legSummaryMessage(
		slip,
		legGrades,
		AlertFriendLeg,
		"Your friends'",
		fmt.Sprintf("slip-%d-friends-legs", slip.ID),
	)
}

// legSummaryMessage formats one settled leg by name or a batch by counts.
func legSummaryMessage(
	slip db.Slip,
	legGrades []slips.LegGradeEvent,
	kind AlertKind,
	subject, batchTag string,
) (Message, bool) {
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
	m.Tag = batchTag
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
	return slipGradedMessageWithDecidingLeg(slip, nil, nil)
}

// slipGradedMessageWithDecidingLeg announces the slip's final result and names
// the deciding leg when the settling grade had one.
func slipGradedMessageWithDecidingLeg(
	slip db.Slip,
	deciding *slips.LegGradeEvent,
	names map[int64]string,
) (Message, bool) {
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
	if deciding != nil && !slip.Mode.IsVersus() {
		var verb string
		switch deciding.Result {
		case parlay.Won:
			verb = "hit"
		case parlay.Lost:
			verb = "missed"
		}
		if verb != "" {
			if owner := names[deciding.UserID]; owner != "" {
				body += fmt.Sprintf(" %s's %s %s.", owner, deciding.Selection, verb)
			} else {
				body += fmt.Sprintf(" %s %s.", deciding.Selection, verb)
			}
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
