package db_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestMigration0046Bankroll(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0046" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 45")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color) VALUES (1, 'Ada', 'sky');
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026201, 2026, 2, 1);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026201, 'Week 1');
		INSERT INTO wagers (slip_id, user_id, book, stake, odds, boost_pct)
			VALUES (10, 1, 'FanDuel', 20, 400, 0);
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	for _, table := range []string{"bankroll_settings", "bankroll_entries"} {
		var count int
		require.NoError(t, database.QueryRowContext(t.Context(),
			"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count))
		assert.Equal(t, 1, count, table)
	}

	var createdAt, updatedAt string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT created_at, updated_at FROM wagers WHERE slip_id = 10 AND user_id = 1").
		Scan(&createdAt, &updatedAt))
	assert.Empty(t, createdAt, "pre-0046 wagers keep empty timestamps")
	assert.Empty(t, updatedAt)

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	edited, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID: 10, UserID: 1, Stake: 30, Odds: 400,
	})
	require.NoError(t, err)
	assert.True(t, edited.CreatedAt.IsZero(), "editing an old wager keeps it pre-tracking")
	assert.False(t, edited.UpdatedAt.IsZero())
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT created_at, updated_at FROM wagers WHERE slip_id = 10 AND user_id = 1").
		Scan(&createdAt, &updatedAt))
	assert.Empty(t, createdAt)
	assert.NotEmpty(t, updatedAt)
}

func TestBankrollSettingsCRUD(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")

	_, found, err := store.BankrollSettingsForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	assert.False(t, found)

	tracked := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	updated := time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)
	saved, err := store.UpsertBankrollSettings(t.Context(), db.BankrollSettings{
		UserID:       ada.ID,
		TrackedSince: tracked,
		UpdatedAt:    updated,
	})
	require.NoError(t, err)
	assert.Equal(t, db.DefaultSizingMode, saved.SizingMode)
	assert.InDelta(t, db.DefaultBaseUnitPct, saved.BaseUnitPct, 0.001)
	assert.Equal(t, db.DefaultHorizonPeriod, saved.HorizonPeriod)
	assert.Equal(t, db.DefaultBetsPerWeek, saved.BetsPerWeek)
	assert.Equal(t, db.DefaultLimitPeriod, saved.LimitPeriod)
	assert.Equal(t, db.DefaultLimitKind, saved.LimitKind)
	assert.Nil(t, saved.LimitAmount)
	assert.True(t, tracked.Equal(saved.TrackedSince))
	assert.True(t, updated.Equal(saved.UpdatedAt))

	limit := 75.0
	later := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	resetTracked := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	saved, err = store.UpsertBankrollSettings(t.Context(), db.BankrollSettings{
		UserID:        ada.ID,
		SizingMode:    db.SizingModeHorizon,
		BaseUnitPct:   10,
		HorizonPeriod: db.HorizonPeriodSeason,
		BetsPerWeek:   4,
		LimitPeriod:   db.LimitPeriodWeek,
		LimitKind:     db.LimitKindLoss,
		LimitAmount:   &limit,
		TrackedSince:  resetTracked,
		UpdatedAt:     later,
	})
	require.NoError(t, err)
	assert.Equal(t, db.SizingModeHorizon, saved.SizingMode)
	assert.InDelta(t, 10.0, saved.BaseUnitPct, 0.001)
	assert.Equal(t, db.HorizonPeriodSeason, saved.HorizonPeriod)
	assert.Equal(t, 4, saved.BetsPerWeek)
	assert.Equal(t, db.LimitPeriodWeek, saved.LimitPeriod)
	assert.Equal(t, db.LimitKindLoss, saved.LimitKind)
	require.NotNil(t, saved.LimitAmount)
	assert.InDelta(t, 75.0, *saved.LimitAmount, 0.001)
	assert.True(t, tracked.Equal(saved.TrackedSince), "tracked_since is set once and preserved")
	assert.True(t, later.Equal(saved.UpdatedAt))

	saved, err = store.UpsertBankrollSettings(t.Context(), db.BankrollSettings{
		UserID:      ada.ID,
		LimitPeriod: db.LimitPeriodNone,
		UpdatedAt:   later.Add(time.Hour),
	})
	require.NoError(t, err)
	assert.Nil(t, saved.LimitAmount)
	assert.True(t, tracked.Equal(saved.TrackedSince))

	_, found, err = store.BankrollSettingsForUser(t.Context(), sam.ID)
	require.NoError(t, err)
	assert.False(t, found, "settings are isolated per user")

	zero := 0.0
	invalid := []db.BankrollSettings{
		{UserID: ada.ID, SizingMode: "martingale"},
		{UserID: ada.ID, BaseUnitPct: 30},
		{UserID: ada.ID, HorizonPeriod: "year"},
		{UserID: ada.ID, BetsPerWeek: 21},
		{UserID: ada.ID, LimitPeriod: db.LimitPeriodMonth},
		{UserID: ada.ID, LimitPeriod: db.LimitPeriodWeek, LimitAmount: &zero},
		{UserID: ada.ID, LimitKind: "profit"},
	}
	for _, settings := range invalid {
		_, err := store.UpsertBankrollSettings(t.Context(), settings)
		require.ErrorIs(t, err, db.ErrBankrollSettingsInvalid)
	}
}

