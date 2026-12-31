package web

import (
	"html"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/eval"
	assets "github.com/kalverra/parlay-club/web"
)

func pairLabelsForTest() map[int64]string {
	return map[int64]string{
		1: "Khalil Shakir Over 55.5 Rec Yds",
		2: "Khalil Shakir Over 4.5 Receptions",
	}
}

func TestPairReadoutCopyStates(t *testing.T) {
	t.Parallel()

	labels := pairLabelsForTest()
	tests := []struct {
		name      string
		read      eval.PairRead
		wantState string
		wantDir   string
		wantLegs  string
		wantHead  string
		wantBody  string
		wantSampl string
	}{
		{
			name: "linked up with narrow interval",
			read: eval.PairRead{
				A: 1, B: 2, State: eval.PairLinked,
				ExpectedPct: 20, ObservedPct: 35.8, LowPct: 32.8, HighPct: 38.8,
				Pairs: 1268, Games: 98,
			},
			wantState: string(eval.PairLinked),
			wantDir:   "up",
			wantLegs:  "Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions",
			wantHead:  "Move together.",
			wantBody:  "Pairs like this landed together about 36% of the time. Multiplying says 20%.",
			wantSampl: "From 1,268 pairs in 98 past games.",
		},
		{
			name: "linked up with wide interval",
			read: eval.PairRead{
				A: 1, B: 2, State: eval.PairLinked,
				ExpectedPct: 20, ObservedPct: 35, LowPct: 25.2, HighPct: 40.8,
				Pairs: 1268, Games: 98,
			},
			wantState: string(eval.PairLinked),
			wantDir:   "up",
			wantLegs:  "Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions",
			wantHead:  "Move together.",
			wantBody:  "Pairs like this landed together 25% to 41% of the time. Multiplying says 20%.",
			wantSampl: "From 1,268 pairs in 98 past games.",
		},
		{
			name: "linked down with narrow interval",
			read: eval.PairRead{
				A: 1, B: 2, State: eval.PairLinked,
				ExpectedPct: 22, ObservedPct: 7.4, LowPct: 5, HighPct: 10,
				Pairs: 420, Games: 51,
			},
			wantState: string(eval.PairLinked),
			wantDir:   "down",
			wantLegs:  "Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions",
			wantHead:  "Pull apart.",
			wantBody:  "Pairs like this landed together about 7% of the time. Multiplying says 22%.",
			wantSampl: "From 420 pairs in 51 past games.",
		},
		{
			name: "no clear link",
			read: eval.PairRead{
				A: 1, B: 2, State: eval.PairNoLink,
				ExpectedPct: 25, ObservedPct: 25.5, LowPct: 20, HighPct: 30,
			},
			wantState: string(eval.PairNoLink),
			wantLegs:  "Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions",
			wantBody:  "No clear link in past games: Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions.",
		},
		{
			name: "not measured",
			read: eval.PairRead{
				A: 1, B: 2, State: eval.PairNotMeasured,
			},
			wantState: string(eval.PairNotMeasured),
			wantLegs:  "Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions",
			wantBody:  "Not enough past games like this to say: Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			row := pairReadoutRow(tc.read, labels)
			assert.Equal(t, tc.wantState, row.State)
			assert.Equal(t, tc.wantDir, row.Direction)
			assert.Equal(t, tc.wantLegs, row.Legs)
			assert.Equal(t, tc.wantHead, row.Heading)
			assert.Equal(t, tc.wantBody, row.Body)
			assert.Equal(t, tc.wantSampl, row.Sample)
		})
	}
}

