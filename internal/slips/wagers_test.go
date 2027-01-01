package slips_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestSetWagerAllowsGroupMemberAndPublishes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// Pat is in the group, not on the slip.
	pat, err := f.store.CreateUserWithIdentity(t.Context(), "Pat", "", "", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(t.Context(), pat.ID, f.group.InviteToken)
	require.NoError(t, err)

	saved, err := f.service.SetWager(t.Context(), pat.ID, f.slip.ID, slips.WagerInput{
		Book:             "  FanDuel  ",
		Stake:            25,
		Odds:             350,
		BoostPct:         25,
		ProtectionFeePct: 3,
	})
	require.NoError(t, err)
	require.NotNil(t, saved.Book)
	assert.Equal(t, "FanDuel", *saved.Book)
	assert.InDelta(t, float64(25), saved.Stake, 0.001)
	assert.Equal(t, 350, saved.Odds)
	assert.Equal(t, db.WagerPriceBook, saved.PriceSource)
	assert.InDelta(t, float64(25), saved.BoostPct, 0.001)
	assert.InDelta(t, float64(3), saved.ProtectionFeePct, 0.001)
	assert.Contains(t, f.published.topics, fmt.Sprintf("slip:%d", f.slip.ID))

	got, found, err := f.store.WagerForUser(t.Context(), f.slip.ID, pat.ID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, saved, got)
}

