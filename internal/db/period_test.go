package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestRecordPeriodQueriesIncludeBothSeasonsForAllTime(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, database := openTestStore(t)

	ada := createUser(t, store, "Ada")
	guest := createUser(t, store, "Guest")
	ben := createUser(t, store, "Ben")
	groupA := createTestGroup(t, store, ada)
	groupB := createTestGroup(t, store, ben)

	wk25 := createSeasonWeek(t, store, 2025, 1)
	wk26 := createSeasonWeek(t, store, 2026, 1)

	// Co-Op: one graded slip per season; Guest authors only the 2025 leg.
	coop25 := createTestSlip(t, store, groupA, wk25, "Co-Op 2025", 2, ada)
	require.NoError(t, store.SetSlipGrade(ctx, coop25.ID, parlay.Won, db.SlipGraded))
	coop26 := createTestSlip(t, store, groupA, wk26, "Co-Op 2026", 2, ada)
	require.NoError(t, store.SetSlipGrade(ctx, coop26.ID, parlay.Lost, db.SlipGraded))
	leg25, err := store.CreateLeg(ctx, db.Leg{
		SlipID: coop25.ID, UserID: guest.ID, MarketType: "ML", Selection: "BUF ML", Odds: -110,
	})
	require.NoError(t, err)
	leg26, err := store.CreateLeg(ctx, db.Leg{
		SlipID: coop26.ID, UserID: ada.ID, MarketType: "ML", Selection: "KC ML", Odds: 120,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegVote(ctx, leg25.ID, ada.ID, 1, time.Now()))
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: coop25.ID, UserID: ada.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: coop26.ID, UserID: ada.ID, Stake: 20, Odds: 100})
	require.NoError(t, err)

	// Versus: one graded slip per season.
	versus25, err := store.CreateSlipWithOptions(
		ctx, groupA.ID, wk25.ID, nil, "Versus 2025", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, guest.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(ctx, versus25.ID, parlay.Won, db.SlipGraded))
	versus26, err := store.CreateSlipWithOptions(
		ctx, groupA.ID, wk26.ID, nil, "Versus 2026", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(ctx, versus26.ID, parlay.Lost, db.SlipGraded))
	vLeg25, err := store.CreateLeg(ctx, db.Leg{
		SlipID: versus25.ID, UserID: guest.ID, MarketType: "ML", Selection: "BUF ML", Odds: 100,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID: versus26.ID, UserID: ada.ID, MarketType: "ML", Selection: "KC ML", Odds: 100,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: versus25.ID, UserID: ada.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: versus26.ID, UserID: ada.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)

	// Pick-Em: one graded pick per season for Ada and Guest.
	g25 := createTestGame(t, database, wk25, "period-g25")
	g26 := createTestGame(t, database, wk26, "period-g26")
	_, err = store.UpsertPickEmPick(ctx, groupA.ID, wk25.ID, g25, guest.ID, "BUF", time.Now())
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, groupA.ID, wk25.ID, g25, ada.ID, "KC", time.Now())
	require.NoError(t, err)
	p26, err := store.UpsertPickEmPick(ctx, groupA.ID, wk26.ID, g26, ada.ID, "BUF", time.Now())
	require.NoError(t, err)

	// Another group's 2025 slip must never leak into all-time queries.
	other := createTestSlip(t, store, groupB, wk25, "Other Group", 1, ben)
	require.NoError(t, store.SetSlipGrade(ctx, other.ID, parlay.Won, db.SlipGraded))

	all := db.Period{}
	season2025 := db.Period{Season: 2025}
	season2026 := db.Period{Season: 2026}

	slipsAll, err := store.GradedSlipsForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	require.Len(t, slipsAll, 2)
	assert.Equal(t, coop25.ID, slipsAll[0].Slip.ID)
	assert.Equal(t, coop26.ID, slipsAll[1].Slip.ID)
	slips25, err := store.GradedSlipsForGroupPeriod(ctx, groupA.ID, season2025)
	require.NoError(t, err)
	require.Len(t, slips25, 1)
	assert.Equal(t, coop25.ID, slips25[0].Slip.ID)
	slips26, err := store.GradedSlipsForGroupPeriod(ctx, groupA.ID, season2026)
	require.NoError(t, err)
	require.Len(t, slips26, 1)
	assert.Equal(t, coop26.ID, slips26[0].Slip.ID)

	legsAll, err := store.GradedLegsForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	require.Len(t, legsAll, 2)
	legs26, err := store.GradedLegsForGroupPeriod(ctx, groupA.ID, season2026)
	require.NoError(t, err)
	require.Len(t, legs26, 1)
	assert.Equal(t, leg26.ID, legs26[0].ID)
	_ = leg25

	votesAll, err := store.VotesForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Equal(t, map[int64]int{leg25.ID: 1}, votesAll)
	votes26, err := store.VotesForGroupPeriod(ctx, groupA.ID, season2026)
	require.NoError(t, err)
	assert.Empty(t, votes26)

	usersAll, err := store.RecordUsersForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, guest.ID}, userIDs(usersAll))
	users25, err := store.RecordUsersForGroupPeriod(ctx, groupA.ID, season2025)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, guest.ID}, userIDs(users25))
	users26, err := store.RecordUsersForGroupPeriod(ctx, groupA.ID, season2026)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID}, userIDs(users26))

	wagersAll, err := store.WagersForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Len(t, wagersAll, 2)
	wagers25, err := store.WagersForGroupPeriod(ctx, groupA.ID, season2025)
	require.NoError(t, err)
	assert.Len(t, wagers25, 1)
	assert.Equal(t, coop25.ID, wagers25[0].SlipID)

	// Versus queries.
	vSlipsAll, err := store.GradedVersusSlipsForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Len(t, vSlipsAll, 2)
	vSlips25, err := store.GradedVersusSlipsForGroupPeriod(ctx, groupA.ID, season2025)
	require.NoError(t, err)
	require.Len(t, vSlips25, 1)
	assert.Equal(t, versus25.ID, vSlips25[0].Slip.ID)
	vLegsAll, err := store.GradedVersusLegsForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Len(t, vLegsAll, 2)
	vLegs25, err := store.GradedVersusLegsForGroupPeriod(ctx, groupA.ID, season2025)
	require.NoError(t, err)
	require.Len(t, vLegs25, 1)
	assert.Equal(t, vLeg25.ID, vLegs25[0].ID)
	vUsersAll, err := store.VersusRecordUsersForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, guest.ID}, userIDs(vUsersAll))
	vWagersAll, err := store.VersusWagersForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Len(t, vWagersAll, 2)
	vWagers26, err := store.VersusWagersForGroupPeriod(ctx, groupA.ID, season2026)
	require.NoError(t, err)
	require.Len(t, vWagers26, 1)
	assert.Equal(t, versus26.ID, vWagers26[0].SlipID)

	// Pick-Em queries.
	picksAll, err := store.PickEmPicksForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	require.Len(t, picksAll, 3)
	assert.Equal(t, 2025, picksAll[0].Week.Season)
	assert.Equal(t, 2025, picksAll[1].Week.Season)
	assert.Equal(t, 2026, picksAll[2].Week.Season)
	picks26, err := store.PickEmPicksForGroupPeriod(ctx, groupA.ID, season2026)
	require.NoError(t, err)
	require.Len(t, picks26, 1)
	assert.Equal(t, p26.ID, picks26[0].Pick.ID)
	pUsersAll, err := store.PickEmUsersForGroupPeriod(ctx, groupA.ID, all)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, guest.ID}, userIDs(pUsersAll))
	pUsers25, err := store.PickEmUsersForGroupPeriod(ctx, groupA.ID, season2025)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID, guest.ID}, userIDs(pUsers25))
	pUsers26, err := store.PickEmUsersForGroupPeriod(ctx, groupA.ID, season2026)
	require.NoError(t, err)
	assert.Equal(t, []int64{ada.ID}, userIDs(pUsers26))
}

func userIDs(users []db.User) []int64 {
	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	return ids
}
