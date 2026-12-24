package push

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// notifySlip is the slip every message test builds on.
var notifySlip = db.Slip{ID: 42, Name: "Sunday Slate"}

func TestLegsAddedMessageNamesOnePickOrCountsABatch(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Message{
		Kind:  AlertFriendPick,
		Title: "Sunday Slate",
		Body:  "Ben added Bills -3.5",
		URL:   "/slips/42",
		Tag:   "slip-42",
	}, legsAddedMessage(notifySlip, "Ben", 1, "Bills -3.5"))

	assert.Equal(t, "Ben added 3 legs", legsAddedMessage(notifySlip, "Ben", 3, "").Body)
	assert.Equal(t, "Ben added a leg", legsAddedMessage(notifySlip, "Ben", 1, "").Body)
}

func TestSlipLockedMessageNamesActorAndInvitesPlacement(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Message{
		Kind:  AlertReady,
		Title: "Sunday Slate",
		Body:  "Ben finalized the slip. Time to place it.",
		URL:   "/slips/42",
		Tag:   "slip-42",
	}, slipLockedMessage(notifySlip, "Ben"))
}

func TestSlipChangedAfterPlacedMessageIncludesActorAndTag(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Message{
		Kind:  AlertReady,
		Title: "Sunday Slate",
		Body:  "Ben changed a pick after you placed it. Check the slip.",
		URL:   "/slips/42",
		Tag:   "slip-42-changed",
	}, slipChangedAfterPlacedMessage(notifySlip, "Ben"))
}

func TestSlipGradedMessageMatchesTheResult(t *testing.T) {
	t.Parallel()

	tests := map[parlay.Result]string{
		parlay.Won:  "Sunday Slate cashed!",
		parlay.Lost: "Sunday Slate came up short.",
		parlay.Push: "Sunday Slate pushed. Stakes back.",
		parlay.Void: "Sunday Slate pushed. Stakes back.",
	}
	for result, body := range tests {
		t.Run(string(result), func(t *testing.T) {
			t.Parallel()

			slip := notifySlip
			slip.Result = result
			message, ok := slipGradedMessage(slip)
			assert.True(t, ok)
			assert.Equal(t, AlertMyResult, message.Kind)
			assert.Equal(t, body, message.Body)
			assert.Equal(t, "slip-42-graded", message.Tag)
		})
	}

	slip := notifySlip
	slip.Result = parlay.Pending
	_, ok := slipGradedMessage(slip)
	assert.False(t, ok, "an ungraded slip sends nothing")
}

func TestLegGradedMessageFormatsSingleAndBatch(t *testing.T) {
	t.Parallel()

	m, ok := legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
	}, "")
	assert.True(t, ok)
	assert.Equal(t, Message{
		Kind:  AlertMyResult,
		Title: "Sunday Slate",
		Body:  "Your Bills -3.5 hit.",
		URL:   "/slips/42",
		Tag:   "slip-42-leg-7",
	}, m)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Lost},
	}, "")
	assert.True(t, ok)
	assert.Equal(t, Message{
		Kind:  AlertMyResult,
		Title: "Sunday Slate",
		Body:  "Your Chiefs ML missed.",
		URL:   "/slips/42",
		Tag:   "slip-42-leg-8",
	}, m)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
	}, "Sam")
	assert.True(t, ok)
	assert.Equal(t, Message{
		Kind:  AlertFriendLeg,
		Title: "Sunday Slate",
		Body:  "Sam's Bills -3.5 hit.",
		URL:   "/slips/42",
		Tag:   "slip-42-leg-7",
	}, m)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Won},
	}, "")
	assert.True(t, ok)
	assert.Equal(t, "Your 2 legs hit.", m.Body)
	assert.Equal(t, "slip-42-legs", m.Tag)
	assert.Equal(t, AlertMyResult, m.Kind)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Lost},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Lost},
	}, "Sam")
	assert.True(t, ok)
	assert.Equal(t, "Sam's 2 legs missed.", m.Body)
	assert.Equal(t, "slip-42-friends-legs", m.Tag)
	assert.Equal(t, AlertFriendLeg, m.Kind)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Won},
		{LegID: 9, Selection: "Over 45.5", Result: parlay.Lost},
	}, "")
	assert.True(t, ok)
	assert.Equal(t, "Your 2 legs hit, 1 missed.", m.Body)

	_, ok = legGradedMessage(notifySlip, nil, "")
	assert.False(t, ok)
}

func TestFriendsLegGradedMessageUsesNeutralSummaryForSeveralOwners(t *testing.T) {
	t.Parallel()

	m, ok := friendsLegGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Lost},
	}, "")
	assert.True(t, ok)
	assert.Equal(t, AlertFriendLeg, m.Kind)
	assert.Equal(t, "Your friends' 1 leg hit, 1 missed.", m.Body)
	assert.Equal(t, "slip-42-friends-legs", m.Tag)

	m, ok = friendsLegGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Won},
	}, "Sam")
	assert.True(t, ok)
	assert.Equal(t, "Sam's 2 legs hit.", m.Body)
}

