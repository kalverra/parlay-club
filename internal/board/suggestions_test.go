package board_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
)

func TestSuggestionsAutoHighlightsMatchSelectHighlights(t *testing.T) {
	t.Parallel()

	games, rows := highlightFixture()

	for _, mode := range []board.RiskMode{
		"",
		board.RiskBalanced,
		board.RiskSafe,
		board.RiskLongshot,
	} {
		want := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
			MaxLegs:       4,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			ExcludePicked: true,
			RiskMode:      mode,
		})
		got := board.Suggestions(rows, games, nil, board.SuggestionOptions{
			MaxLegs:       4,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			ExcludePicked: true,
			RiskMode:      mode,
		})

		assert.Equal(t, want, got, "risk mode %q", mode)
	}
}

func TestSuggestionsFitRankedHighlightsMatchSelectHighlights(t *testing.T) {
	t.Parallel()

	games, rows := highlightFixture()
	slipLegs := []analyzer.Leg{
		{
			ID:         99,
			GameID:     "g1",
			Market:     "PASS_YDS",
			Team:       "BUF",
			PlayerID:   "qb1",
			PlayerName: "Josh Allen",
			Position:   "QB",
			Side:       "OVER",
			Line:       new(265.5),
			Odds:       -110,
		},
	}

	want := board.SelectHighlights(rows, games, nil, board.HighlightOptions{
		MaxLegs:       3,
		MaxParlays:    2,
		MaxPerPlayer:  1,
		ExcludePicked: true,
		RiskMode:      board.RiskBalanced,
		SlipLegs:      slipLegs,
	})
	got := board.Suggestions(rows, games, nil, board.SuggestionOptions{
		MaxLegs:       3,
		MaxParlays:    2,
		MaxPerPlayer:  1,
		ExcludePicked: true,
		RiskMode:      board.RiskBalanced,
		SlipLegs:      slipLegs,
	})

	require.NotEmpty(t, got.Legs)
	assert.Empty(t, got.Parlays)
	assert.Equal(t, want, got)
}

func TestSuggestionsSameGameHighlightsMatchSelectHighlights(t *testing.T) {
	t.Parallel()

	games, rows := highlightFixture()
	gameRows := make([]board.Row, 0, len(rows))
	for _, row := range rows {
		if row.GameID == "g1" {
			gameRows = append(gameRows, row)
		}
	}

	want := board.SelectHighlights(gameRows, games, nil, board.HighlightOptions{
		MaxLegs:       3,
		MaxParlays:    1,
		SameGameOnly:  true,
		ExcludePicked: true,
		RiskMode:      board.RiskBalanced,
	})
	got := board.Suggestions(gameRows, games, nil, board.SuggestionOptions{
		MaxLegs:       3,
		MaxParlays:    1,
		SameGameOnly:  true,
		ExcludePicked: true,
		RiskMode:      board.RiskBalanced,
	})

	assert.Equal(t, want, got)
}

func TestSuggestionsOptimizeParlaysMatchesForTwoToSixLegs(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()

	for targetLegs := 2; targetLegs <= 6; targetLegs++ {
		want := board.HighlightSet{
			Parlays: board.OptimizeParlays(rows, games, board.OptimizeOptions{
				TargetLegs:    targetLegs,
				MaxParlays:    2,
				MaxPerPlayer:  1,
				MaxPerGame:    1,
				ExcludePicked: true,
				RiskMode:      board.RiskBalanced,
			}),
		}
		got := board.Suggestions(rows, games, nil, board.SuggestionOptions{
			TargetLegs:    targetLegs,
			MaxParlays:    2,
			MaxPerPlayer:  1,
			MaxPerGame:    1,
			ExcludePicked: true,
			RiskMode:      board.RiskBalanced,
		})

		require.NotEmpty(t, got.Parlays, "expected parlays for targetLegs=%d", targetLegs)
		assert.Empty(t, got.Legs)
		assert.Equal(t, want, got, "targetLegs=%d", targetLegs)
		for _, parlay := range got.Parlays {
			assert.Len(t, parlay.Legs, targetLegs)
		}
	}
}

func TestSuggestionsOptimizeParlaysOutOfRangeReturnsEmpty(t *testing.T) {
	t.Parallel()

	rows, games := optimizerFixture()

	for _, targetLegs := range []int{1, 7} {
		got := board.Suggestions(rows, games, nil, board.SuggestionOptions{
			TargetLegs: targetLegs,
		})
		assert.Empty(t, got.Legs, "targetLegs=%d", targetLegs)
		assert.Empty(t, got.Parlays, "targetLegs=%d", targetLegs)
	}
}
