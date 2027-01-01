package db_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestUpsertAndGetWager(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, sam)

	_, found, err := store.WagerForUser(t.Context(), slip.ID, ada.ID)
	require.NoError(t, err)
	assert.False(t, found)

	book := "DraftKings"
	straight := 5.2
	inserted, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID:           slip.ID,
		UserID:           ada.ID,
		Book:             &book,
		Stake:            25,
		Odds:             340,
		BoostPct:         25,
		ProtectionFeePct: 3,
		PriceSource:      db.WagerPriceBook,
		StraightDecimal:  &straight,
		StraightKey:      "draftkings|1:-110|2:+100",
	})
	require.NoError(t, err)
	require.NotNil(t, inserted.Book)
	assert.Equal(t, "DraftKings", *inserted.Book)
	assert.InDelta(t, 3.0, inserted.ProtectionFeePct, 0.001)
	assert.Equal(t, db.WagerPriceBook, inserted.PriceSource)
	require.NotNil(t, inserted.StraightDecimal)
	assert.InDelta(t, 5.2, *inserted.StraightDecimal, 1e-9)
	assert.Equal(t, "draftkings|1:-110|2:+100", inserted.StraightKey)

	got, found, err := store.WagerForUser(t.Context(), slip.ID, ada.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, inserted, got)

	blank := "   "
	updated, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID:           slip.ID,
		UserID:           ada.ID,
		Book:             &blank,
		Stake:            50,
		Odds:             -115,
		BoostPct:         0,
		ProtectionFeePct: 0,
	})
	require.NoError(t, err)
	assert.Nil(t, updated.Book)
	assert.Zero(t, updated.ProtectionFeePct)
	assert.Equal(t, db.WagerPriceLegacy, updated.PriceSource)
	assert.Nil(t, updated.StraightDecimal)
	assert.Empty(t, updated.StraightKey)

	got, found, err = store.WagerForUser(t.Context(), slip.ID, ada.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, updated, got)
}

func TestLatestWagerForUser(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip1 := createTestSlip(t, store, group, week, "Week 9 Early", 2, ada, sam)
	slip2 := createTestSlip(t, store, group, week, "Week 9 Late", 2, ada, sam)

	_, found, err := store.LatestWagerForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.False(t, found)

	dk := "DraftKings"
	fd := "FanDuel"
	_, err = store.UpsertWager(t.Context(), db.Wager{SlipID: slip1.ID, UserID: ada.ID, Book: &dk, Stake: 25, Odds: 300})
	require.NoError(t, err)
	want, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID:   slip2.ID,
		UserID:   ada.ID,
		Book:     &fd,
		Stake:    40,
		Odds:     450,
		BoostPct: 25,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{SlipID: slip2.ID, UserID: sam.ID, Book: &dk, Stake: 10, Odds: 200})
	require.NoError(t, err)

	got, found, err := store.LatestWagerForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, want, got)
}

func TestDeleteWagerAndWagersForSlip(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, sam)

	_, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID: slip.ID, UserID: sam.ID, Stake: 10, Odds: 200,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: slip.ID, UserID: ada.ID, Stake: 20, Odds: 250,
	})
	require.NoError(t, err)

	list, err := store.WagersForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, ada.ID, list[0].UserID)
	assert.Equal(t, sam.ID, list[1].UserID)

	require.NoError(t, store.DeleteWager(t.Context(), slip.ID, ada.ID))
	require.NoError(t, store.DeleteWager(t.Context(), slip.ID, ada.ID))

	list, err = store.WagersForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, sam.ID, list[0].UserID)
}

func TestWagersForSlipsGroupsBySlip(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slipA := createTestSlip(t, store, group, week, "A", 2, ada, sam)
	slipB := createTestSlip(t, store, group, week, "B", 2, ada)

	_, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID: slipA.ID, UserID: ada.ID, Stake: 10, Odds: -110,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: slipA.ID, UserID: sam.ID, Stake: 20, Odds: 120,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: slipB.ID, UserID: ada.ID, Stake: 30, Odds: 250,
	})
	require.NoError(t, err)

	got, err := store.WagersForSlips(t.Context(), []int64{slipA.ID, slipB.ID})
	require.NoError(t, err)
	require.Len(t, got[slipA.ID], 2)
	require.Len(t, got[slipB.ID], 1)
	assert.Equal(t, ada.ID, got[slipA.ID][0].UserID)
	assert.Equal(t, sam.ID, got[slipA.ID][1].UserID)
	assert.Equal(t, 250, got[slipB.ID][0].Odds)

	empty, err := store.WagersForSlips(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestWagersForGroupSeasonIsolatesGroupAndSeason(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	groupA := createTestGroup(t, store, ada)
	groupB := createTestGroup(t, store, ada)

	week2026, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)
	week2025, err := store.UpsertWeek(t.Context(), 2025, 2, 9)
	require.NoError(t, err)

	slipA2026 := createTestSlip(t, store, groupA, week2026, "A 2026", 2, ada)
	slipA2025 := createTestSlip(t, store, groupA, week2025, "A 2025", 2, ada)
	slipB2026 := createTestSlip(t, store, groupB, week2026, "B 2026", 2, ada)

	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: slipA2026.ID, UserID: ada.ID, Stake: 15, Odds: 300, ProtectionFeePct: 3,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{SlipID: slipA2025.ID, UserID: ada.ID, Stake: 25, Odds: 300})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{SlipID: slipB2026.ID, UserID: ada.ID, Stake: 35, Odds: 300})
	require.NoError(t, err)

	got, err := store.WagersForGroupPeriod(t.Context(), groupA.ID, db.Period{Season: 2026})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, slipA2026.ID, got[0].SlipID)
	assert.InDelta(t, float64(15), got[0].Stake, 0.001)
	assert.InDelta(t, 3.0, got[0].ProtectionFeePct, 0.001)
}
