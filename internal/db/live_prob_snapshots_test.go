package db_test

import (
	"database/sql"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

type liveProbFixture struct {
	store    *db.Store
	database *sql.DB
	slip     db.Slip
	leg1     db.Leg
	leg2     db.Leg
}

func newLiveProbFixture(t *testing.T) liveProbFixture {
	t.Helper()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)
	gameID := createTestGame(t, database, week, "401772001")

	leg1, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &gameID,
		MarketType: "MONEYLINE",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -130,
	})
	require.NoError(t, err)

	leg2, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &gameID,
		MarketType: "TOTAL",
		Selection:  "Over 47.5",
		Side:       new("OVER"),
		Line:       new(47.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	return liveProbFixture{
		store:    store,
		database: database,
		slip:     slip,
		leg1:     leg1,
		leg2:     leg2,
	}
}

func filterSeriesSnapshots(snaps []db.LiveProbSnapshot, legID *int64) []db.LiveProbSnapshot {
	var out []db.LiveProbSnapshot
	for _, s := range snaps {
		if legID == nil && s.LegID == nil {
			out = append(out, s)
			continue
		}
		if legID != nil && s.LegID != nil && *s.LegID == *legID {
			out = append(out, s)
		}
	}
	return out
}

func TestRecordLiveProbSnapshotsAnchorAndDeduplication(t *testing.T) {
	t.Parallel()

	f := newLiveProbFixture(t)
	ctx := t.Context()

	// Empty sample list and empty read are clean no-ops.
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, time.Now(), nil))
	empty, err := f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, empty)

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	t1 := kickoff.Add(15 * time.Minute)

	// First live tick: slip and leg1 are LIVE, leg2 is still SCHEDULED.
	// Slip and leg1 should each get a SCHEDULED anchor + LIVE point;
	// leg2 should get only its SCHEDULED anchor (no duplicate SCHEDULED row).
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, t1, []db.LiveProbSeriesSample{
		{
			LegID:       nil,
			PreGameProb: 0.28,
			AnchorAt:    kickoff,
			Prob:        0.35,
			State:       "LIVE",
			ClockLabel:  "Q1 4:12",
		},
		{
			LegID:       &f.leg1.ID,
			PreGameProb: 0.56,
			AnchorAt:    kickoff,
			Prob:        0.64,
			State:       "LIVE",
			ClockLabel:  "Q1 4:12",
		},
		{
			LegID:       &f.leg2.ID,
			PreGameProb: 0.50,
			AnchorAt:    time.Time{}, // zero AnchorAt clamps to t1 - 1s
			Prob:        0.50,
			State:       "SCHEDULED",
			ClockLabel:  "",
		},
	}))

	snaps, err := f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)

	slipSnaps := filterSeriesSnapshots(snaps, nil)
	require.Len(t, slipSnaps, 2)
	assert.Equal(t, kickoff, slipSnaps[0].RecordedAt)
	assert.Equal(t, 2800, slipSnaps[0].ProbBps)
	assert.InDelta(t, 0.28, slipSnaps[0].Prob(), 1e-9)
	assert.Equal(t, "SCHEDULED", slipSnaps[0].State)
	assert.Empty(t, slipSnaps[0].ClockLabel)
	assert.Equal(t, t1, slipSnaps[1].RecordedAt)
	assert.Equal(t, 3500, slipSnaps[1].ProbBps)
	assert.Equal(t, "LIVE", slipSnaps[1].State)
	assert.Equal(t, "Q1 4:12", slipSnaps[1].ClockLabel)

	leg1Snaps := filterSeriesSnapshots(snaps, &f.leg1.ID)
	require.Len(t, leg1Snaps, 2)
	assert.Equal(t, 5600, leg1Snaps[0].ProbBps)
	assert.Equal(t, "SCHEDULED", leg1Snaps[0].State)
	assert.Equal(t, 6400, leg1Snaps[1].ProbBps)
	assert.Equal(t, "LIVE", leg1Snaps[1].State)

	leg2Snaps := filterSeriesSnapshots(snaps, &f.leg2.ID)
	require.Len(t, leg2Snaps, 1)
	assert.Equal(t, t1.Add(-time.Second), leg2Snaps[0].RecordedAt)
	assert.Equal(t, 5000, leg2Snaps[0].ProbBps)
	assert.Equal(t, "SCHEDULED", leg2Snaps[0].State)

	// Tick within < 100 bps deadband and same state: must be skipped.
	t2 := t1.Add(25 * time.Second)
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, t2, []db.LiveProbSeriesSample{
		{
			LegID:      nil,
			Prob:       0.3599, // +99 bps
			State:      "LIVE",
			ClockLabel: "Q1 3:47",
		},
		{
			LegID:      &f.leg1.ID,
			Prob:       0.6301, // -99 bps
			State:      "LIVE",
			ClockLabel: "Q1 3:47",
		},
		{
			LegID:      &f.leg2.ID,
			Prob:       0.50,
			State:      "LIVE", // state changed SCHEDULED -> LIVE with 0 bps delta
			ClockLabel: "Q1 0:00",
		},
	}))

	snaps, err = f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	assert.Len(t, filterSeriesSnapshots(snaps, nil), 2)
	assert.Len(t, filterSeriesSnapshots(snaps, &f.leg1.ID), 2)
	leg2Snaps = filterSeriesSnapshots(snaps, &f.leg2.ID)
	require.Len(t, leg2Snaps, 2)
	assert.Equal(t, "LIVE", leg2Snaps[1].State)
	assert.Equal(t, t2, leg2Snaps[1].RecordedAt)

	// Tick at exactly +100 bps writes a new point.
	t3 := t2.Add(5 * time.Minute)
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, t3, []db.LiveProbSeriesSample{
		{
			LegID:      nil,
			Prob:       0.3600, // +100 bps from 3500
			State:      "LIVE",
			ClockLabel: "Q2 12:00",
		},
	}))

	snaps, err = f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	slipSnaps = filterSeriesSnapshots(snaps, nil)
	require.Len(t, slipSnaps, 3)
	assert.Equal(t, 3600, slipSnaps[2].ProbBps)
	assert.Equal(t, "Q2 12:00", slipSnaps[2].ClockLabel)
}

