package board_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/board"
)

func TestRowToAnalyzerLegCarriesPosition(t *testing.T) {
	t.Parallel()

	got := board.RowToAnalyzerLeg(board.Row{
		GameID:     "buf-mia",
		Market:     "RUSH_YDS",
		Team:       "BUF",
		PlayerName: "James Cook",
		PlayerID:   "cook",
		Position:   "RB",
		Side:       "OVER",
		Odds:       -110,
	})

	assert.Equal(t, "RB", got.Position)
}
