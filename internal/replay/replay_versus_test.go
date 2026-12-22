package replay_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

func TestLoadDatasetExcludesVersusSlips(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := newTestStore(t)
	group, user := seedGroupAndMember(t, store, "Ada")

	week, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	gameID := "2025_01_KC_BUF"
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       gameID,
		WeekID:   week.ID,
		AwayTeam: "KC",
		HomeTeam: "BUF",
		Kickoff:  time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
	})
	require.NoError(t, err)

	coopSlip, err := store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Co-Op Slip", db.SlateScopeSundayMain, 1,
		[]int64{user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     coopSlip.ID,
		UserID:     user.ID,
		GameID:     &gameID,
		MarketType: "ML",
		Selection:  "KC ML",
		Odds:       -110,
		Result:     parlay.Won,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(ctx, coopSlip.ID, parlay.Won, db.SlipGraded))

	versusSlip, err := store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Versus Slip", db.SlateScopeSundayMain, 1,
		[]int64{user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     versusSlip.ID,
		UserID:     user.ID,
		GameID:     &gameID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       110,
		Result:     parlay.Lost,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(ctx, versusSlip.ID, parlay.Lost, db.SlipGraded))

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{GroupID: group.ID, Season: 2025})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 1)
	require.Len(t, ds.Weeks[0].Slips, 1)
	assert.Equal(t, coopSlip.ID, ds.Weeks[0].Slips[0].SlipID)
}