func TestRecordLiveProbSnapshotsTerminalStatesAndClamping(t *testing.T) {
	t.Parallel()

	f := newLiveProbFixture(t)
	ctx := t.Context()

	now := time.Date(2026, 11, 8, 21, 0, 0, 0, time.UTC)
	// AnchorAt in the future relative to now must clamp to now - 1s.
	futureAnchor := now.Add(10 * time.Minute)

	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, now, []db.LiveProbSeriesSample{
		{
			LegID:       nil,
			PreGameProb: math.NaN(),
			AnchorAt:    futureAnchor,
			Prob:        1.25, // clamps to 10000
			State:       "CASHED",
			ClockLabel:  "Final",
		},
		{
			LegID:       &f.leg1.ID,
			PreGameProb: -0.1, // clamps to 0
			AnchorAt:    futureAnchor,
			Prob:        0.0,
			State:       "BUSTED",
			ClockLabel:  "Final",
		},
	}))

	// Repeating terminal states on a later tick must never insert duplicates.
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, now.Add(time.Minute), []db.LiveProbSeriesSample{
		{
			LegID:      nil,
			Prob:       1.0,
			State:      "CASHED",
			ClockLabel: "Final",
		},
		{
			LegID:      &f.leg1.ID,
			Prob:       0.0,
			State:      "BUSTED",
			ClockLabel: "Final",
		},
	}))

	snaps, err := f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)

	slipSnaps := filterSeriesSnapshots(snaps, nil)
	require.Len(t, slipSnaps, 2)
	assert.Equal(t, now.Add(-time.Second), slipSnaps[0].RecordedAt)
	assert.Equal(t, 0, slipSnaps[0].ProbBps)
	assert.Equal(t, 10000, slipSnaps[1].ProbBps)
	assert.Equal(t, "CASHED", slipSnaps[1].State)

	leg1Snaps := filterSeriesSnapshots(snaps, &f.leg1.ID)
	require.Len(t, leg1Snaps, 2)
	assert.Equal(t, 0, leg1Snaps[0].ProbBps)
	assert.Equal(t, 0, leg1Snaps[1].ProbBps)
	assert.Equal(t, "BUSTED", leg1Snaps[1].State)
}

func TestLiveProbSnapshotsCascadeOnDelete(t *testing.T) {
	t.Parallel()

	f := newLiveProbFixture(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)

	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, now, []db.LiveProbSeriesSample{
		{LegID: nil, PreGameProb: 0.30, Prob: 0.45, State: "LIVE", ClockLabel: "Q2 5:00"},
		{LegID: &f.leg1.ID, PreGameProb: 0.55, Prob: 0.70, State: "LIVE", ClockLabel: "Q2 5:00"},
		{LegID: &f.leg2.ID, PreGameProb: 0.52, Prob: 0.65, State: "LIVE", ClockLabel: "Q2 5:00"},
	}))

	// Deleting leg1 cascades only leg1 snapshots.
	_, err := f.database.ExecContext(ctx, `DELETE FROM legs WHERE id = ?`, f.leg1.ID)
	require.NoError(t, err)

	snaps, err := f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, filterSeriesSnapshots(snaps, &f.leg1.ID))
	assert.Len(t, filterSeriesSnapshots(snaps, nil), 2)
	assert.Len(t, filterSeriesSnapshots(snaps, &f.leg2.ID), 2)

	// Deleting the slip cascades all remaining snapshots.
	_, err = f.database.ExecContext(ctx, `DELETE FROM slips WHERE id = ?`, f.slip.ID)
	require.NoError(t, err)

	snaps, err = f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)
	assert.Empty(t, snaps)
}

