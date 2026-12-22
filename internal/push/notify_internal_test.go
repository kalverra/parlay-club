package push

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// notifySlip is the slip every message test builds on.
var notifySlip = db.Slip{ID: 42, Name: "Sunday Slate"}

func TestLegsAddedMessageNamesOnePickOrCountsABatch(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Message{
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
		Title: "Sunday Slate",
		Body:  "Ben finalized the slip. Time to place it.",
		URL:   "/slips/42",
		Tag:   "slip-42",
	}, slipLockedMessage(notifySlip, "Ben"))
}

func TestSlipChangedAfterPlacedMessageIncludesActorAndTag(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Message{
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
	})
	assert.True(t, ok)
	assert.Equal(t, Message{
		Title: "Sunday Slate",
		Body:  "Bills -3.5 passed!",
		URL:   "/slips/42",
		Tag:   "slip-42-leg-7",
	}, m)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Lost},
	})
	assert.True(t, ok)
	assert.Equal(t, Message{
		Title: "Sunday Slate",
		Body:  "Chiefs ML failed.",
		URL:   "/slips/42",
		Tag:   "slip-42-leg-8",
	}, m)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Won},
	})
	assert.True(t, ok)
	assert.Equal(t, "2 legs passed!", m.Body)
	assert.Equal(t, "slip-42-legs", m.Tag)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Lost},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Lost},
	})
	assert.True(t, ok)
	assert.Equal(t, "2 legs failed.", m.Body)
	assert.Equal(t, "slip-42-legs", m.Tag)

	m, ok = legGradedMessage(notifySlip, []slips.LegGradeEvent{
		{LegID: 7, Selection: "Bills -3.5", Result: parlay.Won},
		{LegID: 8, Selection: "Chiefs ML", Result: parlay.Won},
		{LegID: 9, Selection: "Over 45.5", Result: parlay.Lost},
	})
	assert.True(t, ok)
	assert.Equal(t, "2 legs passed, 1 failed.", m.Body)
	assert.Equal(t, "slip-42-legs", m.Tag)

	_, ok = legGradedMessage(notifySlip, nil)
	assert.False(t, ok)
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
	}

	_, ok := slipGradedMessage(db.Slip{
		ID:     42,
		Name:   "Sunday Duel",
		Mode:   db.SlipModeVersus,
		Result: parlay.Pending,
	})
	assert.False(t, ok, "ungraded Versus slip must not produce a message")
}
