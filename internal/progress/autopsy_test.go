package progress

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestBuildSweatAutopsySuppression(t *testing.T) {
	t.Parallel()
	baseLegs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "KC -3.5", Odds: -110, Result: parlay.Won},
	}
	users := map[int64]string{10: "Adam"}

	tests := []struct {
		name string
		slip db.Slip
		legs []db.Leg
	}{
		{
			name: "open slip",
			slip: db.Slip{Status: db.SlipOpen, Mode: db.SlipModeCoOp, Result: parlay.Pending},
			legs: baseLegs,
		},
		{
			name: "locked slip",
			slip: db.Slip{Status: db.SlipLocked, Mode: db.SlipModeCoOp, Result: parlay.Pending},
			legs: baseLegs,
		},
		{
			name: "graded push",
			slip: db.Slip{Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Push},
			legs: baseLegs,
		},
		{
			name: "graded versus slip",
			slip: db.Slip{Status: db.SlipGraded, Mode: db.SlipModeVersus, Result: parlay.Won},
			legs: baseLegs,
		},
		{
			name: "graded empty legs",
			slip: db.Slip{Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Won},
			legs: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := BuildSweatAutopsy(tc.slip, tc.legs, users, nil)
			assert.False(t, got.Show)
		})
	}
}

func TestBuildSweatAutopsyLostPeakSwingAndSoleKiller(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	legID := int64(2)
	slip := db.Slip{ID: 100, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Lost}
	legs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "KC -3.5", Odds: -110, Result: parlay.Won},
		{ID: 2, UserID: 20, Selection: "BUF ML", Odds: +145, Result: parlay.Lost},
		{ID: 3, UserID: 30, Selection: "DET -2.5", Odds: -105, Result: parlay.Push},
	}
	users := map[int64]string{10: "Adam", 20: "Ben", 30: "Cara"}

	// Intentionally unsorted snapshots with a leg-level row that must be ignored.
	snaps := []db.LiveProbSnapshot{
		{ID: 4, RecordedAt: t0.Add(2 * time.Hour), ProbBps: 0, State: string(StateBusted), ClockLabel: "Final"},
		{ID: 2, RecordedAt: t0.Add(1 * time.Hour), ProbBps: 8400, State: string(StateLive), ClockLabel: "Q4 6:12"},
		{
			ID:         99,
			LegID:      &legID,
			RecordedAt: t0.Add(90 * time.Minute),
			ProbBps:    9900,
			State:      string(StateLive),
			ClockLabel: "Q4 4:00",
		},
		{ID: 1, RecordedAt: t0, ProbBps: 2500, State: string(StateScheduled)},
		{
			ID:         3,
			RecordedAt: t0.Add(90 * time.Minute),
			ProbBps:    2200,
			State:      string(StateLive),
			ClockLabel: "Q4 3:05",
			EventNote:  " 3rd & 8 sack ",
		},
	}

	got := BuildSweatAutopsy(slip, legs, users, snaps)
	require.True(t, got.Show)
	assert.Equal(t, parlay.Lost, got.Result)
	assert.True(t, got.HasSnapshots)
	assert.Equal(t, 25, got.PreGamePct)

	assert.Equal(t, "Peak live chance", got.ExtremeLabel)
	assert.Equal(t, 84, got.ExtremePct)
	assert.Equal(t, "Q4 6:12", got.ExtremeClock)

	assert.True(t, got.HasSwing)
	assert.Equal(t, 84, got.SwingFromPct)
	assert.Equal(t, 22, got.SwingToPct)
	assert.Equal(t, -62, got.SwingDeltaPct)
	assert.Equal(t, "Q4 3:05", got.SwingClock)
	assert.Equal(t, "3rd & 8 sack", got.SwingNote)

	assert.Equal(t, "Sole killer", got.DecidingLabel)
	assert.Equal(t, "BUF ML", got.DecidingLeg)
	assert.Equal(t, "Ben", got.DecidingOwner)
	assert.Equal(t, "+145", got.DecidingOdds)
	assert.Equal(t, int64(20), got.SoleKillerUserID)
	assert.Equal(t, "Brutal beat. 84% live chance, undone by one leg.", got.Headline)
}

