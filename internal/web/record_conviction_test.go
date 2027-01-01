package web_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func seedConvictionLeg(
	t *testing.T,
	f *recordPeriodFixture,
	week db.Week,
	userID int64,
	mode db.SlipMode,
	name string,
	result parlay.Result,
	est int,
	tags string,
) {
	t.Helper()
	ctx := t.Context()
	opts := db.SlipCreateOptions{Mode: mode}
	if mode == db.SlipModeVersus {
		opts.Rules = db.VersusRules{ChanceRule: db.ChanceRuleNone}
	}
	slip, err := f.store.CreateSlipWithOptions(
		ctx, f.group.ID, week.ID, nil, name, db.SlateScopeFullWeek, 1,
		[]int64{userID}, opts,
	)
	require.NoError(t, err)
	leg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: userID, MarketType: "ML",
		Selection: name + " pick", Odds: -110,
	})
	require.NoError(t, err)
	vegas := 60
	_, err = f.store.UpdateLegReasoning(ctx, leg.ID, db.LegReasoning{
		ConvictionTier: slips.ConvictionStrong,
		EstHitPct:      &est,
		VegasHitPct:    &vegas,
		ReasonTags:     tags,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, leg.ID, result, "Grader"))
	require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, result, db.SlipGraded))
}

func seedConvictionRatedLegs(
	t *testing.T,
	f *recordPeriodFixture,
	week db.Week,
	userID int64,
	mode db.SlipMode,
	prefix string,
) {
	t.Helper()
	for i := range 10 {
		est := 70
		wins := 3
		if i >= 5 {
			est = 50
			wins = 2
		}
		result := parlay.Lost
		if i%5 < wins {
			result = parlay.Won
		}
		tags := "matchup"
		if i == 0 {
			tags = "matchup,weather"
		}
		if mode == db.SlipModeVersus {
			tags = "volume"
		}
		seedConvictionLeg(
			t, f, week, userID, mode,
			fmt.Sprintf("%s %d", prefix, i),
			result, est, tags,
		)
	}
}

func TestRecordMemberShowsConvictionCalibrationForCoOpAndVersus(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	ctx := t.Context()
	adaID := f.user.ID
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	week26, err := f.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	seedConvictionRatedLegs(t, f, week, adaID, db.SlipModeCoOp, "Co-Op Rated")
	seedConvictionRatedLegs(t, f, week, adaID, db.SlipModeVersus, "Versus Rated")

	// A Pure vibes leg shows its tier row without an average estimate.
	vibesSlip, err := f.store.CreateSlip(
		ctx, f.group.ID, week.ID, nil, "Vibes pick", db.SlateScopeFullWeek, 1, []int64{adaID},
	)
	require.NoError(t, err)
	vibesLeg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: vibesSlip.ID, UserID: adaID, MarketType: "ML", Selection: "Vibes pick", Odds: -110,
	})
	require.NoError(t, err)
	_, err = f.store.UpdateLegReasoning(ctx, vibesLeg.ID, db.LegReasoning{
		ConvictionTier: slips.ConvictionVibes, ReasonTags: "vibes",
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, vibesLeg.ID, parlay.Won, "Grader"))
	require.NoError(t, f.store.SetSlipGrade(ctx, vibesSlip.ID, parlay.Won, db.SlipGraded))

	// Two rated legs in 2026 prove the period filter scopes the threshold.
	seedConvictionLeg(
		t,
		f,
		week26,
		adaID,
		db.SlipModeCoOp,
		"2026 One",
		parlay.Won,
		70,
		"matchup",
	)
	seedConvictionLeg(
		t,
		f,
		week26,
		adaID,
		db.SlipModeCoOp,
		"2026 Two",
		parlay.Lost,
		50,
		"matchup",
	)

	coop := f.get(t, fmt.Sprintf("/record/members/%d?season=2025", adaID))
	assert.Contains(t, coop, `data-record-conviction`)
	assert.Contains(t, coop, `data-record-chart="conviction-calibration"`)
	assert.Contains(t, coop, "Pick conviction")
	assert.Contains(t, coop, "You said 60%, Vegas said 60%, they hit 50%.")
	assert.Contains(t, coop, "Calibration vs. Vegas")
	assert.Contains(t, coop, "data-conviction-tiers")
	assert.Contains(t, coop, "Strong")
	assert.Contains(t, coop, "Pure vibes")
	assert.Contains(t, coop, "data-conviction-reasons")
	assert.Contains(t, coop, "Matchup")
	assert.NotContains(t, coop, "Weather")
	assert.Contains(t, coop, "Expected hit %")
	assert.Contains(t, coop, `class="fill-accent stroke-surface"`)
	assert.Contains(t, coop, `class="fill-surface stroke-surface-ink-muted"`)
	// One week of rated picks hides the weekly gap; under 20 hides accuracy.
	assert.NotContains(t, coop, `data-record-chart="conviction-confidence-week"`)
	assert.NotContains(t, coop, `data-record-chart="conviction-accuracy"`)
	assert.Contains(t, coop, "data-conviction-accuracy-threshold")
	assert.Contains(t, coop, "10 of 20 rated picks so far")

	versus := f.get(t, fmt.Sprintf("/record/members/%d?mode=versus&season=2025", adaID))
	assert.Contains(t, versus, `data-record-chart="conviction-calibration"`)
	assert.Contains(t, versus, "You said 60%, Vegas said 60%, they hit 50%.")
	assert.Contains(t, versus, "data-conviction-reasons")
	assert.Contains(t, versus, "Volume")

	below := f.get(t, fmt.Sprintf("/record/members/%d?season=2026", adaID))
	assert.Contains(t, below, "2 of 10 rated picks so far")
	assert.Contains(t, below, "2 of 20 rated picks so far")
	assert.NotContains(t, below, `data-record-chart="conviction-calibration"`)
	assert.NotContains(t, below, `data-record-chart="conviction-accuracy"`)
	assert.Contains(t, below, "Strong")

	noReasoning := f.get(t, fmt.Sprintf("/record/members/%d?season=2025", f.bob.ID))
	assert.NotContains(t, noReasoning, `data-record-conviction`)
}

