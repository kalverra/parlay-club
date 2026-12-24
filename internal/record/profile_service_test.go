package record_test

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
)

func TestServiceMemberProfilesCoOpAndVersus(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(ctx, "Ben", "ben@example.com", "sub-ben", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Sunday Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, ben.ID, group.InviteToken)
	require.NoError(t, err)

	wk1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	wk2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	wk3, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 3)
	require.NoError(t, err)
	g1, g2, g3 := "g-prof-1", "g-prof-2", "g-prof-3"
	seedGameWithOdds(t, store, wk1.ID, g1, time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC))
	seedGameWithOdds(t, store, wk2.ID, g2, time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC))
	seedGameWithOdds(t, store, wk3.ID, g3, time.Date(2025, 9, 21, 17, 0, 0, 0, time.UTC))

	// Lost slip with a usable live peak of 82%.
	peakSlip := seedGradedSlip(t, store, group.ID, wk1.ID, "Peak Beat", parlay.Lost, []db.Leg{
		{
			UserID: ada.ID, GameID: &g1, MarketType: "ML", Team: new("BUF"),
			Odds: -110, Selection: "BUF ML", Result: parlay.Won,
		},
		{
			UserID: ben.ID, GameID: &g1, MarketType: "ML", Team: new("MIA"),
			Odds: -110, Selection: "MIA ML", Result: parlay.Lost,
		},
	})
	base := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, peakSlip.ID, base.Add(time.Hour),
		[]db.LiveProbSeriesSample{
			{PreGameProb: 0.48, AnchorAt: base, Prob: 0.82, State: "LIVE", ClockLabel: "Q4 3:00"},
		}))
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, peakSlip.ID, base.Add(2*time.Hour),
		[]db.LiveProbSeriesSample{
			{Prob: 0, State: "BUSTED", ClockLabel: "FINAL"},
		}))

	// Lost slip with no snapshots that missed by one leg across three legs.
	oneLegSlip := seedGradedSlip(t, store, group.ID, wk2.ID, "One Leg Short", parlay.Lost, []db.Leg{
		{
			UserID: ada.ID, GameID: &g2, MarketType: "ML", Team: new("BUF"),
			Odds: -110, Selection: "BUF ML", Result: parlay.Won,
		},
		{
			UserID: ben.ID, GameID: &g2, MarketType: "ML", Team: new("MIA"),
			Odds: -110, Selection: "MIA ML", Result: parlay.Won,
		},
		{
			UserID: ada.ID, GameID: &g2, MarketType: "ML", Team: new("BUF"),
			Odds: -110, Selection: "BUF ML 2", Result: parlay.Lost,
		},
	})

	// Winning long-odds leg for best bets.
	seedGradedSlip(t, store, group.ID, wk3.ID, "Long Shot", parlay.Won, []db.Leg{
		{
			UserID: ada.ID, GameID: &g3, MarketType: "ML", Team: new("BUF"),
			Odds: 250, Selection: "BUF ML", Result: parlay.Won,
		},
	})

	// Versus match: Ada misses by one leg on her own ticket; Ben misses two.
	versusSlip, err := store.CreateSlipWithOptions(
		ctx, group.ID, wk3.ID, nil, "Versus Beat", db.SlateScopeSundayMain, 2,
		[]int64{ada.ID, ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		sel    string
		team   string
		odds   int
		res    parlay.Result
	}{
		{ada.ID, "Ada Winner", "BUF", 150, parlay.Won},
		{ada.ID, "Ada Loser", "BUF", -110, parlay.Lost},
		{ben.ID, "Ben Loser 1", "MIA", -110, parlay.Lost},
		{ben.ID, "Ben Loser 2", "MIA", -110, parlay.Lost},
	} {
		leg, legErr := store.CreateLeg(ctx, db.Leg{
			SlipID: versusSlip.ID, UserID: spec.userID, GameID: &g3,
			MarketType: "ML", Team: new(spec.team), Selection: spec.sel, Odds: spec.odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, store.SetLegResult(ctx, leg.ID, spec.res, "Grader"))
	}
	require.NoError(t, store.SetSlipGrade(ctx, versusSlip.ID, parlay.Lost, db.SlipGraded))

	svc := record.New(store, nil, zerolog.Nop())
	period := record.Period{Season: 2025}
	report, err := svc.LoadSeason(ctx, group.ID, period)
	require.NoError(t, err)

	adaProfile := report.Profile(ada.ID)
	require.NotEmpty(t, adaProfile.BestBets)
	assert.Equal(t, "BUF ML", adaProfile.BestBets[0].Selection)
	assert.Equal(t, 250, adaProfile.BestBets[0].Odds)
	require.Len(t, adaProfile.WorstBeats, 2)
	assert.Equal(t, peakSlip.ID, adaProfile.WorstBeats[0].SlipID)
	require.NotNil(t, adaProfile.WorstBeats[0].PeakPct)
	assert.Equal(t, 82, *adaProfile.WorstBeats[0].PeakPct)
	assert.Equal(t, oneLegSlip.ID, adaProfile.WorstBeats[1].SlipID)
	assert.Nil(t, adaProfile.WorstBeats[1].PeakPct)

	benProfile := report.Profile(ben.ID)
	require.Len(t, benProfile.WorstBeats, 2, "Ben had a leg on both Co-Op slips")

	versusReport, err := svc.LoadVersusSeason(ctx, group.ID, period)
	require.NoError(t, err)
	adaVersus := versusReport.Profile(ada.ID)
	require.Len(t, adaVersus.WorstBeats, 1)
	assert.Equal(t, versusSlip.ID, adaVersus.WorstBeats[0].SlipID)
	assert.Equal(t, 2, adaVersus.WorstBeats[0].LegCount)
	require.NotEmpty(t, adaVersus.BestBets)
	assert.Equal(t, "Ada Winner", adaVersus.BestBets[0].Selection)
	benVersus := versusReport.Profile(ben.ID)
	assert.Empty(t, benVersus.WorstBeats, "two missed legs is not a one-leg miss")

	// A member who left the group keeps their profile.
	backup, err := store.Create(ctx, ada.ID, "Backup Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, ben.ID, backup.InviteToken)
	require.NoError(t, err)
	require.NoError(t, store.Leave(ctx, group.ID, ben.ID))
	afterLeave, err := svc.LoadSeason(ctx, group.ID, period)
	require.NoError(t, err)
	assert.True(t, afterLeave.Profile(ben.ID).HasContent())
}
