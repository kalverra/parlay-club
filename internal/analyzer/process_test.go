package analyzer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestClassifyProcessResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		checked   bool
		flagged   bool
		result    parlay.Result
		wantKey   string
		wantLabel string
		wantTone  string
		wantText  string
	}{
		{
			name:      "unflagged win is Clean Hit",
			checked:   true,
			result:    parlay.Won,
			wantKey:   "clean_hit",
			wantLabel: "Clean Hit",
			wantTone:  "positive",
			wantText:  "Nothing flagged, and it paid.",
		},
		{
			name:      "unflagged loss is Tough Beat",
			checked:   true,
			result:    parlay.Lost,
			wantKey:   "tough_beat",
			wantLabel: "Tough Beat",
			wantTone:  "neutral",
			wantText:  "Nothing flagged, and it missed. Most parlays do.",
		},
		{
			name:      "flagged win is Total Bailout",
			checked:   true,
			flagged:   true,
			result:    parlay.Won,
			wantKey:   "total_bailout",
			wantLabel: "Total Bailout",
			wantTone:  "warn",
			wantText:  "We flagged a problem, and it hit anyway.",
		},
		{
			name:      "flagged loss is Book Donation",
			checked:   true,
			flagged:   true,
			result:    parlay.Lost,
			wantKey:   "book_donation",
			wantLabel: "Book Donation",
			wantTone:  "bad",
			wantText:  "We flagged a problem, and it missed.",
		},
		{
			name:    "unchecked win stays unclassified",
			flagged: true,
			result:  parlay.Won,
		},
		{
			name:   "unchecked loss stays unclassified",
			result: parlay.Lost,
		},
		{
			name:    "checked push stays unclassified",
			checked: true,
			result:  parlay.Push,
		},
		{
			name:    "checked pending stays unclassified",
			checked: true,
			result:  parlay.Pending,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := analyzer.ClassifyProcessResult(tt.checked, tt.flagged, tt.result)
			assert.Equal(t, tt.wantKey, got.Key)
			assert.Equal(t, tt.wantLabel, got.Label)
			assert.Equal(t, tt.wantTone, got.Tone)
			assert.Equal(t, tt.wantText, got.Summary)
		})
	}
}
