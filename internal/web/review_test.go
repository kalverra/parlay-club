package web

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func TestHitChanceViewPercentages(t *testing.T) {
	t.Parallel()

	view := hitChanceView(analyzer.HitChance{
		Prob:        0.5238,
		Percent:     "52%",
		NoVig:       true,
		Band:        2,
		PayoutShare: 0.347,
	})
	assert.True(t, view.Has)
	assert.False(t, view.Implied)
	assert.InDelta(t, 52.4, view.ProbPct, 1e-9)
	assert.InDelta(t, 34.7, view.PayoutSharePct, 1e-9)

	implied := hitChanceView(analyzer.HitChance{Percent: "40%"})
	assert.True(t, implied.Has)
	assert.True(t, implied.Implied)

	unpriced := hitChanceView(analyzer.HitChance{})
	assert.False(t, unpriced.Has)
	assert.Zero(t, unpriced.ProbPct)
	assert.Zero(t, unpriced.PayoutSharePct)

	clamped := hitChanceView(analyzer.HitChance{
		Prob:        math.NaN(),
		PayoutShare: 1.5,
	})
	assert.Zero(t, clamped.ProbPct)
	assert.InDelta(t, 100.0, clamped.PayoutSharePct, 1e-9)
}

func TestLintSeverityIncludesNote(t *testing.T) {
	t.Parallel()

	label, key, class := lintSeverity(analyzer.LintNote)
	assert.Equal(t, "Note", label)
	assert.Equal(t, "note", key)
	assert.Equal(t, "lint-note", class)
	assert.Equal(t, "lint-note", analyzerSeverityClass("Note"))

	for _, tc := range []struct {
		severity analyzer.LintSeverity
		label    string
	}{
		{analyzer.LintRed, "Red"},
		{analyzer.LintYellow, "Yellow"},
		{analyzer.LintGreen, "Green"},
	} {
		got, _, _ := lintSeverity(tc.severity)
		assert.Equal(t, tc.label, got)
	}
}

func TestNewSlipCompoundingViewEmptyAndOneLeg(t *testing.T) {
	t.Parallel()

	empty := newSlipCompoundingView(analyzer.ChanceBreakdown{})
	assert.False(t, empty.Show)
	assert.Empty(t, empty.Bars)

	one := newSlipCompoundingView(analyzer.ChanceBreakdown{
		Steps: []analyzer.ChanceStep{
			{LegID: 1, Label: "KC -3.5", LegProb: 0.55, Band: 2, PriceScore: 0, PayoutShare: 1.0},
		},
		FairCombinedProb:    0.55,
		ImpliedCombinedProb: 0.5238,
		CombinedBand:        2,
		Compounding: []analyzer.CompoundingStep{
			{Count: 1, Prob: 0.55, Percent: "55%", Band: 2, Current: true},
		},
	})
	assert.True(t, one.Show)
	assert.Equal(t, 2, one.Band)
	assert.Equal(t, "55%", one.CombinedPercent)
	assert.Equal(t, "52%", one.ImpliedPercent)
	assert.InDelta(t, 55.0, one.FairPct, 1e-9)
	assert.InDelta(t, 0.55, one.FairCombinedProb, 1e-9)
	assert.InDelta(t, 0.5238, one.ImpliedCombinedProb, 1e-9)
	require.Len(t, one.Bars, 1)
	assert.Equal(t, CompoundingBarView{
		Count:    1,
		Label:    "1 leg",
		Percent:  "55%",
		WidthPct: 55.0,
		Band:     2,
		Current:  true,
	}, one.Bars[0])
}