func TestBuildSweatAutopsyLostMultipleLosers(t *testing.T) {
	t.Parallel()
	slip := db.Slip{ID: 101, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Lost}
	legs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "KC -3.5", Odds: -110, Result: parlay.Won},
		{ID: 2, UserID: 20, Selection: "BUF ML", Odds: +140, Result: parlay.Lost},
		{ID: 3, UserID: 30, Selection: "BAL -4", Odds: -110, Result: parlay.Lost},
		{ID: 4, UserID: 40, Selection: "SF -1", Odds: -110, Result: parlay.Void},
	}

	got := BuildSweatAutopsy(slip, legs, map[int64]string{20: "Ben", 30: "Cara"}, nil)
	require.True(t, got.Show)
	assert.False(t, got.HasSnapshots)
	assert.Equal(t, "Legs missed", got.DecidingLabel)
	assert.Equal(t, "2 of 3 legs missed", got.DecidingLeg)
	assert.Empty(t, got.DecidingOwner)
	assert.Empty(t, got.DecidingOdds)
	assert.Zero(t, got.SoleKillerUserID)
	assert.Equal(t, "Too many legs missed this week.", got.Headline)
}

func TestBuildSweatAutopsyWonDeepSurvivalDipAndClutchLegTiebreak(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	slip := db.Slip{ID: 102, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Won}
	legs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "KC -3.5", Odds: -110, Result: parlay.Won},
		{ID: 3, UserID: 30, Selection: "WR Over 75.5", Odds: +180, Result: parlay.Won},
		{ID: 2, UserID: 20, Selection: "TE Anytime TD", Odds: +180, Result: parlay.Won},
		{ID: 4, UserID: 40, Selection: "PHI ML", Odds: +300, Result: parlay.Push},
	}
	users := map[int64]string{10: "Adam", 20: "Ben", 30: "Cara", 40: "Dana"}

	snaps := []db.LiveProbSnapshot{
		{ID: 1, RecordedAt: t0, ProbBps: 2000, State: string(StateScheduled)},
		{ID: 2, RecordedAt: t0.Add(30 * time.Minute), ProbBps: 1100, State: string(StateLive), ClockLabel: "Q2 8:44"},
		{
			ID:         3,
			RecordedAt: t0.Add(90 * time.Minute),
			ProbBps:    5900,
			State:      string(StateLive),
			ClockLabel: "Q4 5:10",
			EventNote:  "4th & 2 TD",
		},
		{ID: 4, RecordedAt: t0.Add(2 * time.Hour), ProbBps: 10000, State: string(StateCashed), ClockLabel: "Final"},
	}

	got := BuildSweatAutopsy(slip, legs, users, snaps)
	require.True(t, got.Show)
	assert.Equal(t, parlay.Won, got.Result)
	assert.True(t, got.HasSnapshots)
	assert.Equal(t, 20, got.PreGamePct)

	assert.Equal(t, "Lowest survival dip", got.ExtremeLabel)
	assert.Equal(t, 11, got.ExtremePct)
	assert.Equal(t, "Q2 8:44", got.ExtremeClock)

	assert.True(t, got.HasSwing)
	assert.Equal(t, 11, got.SwingFromPct)
	assert.Equal(t, 59, got.SwingToPct)
	assert.Equal(t, 48, got.SwingDeltaPct)
	assert.Equal(t, "Q4 5:10", got.SwingClock)
	assert.Equal(t, "4th & 2 TD", got.SwingNote)

	// Ties on +180 break by lowest leg ID (ID 2 beats ID 3). Push leg at +300 is ignored.
	assert.Equal(t, "Clutch leg", got.DecidingLabel)
	assert.Equal(t, "TE Anytime TD", got.DecidingLeg)
	assert.Equal(t, "Ben", got.DecidingOwner)
	assert.Equal(t, "+180", got.DecidingOdds)
	assert.Equal(t, "Pure chaos. Survived 11% live chance to cash.", got.Headline)
}

func TestBuildSweatAutopsyWireToWireWonAndSwingFallback(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	slip := db.Slip{ID: 103, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Won}
	legs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "SF -7", Odds: -115, Result: parlay.Won},
	}

	// Only small swings (< 500 bps) before the terminal cashout jump isn't needed;
	// here we also verify a wire-to-wire dip stays above 35%.
	snaps := []db.LiveProbSnapshot{
		{ID: 1, RecordedAt: t0, ProbBps: 5200, State: string(StateScheduled)},
		{ID: 2, RecordedAt: t0.Add(30 * time.Minute), ProbBps: 5000, State: string(StateLive), ClockLabel: "Q1 4:00"},
		{
			ID:         3,
			RecordedAt: t0.Add(60 * time.Minute),
			ProbBps:    5300,
			State:      string(StateLive),
			ClockLabel: "Q2 2:00",
			EventNote:  "FG good",
		},
	}

	got := BuildSweatAutopsy(slip, legs, map[int64]string{10: "Adam"}, snaps)
	require.True(t, got.Show)
	assert.True(t, got.HasSnapshots)
	assert.Equal(t, 50, got.ExtremePct)
	assert.Equal(t, "Low drama. Never dipped below 50%.", got.Headline)

	// No step reached +500 bps, so fallback picks the largest absolute step (+300 bps).
	assert.True(t, got.HasSwing)
	assert.Equal(t, 50, got.SwingFromPct)
	assert.Equal(t, 53, got.SwingToPct)
	assert.Equal(t, 3, got.SwingDeltaPct)
	assert.Equal(t, "FG good", got.SwingNote)
}

