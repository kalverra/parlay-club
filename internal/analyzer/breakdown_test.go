package analyzer

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestBuildChanceBreakdownZeroLegs(t *testing.T) {
	t.Parallel()

	review := ReviewSlip(nil, nil)
	got := BuildChanceBreakdown(nil, review)

	assert.Empty(t, got.Steps)
	assert.Zero(t, got.FairCombinedProb)
	assert.Zero(t, got.ImpliedCombinedProb)
	assert.Zero(t, got.AvgLegProb)
	assert.Zero(t, got.CombinedBand)
	assert.False(t, got.HasVigDrag)
	assert.Empty(t, got.VigNote)
	assert.Empty(t, got.Compounding)
	assert.Empty(t, got.Takeaway)
	assert.Zero(t, got.RedCount)
	assert.Zero(t, got.GreenCount)
}

func TestBuildChanceBreakdownOneLeg(t *testing.T) {
	t.Parallel()

	line := -3.5
	legs := []Leg{
		{ID: 1, GameID: "kc-buf", Market: marketSpread, Team: "KC", Side: "TEAM", Line: &line, Odds: -110},
	}
	games := map[string]Game{
		"kc-buf": {ID: "kc-buf", Home: "KC", Away: "BUF"},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	require.Len(t, got.Steps, 1)
	expectedProb := parlay.ImpliedProb(-110)
	assert.InDelta(t, expectedProb, got.Steps[0].LegProb, 1e-9)
	assert.Equal(t, 2, got.Steps[0].Band)
	assert.Equal(t, 2, got.CombinedBand)
	assert.InDelta(t, expectedProb, got.FairCombinedProb, 1e-9)
	assert.InDelta(t, expectedProb, got.ImpliedCombinedProb, 1e-9)
	assert.False(t, got.HasVigDrag)
	assert.Empty(t, got.VigNote)
	assert.InDelta(t, expectedProb, got.AvgLegProb, 1e-9)
	assert.Empty(t, got.Takeaway)
	require.Len(t, got.Compounding, 4)
	assert.True(t, got.Compounding[0].Current)
	assert.Equal(t, 1, got.Compounding[0].Count)
	assert.InDelta(t, expectedProb, got.Compounding[0].Prob, 1e-9)
}

func TestBuildChanceBreakdownTwoLegsFairVsImplied(t *testing.T) {
	t.Parallel()

	legs := []Leg{
		{ID: 10, GameID: "kc-buf", Market: marketML, Team: "KC", Side: "TEAM", Odds: -200},
		{
			ID:         20,
			GameID:     "dal-phi",
			Market:     marketAnytimeTD,
			Team:       "DAL",
			PlayerName: "CeeDee Lamb",
			Side:       sideYes,
			Odds:       240,
		},
	}
	key1 := sharpKeyForLeg(legs[0])
	games := map[string]Game{
		"kc-buf": {
			ID:   "kc-buf",
			Home: "KC",
			Away: "BUF",
			Sharp: map[SharpKey]SharpQuote{
				key1: {FairProb: 0.62, BookCount: 4, Tier: sharpTier1},
			},
		},
		"dal-phi": {ID: "dal-phi", Home: "PHI", Away: "DAL"},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	require.Len(t, got.Steps, 2)
	p1 := 0.62
	p2 := review.Legs[1].Hit.Prob // anytime TD uses estimated fair ref when unquoted or implied
	assert.InDelta(t, p1, got.Steps[0].LegProb, 1e-9)
	assert.False(t, got.Steps[0].HasRedLint)

	assert.InDelta(t, p2, got.Steps[1].LegProb, 1e-9)
	assert.False(t, got.Steps[1].HasRedLint)

	assert.InDelta(t, p1*p2, got.FairCombinedProb, 1e-9)
	expectedImplied := parlay.ImpliedProb(-200) * parlay.ImpliedProb(240)
	assert.InDelta(t, expectedImplied, got.ImpliedCombinedProb, 1e-9)

	assert.True(t, got.HasVigDrag)
	assert.Contains(t, got.VigNote, "Fair ")
	assert.Contains(t, got.VigNote, "Book implied ")
	assertValueCopy(t, "vig note", got.VigNote)
}

func TestBuildChanceBreakdownFairTotalMatchesCombineHitChances(t *testing.T) {
	t.Parallel()

	legs := []Leg{
		{ID: 1, GameID: "kc-buf", Market: marketML, Team: "KC", Side: "TEAM", Odds: -110},
		{ID: 2, Market: marketML, Team: "DAL", Side: "TEAM", Odds: 150},
	}
	key := sharpKeyForLeg(legs[0])
	games := map[string]Game{
		"kc-buf": {
			ID:   "kc-buf",
			Home: "KC",
			Away: "BUF",
			Sharp: map[SharpKey]SharpQuote{
				key: {FairProb: 0.60, BookCount: 4, Tier: sharpTier1},
			},
		},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)
	chances := make([]HitChance, 0, len(review.Legs))
	for _, report := range review.Legs {
		chances = append(chances, report.Hit)
	}
	combined := CombineHitChances(chances)
	assert.InDelta(t, combined.Prob, got.FairCombinedProb, 1e-12)
	assert.False(t, combined.NoVig, "the unbenchmarked leg makes the combined chance implied")
}

func TestBuildChanceBreakdownBetterThanFairLeavesHasVigDragFalse(t *testing.T) {
	t.Parallel()

	legs := []Leg{
		{ID: 1, GameID: "kc-buf", Market: marketML, Team: "KC", Side: "TEAM", Odds: -110},
	}
	key := sharpKeyForLeg(legs[0])
	games := map[string]Game{
		"kc-buf": {
			ID:   "kc-buf",
			Home: "KC",
			Away: "BUF",
			Sharp: map[SharpKey]SharpQuote{
				key: {FairProb: 0.60, BookCount: 4, Tier: sharpTier1},
			},
		},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	assert.Greater(t, got.FairCombinedProb, got.ImpliedCombinedProb)
	assert.False(t, got.HasVigDrag, "better-than-fair price must not flag HasVigDrag")
	assert.Contains(t, got.VigNote, "Fair ")
	assert.Contains(t, got.VigNote, "Book implied ")
	assertValueCopy(t, "better-than-fair vig note", got.VigNote)
}

func TestBuildChanceBreakdownUngradedHighCutLeavesVigDragFalse(t *testing.T) {
	t.Parallel()

	legs := []Leg{
		{ID: 1, Market: marketAnytimeTD, Team: "KC", PlayerName: "A", Side: sideYes, Odds: -110},
		{ID: 2, Market: marketAnytimeTD, Team: "BUF", PlayerName: "B", Side: sideYes, Odds: -110},
		{ID: 3, Market: marketAnytimeTD, Team: "DAL", PlayerName: "C", Side: sideYes, Odds: -110},
	}

	review := ReviewSlip(legs, nil)
	require.False(t, review.Build.Scored)
	require.Greater(t, review.Cut.Share, 0.25)

	got := BuildChanceBreakdown(legs, review)
	assert.False(t, got.HasVigDrag, "an ungraded slip must not print the vig note based only on its cut")
	assert.Empty(t, got.VigNote)
}

func TestBuildChanceBreakdownForViewerHighCutKeepsVigDrag(t *testing.T) {
	t.Parallel()

	legs := []Leg{
		{ID: 1, GameID: "kc-buf", Market: marketSpread, Team: "KC", Side: "TEAM", Odds: -110},
		{ID: 2, Market: marketAnytimeTD, Team: "KC", PlayerName: "A", Side: sideYes, Odds: -110},
		{ID: 3, Market: marketAnytimeTD, Team: "BUF", PlayerName: "B", Side: sideYes, Odds: -110},
		{ID: 4, Market: marketAnytimeTD, Team: "DAL", PlayerName: "C", Side: sideYes, Odds: -110},
	}
	games := map[string]Game{
		"kc-buf": {ID: "kc-buf", Home: "KC", Away: "BUF"},
	}

	review := ReviewSlip(legs, games)
	require.True(t, review.Build.Scored)

	filtered := (ReviewedSlip{Legs: legs, Review: review}).ForViewer([]db.Leg{{ID: 2}, {ID: 3}, {ID: 4}})
	require.True(t, filtered.Review.Build.Scored)
	require.Greater(t, filtered.Review.Cut.Share, 0.25)

	got := filtered.ChanceBreakdown()
	assert.True(t, got.HasVigDrag)
}

func TestBuildChanceBreakdownSixLegsWithLintsAndUnpriced(t *testing.T) {
	t.Parallel()

	spreadLine := -7.5
	totalUnder := 37.5
	passLine := 245.5
	rushLine := 64.5
	recLine := 41.5
	legs := []Leg{
		{
			ID:     1,
			Owner:  "Adam",
			GameID: "buf-mia",
			Market: marketSpread,
			Team:   "BUF",
			Side:   "TEAM",
			Line:   &spreadLine,
			Odds:   -110,
		},
		{ID: 2, Owner: "Adam", GameID: "buf-mia", Market: marketTotal, Side: sideUnder, Line: &totalUnder, Odds: -110},
		{
			ID:         3,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketPassYds,
			Team:       "BUF",
			PlayerID:   "allen",
			PlayerName: "Josh Allen",
			Side:       sideOver,
			Line:       &passLine,
			Odds:       -115,
		},
		{
			ID:         4,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketRushYds,
			Team:       "BUF",
			PlayerID:   "cook",
			PlayerName: "James Cook",
			Side:       sideOver,
			Line:       &rushLine,
			Odds:       -120,
		},
		{
			ID:         5,
			Owner:      "Adam",
			GameID:     "buf-mia",
			Market:     marketRecYds,
			Team:       "BUF",
			PlayerID:   "coleman",
			PlayerName: "Keon Coleman",
			Side:       sideOver,
			Line:       &recLine,
			Odds:       260,
		},
		{ID: 6, Owner: "Sam", GameID: "dal-phi", Market: marketML, Team: "DAL", Side: "TEAM", Odds: 150},
		{ID: 7, Owner: "Sam", GameID: "dal-phi", Market: marketML, Team: "PHI", Side: "TEAM", Odds: 0}, // unpriced
	}
	games := map[string]Game{
		"buf-mia": {ID: "buf-mia", Home: "MIA", Away: "BUF"},
		"dal-phi": {ID: "dal-phi", Home: "PHI", Away: "DAL"},
	}

	review := ReviewSlip(legs, games)
	got := BuildChanceBreakdown(legs, review)

	require.Len(t, got.Steps, 6, "unpriced 7th leg should be excluded from steps")
	product := 1.0
	for _, step := range got.Steps {
		product *= step.LegProb
	}
	assert.InDelta(t, product, got.FairCombinedProb, 1e-9)
	assert.Equal(t, 4, got.CombinedBand)
	assert.Equal(t, int64(5), got.Steps[4].LegID)
	assert.Positive(t, got.RedCount, "fav spread + under in buf-mia trips a Red lint")
	assert.Positive(t, got.GreenCount, "pass+rec stack in buf-mia trips a Green lint")
	assert.True(t, got.Steps[0].HasRedLint, "fav spread leg in Red lint should be flagged")
	assert.True(t, got.Steps[1].HasRedLint, "under leg in Red lint should be flagged")
	assert.True(t, got.Steps[5].HasRedLint, "conflicting ML leg in Red lint should be flagged")
	for i, step := range got.Steps {
		assert.Equal(t, hitBand(step.LegProb), step.Band, "step %d per-leg band", i)
		assert.NotZero(t, step.Odds, "step %d odds", i)
	}
	assert.Positive(t, got.Steps[4].PayoutShare)
	assert.Positive(t, got.Steps[0].PriceScore)
	assert.NotEmpty(t, got.Steps[0].PriceTag)
}

func TestBuildChanceBreakdownCompoundingWindow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		legs       int
		wantCounts []int
	}{
		{name: "1 leg", legs: 1, wantCounts: []int{1, 2, 3, 4}},
		{name: "2 legs", legs: 2, wantCounts: []int{1, 2, 3, 4}},
		{name: "3 legs", legs: 3, wantCounts: []int{1, 2, 3, 4}},
		{name: "4 legs", legs: 4, wantCounts: []int{1, 2, 3, 4, 5}},
		{name: "6 legs", legs: 6, wantCounts: []int{3, 4, 5, 6, 7}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			legs := make([]Leg, tc.legs)
			review := SlipReview{Legs: make([]LegReport, tc.legs)}
			for i := range tc.legs {
				legs[i] = Leg{
					ID:     int64(i + 1),
					GameID: "g1",
					Market: marketSpread,
					Team:   "KC",
					Side:   "TEAM",
					Odds:   -110 - i*5,
				}
				prob := parlay.ImpliedProb(legs[i].Odds)
				review.Legs[i] = LegReport{
					LegID: legs[i].ID,
					Hit:   HitChance{Prob: prob, Band: hitBand(prob), PayoutShare: 1.0 / float64(tc.legs)},
				}
			}

			got := BuildChanceBreakdown(legs, review)
			require.Len(t, got.Compounding, len(tc.wantCounts))
			assert.GreaterOrEqual(t, len(got.Compounding), 4)
			assert.LessOrEqual(t, len(got.Compounding), 5)

			expectedAvg := math.Pow(got.FairCombinedProb, 1.0/float64(tc.legs))
			assert.InDelta(t, expectedAvg, got.AvgLegProb, 1e-9)

			currentCount := 0
			for i, step := range got.Compounding {
				assert.Equal(t, tc.wantCounts[i], step.Count)
				assert.Equal(t, FormatBreakdownPct(step.Prob), step.Percent)
				assert.Equal(t, hitBand(step.Prob), step.Band)
				if step.Count == tc.legs {
					assert.True(t, step.Current)
					assert.InDelta(t, got.FairCombinedProb, step.Prob, 1e-9)
					assert.Equal(t, FormatBreakdownPct(got.FairCombinedProb), step.Percent)
					currentCount++
				} else {
					assert.False(t, step.Current)
					assert.InDelta(t, math.Pow(got.AvgLegProb, float64(step.Count)), step.Prob, 1e-9)
				}
			}
			assert.Equal(t, 1, currentCount, "exactly one compounding step should be marked Current")
		})
	}
}