func TestMemberRecordPageConvictionHidesWithoutTierRows(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	body := f.get(t, fmt.Sprintf("/record/members/%d", f.bob.ID))
	assert.NotContains(t, body, "Pick conviction")
	assert.NotContains(t, body, "rated picks so far")
}

func TestRecordMemberShowsConvictionWeeklyGapAndAccuracyTrend(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	ctx := t.Context()
	adaID := f.user.ID
	week1, err := f.store.UpsertWeek(ctx, 2025, 2, 3)
	require.NoError(t, err)
	week2, err := f.store.UpsertWeek(ctx, 2025, 2, 4)
	require.NoError(t, err)

	seedConvictionRatedLegs(t, f, week1, adaID, db.SlipModeCoOp, "Co-Op Week 3")
	seedConvictionRatedLegs(t, f, week2, adaID, db.SlipModeCoOp, "Co-Op Week 4")
	seedConvictionRatedLegs(t, f, week1, adaID, db.SlipModeVersus, "Versus Week 3")
	seedConvictionRatedLegs(t, f, week2, adaID, db.SlipModeVersus, "Versus Week 4")

	coop := f.get(t, fmt.Sprintf("/record/members/%d?season=2025", adaID))
	assert.Contains(t, coop, `data-record-chart="conviction-confidence-week"`)
	assert.Contains(t, coop, `data-record-chart="conviction-accuracy"`)
	assert.Contains(t, coop, "Confidence by week")
	assert.Contains(t, coop, "spot on")
	assert.Contains(t, coop, "you said 60%, Vegas said 60%, they hit 50% (5 of 10 picks)")
	assert.Contains(t, coop, "Accuracy vs. Vegas")
	assert.Contains(t, coop, "better than Vegas")
	assert.Contains(t, coop, "worse than Vegas")
	assert.Contains(t, coop, "Ahead of Vegas over these 20 picks.")
	assert.NotContains(t, coop, "data-conviction-accuracy-threshold")
	assert.NotContains(t, coop, `data-conviction-weekly-scroll hidden`)

	versus := f.get(t, fmt.Sprintf("/record/members/%d?mode=versus&season=2025", adaID))
	assert.Contains(t, versus, `data-record-chart="conviction-confidence-week"`)
	assert.Contains(t, versus, `data-record-chart="conviction-accuracy"`)
	assert.Contains(t, versus, "Ahead of Vegas over these 20 picks.")
}

func TestRecordGroupShowsConvictionScatterBesideSkillChalk(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	ctx := t.Context()
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	week26, err := f.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	seedConvictionRatedLegs(t, f, week, f.user.ID, db.SlipModeCoOp, "Ada Rated")
	seedConvictionRatedLegs(t, f, week, f.bob.ID, db.SlipModeCoOp, "Bob Rated")
	// One qualified member in 2026 is not enough for the group comparison.
	seedConvictionRatedLegs(t, f, week26, f.user.ID, db.SlipModeCoOp, "2026 Rated")

	body := f.get(t, "/record?season=2025")
	assert.Contains(t, body, `data-record-chart="conviction-scatter"`)
	assert.Contains(t, body, "Conviction vs. Vegas")
	assert.Contains(t, body, `data-record-chart="skill-chalk"`)
	assert.Contains(t, body, fmt.Sprintf(`data-href="/record/members/%d?season=2025"`, f.user.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-href="/record/members/%d?season=2025"`, f.bob.ID))
	assert.Contains(t, body, "Said 60%, Vegas said 60%, hit 50% (5 of 10 picks).")
	assert.Contains(t, body, "Group conviction vs. Vegas across 2 members")
	assert.Contains(t, body, `class="fill-accent stroke-surface"`)
	assert.Contains(t, body, `class="fill-surface stroke-surface-ink-muted"`)
	assert.Contains(t, body, `sm:grid-cols-2`)

	other := f.get(t, "/record?season=2026")
	assert.NotContains(t, other, `data-record-chart="conviction-scatter"`)

	versus := f.get(t, "/record?mode=versus&season=2025")
	assert.NotContains(t, versus, `data-record-chart="conviction-scatter"`)
}

func TestRecordMemberConvictionFadesThinWeeksAndShowsAccuracyThreshold(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	ctx := t.Context()
	adaID := f.user.ID
	week1, err := f.store.UpsertWeek(ctx, 2025, 2, 5)
	require.NoError(t, err)
	week2, err := f.store.UpsertWeek(ctx, 2025, 2, 6)
	require.NoError(t, err)

	seedConvictionLeg(
		t, f, week1, adaID, db.SlipModeCoOp, "Thin One", parlay.Won,
		70, "matchup",
	)
	seedConvictionLeg(
		t, f, week2, adaID, db.SlipModeCoOp, "Thin Two", parlay.Lost,
		70, "matchup",
	)

	body := f.get(t, fmt.Sprintf("/record/members/%d?season=2025", adaID))
	assert.Contains(t, body, `data-record-chart="conviction-confidence-week"`)
	assert.Contains(t, body, "opacity-40")
	assert.Contains(t, body, "data-conviction-accuracy-threshold")
	assert.Contains(t, body, "2 of 20 rated picks so far")
	assert.NotContains(t, body, `data-record-chart="conviction-accuracy"`)
}
