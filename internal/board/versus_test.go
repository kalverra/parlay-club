package board_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
)

func TestRowHitPct(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		row   board.Row
		want  int
		found bool
	}{
		{
			name: "uses analyzer report hit chance",
			row: board.Row{
				Market: "SPREAD",
				Odds:   -200,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.44}},
			},
			want:  44,
			found: true,
		},
		{
			name:  "does not fall back to raw odds",
			row:   board.Row{Market: "MONEYLINE", Odds: 100},
			found: false,
		},
		{
			name:  "unpriced OTHER row",
			row:   board.Row{Market: "OTHER", Odds: 0},
			found: false,
		},
		{
			name: "rounded and clamped percent",
			row: board.Row{
				Market: "MONEYLINE",
				Odds:   -110,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.524}},
			},
			want:  52,
			found: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pct, ok := board.RowHitPct(tc.row)
			assert.Equal(t, tc.found, ok)
			assert.Equal(t, tc.want, pct)
		})
	}
}

func TestSuggestionsFilterByPerLegHitPctBounds(t *testing.T) {
	t.Parallel()

	games, rows := highlightFixture()

	// Bound to 40–60% per leg across auto highlights, fit-ranked highlights,
	// and Cleanest Builds (TargetLegs > 0).
	const minPct, maxPct = 40, 60

	auto := board.Suggestions(rows, games, nil, board.SuggestionOptions{
		MaxLegs:       6,
		MaxParlays:    3,
		MaxPerPlayer:  1,
		ExcludePicked: true,
		MinHitPct:     minPct,
		MaxHitPct:     maxPct,
	})
	for _, leg := range auto.Legs {
		pct, ok := board.RowHitPct(board.Row{
			Market: leg.Row.Market,
			Odds:   leg.Row.Odds,
			Report: leg.Report,
		})
		require.True(t, ok)
		assert.GreaterOrEqual(t, pct, minPct, "auto leg %q below min", leg.Row.Text)
		assert.LessOrEqual(t, pct, maxPct, "auto leg %q above max", leg.Row.Text)
	}
	for _, parlay := range auto.Parlays {
		for _, leg := range parlay.Legs {
			pct, ok := board.RowHitPct(board.Row{
				Market: leg.Row.Market,
				Odds:   leg.Row.Odds,
				Report: leg.Report,
			})
			require.True(t, ok)
			assert.GreaterOrEqual(t, pct, minPct, "auto parlay leg %q below min", leg.Row.Text)
			assert.LessOrEqual(t, pct, maxPct, "auto parlay leg %q above max", leg.Row.Text)
		}
	}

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
	fits := board.Suggestions(rows, games, nil, board.SuggestionOptions{
		MaxLegs:       6,
		ExcludePicked: true,
		SlipLegs:      slipLegs,
		MinHitPct:     minPct,
		MaxHitPct:     maxPct,
	})
	for _, leg := range fits.Legs {
		pct, ok := board.RowHitPct(board.Row{
			Market: leg.Row.Market,
			Odds:   leg.Row.Odds,
			Report: leg.Report,
		})
		require.True(t, ok)
		assert.GreaterOrEqual(t, pct, minPct, "fit leg %q below min", leg.Row.Text)
		assert.LessOrEqual(t, pct, maxPct, "fit leg %q above max", leg.Row.Text)
	}

	optimized := board.Suggestions(rows, games, nil, board.SuggestionOptions{
		TargetLegs:    3,
		MaxParlays:    2,
		ExcludePicked: true,
		SlipLegs:      slipLegs,
		MinHitPct:     minPct,
		MaxHitPct:     maxPct,
	})
	for _, parlay := range optimized.Parlays {
		for _, leg := range parlay.Legs {
			pct, ok := board.RowHitPct(board.Row{
				Market: leg.Row.Market,
				Odds:   leg.Row.Odds,
				Report: leg.Report,
			})
			require.True(t, ok)
			assert.GreaterOrEqual(t, pct, minPct, "optimizer leg %q below min", leg.Row.Text)
			assert.LessOrEqual(t, pct, maxPct, "optimizer leg %q above max", leg.Row.Text)
		}
	}
}