func TestBuildChanceBreakdownTakeawayBranches(t *testing.T) {
	t.Parallel()

	assertNoOneIn := func(t *testing.T, label, text string) {
		t.Helper()
		assert.NotContains(t, strings.ToLower(text), "1 in", "%s must not use 1-in-N phrasing: %q", label, text)
		assertValueCopy(t, label, text)
	}

	t.Run("single leg empty", func(t *testing.T) {
		t.Parallel()
		legs := []Leg{{ID: 1, GameID: "g1", Market: marketML, Team: "KC", Side: "TEAM", Odds: -200}}
		review := SlipReview{Legs: []LegReport{{
			LegID: 1,
			Hit:   HitChance{Prob: 0.70, PayoutShare: 1.0},
			Value: ValueGrade{Tag: PriceTagRipOff, Score: 75},
		}}}
		got := BuildChanceBreakdown(legs, review)
		assert.Empty(t, got.Takeaway)
	})

	t.Run("chalk tax high prob low share", func(t *testing.T) {
		t.Parallel()
		legs := []Leg{
			{ID: 1, GameID: "g1", Market: marketML, Team: "KC", Side: "TEAM", Odds: -400},
			{ID: 2, GameID: "g2", Market: marketML, Team: "DAL", Side: "TEAM", Odds: 250},
		}
		review := SlipReview{Legs: []LegReport{
			{LegID: 1, Hit: HitChance{Prob: 0.78, PayoutShare: 0.12}, Value: ValueGrade{Tag: PriceTagFair, Score: 86}},
			{LegID: 2, Hit: HitChance{Prob: 0.28, PayoutShare: 0.88}, Value: ValueGrade{Tag: PriceTagGood, Score: 90}},
		}}
		got := BuildChanceBreakdown(legs, review)
		assert.Contains(t, got.Takeaway, "adds 12% of the payout while still carrying 22% bust risk.")
		assertNoOneIn(t, "chalk tax", got.Takeaway)
	})

	t.Run("chalk tax rip off at 65pct+", func(t *testing.T) {
		t.Parallel()
		legs := []Leg{
			{ID: 1, GameID: "g1", Market: marketML, Team: "KC", Side: "TEAM", Odds: -250},
			{ID: 2, GameID: "g2", Market: marketML, Team: "DAL", Side: "TEAM", Odds: 150},
		}
		review := SlipReview{Legs: []LegReport{
			{
				LegID: 1,
				Hit:   HitChance{Prob: 0.66, PayoutShare: 0.28},
				Value: ValueGrade{Tag: PriceTagRipOff, Score: 80},
			},
			{LegID: 2, Hit: HitChance{Prob: 0.40, PayoutShare: 0.72}, Value: ValueGrade{Tag: PriceTagGood, Score: 90}},
		}}
		got := BuildChanceBreakdown(legs, review)
		assert.Contains(t, got.Takeaway, "adds 28% of the payout while still carrying 34% bust risk.")
		assertNoOneIn(t, "chalk tax rip off", got.Takeaway)
	})

	t.Run("rip off leg", func(t *testing.T) {
		t.Parallel()
		legs := []Leg{
			{ID: 1, GameID: "g1", Market: marketML, Team: "KC", Side: "TEAM", Odds: -110},
			{ID: 2, GameID: "g2", Market: marketML, Team: "DAL", Side: "TEAM", Odds: 150},
		}
		review := SlipReview{Legs: []LegReport{
			{LegID: 1, Hit: HitChance{Prob: 0.52, PayoutShare: 0.40}, Value: ValueGrade{Tag: PriceTagFair, Score: 86}},
			{
				LegID: 2,
				Hit:   HitChance{Prob: 0.38, PayoutShare: 0.60},
				Value: ValueGrade{Tag: PriceTagRipOff, Score: 81},
			},
		}}
		got := BuildChanceBreakdown(legs, review)
		assert.Contains(t, got.Takeaway, "is priced as a Rip Off — swapping it trims book hold.")
		assertNoOneIn(t, "rip off leg", got.Takeaway)
	})

	t.Run("dominant long shot", func(t *testing.T) {
		t.Parallel()
		legs := []Leg{
			{ID: 1, GameID: "g1", Market: marketML, Team: "KC", Side: "TEAM", Odds: -150},
			{ID: 2, GameID: "g2", Market: marketML, Team: "BUF", Side: "TEAM", Odds: -140},
			{ID: 3, GameID: "g3", Market: marketAnytimeTD, PlayerName: "CeeDee Lamb", Side: sideYes, Odds: 300},
		}
		review := SlipReview{Legs: []LegReport{
			{LegID: 1, Hit: HitChance{Prob: 0.60, PayoutShare: 0.22}, Value: ValueGrade{Tag: PriceTagFair, Score: 86}},
			{LegID: 2, Hit: HitChance{Prob: 0.58, PayoutShare: 0.23}, Value: ValueGrade{Tag: PriceTagFair, Score: 86}},
			{LegID: 3, Hit: HitChance{Prob: 0.24, PayoutShare: 0.55}, Value: ValueGrade{Tag: PriceTagGood, Score: 90}},
		}}
		got := BuildChanceBreakdown(legs, review)
		assert.Contains(
			t,
			got.Takeaway,
			"CeeDee Lamb Anytime TD carries 55% of the payout — without it the ticket jumps from 8% to 35%.",
		)
		assertNoOneIn(t, "dominant long shot", got.Takeaway)
	})

	t.Run("leg count bloat", func(t *testing.T) {
		t.Parallel()
		legs := make([]Leg, 4)
		reports := make([]LegReport, 4)
		for i := range 4 {
			legs[i] = Leg{ID: int64(i + 1), GameID: "g1", Market: marketSpread, Team: "KC", Side: "TEAM", Odds: -110}
			reports[i] = LegReport{
				LegID: int64(i + 1),
				Hit:   HitChance{Prob: 0.52, PayoutShare: 0.25},
				Value: ValueGrade{Tag: PriceTagFair, Score: 86},
			}
		}
		got := BuildChanceBreakdown(legs, SlipReview{Legs: reports})
		assert.Equal(t, "4 legs averaging 52% each lands at 7% — every extra leg compounds the risk.", got.Takeaway)
		assertNoOneIn(t, "leg count bloat", got.Takeaway)
	})

	t.Run("balanced multi-leg", func(t *testing.T) {
		t.Parallel()
		legs := []Leg{
			{ID: 1, GameID: "g1", Market: marketSpread, Team: "KC", Side: "TEAM", Odds: -110},
			{ID: 2, GameID: "g2", Market: marketSpread, Team: "BUF", Side: "TEAM", Odds: -110},
		}
		review := SlipReview{Legs: []LegReport{
			{LegID: 1, Hit: HitChance{Prob: 0.52, PayoutShare: 0.50}, Value: ValueGrade{Tag: PriceTagFair, Score: 86}},
			{LegID: 2, Hit: HitChance{Prob: 0.52, PayoutShare: 0.50}, Value: ValueGrade{Tag: PriceTagFair, Score: 86}},
		}}
		got := BuildChanceBreakdown(legs, review)
		assert.Equal(t, "Balanced 2-leg slip (~52% each) — cutting 1 leg lifts hit chance to 52%.", got.Takeaway)
		assertNoOneIn(t, "balanced multi-leg", got.Takeaway)
	})
}