func TestSetWagerRejectsOutsiderAndInvalidInputs(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	outsider, err := f.store.CreateUserWithIdentity(t.Context(), "Outsider", "", "", "")
	require.NoError(t, err)

	_, err = f.service.SetWager(t.Context(), outsider.ID, f.slip.ID, slips.WagerInput{
		Stake: 10,
		Odds:  200,
	})
	require.ErrorIs(t, err, slips.ErrNotMember)

	cases := []struct {
		name  string
		input slips.WagerInput
		want  error
	}{
		{name: "zero stake", input: slips.WagerInput{Stake: 0, Odds: 200}, want: slips.ErrWagerStakeInvalid},
		{name: "negative stake", input: slips.WagerInput{Stake: -5, Odds: 200}, want: slips.ErrWagerStakeInvalid},
		{name: "nan stake", input: slips.WagerInput{Stake: math.NaN(), Odds: 200}, want: slips.ErrWagerStakeInvalid},
		{name: "inf stake", input: slips.WagerInput{Stake: math.Inf(1), Odds: 200}, want: slips.ErrWagerStakeInvalid},
		{name: "zero odds", input: slips.WagerInput{Stake: 10, Odds: 0}, want: slips.ErrWagerPriceMissing},
		{name: "odds 50", input: slips.WagerInput{Stake: 10, Odds: 50}, want: slips.ErrWagerOddsInvalid},
		{name: "odds -99", input: slips.WagerInput{Stake: 10, Odds: -99}, want: slips.ErrWagerOddsInvalid},
		{
			name:  "negative boost",
			input: slips.WagerInput{Stake: 10, Odds: -110, BoostPct: -1},
			want:  slips.ErrWagerBoostInvalid,
		},
		{
			name:  "nan boost",
			input: slips.WagerInput{Stake: 10, Odds: -110, BoostPct: math.NaN()},
			want:  slips.ErrWagerBoostInvalid,
		},
		{
			name:  "negative protection fee",
			input: slips.WagerInput{Stake: 10, Odds: -110, ProtectionFeePct: -0.1},
			want:  slips.ErrWagerProtectionFeeInvalid,
		},
		{
			name:  "protection fee over 100",
			input: slips.WagerInput{Stake: 10, Odds: -110, ProtectionFeePct: 100.1},
			want:  slips.ErrWagerProtectionFeeInvalid,
		},
		{
			name:  "nan protection fee",
			input: slips.WagerInput{Stake: 10, Odds: -110, ProtectionFeePct: math.NaN()},
			want:  slips.ErrWagerProtectionFeeInvalid,
		},
		{
			name:  "inf protection fee",
			input: slips.WagerInput{Stake: 10, Odds: -110, ProtectionFeePct: math.Inf(1)},
			want:  slips.ErrWagerProtectionFeeInvalid,
		},
		{
			name:  "book too long",
			input: slips.WagerInput{Stake: 10, Odds: 100, Book: strings.Repeat("x", 41)},
			want:  slips.ErrWagerBookTooLong,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := f.service.SetWager(t.Context(), f.ada.ID, f.slip.ID, tc.input)
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestSetWagerUsesInjectedClockForTrackingAndWeeklyLimits(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	_, err := f.store.CreateBankrollEntry(ctx, db.BankrollEntry{
		UserID:    f.ada.ID,
		Kind:      db.BankrollEntryDeposit,
		Amount:    100,
		CreatedAt: testNow,
	})
	require.NoError(t, err)
	_, err = f.store.UpsertBankrollSettings(ctx, db.BankrollSettings{
		UserID:      f.ada.ID,
		LimitPeriod: db.LimitPeriodWeek,
		LimitKind:   db.LimitKindSpend,
		LimitAmount: new(50.0),
		UpdatedAt:   testNow,
	})
	require.NoError(t, err)

	// A pre-tracking wager inside the same game week never counts toward the
	// balance or weekly limit.
	_, err = f.store.UpsertWager(ctx, db.Wager{
		SlipID:    f.pastSlip.ID,
		UserID:    f.ada.ID,
		Stake:     10,
		Odds:      200,
		CreatedAt: testNow.Add(-time.Hour),
		UpdatedAt: testNow.Add(-time.Hour),
	})
	require.NoError(t, err)

	saved, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
		Stake: 25,
		Odds:  200,
	})
	require.NoError(t, err)
	assert.True(t, testNow.Equal(saved.CreatedAt), "saved wager uses the injected app clock")
	assert.True(t, testNow.Equal(saved.UpdatedAt), "saved wager uses the injected app clock")

	service := bankroll.New(f.store)
	summary, err := service.Summary(ctx, f.ada.ID, testNow)
	require.NoError(t, err)
	assert.True(t, summary.Settings.TrackedSince.Equal(testNow))
	assert.InDelta(t, 25, summary.Balance.InPlay, 1e-9, "pre-tracking wager is excluded")
	assert.InDelta(t, 75, summary.Balance.Available, 1e-9)

	limit := service.LimitState(summary, 0, 0)
	assert.True(t, limit.Active)
	assert.InDelta(t, 25, limit.Used, 1e-9, "tracked wager counts in the current week window")
	assert.Equal(t, bankroll.LimitStatusOK, limit.Status)
}

func TestDeleteWagerChecksMembershipAndRemovesRow(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	outsider, err := f.store.CreateUserWithIdentity(t.Context(), "Outsider", "", "", "")
	require.NoError(t, err)

	_, err = f.service.SetWager(t.Context(), f.ada.ID, f.slip.ID, slips.WagerInput{
		Stake: 20,
		Odds:  -110,
	})
	require.NoError(t, err)

	err = f.service.DeleteWager(t.Context(), outsider.ID, f.slip.ID)
	require.ErrorIs(t, err, slips.ErrNotMember)

	require.NoError(t, f.service.DeleteWager(t.Context(), f.ada.ID, f.slip.ID))

	_, found, err := f.store.WagerForUser(t.Context(), f.slip.ID, f.ada.ID)
	require.NoError(t, err)
	assert.False(t, found)

	// Missing slip returns ErrSlipNotFound.
	err = f.service.DeleteWager(t.Context(), f.ada.ID, 999999)
	require.ErrorIs(t, err, db.ErrSlipNotFound)
}

func TestSetWagerAutoMarksPlacedOnNonOpenSlips(t *testing.T) {
	t.Parallel()

	input := slips.WagerInput{Book: "DraftKings", Stake: 25, Odds: 320}

	t.Run("OPEN slip does not mark placed_at", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		_, err := f.service.SetWager(t.Context(), f.ada.ID, f.slip.ID, input)
		require.NoError(t, err)

		members, err := f.store.SlipMembers(t.Context(), f.slip.ID)
		require.NoError(t, err)
		assert.Nil(t, members[0].PlacedAt)
	})

	t.Run("LOCKED slip auto-marks placed_at and DeleteWager keeps it", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		require.NoError(t, f.store.SetSlipStatus(t.Context(), f.slip.ID, db.SlipLocked))

		_, err := f.service.SetWager(t.Context(), f.ada.ID, f.slip.ID, input)
		require.NoError(t, err)

		members, err := f.store.SlipMembers(t.Context(), f.slip.ID)
		require.NoError(t, err)
		require.NotNil(t, members[0].PlacedAt)
		assert.True(t, testNow.Equal(*members[0].PlacedAt))
		assert.Nil(t, members[1].PlacedAt)

		require.NoError(t, f.service.DeleteWager(t.Context(), f.ada.ID, f.slip.ID))
		members, err = f.store.SlipMembers(t.Context(), f.slip.ID)
		require.NoError(t, err)
		assert.NotNil(t, members[0].PlacedAt)
	})

	t.Run("GRADED slip auto-marks placed_at and preserves existing timestamp", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		_, err := f.store.JoinByToken(t.Context(), f.sam.ID, f.group.InviteToken)
		require.NoError(t, err)
		earlier := testNow.Add(-time.Hour)
		require.NoError(t, f.store.SetSlipStatus(t.Context(), f.slip.ID, db.SlipGraded))
		require.NoError(t, f.store.SetSlipMemberPlaced(t.Context(), f.slip.ID, f.ada.ID, &earlier))

		_, err = f.service.SetWager(t.Context(), f.ada.ID, f.slip.ID, input)
		require.NoError(t, err)
		_, err = f.service.SetWager(t.Context(), f.sam.ID, f.slip.ID, input)
		require.NoError(t, err)

		members, err := f.store.SlipMembers(t.Context(), f.slip.ID)
		require.NoError(t, err)
		require.NotNil(t, members[0].PlacedAt)
		assert.True(t, earlier.Equal(*members[0].PlacedAt), "existing placed_at is preserved")
		require.NotNil(t, members[1].PlacedAt)
		assert.True(t, testNow.Equal(*members[1].PlacedAt))
	})
}

