package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
)

func TestNewProcessOutcomeView(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		checked   bool
		flagged   bool
		result    parlay.Result
		wantHas   bool
		wantKey   string
		wantLabel string
		wantClass string
	}{
		{
			name:      "unflagged win is Clean Hit",
			checked:   true,
			result:    parlay.Won,
			wantHas:   true,
			wantKey:   "clean_hit",
			wantLabel: "Clean Hit",
			wantClass: "bg-positive-soft text-positive-ink",
		},
		{
			name:      "unflagged loss is Tough Beat",
			checked:   true,
			result:    parlay.Lost,
			wantHas:   true,
			wantKey:   "tough_beat",
			wantLabel: "Tough Beat",
			wantClass: "bg-surface-2 text-surface-2-ink-muted",
		},
		{
			name:      "flagged win is Total Bailout",
			checked:   true,
			flagged:   true,
			result:    parlay.Won,
			wantHas:   true,
			wantKey:   "total_bailout",
			wantLabel: "Total Bailout",
			wantClass: "bg-warning-soft text-warning-ink",
		},
		{
			name:      "flagged loss is Book Donation",
			checked:   true,
			flagged:   true,
			result:    parlay.Lost,
			wantHas:   true,
			wantKey:   "book_donation",
			wantLabel: "Book Donation",
			wantClass: "bg-danger-soft text-danger-ink",
		},
		{
			name:    "push returns empty view",
			checked: true,
			result:  parlay.Push,
			wantHas: false,
		},
		{
			name:    "unchecked returns empty view",
			checked: false,
			flagged: true,
			result:  parlay.Won,
			wantHas: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := newProcessOutcomeView(analyzer.ClassifyProcessResult(tt.checked, tt.flagged, tt.result))
			assert.Equal(t, tt.wantHas, got.Has)
			assert.Equal(t, tt.wantKey, got.Key)
			assert.Equal(t, tt.wantLabel, got.Label)
			assert.Equal(t, tt.wantClass, got.Class)
		})
	}
}

func TestBuildRecordSlipsAndMemberBetsProcessOutcome(t *testing.T) {
	t.Parallel()

	entries := []record.SlipEntry{
		{
			Slip:           db.Slip{ID: 20, Name: "Week 2", Status: db.SlipGraded, Result: parlay.Lost},
			Week:           db.Week{Season: 2025, SeasonType: 2, WeekNum: 2},
			Checked:        true,
			CalloutCode:    analyzer.CalloutConflict,
			CutShare:       0.06,
			ProcessOutcome: analyzer.ClassifyProcessResult(true, true, parlay.Lost),
		},
		{
			Slip:           db.Slip{ID: 10, Name: "Week 1", Status: db.SlipGraded, Result: parlay.Won},
			Week:           db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
			Checked:        true,
			CutShare:       0.04,
			ProcessOutcome: analyzer.ClassifyProcessResult(true, false, parlay.Won),
		},
	}

	views := buildRecordSlips(entries, nil, record.Period{Season: 2025})
	require.Len(t, views, 2)

	// Newest first: Week 2 (ID 20) then Week 1 (ID 10).
	assert.Equal(t, int64(20), views[0].SlipID)
	assert.Equal(t, "Cut ~$6", views[0].CutShort)
	assert.Equal(t, "Book Donation", views[0].ProcessOutcome.Label)

	assert.Equal(t, int64(10), views[1].SlipID)
	assert.Equal(t, "Cut ~$4", views[1].CutShort)
	assert.Equal(t, "Clean Hit", views[1].ProcessOutcome.Label)

	memberBets := []record.MemberBet{
		{
			Week:               db.Week{Season: 2025, SeasonType: 2, WeekNum: 2},
			Slip:               db.Slip{ID: 20, Name: "Week 2", Status: db.SlipGraded, Result: parlay.Lost},
			SlipChecked:        true,
			SlipCutShare:       0.06,
			SlipProcessOutcome: analyzer.ClassifyProcessResult(true, true, parlay.Lost),
			Leg: db.Leg{
				ID:         102,
				SlipID:     20,
				UserID:     1,
				MarketType: "ML",
				Selection:  "NYJ ML",
				Odds:       130,
				Result:     parlay.Lost,
			},
			LegGrade: string(analyzer.PriceTagRipOff),
		},
		{
			Week:               db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
			Slip:               db.Slip{ID: 10, Name: "Week 1", Status: db.SlipGraded, Result: parlay.Won},
			SlipChecked:        true,
			SlipCutShare:       0.04,
			SlipProcessOutcome: analyzer.ClassifyProcessResult(true, false, parlay.Won),
			Leg: db.Leg{
				ID:         101,
				SlipID:     10,
				UserID:     1,
				MarketType: "ML",
				Selection:  "BUF ML",
				Odds:       -110,
				Result:     parlay.Won,
			},
			LegGrade: string(analyzer.PriceTagGood),
		},
	}
	bets := buildMemberBets(memberBets, record.Period{Season: 2025})
	require.Len(t, bets, 2)
	assert.Equal(t, "Cut ~$6", bets[0].SlipCutShort)
	assert.Equal(t, "Book Donation", bets[0].SlipProcessOutcome.Label)
	assert.Equal(t, "Rip Off", bets[0].Grade)
	assert.Equal(t, "price-rip-off", bets[0].GradeClass)
	assert.Equal(t, "Cut ~$4", bets[1].SlipCutShort)
	assert.Equal(t, "Clean Hit", bets[1].SlipProcessOutcome.Label)
	assert.Equal(t, "Good Price", bets[1].Grade)
	assert.Equal(t, "price-good", bets[1].GradeClass)
}