func TestBankrollEntriesCRUDAndOwnership(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")

	firstAt := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	deposit, err := store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
		UserID:    ada.ID,
		Kind:      db.BankrollEntryDeposit,
		Amount:    200,
		Note:      "  Opening balance  ",
		CreatedAt: firstAt,
	})
	require.NoError(t, err)
	assert.Positive(t, deposit.ID)
	assert.Equal(t, "Opening balance", deposit.Note)
	assert.True(t, firstAt.Equal(deposit.CreatedAt))

	settings, found, err := store.BankrollSettingsForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	require.True(t, found, "the first entry creates settings")
	assert.True(t, firstAt.Equal(settings.TrackedSince))

	secondAt := firstAt.Add(time.Hour)
	withdrawal, err := store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
		UserID:    ada.ID,
		Kind:      db.BankrollEntryWithdrawal,
		Amount:    -50,
		CreatedAt: secondAt,
	})
	require.NoError(t, err)
	require.NotNil(t, withdrawal)
	thirdAt := firstAt.Add(2 * time.Hour)
	adjustment, err := store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
		UserID:    ada.ID,
		Kind:      db.BankrollEntryAdjustment,
		Amount:    12.5,
		Note:      "Set balance",
		CreatedAt: thirdAt,
	})
	require.NoError(t, err)

	settings, found, err = store.BankrollSettingsForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.True(t, firstAt.Equal(settings.TrackedSince), "later entries do not move tracked_since")

	entries, err := store.BankrollEntriesForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	require.Len(t, entries, 3)
	assert.Equal(t, adjustment.ID, entries[0].ID, "newest first")
	assert.Equal(t, withdrawal.ID, entries[1].ID)
	assert.Equal(t, deposit.ID, entries[2].ID)

	samEntries, err := store.BankrollEntriesForUser(t.Context(), sam.ID)
	require.NoError(t, err)
	assert.Empty(t, samEntries)

	edited, err := store.UpdateBankrollEntry(t.Context(), db.BankrollEntry{
		ID:     deposit.ID,
		UserID: ada.ID,
		Kind:   db.BankrollEntryDeposit,
		Amount: 250,
		Note:   "Corrected opening",
	})
	require.NoError(t, err)
	assert.InDelta(t, 250.0, edited.Amount, 0.001)
	assert.Equal(t, "Corrected opening", edited.Note)
	assert.True(t, firstAt.Equal(edited.CreatedAt), "editing leaves created_at fixed")

	_, err = store.UpdateBankrollEntry(t.Context(), db.BankrollEntry{
		ID: deposit.ID, UserID: sam.ID, Kind: db.BankrollEntryDeposit, Amount: 1,
	})
	require.ErrorIs(t, err, db.ErrBankrollEntryNotFound)
	stillThere, err := store.BankrollEntryByID(t.Context(), ada.ID, deposit.ID)
	require.NoError(t, err)
	assert.InDelta(t, 250.0, stillThere.Amount, 0.001)

	_, err = store.BankrollEntryByID(t.Context(), sam.ID, deposit.ID)
	require.ErrorIs(t, err, db.ErrBankrollEntryNotFound)
	require.ErrorIs(t, store.DeleteBankrollEntry(t.Context(), sam.ID, deposit.ID), db.ErrBankrollEntryNotFound)
	require.NoError(t, store.DeleteBankrollEntry(t.Context(), ada.ID, deposit.ID))
	require.ErrorIs(t, store.DeleteBankrollEntry(t.Context(), ada.ID, deposit.ID), db.ErrBankrollEntryNotFound)

	invalid := []db.BankrollEntry{
		{UserID: ada.ID, Kind: "bonus", Amount: 10},
		{UserID: ada.ID, Kind: db.BankrollEntryDeposit, Amount: 0},
		{UserID: ada.ID, Kind: db.BankrollEntryDeposit, Amount: -10},
		{UserID: ada.ID, Kind: db.BankrollEntryWithdrawal, Amount: 10},
		{UserID: ada.ID, Kind: db.BankrollEntryAdjustment, Amount: 0},
	}
	for _, entry := range invalid {
		_, err := store.CreateBankrollEntry(t.Context(), entry)
		require.ErrorIs(t, err, db.ErrBankrollEntryInvalid)
	}
	_, err = store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
		UserID: ada.ID,
		Kind:   db.BankrollEntryDeposit,
		Amount: 10,
		Note:   strings.Repeat("a", 121),
	})
	require.ErrorIs(t, err, db.ErrBankrollEntryNoteTooLong)

	exactNote, err := store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
		UserID: ada.ID, Kind: db.BankrollEntryDeposit, Amount: 10,
		Note: strings.Repeat("é", 120),
	})
	require.NoError(t, err)
	assert.Len(t, []rune(exactNote.Note), 120)
}

