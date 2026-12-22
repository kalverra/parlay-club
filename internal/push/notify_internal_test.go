package push

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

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