func TestBuildRecordProfileViewStandoutsAndPatterns(t *testing.T) {
	t.Parallel()

	empty := buildRecordProfileView(record.Profile{}, record.Period{}, ModePresentation{})
	assert.Equal(t, []string{record.NoStandoutSentence}, empty.StandoutLines)
	assert.Empty(t, empty.PatternGroups)

	hit := 62.5
	profile := record.Profile{
		Standouts: []record.ProfileStandout{
			{Sentence: "Overs are not your friend: 2-9."},
			{Sentence: "Thursday nights are not your friend: 2-9."},
		},
		Patterns: []record.ProfilePattern{
			{
				Key: "over_under:overs", GroupKey: "over_under", Group: "Over or under",
				Label: "Overs", Decided: 11, Wins: 2, Losses: 9, HitPct: &hit, UnitsPL: -7.2,
			},
			{
				Key: "over_under:unders", GroupKey: "over_under", Group: "Over or under",
				Label: "Unders", Decided: 4, Wins: 3, Losses: 1, UnitsPL: 0.73,
			},
			{
				Key: "last_10:last_10", GroupKey: "last_10", Group: "Recent form",
				Label: "Last 10 decided legs", Decided: 10, Wins: 6, Losses: 4, HitPct: &hit, UnitsPL: 1.25,
			},
		},
	}
	view := buildRecordProfileView(profile, record.Period{}, ModePresentation{})
	assert.Equal(t, []string{
		"Overs are not your friend: 2-9.",
		"Thursday nights are not your friend: 2-9.",
	}, view.StandoutLines)
	require.Len(t, view.PatternGroups, 2)
	assert.Equal(t, "over_under", view.PatternGroups[0].Key)
	assert.Equal(t, "Over or under", view.PatternGroups[0].Title)
	require.Len(t, view.PatternGroups[0].Rows, 2)
	assert.Equal(t, "2-9", view.PatternGroups[0].Rows[0].Record)
	assert.Equal(t, "62.5%", view.PatternGroups[0].Rows[0].HitPct)
	assert.Equal(t, "-7.20u", view.PatternGroups[0].Rows[0].UnitsPL)
	assert.True(t, view.PatternGroups[0].Rows[0].UnitsNegative)
	assert.Equal(t, "–", view.PatternGroups[0].Rows[1].HitPct)
	assert.Equal(t, "+0.73u", view.PatternGroups[0].Rows[1].UnitsPL)
	assert.True(t, view.PatternGroups[0].Rows[1].UnitsPositive)
	assert.Equal(t, "last_10", view.PatternGroups[1].Key)
}