func TestUpsertWagerPreservesCreatedAt(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, sam)

	inserted, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID: slip.ID, UserID: ada.ID, Stake: 10, Odds: 200,
	})
	require.NoError(t, err)
	assert.False(t, inserted.CreatedAt.IsZero())
	assert.False(t, inserted.UpdatedAt.IsZero())

	old := "2026-01-01T00:00:00Z"
	_, err = database.ExecContext(t.Context(),
		"UPDATE wagers SET created_at = ?, updated_at = ? WHERE slip_id = ? AND user_id = ?",
		old, old, slip.ID, ada.ID)
	require.NoError(t, err)

	edited, err := store.UpsertWager(t.Context(), db.Wager{
		SlipID: slip.ID, UserID: ada.ID, Stake: 25, Odds: 250,
	})
	require.NoError(t, err)
	assert.Equal(t, old, edited.CreatedAt.UTC().Format(time.RFC3339))
	assert.NotEqual(t, old, edited.UpdatedAt.UTC().Format(time.RFC3339))

	got, found, err := store.WagerForUser(t.Context(), slip.ID, ada.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, edited, got)

	var rawCreated, rawUpdated string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT created_at, updated_at FROM wagers WHERE slip_id = ? AND user_id = ?",
		slip.ID, ada.ID).Scan(&rawCreated, &rawUpdated))
	assert.Equal(t, old, rawCreated)
	assert.Equal(t, edited.UpdatedAt.UTC().Format(time.RFC3339), rawUpdated)

	latest, found, err := store.LatestWagerForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, edited, latest)

	listed, err := store.WagersForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, edited, listed[0])

	grouped, err := store.WagersForGroupPeriod(t.Context(), group.ID, db.Period{Season: 2026})
	require.NoError(t, err)
	require.Len(t, grouped, 1)
	assert.Equal(t, edited, grouped[0])
}

