package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestRecordSeasonQueriesIsolateGroupAndStatus(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	ben := createUser(t, store, "Ben")

	groupA := createTestGroup(t, store, ada)
	_, err := store.JoinByToken(t.Context(), sam.ID, groupA.InviteToken)
	require.NoError(t, err)
	groupB := createTestGroup(t, store, ben)

	wk2024 := createSeasonWeek(t, store, 2024, 10)
	wk2025 := createSeasonWeek(t, store, 2025, 1)
	wk2025W2 := createSeasonWeek(t, store, 2025, 2)
	wk2026 := createSeasonWeek(t, store, 2026, 1)

	// Group A: 2024 graded, 2025 graded (two weeks), 2026 open only.
	slip2024 := createTestSlip(t, store, groupA, wk2024, "2024 W10", 2, ada, sam)
	require.NoError(t, store.SetSlipGrade(t.Context(), slip2024.ID, parlay.Won, db.SlipGraded))

	slip2025W2 := createTestSlip(t, store, groupA, wk2025W2, "2025 W2", 2, ada, sam)
	require.NoError(t, store.SetSlipGrade(t.Context(), slip2025W2.ID, parlay.Lost, db.SlipGraded))

	slip2025W1 := createTestSlip(t, store, groupA, wk2025, "2025 W1", 2, ada, sam)
	require.NoError(t, store.SetSlipGrade(t.Context(), slip2025W1.ID, parlay.Push, db.SlipGraded))

	slip2025Open := createTestSlip(t, store, groupA, wk2025, "2025 W1 Open", 2, ada)
	require.NoError(t, store.SetSlipStatus(t.Context(), slip2025Open.ID, db.SlipLocked))

	_ = createTestSlip(t, store, groupA, wk2026, "2026 W1 Open", 2, ada)

	// Group B: 2026 graded (must not leak into Group A).
	slipB2026 := createTestSlip(t, store, groupB, wk2026, "B 2026", 2, ben)
	require.NoError(t, store.SetSlipGrade(t.Context(), slipB2026.ID, parlay.Won, db.SlipGraded))

	// Add legs across slips.
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip2025W1.ID, UserID: ada.ID, MarketType: "ML", Selection: "Chiefs ML", Odds: -120,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip2025W2.ID, UserID: sam.ID, MarketType: "SPREAD", Selection: "Bills -3.5", Odds: -110,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip2025Open.ID, UserID: ada.ID, MarketType: "TOTAL", Selection: "Over 45.5", Odds: -110,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slipB2026.ID, UserID: ben.ID, MarketType: "ML", Selection: "Lions ML", Odds: -150,
	})
	require.NoError(t, err)

	seasons, err := store.SeasonsForGroup(t.Context(), groupA.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2026, 2025, 2024}, seasons)

	allSeasons, err := store.Seasons(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []int{2026, 2025, 2024}, allSeasons)

	gradedSeasons, err := store.GradedSeasonsForGroup(t.Context(), groupA.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2025, 2024}, gradedSeasons)

	allGradedSeasons, err := store.GradedSeasons(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []int{2026, 2025, 2024}, allGradedSeasons)

	gradedSlips, err := store.GradedSlipsForGroupSeason(t.Context(), groupA.ID, 2025)
	require.NoError(t, err)
	require.Len(t, gradedSlips, 2)
	// Week 1 must sort before Week 2 even though Week 2 was created first.
	assert.Equal(t, slip2025W1.ID, gradedSlips[0].Slip.ID)
	assert.Equal(t, 1, gradedSlips[0].Week.WeekNum)
	assert.Equal(t, slip2025W2.ID, gradedSlips[1].Slip.ID)
	assert.Equal(t, 2, gradedSlips[1].Week.WeekNum)

	gradedLegs, err := store.GradedLegsForGroupPeriod(t.Context(), groupA.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	require.Len(t, gradedLegs, 2)
	assert.Equal(t, slip2025W2.ID, gradedLegs[0].SlipID)
	assert.Equal(t, slip2025W1.ID, gradedLegs[1].SlipID)

	// Sam leaves group A, but still authored a leg on a 2025 graded slip.
	_, err = store.JoinByToken(t.Context(), sam.ID, groupB.InviteToken)
	require.NoError(t, err)
	require.NoError(t, store.Leave(t.Context(), groupA.ID, sam.ID))

	recordUsers, err := store.RecordUsersForGroupSeason(t.Context(), groupA.ID, 2025)
	require.NoError(t, err)
	require.Len(t, recordUsers, 2)
	assert.Equal(t, []int64{ada.ID, sam.ID}, []int64{recordUsers[0].ID, recordUsers[1].ID})
}