func TestPreviewChanceStep(t *testing.T) {
	t.Parallel()

	p := PreviewChanceStep(0.50, 0.28)
	assert.InDelta(t, 0.50, p.BeforeProb, 1e-9)
	assert.InDelta(t, 0.14, p.AfterProb, 1e-9)
	assert.Equal(t, "50%", p.BeforePercent)
	assert.Equal(t, "14%", p.AfterPercent)
	assert.Equal(t, 2, p.BeforeBand)
	assert.Equal(t, 4, p.AfterBand)
	assert.Equal(t, -36, p.DeltaPP)

	fromOne := PreviewChanceStep(1.0, 0.65)
	assert.Equal(t, "100%", fromOne.BeforePercent)
	assert.Equal(t, "65%", fromOne.AfterPercent)
	assert.Equal(t, 1, fromOne.BeforeBand)
	assert.Equal(t, 1, fromOne.AfterBand)
	assert.Equal(t, -35, fromOne.DeltaPP)

	assert.Zero(t, PreviewChanceStep(0, 0.5))
	assert.Zero(t, PreviewChanceStep(0.5, 0))
	assert.Zero(t, PreviewChanceStep(0.5, 1.0))
	assert.Zero(t, PreviewChanceStep(math.NaN(), 0.5))
}

func TestFormatBreakdownPctBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		prob float64
		want string
	}{
		{name: "below half a percent", prob: 0.004, want: "<1%"},
		{name: "at half a percent", prob: 0.005, want: "1%"},
		{name: "even money", prob: 0.5, want: "50%"},
		{name: "slightly over half", prob: 0.52, want: "52%"},
		{name: "above ninety-nine", prob: 0.999, want: ">99%"},
		{name: "certain", prob: 1, want: "100%"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, FormatBreakdownPct(tc.prob))
		})
	}
}
