package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestRecordQueriesIsolateCoOpAndVersus(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	guest := createUser(t, store, "Guest")

	group := createTestGroup(t, store, ada)
	_, err := store.JoinByToken(ctx, sam.ID, group.InviteToken)
	require.NoError(t, err)

	wk2024 := createSeasonWeek(t, store, 2024, 1)
	wk2025 := createSeasonWeek(t, store, 2025, 1)
	wk2026 := createSeasonWeek(t, store, 2026, 1)

	// 2024: Versus only (must NOT appear in Co-Op seasons).
	v2024, err := store.CreateSlipWithOptions(
		ctx, group.ID, wk2024.ID, nil, "V 2024", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, sam.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(ctx, v2024.ID, parlay.Won, db.SlipGraded))

	// 2025: both Co-Op and Versus graded slips.
	coop2025 := createTestSlip(t, store, group, wk2025, "Co-Op 2025", 1, ada, sam)
	require.NoError(t, store.SetSlipGrade(ctx, coop2025.ID, parlay.Lost, db.SlipGraded))

	v2025, err := store.CreateSlipWithOptions(
		ctx, group.ID, wk2025.ID, nil, "V 2025", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, sam.ID, guest.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(ctx, v2025.ID, parlay.Lost, db.SlipGraded))

	// 2026: open Versus slip (appears in VersusSeasonsForGroup, not GradedVersusSeasonsForGroup).
	_, err = store.CreateSlipWithOptions(
		ctx, group.ID, wk2026.ID, nil, "V 2026 Open", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, sam.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	// Legs: guest only appears on the Versus slip so we can verify user isolation.
	coopLeg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: coop2025.ID, UserID: ada.ID, MarketType: "ML", Selection: "Co-Op Chiefs ML", Odds: -110,
	})
	require.NoError(t, err)
	vLegAda, err := store.CreateLeg(ctx, db.Leg{
		SlipID: v2025.ID, UserID: ada.ID, MarketType: "ML", Selection: "Versus Bills ML", Odds: 120,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID: v2025.ID, UserID: guest.ID, MarketType: "ML", Selection: "Versus Lions ML", Odds: 150,
	})
	require.NoError(t, err)

	// Votes on both slips.
	voteAt := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	require.NoError(t, store.SetLegVote(ctx, coopLeg.ID, sam.ID, 1, voteAt))
	require.NoError(t, store.SetLegVote(ctx, vLegAda.ID, sam.ID, -1, voteAt))

	// Wagers on both slips.
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: coop2025.ID, UserID: ada.ID, Stake: 20, Odds: 250})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: v2025.ID, UserID: ada.ID, Stake: 10, Odds: 120})
	require.NoError(t, err)

	// Co-Op season queries exclude Versus-only 2024 and 2026.
	coopSeasons, err := store.SeasonsForGroup(ctx, group.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2025}, coopSeasons)

	coopGradedSeasons, err := store.GradedSeasonsForGroup(ctx, group.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2025}, coopGradedSeasons)

	allCoopSeasons, err := store.Seasons(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int{2025}, allCoopSeasons)

	allGradedCoopSeasons, err := store.GradedSeasons(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int{2025}, allGradedCoopSeasons)

	// Versus season queries return Versus seasons only.
	versusSeasons, err := store.VersusSeasonsForGroup(ctx, group.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2026, 2025, 2024}, versusSeasons)

	versusGradedSeasons, err := store.GradedVersusSeasonsForGroup(ctx, group.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2025, 2024}, versusGradedSeasons)

	// Slips isolated by mode.
	coopSlips, err := store.GradedSlipsForGroupSeason(ctx, group.ID, 2025)
	require.NoError(t, err)
	require.Len(t, coopSlips, 1)
	assert.Equal(t, coop2025.ID, coopSlips[0].Slip.ID)

	versusSlips, err := store.GradedVersusSlipsForGroupPeriod(ctx, group.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	require.Len(t, versusSlips, 1)
	assert.Equal(t, v2025.ID, versusSlips[0].Slip.ID)

	// Legs isolated by mode.
	coopLegs, err := store.GradedLegsForGroupPeriod(ctx, group.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	require.Len(t, coopLegs, 1)
	assert.Equal(t, coopLeg.ID, coopLegs[0].ID)

	versusLegs, err := store.GradedVersusLegsForGroupPeriod(ctx, group.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	require.Len(t, versusLegs, 2)
	assert.Equal(t, vLegAda.ID, versusLegs[0].ID)

	// Votes only include Co-Op legs.
	votes, err := store.VotesForGroupPeriod(ctx, group.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	assert.Equal(t, map[int64]int{coopLeg.ID: 1}, votes)

	// Users isolated by mode (guest only authored on Versus).
	coopUsers, err := store.RecordUsersForGroupSeason(ctx, group.ID, 2025)
	require.NoError(t, err)
	assert.Len(t, coopUsers, 2)

	versusUsers, err := store.VersusRecordUsersForGroupSeason(ctx, group.ID, 2025)
	require.NoError(t, err)
	assert.Len(t, versusUsers, 3)

	// Wagers isolated by mode.
	coopWagers, err := store.WagersForGroupPeriod(ctx, group.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	require.Len(t, coopWagers, 1)
	assert.Equal(t, coop2025.ID, coopWagers[0].SlipID)

	versusWagers, err := store.VersusWagersForGroupPeriod(ctx, group.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	require.Len(t, versusWagers, 1)
	assert.Equal(t, v2025.ID, versusWagers[0].SlipID)
}