func TestRecordLiveProbSnapshotsEventNotePersistence(t *testing.T) {
	t.Parallel()

	f := newLiveProbFixture(t)
	ctx := t.Context()
	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	t1 := kickoff.Add(12 * time.Minute)
	t2 := kickoff.Add(25 * time.Minute)

	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, t1, []db.LiveProbSeriesSample{
		{
			LegID:       nil,
			PreGameProb: 0.28,
			AnchorAt:    kickoff,
			Prob:        0.38,
			State:       "LIVE",
			ClockLabel:  "Q1 6:10",
			EventNote:   "  BUF TD · BUF ML  ",
		},
		{
			LegID:       &f.leg1.ID,
			PreGameProb: 0.56,
			AnchorAt:    kickoff,
			Prob:        0.71,
			State:       "LIVE",
			ClockLabel:  "Q1 6:10",
			EventNote:   "BUF TD",
		},
	}))

	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, f.slip.ID, t2, []db.LiveProbSeriesSample{
		{
			LegID:      nil,
			Prob:       0.32,
			State:      "LIVE",
			ClockLabel: "Q2 12:00",
			EventNote:  "   ",
		},
	}))

	snaps, err := f.store.LiveProbSnapshotsForSlip(ctx, f.slip.ID)
	require.NoError(t, err)

	slipSnaps := filterSeriesSnapshots(snaps, nil)
	require.Len(t, slipSnaps, 3)
	assert.Empty(t, slipSnaps[0].EventNote)
	assert.Equal(t, "BUF TD · BUF ML", slipSnaps[1].EventNote)
	assert.Empty(t, slipSnaps[2].EventNote)

	leg1Snaps := filterSeriesSnapshots(snaps, &f.leg1.ID)
	require.Len(t, leg1Snaps, 2)
	assert.Empty(t, leg1Snaps[0].EventNote)
	assert.Equal(t, "BUF TD", leg1Snaps[1].EventNote)

	// Verify blank notes are stored as SQL NULL, not empty strings.
	var nullCount int
	require.NoError(t, f.database.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM live_prob_snapshots
		WHERE slip_id = ? AND event_note IS NULL`,
		f.slip.ID,
	).Scan(&nullCount))
	assert.Equal(t, 3, nullCount)
}

func TestLiveProbPeakPctForSlipsMatchesSweatAutopsy(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ctx := t.Context()
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)

	makeLostSlip := func(name string) (db.Slip, []db.Leg) {
		slip := createTestSlip(t, store, group, week, name, 1, ada)
		leg, err := store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML", Odds: -110,
		})
		require.NoError(t, err)
		require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Lost, "Grader"))
		require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Lost, db.SlipGraded))
		slip, err = store.SlipByID(ctx, slip.ID)
		require.NoError(t, err)
		return slip, []db.Leg{leg}
	}
	insertSnapshot := func(slipID int64, legID *int64, at time.Time, bps int, state string) {
		_, err := database.ExecContext(ctx, `
			INSERT INTO live_prob_snapshots (
				slip_id, leg_id, recorded_at, prob_bps, state, clock_label, event_note
			) VALUES (?, ?, ?, ?, ?, '', NULL)`,
			slipID, legID, at.UTC().Format(time.RFC3339), bps, state,
		)
		require.NoError(t, err)
	}

	base := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	usable, usableLegs := makeLostSlip("Usable live history")
	legID := usableLegs[0].ID
	insertSnapshot(usable.ID, nil, base, 4000, "SCHEDULED")
	insertSnapshot(usable.ID, nil, base.Add(10*time.Minute), 8246, "LIVE")
	insertSnapshot(usable.ID, nil, base.Add(3*time.Hour), 0, "BUSTED")
	insertSnapshot(usable.ID, &legID, base.Add(10*time.Minute), 9900, "LIVE")

	scheduledOnly, _ := makeLostSlip("Scheduled only")
	insertSnapshot(scheduledOnly.ID, nil, base, 5500, "SCHEDULED")
	insertSnapshot(scheduledOnly.ID, nil, base.Add(time.Minute), 6000, "SCHEDULED")

	terminalOnly, _ := makeLostSlip("Terminal only")
	insertSnapshot(terminalOnly.ID, nil, base, 4500, "SCHEDULED")
	insertSnapshot(terminalOnly.ID, nil, base.Add(time.Hour), 0, "BUSTED")

	oneLive, _ := makeLostSlip("One live row")
	insertSnapshot(oneLive.ID, nil, base, 7000, "LIVE")

	slips := []struct {
		slip db.Slip
		legs []db.Leg
	}{
		{usable, usableLegs},
		{scheduledOnly, nil},
		{terminalOnly, nil},
		{oneLive, nil},
	}
	ids := make([]int64, 0, len(slips))
	for _, item := range slips {
		ids = append(ids, item.slip.ID)
	}
	peaks, err := store.LiveProbPeakPctForSlips(ctx, ids)
	require.NoError(t, err)

	names := map[int64]string{ada.ID: ada.Name}
	for _, item := range slips {
		snaps, snapErr := store.LiveProbSnapshotsForSlip(ctx, item.slip.ID)
		require.NoError(t, snapErr)
		autopsy := progress.BuildSweatAutopsy(item.slip, item.legs, names, snaps)
		peak, ok := peaks[item.slip.ID]
		assert.Equal(t, autopsy.HasSnapshots, ok, item.slip.Name)
		if autopsy.HasSnapshots {
			assert.Equal(t, autopsy.ExtremePct, peak, item.slip.Name)
		}
	}
	assert.Equal(t, 82, peaks[usable.ID])
}

func TestLiveProbSnapshotsForSlipsBatchingAndOrdering(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ctx := t.Context()

	// Empty and nil slices return an empty non-nil map with no error.
	emptyNil, err := store.LiveProbSnapshotsForSlips(ctx, nil)
	require.NoError(t, err)
	assert.NotNil(t, emptyNil)
	assert.Empty(t, emptyNil)

	emptySlice, err := store.LiveProbSnapshotsForSlips(ctx, []int64{})
	require.NoError(t, err)
	assert.NotNil(t, emptySlice)
	assert.Empty(t, emptySlice)

	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slipA := createTestSlip(t, store, group, week, "Slip A", 1, ada)
	slipB := createTestSlip(t, store, group, week, "Slip B", 1, ada)
	slipEmpty := createTestSlip(t, store, group, week, "Slip Empty", 1, ada)
	slipOther := createTestSlip(t, store, group, week, "Slip Other", 1, ada)

	t0 := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Minute)
	t2 := t0.Add(20 * time.Minute)

	// Record slipB points out of chronological order relative to slipA to verify ordering per slip.
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, slipB.ID, t2, []db.LiveProbSeriesSample{
		{LegID: nil, PreGameProb: 0.40, AnchorAt: t0, Prob: 0.15, State: "LIVE", ClockLabel: "Q3 5:00"},
	}))
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, slipA.ID, t1, []db.LiveProbSeriesSample{
		{LegID: nil, PreGameProb: 0.30, AnchorAt: t0, Prob: 0.55, State: "LIVE", ClockLabel: "Q2 8:00"},
	}))
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, slipA.ID, t2, []db.LiveProbSeriesSample{
		{LegID: nil, Prob: 0.80, State: "LIVE", ClockLabel: "Q4 2:00"},
	}))
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, slipOther.ID, t1, []db.LiveProbSeriesSample{
		{LegID: nil, PreGameProb: 0.50, AnchorAt: t0, Prob: 0.90, State: "LIVE", ClockLabel: "Q2 1:00"},
	}))

	got, err := store.LiveProbSnapshotsForSlips(ctx, []int64{slipB.ID, slipA.ID, slipEmpty.ID})
	require.NoError(t, err)

	assert.NotContains(t, got, slipOther.ID)
	assert.Empty(t, got[slipEmpty.ID])

	require.Len(t, got[slipA.ID], 3)
	assert.Equal(t, []int{3000, 5500, 8000}, []int{
		got[slipA.ID][0].ProbBps,
		got[slipA.ID][1].ProbBps,
		got[slipA.ID][2].ProbBps,
	})
	assert.False(t, got[slipA.ID][0].RecordedAt.After(got[slipA.ID][1].RecordedAt))
	assert.False(t, got[slipA.ID][1].RecordedAt.After(got[slipA.ID][2].RecordedAt))

	require.Len(t, got[slipB.ID], 2)
	assert.Equal(t, []int{4000, 1500}, []int{
		got[slipB.ID][0].ProbBps,
		got[slipB.ID][1].ProbBps,
	})
}