func TestSetWagerPriceSourceAndBaselineTransitions(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	t.Run("new typed price becomes book", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		saved, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
			Book:            "FanDuel",
			Stake:           10,
			Odds:            350,
			StraightDecimal: 5.5,
			StraightKey:     "fanduel|1:-110",
		})
		require.NoError(t, err)
		assert.Equal(t, db.WagerPriceBook, saved.PriceSource)
		assert.Equal(t, 350, saved.Odds)
		require.NotNil(t, saved.StraightDecimal)
		assert.InDelta(t, 5.5, *saved.StraightDecimal, 1e-9)
		assert.Equal(t, "fanduel|1:-110", saved.StraightKey)
	})

	t.Run("new unknown price ignores odds and stores zero", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		saved, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
			Book:            "FanDuel",
			Stake:           10,
			Odds:            50, // ignored when PriceUnknown is true
			PriceUnknown:    true,
			StraightDecimal: 5.5,
			StraightKey:     "fanduel|1:-110",
		})
		require.NoError(t, err)
		assert.Equal(t, db.WagerPriceUnknown, saved.PriceSource)
		assert.Zero(t, saved.Odds)
		require.NotNil(t, saved.StraightDecimal)
		assert.InDelta(t, 5.5, *saved.StraightDecimal, 1e-9)

		// Adding the price later with same key keeps the original baseline.
		updated, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
			Book:            "FanDuel",
			Stake:           10,
			Odds:            320,
			StraightDecimal: 6.2,
			StraightKey:     "fanduel|1:-110",
		})
		require.NoError(t, err)
		assert.Equal(t, db.WagerPriceBook, updated.PriceSource)
		assert.Equal(t, 320, updated.Odds)
		require.NotNil(t, updated.StraightDecimal)
		assert.InDelta(t, 5.5, *updated.StraightDecimal, 1e-9)

		// Ticking unknown again transitions book -> unknown.
		back, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
			Book:         "FanDuel",
			Stake:        10,
			PriceUnknown: true,
		})
		require.NoError(t, err)
		assert.Equal(t, db.WagerPriceUnknown, back.PriceSource)
		assert.Zero(t, back.Odds)
		// Key changed (empty) so baseline is cleared.
		assert.Nil(t, back.StraightDecimal)
		assert.Empty(t, back.StraightKey)
	})

	t.Run("legacy transitions", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		_, err := f.store.UpsertWager(ctx, db.Wager{
			SlipID:      f.slip.ID,
			UserID:      f.ada.ID,
			Stake:       10,
			Odds:        400,
			PriceSource: db.WagerPriceLegacy,
		})
		require.NoError(t, err)

		// Same odds keeps legacy.
		same, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
			Stake: 15,
			Odds:  400,
		})
		require.NoError(t, err)
		assert.Equal(t, db.WagerPriceLegacy, same.PriceSource)
		assert.Equal(t, 400, same.Odds)

		// Different odds promotes to book.
		changed, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
			Stake: 15,
			Odds:  380,
		})
		require.NoError(t, err)
		assert.Equal(t, db.WagerPriceBook, changed.PriceSource)
		assert.Equal(t, 380, changed.Odds)

		// Reset to legacy and tick unknown -> unknown.
		_, err = f.store.UpsertWager(ctx, db.Wager{
			SlipID:      f.slip.ID,
			UserID:      f.ada.ID,
			Stake:       15,
			Odds:        380,
			PriceSource: db.WagerPriceLegacy,
		})
		require.NoError(t, err)
		unknown, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, slips.WagerInput{
			Stake:        15,
			PriceUnknown: true,
		})
		require.NoError(t, err)
		assert.Equal(t, db.WagerPriceUnknown, unknown.PriceSource)
		assert.Zero(t, unknown.Odds)
	})
}