func TestAllPicksInMessageAnnouncesReadyToFinalize(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Message{
		Kind:  AlertReady,
		Title: "Sunday Slate",
		Body:  "All picks are in. Finalize it when you're ready.",
		URL:   "/slips/42",
		Tag:   "slip-42",
	}, allPicksInMessage(notifySlip))
}

func TestOwnLegMessageAppendsHomeCountWhileAlive(t *testing.T) {
	t.Parallel()

	grades := []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
	}
	m, ok := ownLegGradedMessage(notifySlip, grades, homeCount{won: 3, total: 5})
	require.True(t, ok)
	assert.Equal(t, "Your Bills -3.5 hit. 3 of 5 home.", m.Body)
	assert.Equal(t, "slip-42-leg-7", m.Tag)

	m, ok = ownLegGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Won},
	}, homeCount{won: 3, total: 5})
	require.True(t, ok)
	assert.Equal(t, "Your 2 legs hit. 3 of 5 home.", m.Body)

	m, ok = ownLegGradedMessage(notifySlip, grades, homeCount{won: 3, total: 5, busted: true})
	require.True(t, ok)
	assert.Equal(t, "Your Bills -3.5 hit.", m.Body, "a busted slip skips the home count")

	m, ok = ownLegGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 9, Selection: "Over 45.5", Result: parlay.Lost},
	}, homeCount{won: 3, total: 5})
	require.True(t, ok)
	assert.Equal(t, "Your Over 45.5 missed.", m.Body,
		"a lost leg never reports how many are home")
}

func TestOwnerHomeCountsWholeSlipForCoOpAndOwnerForVersus(t *testing.T) {
	t.Parallel()

	legs := []db.Leg{
		{UserID: 1, Result: parlay.Won},
		{UserID: 1, Result: parlay.Won},
		{UserID: 2, Result: parlay.Won},
		{UserID: 2, Result: parlay.Lost},
	}

	coop := notifySlip
	coop.Mode = db.SlipModeCoOp
	coop.LegsPerMember = 3
	assert.Equal(t, homeCount{won: 3, total: 6, busted: true},
		ownerHome(coop, legs, 1, 2), "a co-op count covers the whole slip and a loss busts it")

	versus := notifySlip
	versus.Mode = db.SlipModeVersus
	versus.LegsPerMember = 3
	assert.Equal(t, homeCount{won: 2, total: 3},
		ownerHome(versus, legs, 1, 2), "a versus count stays on the owner and their own legs")

	clean := []db.Leg{
		{UserID: 1, Result: parlay.Won},
		{UserID: 1, Result: parlay.Won},
		{UserID: 2, Result: parlay.Won},
		{UserID: 2, Result: parlay.Pending},
	}
	assert.Equal(t, homeCount{won: 3, total: 6},
		ownerHome(coop, clean, 1, 2), "the co-op total is at least the members' quota")

	coop.Result = parlay.Lost
	assert.True(t, ownerHome(coop, clean, 1, 2).busted,
		"a busted slip drops the count for later legs")

	versus.Result = parlay.Lost
	assert.True(t, ownerHome(versus, clean, 1, 2).busted,
		"a busted versus slip drops the count for later legs")
}

func TestSlipGradedMessageNamesTheDecidingLeg(t *testing.T) {
	t.Parallel()

	slip := notifySlip
	slip.Result = parlay.Won
	m, ok := slipGradedMessageWithDecidingLeg(slip, &slips.LegGradeEvent{
		UserID:    2,
		Selection: "Bills -3.5",
		Result:    parlay.Won,
	}, map[int64]string{2: "Sam"})
	require.True(t, ok)
	assert.Equal(t, "Sunday Slate cashed! Sam's Bills -3.5 hit.", m.Body)

	slip.Result = parlay.Lost
	m, ok = slipGradedMessageWithDecidingLeg(slip, &slips.LegGradeEvent{
		UserID:    3,
		Selection: "Over 45.5",
		Result:    parlay.Lost,
	}, map[int64]string{3: "Kim"})
	require.True(t, ok)
	assert.Equal(t, "Sunday Slate came up short. Kim's Over 45.5 missed.", m.Body)

	slip.Mode = db.SlipModeVersus
	slip.Result = parlay.Won
	m, ok = slipGradedMessageWithDecidingLeg(slip, &slips.LegGradeEvent{
		UserID:    2,
		Selection: "Bills -3.5",
		Result:    parlay.Won,
	}, map[int64]string{2: "Sam"})
	require.True(t, ok)
	assert.Equal(t, "Results are in for Sunday Slate", m.Body,
		"a Versus result has no single deciding leg")
}