func TestBuildSlipPairsViewSelectionAndNotes(t *testing.T) {
	t.Parallel()

	labels := pairLabelsForTest()
	linked := func(id int64, lift float64) eval.PairRead {
		observed := 20 + lift
		return eval.PairRead{
			A: id, B: id + 100, State: eval.PairLinked,
			ExpectedPct: 20, ObservedPct: observed,
			LowPct: observed - 1.5, HighPct: observed + 1.5,
			Pairs: 1268, Games: 98,
		}
	}

	t.Run("top three include both directions", func(t *testing.T) {
		t.Parallel()

		reads := []eval.PairRead{
			linked(1, 12),
			linked(2, 10),
			linked(3, 8),
			linked(4, -7),
			{A: 5, B: 6, State: eval.PairNoLink},
			{A: 7, B: 8, State: eval.PairNotMeasured},
		}
		view := buildSlipPairsView(reads, labels, "/slips/9")
		assert.Equal(t, "/slips/9", view.From)
		assert.True(t, view.HasLinked)
		assert.Empty(t, view.EmptyLine)
		require.Len(t, view.Top, 3)
		assert.Equal(t, []string{"up", "up", "down"}, []string{
			view.Top[0].Direction, view.Top[1].Direction, view.Top[2].Direction,
		})
		assert.Equal(t, "All 6 pairs", view.RestLabel)
		require.Len(t, view.Rest, 3)
		assert.Equal(t, string(eval.PairLinked), view.Rest[0].State)
		assert.Equal(t, string(eval.PairNoLink), view.Rest[1].State)
		assert.Equal(t, string(eval.PairNotMeasured), view.Rest[2].State)
		assert.Contains(t, view.Note, "These are averages from past games, not this pair's own chance.")
		assert.Contains(t, view.Note, "Your ticket's chance and price still just multiply the legs.")
		assert.Contains(t, view.Note, "Books usually pay less when legs move together.")
		assert.Contains(t, view.Note, "Legs that pull apart make a ticket a longer shot than its chance says.")
	})

	t.Run("no linked pairs keeps one quiet line and the base note", func(t *testing.T) {
		t.Parallel()

		reads := []eval.PairRead{
			{A: 1, B: 2, State: eval.PairNoLink},
			{A: 3, B: 4, State: eval.PairNotMeasured},
		}
		view := buildSlipPairsView(reads, labels, "/slips/9")
		assert.False(t, view.HasLinked)
		assert.Empty(t, view.Top)
		assert.Equal(t, "No strong links between these legs in past games.", view.EmptyLine)
		assert.Equal(t, "All 2 pairs", view.RestLabel)
		assert.Len(t, view.Rest, 2)
		assert.Equal(
			t,
			"These are averages from past games, not this pair's own chance. Your ticket's chance and price still just multiply the legs.",
			view.Note,
		)
	})

	t.Run("all not measured says there is not enough data", func(t *testing.T) {
		t.Parallel()

		view := buildSlipPairsView(
			[]eval.PairRead{{A: 1, B: 2, State: eval.PairNotMeasured}},
			labels,
			"/slips/9",
		)
		assert.False(t, view.HasLinked)
		assert.Equal(t, "We haven't seen enough pairs like these to say.", view.EmptyLine)
		assert.Equal(t, "All 1 pairs", view.RestLabel)
		assert.Len(t, view.Rest, 1)
	})

	t.Run("a single linked pair needs no details toggle", func(t *testing.T) {
		t.Parallel()

		view := buildSlipPairsView([]eval.PairRead{linked(1, 5)}, labels, "/slips/9")
		require.Len(t, view.Top, 1)
		assert.Empty(t, view.Rest)
		assert.Empty(t, view.RestLabel)
		assert.Contains(t, view.Note, "Books usually pay less when legs move together.")
		assert.NotContains(t, view.Note, "Legs that pull apart")
	})
}

func TestSlipPairsPartialRendersNeutralCardAndContext(t *testing.T) {
	t.Parallel()

	view := buildSlipPairsView([]eval.PairRead{
		{
			A: 1, B: 2, State: eval.PairLinked,
			ExpectedPct: 20, ObservedPct: 35, LowPct: 32, HighPct: 38,
			Pairs: 1268, Games: 98,
		},
		{
			A: 1, B: 2, State: eval.PairNoLink,
		},
	}, pairLabelsForTest(), "/slips/42")

	assert.NotEmpty(t, glossaryBySlug["correlation"].Contexts["pair-readout"])

	renderer, err := NewRenderer(assets.Templates, false)
	require.NoError(t, err)
	raw, err := renderer.RenderPartial("slip-pairs", view)
	require.NoError(t, err)
	body := string(raw)
	text := html.UnescapeString(body)

	for _, want := range []string{
		"How these legs mix",
		`data-slip-pairs`,
		`data-term-tip="correlation"`,
		"Move together.",
		"Pairs like this landed together about 35% of the time. Multiplying says 20%.",
		"From 1,268 pairs in 98 past games.",
		"Where this comes from",
		"All 2 pairs",
		"No clear link in past games:",
		`data-pair-note`,
		"These are averages from past games, not this pair's own chance.",
		"Books usually pay less when legs move together.",
	} {
		assert.Contains(t, text, want)
	}
	assert.Contains(t, text, "This card compares how often pairs like these landed together in past games")
	assert.NotRegexp(t, `\d+\.\d+%`, text, "percents must be whole numbers")
	assert.NotRegexp(t, `(?i)\b\d+\s+(?:times\s+)?in\s+\d+\b`, text, "no x-in-y copy")
	for _, tone := range []string{"text-positive", "text-danger", "bg-positive", "bg-danger", "badge-lost"} {
		assert.NotContains(t, body, tone, "linked pairs use neutral styling")
	}
}

func TestFormatPairCount(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "0", formatPairCount(0))
	assert.Equal(t, "98", formatPairCount(98))
	assert.Equal(t, "999", formatPairCount(999))
	assert.Equal(t, "1,000", formatPairCount(1000))
	assert.Equal(t, "1,268", formatPairCount(1268))
	assert.Equal(t, "1,234,567", formatPairCount(1234567))
}
