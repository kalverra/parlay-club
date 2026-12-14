package refresh

import (
	"context"
	"sync"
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
