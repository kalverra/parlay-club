package db_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestWriteGateRespectsContextTimeout(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 1)
	require.NoError(t, err)
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID:       "timeout-game-1",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  now.Add(5 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- store.TxNamed(t.Context(), "holder", func(_ *db.Store) error {
			close(entered)
			<-release
			return nil
		})
	}()

	<-entered

	// A second TxNamed with a short timeout must fail without running its callback.
	txCtx, txCancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer txCancel()

	var ran atomic.Bool
	err = store.TxNamed(txCtx, "waiter_tx", func(_ *db.Store) error {
		ran.Store(true)
		return nil
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.False(t, ran.Load())

	// A non-transactional ExecContext write must also block on the gate and time out.
	execCtx, execCancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer execCancel()

	err = store.RecordSync(execCtx, "espn", now, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	// A non-transactional UpsertPickEmPick (INSERT ... RETURNING via withWriteLock)
	// must also block on the gate and time out.
	pickCtx, pickCancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer pickCancel()

	_, err = store.UpsertPickEmPick(pickCtx, group.ID, week.ID, "timeout-game-1", user.ID, "BUF", now)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	close(release)
	require.NoError(t, <-done)

	// Once released, the gate accepts new writes again.
	require.NoError(t, store.TxNamed(t.Context(), "after_release", func(_ *db.Store) error {
		ran.Store(true)
		return nil
	}))
	assert.True(t, ran.Load())
	require.NoError(t, store.RecordSync(t.Context(), "espn", now, nil))
	_, err = store.UpsertPickEmPick(t.Context(), group.ID, week.ID, "timeout-game-1", user.ID, "BUF", now)
	require.NoError(t, err)
}

func TestWriteGateAlreadyCanceled(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var ran atomic.Bool
	err := store.TxNamed(ctx, "canceled_tx", func(_ *db.Store) error {
		ran.Store(true)
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, ran.Load())

	err = store.RecordSync(ctx, "espn", time.Now().UTC(), nil)
	require.ErrorIs(t, err, context.Canceled)
}

func TestWriteGateReentrantInsideTx(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	user, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 1)
	require.NoError(t, err)
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID:       "reentrant-game-1",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  now.Add(5 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	err = store.TxNamed(t.Context(), "outer", func(tx *db.Store) error {
		// Nested TxNamed.
		if err := tx.TxNamed(t.Context(), "inner", func(_ *db.Store) error {
			return nil
		}); err != nil {
			return err
		}
		// Nested UpsertOdds.
		if _, err := tx.UpsertOdds(t.Context(), []db.Odds{{
			GameID:     "reentrant-game-1",
			Book:       "draftkings",
			MarketType: "spread",
			Team:       "BUF",
			Side:       "home",
			Price:      -110,
			FetchedAt:  now,
		}}); err != nil {
			return err
		}
		// Nested non-tx ExecContext.
		if err := tx.RecordSync(t.Context(), "espn", now, nil); err != nil {
			return err
		}
		// Nested UpsertPickEmPick (INSERT ... RETURNING via withWriteLock).
		_, err := tx.UpsertPickEmPick(t.Context(), group.ID, week.ID, "reentrant-game-1", user.ID, "BUF", now)
		return err
	})
	require.NoError(t, err)

	picks, err := store.PickEmPicksForGroupWeek(t.Context(), group.ID, week.ID)
	require.NoError(t, err)
	require.Len(t, picks, 1)
	assert.Equal(t, "BUF", picks[0].PickedTeam)
}

func TestWriteGateSharedAcrossWithLogger(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	logged := store.WithLogger(zerolog.Nop())

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- store.TxNamed(t.Context(), "holder", func(_ *db.Store) error {
			close(entered)
			<-release
			return nil
		})
	}()

	<-entered

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	var ran atomic.Bool
	err := logged.TxNamed(ctx, "logged_waiter", func(_ *db.Store) error {
		ran.Store(true)
		return nil
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.False(t, ran.Load())

	// Also verify the reverse direction: holding on logged blocks store.
	close(release)
	require.NoError(t, <-done)

	entered2 := make(chan struct{})
	release2 := make(chan struct{})
	done2 := make(chan error, 1)
	go func() {
		done2 <- logged.TxNamed(t.Context(), "logged_holder", func(_ *db.Store) error {
			close(entered2)
			<-release2
			return nil
		})
	}()

	<-entered2

	ctx2, cancel2 := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel2()

	err = store.RecordSync(ctx2, "espn", time.Now().UTC(), nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	close(release2)
	require.NoError(t, <-done2)
}

func TestWriteGateChunkedUpsertOddsInterleaves(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	week, err := store.UpsertWeek(t.Context(), 2026, 2, 1)
	require.NoError(t, err)
	now := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID:       "chunk-game-1",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  now.Add(5 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	// Build >2 chunks (upsertOddsBatchSize is 250).
	const totalRows = 600
	rows := make([]db.Odds, totalRows)
	for i := range totalRows {
		rows[i] = db.Odds{
			GameID:     "chunk-game-1",
			Book:       "draftkings",
			MarketType: "player_receiving_yds",
			PlayerName: fmt.Sprintf("Player %04d", i),
			Side:       "over",
			Line:       new(float64(i) + 0.5),
			Price:      -110,
			FetchedAt:  now,
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errs := make(chan error, 64)

	wg.Go(func() {
		if _, err := store.UpsertOdds(ctx, rows); err != nil {
			errs <- fmt.Errorf("chunked upsert odds: %w", err)
		}
	})

	// Hammer interactive writes alongside chunked UpsertOdds.
	for i := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if err := store.RecordSync(ctx, fmt.Sprintf("interactive-%d", id), now, nil); err != nil {
				errs <- fmt.Errorf("record sync %d: %w", id, err)
			}
		}(i)
	}

	wg.Go(func() {
		if err := store.TxNamed(ctx, "interactive_tx", func(tx *db.Store) error {
			return tx.RecordSync(ctx, "interactive-tx", now, nil)
		}); err != nil {
			errs <- fmt.Errorf("interactive tx: %w", err)
		}
	})

	wg.Wait()
	close(errs)

	var got []error
	for err := range errs {
		got = append(got, err)
	}
	require.Empty(t, got, "interactive writes must interleave cleanly with chunked UpsertOdds")

	saved, err := store.OddsForWeek(t.Context(), week.ID)
	require.NoError(t, err)
	assert.Len(t, saved, totalRows)
}
