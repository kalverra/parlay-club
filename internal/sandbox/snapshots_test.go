package sandbox_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/sandbox"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestSeedStageSnapshots(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	store, database := dbtest.OpenStore(t)
	week9, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)

	for _, gameID := range []string{
		sandbox.FeaturedGameID,
		"401873045",
		"401873049",
		"401873043",
	} {
		_, upsertErr := store.UpsertGame(ctx, db.Game{
			ID:       gameID,
			WeekID:   week9.ID,
			AwayTeam: "AWAY",
			HomeTeam: "HOME",
			Kickoff:  time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
			Status:   db.GameScheduled,
		})
		require.NoError(t, upsertErr)
	}

	slipSvc := slips.New(store, &live.Hub{}, sandbox.MorningTime)
	seed, err := sandbox.SeedScenario(ctx, store, slipSvc, week9)
	require.NoError(t, err)

	// Morning has no live snapshots.
	require.NoError(t, sandbox.SeedStageSnapshots(ctx, store, seed, sandbox.Morning))
	snaps, err := store.LiveProbSnapshotsForSlip(ctx, seed.Slip.ID)
	require.NoError(t, err)
	assert.Empty(t, snaps)

	// EarlyLoss seeds a multi-point progression ending in BUSTED.
	require.NoError(t, sandbox.SeedStageSnapshots(ctx, store, seed, sandbox.EarlyLoss))
	snaps, err = store.LiveProbSnapshotsForSlip(ctx, seed.Slip.ID)
	require.NoError(t, err)
	require.NotEmpty(t, snaps)

	var slipPoints []progress.ProbPoint
	legPoints := make(map[int64][]progress.ProbPoint)
	for _, snap := range snaps {
		pt := progress.ProbPoint{
			RecordedAt: snap.RecordedAt,
			Prob:       snap.Prob(),
			State:      progress.State(snap.State),
			ClockLabel: snap.ClockLabel,
		}
		if snap.LegID == nil {
			slipPoints = append(slipPoints, pt)
		} else {
			legPoints[*snap.LegID] = append(legPoints[*snap.LegID], pt)
		}
	}
	require.GreaterOrEqual(t, len(slipPoints), 4)
	assert.Equal(t, progress.State("SCHEDULED"), slipPoints[0].State)
	assert.Equal(t, progress.State("BUSTED"), slipPoints[len(slipPoints)-1].State)
	assert.Zero(t, slipPoints[len(slipPoints)-1].Prob)
	var earlyLossNotes []string
	for _, snap := range snaps {
		if snap.LegID == nil && snap.EventNote != "" {
			earlyLossNotes = append(earlyLossNotes, snap.EventNote)
		}
	}
	assert.Contains(t, earlyLossNotes, "CIN TD · CIN ML")
	assert.Contains(t, earlyLossNotes, "CIN ML busted")
	assert.GreaterOrEqual(t, len(legPoints[seed.Legs[sandbox.LegAdaBengalsML]]), 4)
	assert.GreaterOrEqual(t, len(legPoints[seed.Legs[sandbox.LegCleoFeaturedUnder]]), 4)
	assert.Empty(t, legPoints[seed.Legs[sandbox.LegAdaChiefsSpread]])
	assert.Empty(t, legPoints[seed.Legs[sandbox.LegBenPackersML]])
	assert.Empty(t, legPoints[seed.Legs[sandbox.LegCleoPackersOver]])
	assert.Empty(t, legPoints[seed.Legs[sandbox.LegBenRamsSpread]])

	// AllClear replaces prior snapshots with a multi-window winning progression.
	require.NoError(t, sandbox.SeedStageSnapshots(ctx, store, seed, sandbox.AllClear))
	snaps, err = store.LiveProbSnapshotsForSlip(ctx, seed.Slip.ID)
	require.NoError(t, err)
	slipPoints = slipPoints[:0]
	legPoints = make(map[int64][]progress.ProbPoint)
	for _, snap := range snaps {
		pt := progress.ProbPoint{
			RecordedAt: snap.RecordedAt,
			Prob:       snap.Prob(),
			State:      progress.State(snap.State),
			ClockLabel: snap.ClockLabel,
		}
		if snap.LegID == nil {
			slipPoints = append(slipPoints, pt)
		} else {
			legPoints[*snap.LegID] = append(legPoints[*snap.LegID], pt)
		}
	}
	require.GreaterOrEqual(t, len(slipPoints), 7)
	assert.Equal(t, progress.State("CASHED"), slipPoints[len(slipPoints)-1].State)
	assert.InDelta(t, 1.0, slipPoints[len(slipPoints)-1].Prob, 0.0001)
	var allClearNotes []string
	for _, snap := range snaps {
		if snap.LegID == nil && snap.EventNote != "" {
			allClearNotes = append(allClearNotes, snap.EventNote)
		}
	}
	assert.Contains(t, allClearNotes, "KC TD · KC -9.5")
	assert.Contains(t, allClearNotes, "LAR -4.5 cashed")
	assert.Equal(
		t,
		time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
		legPoints[seed.Legs[sandbox.LegAdaChiefsSpread]][0].RecordedAt,
	)
	assert.Equal(
		t,
		time.Date(2026, time.November, 8, 21, 25, 0, 0, time.UTC),
		legPoints[seed.Legs[sandbox.LegBenRamsSpread]][0].RecordedAt,
	)

	chart := progress.BuildSlipChart(slipPoints[0].Prob, slipPoints, nil)
	assert.True(t, chart.Show)
	assert.NotEmpty(t, chart.WindowBreaks)

	// Clear removes live_prob_snapshots along with the rest of the sandbox.
	require.NoError(t, sandbox.Clear(ctx, database))
	snaps, err = store.LiveProbSnapshotsForSlip(ctx, seed.Slip.ID)
	require.NoError(t, err)
	assert.Empty(t, snaps)
}