func createSeasonWeek(t *testing.T, store *db.Store, season, weekNum int) db.Week {
	t.Helper()
	week, err := store.UpsertWeek(t.Context(), season, 2, weekNum)
	require.NoError(t, err)
	return week
}

func TestVotesForGroupSeasonScopesAndSums(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	ben := createUser(t, store, "Ben")

	groupA := createTestGroup(t, store, ada)
	_, err := store.JoinByToken(t.Context(), sam.ID, groupA.InviteToken)
	require.NoError(t, err)
	groupB := createTestGroup(t, store, ben)

	wk2024 := createSeasonWeek(t, store, 2024, 1)
	wk2025 := createSeasonWeek(t, store, 2025, 1)

	slip2025Graded := createTestSlip(t, store, groupA, wk2025, "2025 W1", 2, ada, sam)
	require.NoError(t, store.SetSlipGrade(t.Context(), slip2025Graded.ID, parlay.Won, db.SlipGraded))

	slip2025Locked := createTestSlip(t, store, groupA, wk2025, "2025 W1 Locked", 2, ada, sam)
	require.NoError(t, store.SetSlipStatus(t.Context(), slip2025Locked.ID, db.SlipLocked))

	slip2024Graded := createTestSlip(t, store, groupA, wk2024, "2024 W1", 2, ada, sam)
	require.NoError(t, store.SetSlipGrade(t.Context(), slip2024Graded.ID, parlay.Lost, db.SlipGraded))

	slipB2025Graded := createTestSlip(t, store, groupB, wk2025, "B 2025 W1", 2, ben)
	require.NoError(t, store.SetSlipGrade(t.Context(), slipB2025Graded.ID, parlay.Won, db.SlipGraded))

	legUp, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip2025Graded.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML", Odds: -120,
	})
	require.NoError(t, err)
	legDown, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip2025Graded.ID, UserID: sam.ID, MarketType: "SPREAD", Selection: "KC -3.5", Odds: -110,
	})
	require.NoError(t, err)
	legLocked, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip2025Locked.ID, UserID: ada.ID, MarketType: "ML", Selection: "DET ML", Odds: -130,
	})
	require.NoError(t, err)
	leg2024, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip2024Graded.ID, UserID: ada.ID, MarketType: "ML", Selection: "BAL ML", Odds: -140,
	})
	require.NoError(t, err)
	legGroupB, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slipB2025Graded.ID, UserID: ben.ID, MarketType: "ML", Selection: "SF ML", Odds: -150,
	})
	require.NoError(t, err)

	at := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	// legUp: +1 + 1 = +2
	require.NoError(t, store.SetLegVote(t.Context(), legUp.ID, ada.ID, 1, at))
	require.NoError(t, store.SetLegVote(t.Context(), legUp.ID, sam.ID, 1, at))
	// legDown: +1 - 1 - 1 = -1
	require.NoError(t, store.SetLegVote(t.Context(), legDown.ID, ada.ID, 1, at))
	require.NoError(t, store.SetLegVote(t.Context(), legDown.ID, sam.ID, -1, at))
	require.NoError(t, store.SetLegVote(t.Context(), legDown.ID, ben.ID, -1, at))
	// Out-of-scope votes (non-graded slip, prior season, other group)
	require.NoError(t, store.SetLegVote(t.Context(), legLocked.ID, sam.ID, 1, at))
	require.NoError(t, store.SetLegVote(t.Context(), leg2024.ID, sam.ID, 1, at))
	require.NoError(t, store.SetLegVote(t.Context(), legGroupB.ID, ben.ID, 1, at))

	votes, err := store.VotesForGroupPeriod(t.Context(), groupA.ID, db.Period{Season: 2025})
	require.NoError(t, err)
	assert.Equal(t, map[int64]int{
		legUp.ID:   2,
		legDown.ID: -1,
	}, votes)

	emptyVotes, err := store.VotesForGroupPeriod(t.Context(), groupA.ID, db.Period{Season: 2026})
	require.NoError(t, err)
	assert.Empty(t, emptyVotes)
}

