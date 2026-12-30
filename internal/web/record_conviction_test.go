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
	est, vegas int,
	tier, tags string,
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
	_, err = f.store.UpdateLegReasoning(ctx, leg.ID, db.LegReasoning{
		ConvictionTier: tier,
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
		vegas := 60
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
			result, est, vegas, slips.ConvictionStrong, tags,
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
		60,
		slips.ConvictionStrong,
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
		60,
		slips.ConvictionStrong,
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
	assert.Contains(t, coop, `class="fill-surface stroke-ink-muted"`)

	versus := f.get(t, fmt.Sprintf("/record/members/%d?mode=versus&season=2025", adaID))
	assert.Contains(t, versus, `data-record-chart="conviction-calibration"`)
	assert.Contains(t, versus, "You said 60%, Vegas said 60%, they hit 50%.")
	assert.Contains(t, versus, "data-conviction-reasons")
	assert.Contains(t, versus, "Volume")

	below := f.get(t, fmt.Sprintf("/record/members/%d?season=2026", adaID))
	assert.Contains(t, below, "2 of 10 rated picks so far")
	assert.NotContains(t, below, `data-record-chart="conviction-calibration"`)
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