func TestNewSlipCompoundingViewSixLegsClampsAndPreservesSummary(t *testing.T) {
	t.Parallel()

	view := newSlipCompoundingView(analyzer.ChanceBreakdown{
		Steps: []analyzer.ChanceStep{
			{LegID: 1, Label: "Leg 1", LegProb: 0.52, Band: 2},
			{LegID: 2, Label: "Leg 2", LegProb: 0.52, Band: 2},
			{LegID: 3, Label: "Leg 3", LegProb: 0.52, Band: 2},
			{LegID: 4, Label: "Leg 4", LegProb: 0.52, Band: 2},
			{LegID: 5, Label: "Leg 5", LegProb: 0.52, Band: 2},
			{LegID: 6, Label: "Leg 6", LegProb: 0.52, Band: 2},
		},
		FairCombinedProb:    0.0198,
		ImpliedCombinedProb: 0.015,
		CombinedBand:        4,
		HasVigDrag:          true,
		VigNote:             "Fair 2% · Book implied 2%",
		Takeaway:            "Each leg trims the chance by nearly half.",
		RedCount:            1,
		GreenCount:          2,
		Compounding: []analyzer.CompoundingStep{
			{Count: 1, Prob: 1.2, Percent: "100%", Band: 1},
			{Count: 2, Prob: 0.52, Percent: "52%", Band: 2},
			{Count: 3, Prob: 0.27, Percent: "27%", Band: 3},
			{Count: 4, Prob: 0.14, Percent: "14%", Band: 3},
			{Count: 5, Prob: 0.02, Percent: "2%", Band: 4},
			{Count: 6, Prob: 0.008, Percent: "1%", Band: 4, Current: true},
		},
	})
	assert.True(t, view.Show)
	assert.True(t, view.HasVigDrag)
	assert.Equal(t, "Fair 2% · Book implied 2%", view.VigNote)
	assert.Equal(t, "Each leg trims the chance by nearly half.", view.Takeaway)
	assert.Equal(t, 1, view.RedCount)
	assert.Equal(t, 2, view.GreenCount)
	assert.InDelta(t, 2.0, view.FairPct, 1e-9)

	require.Len(t, view.Bars, 6)
	assert.Equal(t, "1 leg", view.Bars[0].Label)
	assert.InDelta(t, 100.0, view.Bars[0].WidthPct, 1e-9, "width should clamp at 100")
	assert.Equal(t, "2 legs", view.Bars[1].Label)
	assert.InDelta(t, 52.0, view.Bars[1].WidthPct, 1e-9)
	assert.InDelta(t, 4.0, view.Bars[4].WidthPct, 1e-9, "tiny tail bar should clamp to 4%")
	assert.InDelta(t, 4.0, view.Bars[5].WidthPct, 1e-9, "sub-1% bar should clamp to 4%")
	for i, bar := range view.Bars {
		assert.Equal(t, i == 5, bar.Current, "only the 6th bar should be marked current")
		assert.GreaterOrEqual(t, bar.WidthPct, minCompoundingBarWidthPct)
		assert.LessOrEqual(t, bar.WidthPct, 100.0)
	}
}

func TestFinalizeTicketCheckSeparatesNotesAndCapsRows(t *testing.T) {
	t.Parallel()

	lint := func(code, severityKey string) LintView {
		return LintView{
			Code:        code,
			Kind:        "together",
			KindLabel:   "Together",
			Symbol:      "≈",
			Short:       code,
			SeverityKey: severityKey,
			Class:       "lint-" + severityKey,
			Legs:        []AnalyzerLegView{{LegID: 1, Owner: "Ada", Selection: "Leg"}},
		}
	}
	view := finalizeTicketCheck(SlipReviewView{
		From: "/slips/1",
		Lints: []LintView{
			lint("green_one", "green"),
			lint("yellow_one", "yellow"),
			lint("red_one", "red"),
			lint("note_one", "note"),
			lint("green_two", "green"),
			lint("green_one", "green"),
		},
	})
	require.Len(t, view.Notes, 1, "Note findings become chips")
	assert.Equal(t, "note_one", view.Notes[0].Code)
	require.Len(t, view.Rows, 3)
	require.Len(t, view.MoreRows, 1)
	assert.Equal(t, []string{"red_one", "yellow_one", "green_one"}, []string{
		view.Rows[0].Code, view.Rows[1].Code, view.Rows[2].Code,
	})
	assert.Equal(t, "green_two", view.MoreRows[0].Code, "duplicates collapse and order stays red, yellow, green")

	view.Callout = CalloutView{
		Has:         true,
		Code:        "callout_rip_off",
		Kind:        "book",
		KindLabel:   "Book",
		Symbol:      "$",
		SeverityKey: "yellow",
		Short:       "Overpriced leg",
		Legs:        []AnalyzerLegView{{LegID: 2, Owner: "Ada", Selection: "Another leg"}},
	}
	view = finalizeTicketCheck(view)
	require.Len(t, view.Rows, 2, "the callout counts toward the three-row limit")
	require.Len(t, view.MoreRows, 2)

	symbols := legSymbols(view)
	assert.Equal(t, "callout_rip_off", symbols[2].Code)
	assert.Equal(t, "red_one", symbols[1].Code, "each leg wears its loudest finding symbol")
}