func TestBuildVersusMemberMatchesPairPricesWithImpliedChances(t *testing.T) {
	t.Parallel()

	matches := []record.VersusMemberMatch{{
		Slip:            db.Slip{ID: 1, Name: "Duel"},
		Week:            db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
		Rank:            2,
		LegsHit:         1,
		LegsTotal:       2,
		CombinedDecimal: 4.5833333333,
		HitDecimal:      2.5,
		Legs: []db.Leg{
			{ID: 10, SlipID: 1, MarketType: "ML", Selection: "BUF ML", Odds: 150, Result: parlay.Won},
			{ID: 11, SlipID: 1, MarketType: "ML", Selection: "MIA ML", Odds: -120, Result: parlay.Lost},
		},
	}}

	views := buildVersusMemberMatches(matches, record.Period{Season: 2025})
	require.Len(t, views, 1)
	view := views[0]
	assert.Equal(t, "40%", view.Legs[0].PriceChance.Chance)
	assert.True(t, view.Legs[0].PriceChance.Implied)
	assert.Equal(t, "22%", view.CombinedPriceChance.Chance)
	assert.True(t, view.CombinedPriceChance.Implied)
	assert.Equal(t, "40%", view.HitPriceChance.Chance)
	assert.True(t, view.HitPriceChance.Implied)
}

func TestBuildRecordTransparencyView(t *testing.T) {
	t.Parallel()

	empty := buildRecordTransparencyView(record.TransparencySummary{})
	assert.False(t, empty.HasData)
	assert.Empty(t, empty.CutBands)

	hold := 4.5
	hit := 60.0
	roi := 12.5
	exp := 55.0
	act := 60.0
	view := buildRecordTransparencyView(record.TransparencySummary{
		GradedSlips: 12,
		DecidedLegs: 24,
		LowSample:   false,
		CutBands: []record.CutBandRow{
			{
				Band:      "under $10",
				Slips:     4,
				Wins:      3,
				Losses:    1,
				UnitsPL:   1.85,
				AvgCutPct: &hold,
				ProcessOutcome: record.ProcessOutcomeCounts{
					CleanHits:  3,
					ToughBeats: 1,
				},
			},
		},
		PriceTags: []record.PriceTagRow{
			{
				Tag:         analyzer.PriceTagGood,
				DecidedLegs: 10,
				WonLegs:     6,
				LostLegs:    4,
				HitPct:      &hit,
				UnitsPL:     1.25,
				ROIPct:      &roi,
				AvgOdds:     -105,
			},
			{
				Tag: analyzer.PriceTagRipOff,
			},
		},
		HitChanceBands: []record.HitChanceBandRow{
			{
				Band:           2,
				Label:          "45–65%",
				DecidedLegs:    10,
				WonLegs:        6,
				LostLegs:       4,
				ExpectedHitPct: &exp,
				ActualHitPct:   &act,
			},
		},
		Linter: record.LinterSummary{
			RedSlips:   record.LinterBucket{Slips: 2, Wins: 0, Losses: 2, UnitsPL: -2.0},
			CleanSlips: record.LinterBucket{Slips: 10, Wins: 6, Losses: 4, UnitsPL: 2.5},
		},
	})

	assert.True(t, view.HasData)
	assert.False(t, view.LowSample)
	require.Len(t, view.CutBands, 1)
	assert.Equal(t, "under $10", view.CutBands[0].Label)
	assert.Equal(t, "3-1", view.CutBands[0].Record)
	assert.Equal(t, "+1.85u", view.CutBands[0].UnitsPL)
	assert.True(t, view.CutBands[0].UnitsPositive)
	assert.Equal(t, "4.5%", view.CutBands[0].AvgCut)
	assert.Equal(t, 3, view.CutBands[0].CleanHits)
	assert.Equal(t, 1, view.CutBands[0].ToughBeats)

	require.Len(t, view.PriceTags, 2)
	assert.Equal(t, "60.0%", view.PriceTags[0].HitPct)
	assert.Equal(t, "+12.5%", view.PriceTags[0].ROIPct)
	assert.Equal(t, "-105", view.PriceTags[0].AvgOdds)
	assert.Equal(t, "–", view.PriceTags[1].HitPct)
	assert.Equal(t, "–", view.PriceTags[1].ROIPct)
	assert.Equal(t, "–", view.PriceTags[1].AvgOdds)

	require.Len(t, view.HitChanceBands, 1)
	assert.Equal(t, "55.0%", view.HitChanceBands[0].ExpectedHitPct)
	assert.Equal(t, "60.0%", view.HitChanceBands[0].ActualHitPct)

	assert.True(t, view.HasLinter)
	require.Len(t, view.LinterBuckets, 3)
	assert.Equal(t, "-2.00u", view.LinterBuckets[0].UnitsPL)
	assert.True(t, view.LinterBuckets[0].UnitsNegative)
	assert.Equal(t, "+2.50u", view.LinterBuckets[1].UnitsPL)
	assert.True(t, view.LinterBuckets[1].UnitsPositive)
}