func TestSettledWeeksForGroupScopesModesPickEmAndOrder(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	ben := createUser(t, store, "Ben")

	groupA := createTestGroup(t, store, ada)
	groupB := createTestGroup(t, store, ben)

	emptyGroup := createTestGroup(t, store, ada)
	none, err := store.SettledWeeksForGroup(ctx, emptyGroup.ID)
	require.NoError(t, err)
	assert.NotNil(t, none)
	assert.Empty(t, none)

	wk2025CoOp := createSeasonWeek(t, store, 2025, 2)
	wk2025Versus := createSeasonWeek(t, store, 2025, 5)
	wk2025PickEm := createSeasonWeek(t, store, 2025, 6)
	wk2025Open := createSeasonWeek(t, store, 2025, 7)
	wk2025PendingPick := createSeasonWeek(t, store, 2025, 8)
	wk2026OtherGroup := createSeasonWeek(t, store, 2026, 1)

	// Co-Op graded slip (plus a second settled slip in the same week to confirm dedup).
	coop := createTestSlip(t, store, groupA, wk2025CoOp, "Co-Op W2", 1, ada)
	require.NoError(t, store.SetSlipGrade(ctx, coop.ID, parlay.Won, db.SlipGraded))
	coop2 := createTestSlip(t, store, groupA, wk2025CoOp, "Co-Op W2 #2", 1, ada)
	require.NoError(t, store.SetSlipGrade(ctx, coop2.ID, parlay.Lost, db.SlipGraded))

	// Versus graded slip only.
	versus, err := store.CreateSlipWithOptions(
		ctx, groupA.ID, wk2025Versus.ID, nil, "Versus W5", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(ctx, versus.ID, parlay.Won, db.SlipGraded))

	// Decided Pick-Em pick only.
	gamePickEm := createTestGame(t, database, wk2025PickEm, "401779001")
	now := time.Date(2025, 10, 12, 18, 0, 0, 0, time.UTC)
	pickDecided, err := store.UpsertPickEmPick(ctx, groupA.ID, wk2025PickEm.ID, gamePickEm, ada.ID, "BUF", now)
	require.NoError(t, err)
	_, err = store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
		{ID: pickDecided.ID, Result: parlay.Won},
	})
	require.NoError(t, err)

	// Unsettled week with locked slip only.
	locked := createTestSlip(t, store, groupA, wk2025Open, "Locked W7", 1, ada)
	require.NoError(t, store.SetSlipStatus(ctx, locked.ID, db.SlipLocked))

	// Unsettled week with PENDING Pick-Em pick only.
	gamePending := createTestGame(t, database, wk2025PendingPick, "401779002")
	_, err = store.UpsertPickEmPick(ctx, groupA.ID, wk2025PendingPick.ID, gamePending, ada.ID, "KC", now)
	require.NoError(t, err)

	// Other group settled slip and decided Pick-Em pick must never leak into groupA.
	otherSlip := createTestSlip(t, store, groupB, wk2026OtherGroup, "Other W1", 1, ben)
	require.NoError(t, store.SetSlipGrade(ctx, otherSlip.ID, parlay.Won, db.SlipGraded))
	gameOther := createTestGame(t, database, wk2026OtherGroup, "401779003")
	pickOther, err := store.UpsertPickEmPick(ctx, groupB.ID, wk2026OtherGroup.ID, gameOther, ben.ID, "DET", now)
	require.NoError(t, err)
	_, err = store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
		{ID: pickOther.ID, Result: parlay.Lost},
	})
	require.NoError(t, err)

	weeksA, err := store.SettledWeeksForGroup(ctx, groupA.ID)
	require.NoError(t, err)
	assert.Equal(t, []db.Week{wk2025PickEm, wk2025Versus, wk2025CoOp}, weeksA)

	weeksB, err := store.SettledWeeksForGroup(ctx, groupB.ID)
	require.NoError(t, err)
	assert.Equal(t, []db.Week{wk2026OtherGroup}, weeksB)
}