func TestBuildSweatAutopsyZeroSnapshotDegradation(t *testing.T) {
	t.Parallel()
	slip := db.Slip{ID: 104, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Won}
	legs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "DET -3", Odds: -110, Result: parlay.Won},
	}

	got := BuildSweatAutopsy(slip, legs, map[int64]string{10: "Adam"}, nil)
	require.True(t, got.Show)
	assert.False(t, got.HasSnapshots)
	assert.False(t, got.HasSwing)
	assert.Empty(t, got.ExtremeLabel)
	assert.Equal(t, "Clutch leg", got.DecidingLabel)
	assert.Equal(t, "DET -3", got.DecidingLeg)
	assert.Equal(t, "Adam", got.DecidingOwner)
	assert.Equal(t, "-110", got.DecidingOdds)
	assert.Equal(t, "Clean cash.", got.Headline)

	// Single SCHEDULED anchor without any non-SCHEDULED snapshot also degrades.
	onlyAnchor := []db.LiveProbSnapshot{
		{ID: 1, RecordedAt: time.Now(), ProbBps: 4000, State: string(StateScheduled)},
	}
	gotAnchor := BuildSweatAutopsy(slip, legs, map[int64]string{10: "Adam"}, onlyAnchor)
	assert.False(t, gotAnchor.HasSnapshots)

	// Lost slip with zero snapshots and one losing leg.
	lostSlip := db.Slip{ID: 105, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Lost}
	lostLegs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "DET -3", Odds: -110, Result: parlay.Lost},
	}
	gotLost := BuildSweatAutopsy(lostSlip, lostLegs, map[int64]string{10: "Adam"}, nil)
	require.True(t, gotLost.Show)
	assert.False(t, gotLost.HasSnapshots)
	assert.Equal(t, "One leg short.", gotLost.Headline)
	assert.Equal(t, "Sole killer", gotLost.DecidingLabel)
}

func TestBuildSweatAutopsyAnchorAndTerminalOnlyDegradation(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)

	wonSlip := db.Slip{ID: 106, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Won}
	wonLegs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "KC -3.5", Odds: +120, Result: parlay.Won},
		{ID: 2, UserID: 20, Selection: "BUF ML", Odds: +150, Result: parlay.Won},
	}
	cashedPair := []db.LiveProbSnapshot{
		{ID: 1, RecordedAt: t0, ProbBps: 1800, State: string(StateScheduled)},
		{ID: 2, RecordedAt: t0.Add(3 * time.Hour), ProbBps: 10000, State: string(StateCashed), ClockLabel: "Final"},
	}
	gotWon := BuildSweatAutopsy(wonSlip, wonLegs, map[int64]string{10: "Adam", 20: "Ben"}, cashedPair)
	require.True(t, gotWon.Show)
	assert.False(t, gotWon.HasSnapshots)
	assert.False(t, gotWon.HasSwing)
	assert.Empty(t, gotWon.ExtremeLabel)
	assert.Zero(t, gotWon.ExtremePct)
	assert.Equal(t, "Clean cash.", gotWon.Headline)

	lostSlip := db.Slip{ID: 107, Status: db.SlipGraded, Mode: db.SlipModeCoOp, Result: parlay.Lost}
	lostLegs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "SF -7", Odds: -150, Result: parlay.Lost},
	}
	bustedPair := []db.LiveProbSnapshot{
		{ID: 1, RecordedAt: t0, ProbBps: 6000, State: string(StateScheduled)},
		{ID: 2, RecordedAt: t0.Add(3 * time.Hour), ProbBps: 0, State: string(StateBusted), ClockLabel: "Final"},
	}
	gotLost := BuildSweatAutopsy(lostSlip, lostLegs, map[int64]string{10: "Adam"}, bustedPair)
	require.True(t, gotLost.Show)
	assert.False(t, gotLost.HasSnapshots)
	assert.False(t, gotLost.HasSwing)
	assert.Empty(t, gotLost.ExtremeLabel)
	assert.Zero(t, gotLost.ExtremePct)
	assert.Equal(t, "One leg short.", gotLost.Headline)
}
