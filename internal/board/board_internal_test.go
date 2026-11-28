package board

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRushRecYdsMarketWiring pins the market's pick-board branches that the
// external tests cannot reach: its chip category, its prominence scale, and its
// eligibility as a stack partner.
func TestRushRecYdsMarketWiring(t *testing.T) {
	t.Parallel()

	ptr := func(v float64) *float64 { return &v }

	t.Run("groups under rushing", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, CategoryRushing, categoryFor("RUSH_REC_YDS"))
	})

	t.Run("uses the combined-yardage prominence scale", func(t *testing.T) {
		t.Parallel()
		// 60 / 120 * 15 rounds to 8. A 100-yard scale would round to 9.
		assert.Equal(t, 8, lineProminenceScore("RUSH_REC_YDS", ptr(60), 0))
		assert.Equal(t, 9, lineProminenceScore("RUSH_YDS", ptr(60), 0))
		assert.Equal(t, 15, lineProminenceScore("RUSH_REC_YDS", ptr(120), 0))
	})

	t.Run("is a stack partner only on an over", func(t *testing.T) {
		t.Parallel()
		assert.True(t, isStackPartnerCandidate(Row{Market: "RUSH_REC_YDS", Side: "OVER"}))
		assert.False(t, isStackPartnerCandidate(Row{Market: "RUSH_REC_YDS", Side: "UNDER"}))
	})
}