func TestUserWagersForBankrollAcrossGroupsAndVersusLegs(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	sam := createUser(t, store, "Sam")
	ben := createUser(t, store, "Ben")

	groupA := createTestGroup(t, store, ada)
	_, err := store.JoinByToken(t.Context(), sam.ID, groupA.InviteToken)
	require.NoError(t, err)
	groupB := createTestGroup(t, store, ben)
	_, err = store.JoinByToken(t.Context(), ada.ID, groupB.InviteToken)
	require.NoError(t, err)

	wk2025, err := store.UpsertWeek(t.Context(), 2025, 2, 9)
	require.NoError(t, err)
	wk2026, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	coopGraded := createTestSlip(t, store, groupA, wk2025, "2025 Co-Op", 2, ada, sam)
	require.NoError(t, store.SetSlipGrade(t.Context(), coopGraded.ID, parlay.Won, db.SlipGraded))

	versus, err := store.CreateSlipWithOptions(t.Context(),
		groupA.ID, wk2026.ID, nil, "2026 Versus", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, sam.ID}, db.SlipCreateOptions{Mode: db.SlipModeVersus})
	require.NoError(t, err)

	adaLeg1, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: versus.ID, UserID: ada.ID, MarketType: "ML", Selection: "Bills ML", Odds: -110,
	})
	require.NoError(t, err)
	adaLeg2, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: versus.ID, UserID: ada.ID, MarketType: "TOTAL", Selection: "Over 44.5", Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(t.Context(), adaLeg1.ID, parlay.Won, "auto"))
	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: versus.ID, UserID: sam.ID, MarketType: "ML", Selection: "Dolphins ML", Odds: 120,
	})
	require.NoError(t, err)

	coopGroupB := createTestSlip(t, store, groupB, wk2026, "2026 Group B", 2, ada, ben)

	draft := createTestSlip(t, store, groupA, wk2026, "Draft", 2, ada)
	require.NoError(t, store.SetSlipStatus(t.Context(), draft.ID, db.SlipDraft))

	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: coopGraded.ID, UserID: ada.ID, Stake: 20, Odds: 200, ProtectionFeePct: 3,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: coopGraded.ID, UserID: sam.ID, Stake: 99, Odds: 300,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: versus.ID, UserID: ada.ID, Stake: 10, Odds: 300, BoostPct: 25,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: versus.ID, UserID: sam.ID, Stake: 55, Odds: 300,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: coopGroupB.ID, UserID: ada.ID, Stake: 30, Odds: -110,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(t.Context(), db.Wager{
		SlipID: draft.ID, UserID: ada.ID, Stake: 5, Odds: -110,
	})
	require.NoError(t, err)

	got, err := store.UserWagersForBankroll(t.Context(), ada.ID)
	require.NoError(t, err)
	require.Len(t, got, 3, "drafts and other users' wagers are excluded")

	bySlip := make(map[int64]db.BankrollWager, len(got))
	for _, wager := range got {
		assert.Equal(t, ada.ID, wager.UserID)
		bySlip[wager.SlipID] = wager
	}

	gradedWager := bySlip[coopGraded.ID]
	assert.Equal(t, db.SlipModeCoOp, gradedWager.Mode)
	assert.Equal(t, db.SlipGraded, gradedWager.Status)
	assert.Equal(t, parlay.Won, gradedWager.Result)
	assert.Equal(t, 2025, gradedWager.Season)
	assert.InDelta(t, 3.0, gradedWager.ProtectionFeePct, 0.001)
	assert.Nil(t, gradedWager.OwnLegs, "Co-Op slips do not attach own legs")

	versusWager := bySlip[versus.ID]
	assert.Equal(t, db.SlipModeVersus, versusWager.Mode)
	assert.Equal(t, db.SlipOpen, versusWager.Status)
	assert.Equal(t, parlay.Pending, versusWager.Result)
	assert.Equal(t, 2026, versusWager.Season)
	require.Len(t, versusWager.OwnLegs, 2, "only the user's own Versus legs come back")
	assert.Equal(t, adaLeg1.ID, versusWager.OwnLegs[0].ID)
	assert.Equal(t, adaLeg2.ID, versusWager.OwnLegs[1].ID)
	assert.Equal(t, parlay.Won, versusWager.OwnLegs[0].Result)
	assert.Equal(t, parlay.Pending, versusWager.OwnLegs[1].Result)

	groupBWager := bySlip[coopGroupB.ID]
	assert.Equal(t, db.SlipModeCoOp, groupBWager.Mode)
	assert.InDelta(t, 30.0, groupBWager.Stake, 0.001)

	samWagers, err := store.UserWagersForBankroll(t.Context(), sam.ID)
	require.NoError(t, err)
	require.Len(t, samWagers, 2)
	for _, wager := range samWagers {
		assert.Equal(t, sam.ID, wager.UserID)
	}
}

func TestBankrollEntryTimestampDefaultsToNow(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	before := time.Now().UTC().Add(-2 * time.Second)
	entry, err := store.CreateBankrollEntry(t.Context(), db.BankrollEntry{
		UserID: ada.ID, Kind: db.BankrollEntryDeposit, Amount: 25,
	})
	require.NoError(t, err)
	assert.False(t, entry.CreatedAt.Before(before))
	settings, found, err := store.BankrollSettingsForUser(t.Context(), ada.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.True(t, settings.TrackedSince.Equal(entry.CreatedAt))
}
