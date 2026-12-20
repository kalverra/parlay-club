package refresh

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

type gatedScoreboard struct {
	mu    sync.Mutex
	board espn.Scoreboard
	gate  chan struct{}
}

func (g *gatedScoreboard) Scoreboard(ctx context.Context, _ espn.ScoreboardParams) (espn.Scoreboard, error) {
	g.mu.Lock()
	gate := g.gate
	board := g.board
	g.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return espn.Scoreboard{}, ctx.Err()
		}
	}
	return board, nil
}

func (g *gatedScoreboard) setBoard(board espn.Scoreboard) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.board = board
}

func TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	// Start on Sunday afternoon during Week 9 while the game is live.
	clock := &fakeClock{now: novemberTime(8, 14, 0)}
	evalCache := &eval.SnapshotCache{}

	liveBoard := espnWeek()
	liveBoard.Games[0].Status = espn.Live
	gate := make(chan struct{})
	sb := &gatedScoreboard{board: liveBoard, gate: gate}
	nflv := &fakeNFLverseClient{}

	service := New(Deps{
		Store:      store,
		Scoreboard: sb,
		NFLverse:   nflv,
		EvalCache:  evalCache,
		Now:        clock.Now,
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	// Kick must return immediately without waiting on the background refresh.
	returned := make(chan struct{})
	go func() {
		service.Kick()
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("Kick blocked waiting on background refresh")
	}

	// Unblock scoreboard and wait for the first background pass.
	sb.mu.Lock()
	sb.gate = nil
	sb.mu.Unlock()
	close(gate)
	service.wait()

	snap1, ok, err := evalCache.Get(t.Context(), store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, 0, snap1.Report.Coverage.FinalGames)
	assert.Equal(t, clock.Now().UTC(), snap1.ComputedAt)
	initialNFLverseCalls := nflv.calls
	assert.Equal(t, 1, initialNFLverseCalls)

	// A second Kick with unchanged watermark must not rebuild the snapshot.
	clock.Advance(20 * time.Minute)
	service.Kick()
	service.wait()

	snap2, ok, err := evalCache.Get(t.Context(), store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, snap1.Watermark, snap2.Watermark)
	assert.Equal(t, snap1.ComputedAt, snap2.ComputedAt)

	// Transition the game to FINAL on the scoreboard and advance past scoreboard staleness.
	finalBoard := espnWeek()
	finalBoard.Games[0].Status = espn.Final
	sb.setBoard(finalBoard)
	clock.Advance(20 * time.Minute)
	service.Kick()
	service.wait()

	snap3, ok, err := evalCache.Get(t.Context(), store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, 1, snap3.Report.Coverage.FinalGames)
	assert.NotEqual(t, snap2.Watermark, snap3.Watermark)
	assert.Equal(t, clock.Now().UTC(), snap3.ComputedAt)

	// Another Kick with the same FINAL game must not rebuild again.
	clock.Advance(20 * time.Minute)
	service.Kick()
	service.wait()

	snap4, ok, err := evalCache.Get(t.Context(), store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, snap3.Watermark, snap4.Watermark)
	assert.Equal(t, snap3.ComputedAt, snap4.ComputedAt)

	// Advance past nflverse game-day staleness (6h) with no alias changes:
	// nflverse syncs, but the eval watermark and snapshot must stay unchanged.
	clock.Advance(7 * time.Hour)
	service.Kick()
	service.wait()

	assert.Greater(t, nflv.calls, initialNFLverseCalls)
	snap5, ok, err := evalCache.Get(t.Context(), store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, snap4.Watermark, snap5.Watermark)
	assert.Equal(t, snap4.ComputedAt, snap5.ComputedAt)

	// Introduce a new player alias and advance past the Tuesday post-final
	// nflverse cutoff so nflverse syncs again; now the alias addition must
	// advance the watermark and rebuild.
	nflv.players = []nflverse.Player{
		{ESPNID: "3139477", DisplayName: "Patrick Mahomes"},
	}
	prevCalls := nflv.calls
	clock.Advance(48 * time.Hour)
	service.Kick()
	service.wait()

	assert.Greater(t, nflv.calls, prevCalls)
	snap6, ok, err := evalCache.Get(t.Context(), store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.NotEqual(t, snap5.Watermark, snap6.Watermark)
	assert.Equal(t, clock.Now().UTC(), snap6.ComputedAt)

	// One more Kick right after nflverse sync must be a no-op for the snapshot.
	clock.Advance(20 * time.Minute)
	service.Kick()
	service.wait()

	snap7, ok, err := evalCache.Get(t.Context(), store)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, snap6.Watermark, snap7.Watermark)
	assert.Equal(t, snap6.ComputedAt, snap7.ComputedAt)
}

func TestKickAndNotifyAfterPassDoNotWaitForEvalReplay(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	clock := &fakeClock{now: novemberTime(8, 14, 0)}

	var evalCalls atomic.Int32
	evalStarted := make(chan struct{})
	release := make(chan struct{})
	afterPassCalled := make(chan struct{})
	var afterPassOnce sync.Once

	service := New(Deps{
		Store:      store,
		Scoreboard: &countingScoreboard{board: espnWeek()},
		Now:        clock.Now,
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	service.SetAfterPass(func(context.Context) {
		afterPassOnce.Do(func() {
			close(afterPassCalled)
		})
	})
	service.refreshEval = func(ctx context.Context, _ time.Time) (bool, error) {
		n := evalCalls.Add(1)
		if n == 1 {
			deadline, ok := ctx.Deadline()
			assert.True(t, ok, "async eval context should have a timeout")
			assert.WithinDuration(t, time.Now().Add(evalSnapshotTimeout), deadline, 5*time.Second)
			close(evalStarted)
			select {
			case <-release:
			case <-ctx.Done():
				return false, ctx.Err()
			}
		}
		return false, nil
	}

	kickDone := make(chan struct{})
	go func() {
		service.kick(t.Context())
		close(kickDone)
	}()

	select {
	case <-kickDone:
	case <-time.After(time.Second):
		t.Fatal("kick() blocked waiting for eval replay")
	}
	select {
	case <-afterPassCalled:
	case <-time.After(time.Second):
		t.Fatal("notifyAfterPass did not run promptly after kick()")
	}
	select {
	case <-evalStarted:
	case <-time.After(time.Second):
		t.Fatal("async eval goroutine did not start")
	}

	// Concurrent kicks while eval is in flight must coalesce.
	service.kick(t.Context())
	service.triggerEvalSnapshot(clock.Now())
	assert.Equal(t, int32(1), evalCalls.Load())
	assert.True(t, service.evalRunning.Load())

	// Release the first eval and wait for it to drain.
	close(release)
	service.wait()
	assert.False(t, service.evalRunning.Load())
	assert.Equal(t, int32(1), evalCalls.Load())

	// A subsequent kick after the first eval finishes runs a new eval pass.
	service.kick(t.Context())
	service.wait()
	assert.Equal(t, int32(2), evalCalls.Load())
}

func TestShutdownCancelsAndDrainsInFlightEval(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	clock := &fakeClock{now: novemberTime(8, 14, 0)}

	var evalCalls atomic.Int32
	entered := make(chan struct{})
	left := make(chan struct{})

	service := New(Deps{
		Store:      store,
		Scoreboard: &countingScoreboard{board: espnWeek()},
		Now:        clock.Now,
		Logger:     zerolog.Nop(),
	})
	service.refreshEval = func(ctx context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		close(entered)
		<-ctx.Done()
		close(left)
		return false, ctx.Err()
	}

	service.Kick()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("async eval did not start")
	}

	shutdownCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	require.NoError(t, service.Shutdown(shutdownCtx))

	select {
	case <-left:
	default:
		t.Fatal("Shutdown returned while in-flight eval was still running")
	}
	assert.False(t, service.evalRunning.Load())

	// Triggering eval after Shutdown must be a no-op.
	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	assert.Equal(t, int32(1), evalCalls.Load())
	assert.False(t, service.paused(EvalSnapshotSource, clock.Now()), "shutdown cancellation must not record backoff")
}

func TestEvalSnapshotFailureBackoffAndRecovery(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	clock := &fakeClock{now: novemberTime(8, 14, 0)}

	var evalCalls atomic.Int32
	var shouldFail atomic.Bool
	var advanceOnFail time.Duration
	shouldFail.Store(true)

	service := New(Deps{
		Store:      store,
		Scoreboard: &countingScoreboard{board: espnWeek()},
		Now:        clock.Now,
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	service.refreshEval = func(_ context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		if shouldFail.Load() {
			if advanceOnFail > 0 {
				clock.Advance(advanceOnFail)
			}
			return false, errors.New("replay failed")
		}
		return true, nil
	}

	// Simulate a slow failure (1 minute elapsed before returning error) so we
	// verify backoff is measured from failure time, not kick start time.
	advanceOnFail = time.Minute
	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	assert.Equal(t, int32(1), evalCalls.Load())
	assert.True(t, service.paused(EvalSnapshotSource, clock.Now()))

	// Immediate retry and retry at failure+4m59s must both be skipped.
	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	clock.Advance(failureBackoff - time.Second)
	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	assert.Equal(t, int32(1), evalCalls.Load())

	// At failure+5m, the cooldown expires and a retry runs. Success clears backoff.
	shouldFail.Store(false)
	advanceOnFail = 0
	clock.Advance(time.Second)
	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	assert.Equal(t, int32(2), evalCalls.Load())
	assert.False(t, service.paused(EvalSnapshotSource, clock.Now()))

	// Next trigger runs immediately without waiting for another cooldown.
	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	assert.Equal(t, int32(3), evalCalls.Load())
}

func TestEvalSnapshotClearBackoff(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	clock := &fakeClock{now: novemberTime(8, 14, 0)}

	var evalCalls atomic.Int32
	shouldFail := true

	service := New(Deps{
		Store:      store,
		Scoreboard: &countingScoreboard{board: espnWeek()},
		Now:        clock.Now,
		Logger:     zerolog.Nop(),
	})
	t.Cleanup(func() {
		assert.NoError(t, service.Shutdown(context.Background()))
	})

	service.refreshEval = func(_ context.Context, _ time.Time) (bool, error) {
		evalCalls.Add(1)
		if shouldFail {
			return false, errors.New("replay failed")
		}
		return true, nil
	}

	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	assert.Equal(t, int32(1), evalCalls.Load())
	assert.True(t, service.paused(EvalSnapshotSource, clock.Now()))

	// Still inside the 5-minute window, ClearBackoff lifts the pause immediately.
	shouldFail = false
	service.ClearBackoff()
	assert.False(t, service.paused(EvalSnapshotSource, clock.Now()))

	service.triggerEvalSnapshot(clock.Now())
	service.wait()
	assert.Equal(t, int32(2), evalCalls.Load())
}