func TestDecidingLegPicksTheSingleCause(t *testing.T) {
	t.Parallel()

	won := slips.LegGradeEvent{LegID: 1, Result: parlay.Won}
	lost := slips.LegGradeEvent{LegID: 2, Result: parlay.Lost}
	otherLost := slips.LegGradeEvent{LegID: 3, Result: parlay.Lost}

	assert.Equal(t, &won, decidingLeg([]slips.LegGradeEvent{won}, parlay.Won, db.SlipModeCoOp))
	assert.Equal(t, &lost, decidingLeg([]slips.LegGradeEvent{won, lost}, parlay.Lost, db.SlipModeCoOp),
		"the single losing leg busts the slip")
	assert.Nil(t, decidingLeg([]slips.LegGradeEvent{won, otherLost, lost}, parlay.Lost, db.SlipModeCoOp),
		"two losing legs leave no single deciding leg")
	assert.Nil(t, decidingLeg([]slips.LegGradeEvent{won, {LegID: 4, Result: parlay.Won}}, parlay.Won, db.SlipModeCoOp),
		"a batch of winners has no single deciding leg")
	assert.Nil(t, decidingLeg([]slips.LegGradeEvent{lost}, parlay.Lost, db.SlipModeVersus))
}

func TestSlipGradedMessageVersusCopy(t *testing.T) {
	t.Parallel()

	for _, res := range []parlay.Result{parlay.Won, parlay.Lost, parlay.Push, parlay.Void} {
		msg, ok := slipGradedMessage(db.Slip{
			ID:     42,
			Name:   "Sunday Duel",
			Mode:   db.SlipModeVersus,
			Result: res,
		})
		assert.True(t, ok, "result %s should produce a message", res)
		assert.Equal(t, "Results are in for Sunday Duel", msg.Body)
		assert.Equal(t, "slip-42-graded", msg.Tag)
		assert.Equal(t, "/slips/42", msg.URL)
		assert.Equal(t, AlertMyResult, msg.Kind)
	}

	_, ok := slipGradedMessage(db.Slip{
		ID:     42,
		Name:   "Sunday Duel",
		Mode:   db.SlipModeVersus,
		Result: parlay.Pending,
	})
	assert.False(t, ok, "ungraded Versus slip must not produce a message")
}

func TestEverySlipMessageHasAKnownAlertKind(t *testing.T) {
	t.Parallel()

	slip := notifySlip
	slip.Result = parlay.Won
	slip.LegsPerMember = 2
	legGrades := []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
	}
	legMessage, ok := legGradedMessage(slip, legGrades, "")
	require.True(t, ok)
	friendLegMessage, ok := legGradedMessage(slip, legGrades, "Sam")
	require.True(t, ok)
	gradedMessage, ok := slipGradedMessage(slip)
	require.True(t, ok)

	messages := map[string]Message{
		"legs added":   legsAddedMessage(slip, "Ben", 1, "Bills -3.5"),
		"slip locked":  slipLockedMessage(slip, "Ben"),
		"changed":      slipChangedAfterPlacedMessage(slip, "Ben"),
		"my leg":       legMessage,
		"friend leg":   friendLegMessage,
		"slip graded":  gradedMessage,
		"new slip":     newSlipOpenedMessage(slip, "Ben"),
		"new slips":    newSlipsOpenedMessage(db.Group{ID: 1, Name: "Sunday Parlay Club"}, 3, 5),
		"all picks in": allPicksInMessage(slip),
	}
	for name, message := range messages {
		assert.NotEmpty(t, message.Kind, "%s must carry an alert kind", name)
		_, known := AlertTypeFor(message.Kind)
		assert.True(t, known, "%s uses a kind from the alert table", name)
	}
}

func TestNewSlipOpenedMessageUsesCreatorOrScheduleWording(t *testing.T) {
	t.Parallel()

	scheduledID := int64(9)
	scheduled := notifySlip
	scheduled.LegsPerMember = 2
	scheduled.ScheduleID = &scheduledID
	assert.Equal(t, Message{
		Kind:  AlertNewSlip,
		Title: "Sunday Slate",
		Body:  "Picks are open. You need 2 legs.",
		URL:   "/slips/42",
		Tag:   "slip-42",
	}, newSlipOpenedMessage(scheduled, "Ben"))

	handMade := notifySlip
	handMade.LegsPerMember = 1
	assert.Equal(t, Message{
		Kind:  AlertNewSlip,
		Title: "Sunday Slate",
		Body:  "Ben started this one. You need 1 leg.",
		URL:   "/slips/42",
		Tag:   "slip-42",
	}, newSlipOpenedMessage(handMade, "Ben"))
}

func TestNewSlipsOpenedMessageCollapsesForTheGroupWeek(t *testing.T) {
	t.Parallel()

	group := db.Group{ID: 7, Name: "Sunday Parlay Club"}
	assert.Equal(t, Message{
		Kind:  AlertNewSlip,
		Title: "Sunday Parlay Club",
		Body:  "3 slips are open. You need 5 legs.",
		URL:   "/groups/7/week",
		Tag:   "group-7-week",
	}, newSlipsOpenedMessage(group, 3, 5))

	assert.Equal(t,
		"1 slip is open. You need 1 leg.",
		newSlipsOpenedMessage(group, 1, 1).Body,
	)
}
