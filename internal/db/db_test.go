package db_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

// openTestDB opens a fresh database file under the test's temp dir with fsync
// disabled so migration and store tests avoid per-transaction disk flushes.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	database, err := db.Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	_, err = database.ExecContext(t.Context(), "PRAGMA synchronous = OFF")
	require.NoError(t, err)

	return database
}

func TestOpenAppliesPragmas(t *testing.T) {
	t.Parallel()

	database, err := db.Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })

	tests := map[string]string{
		"journal_mode": "wal",
		"foreign_keys": "1",
		"busy_timeout": "30000",
		"synchronous":  "1",
	}
	for pragma, want := range tests {
		var got string
		require.NoError(t, database.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&got), pragma)
		assert.Equal(t, want, got, pragma)
	}
}

func TestOpenEnforcesForeignKeys(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	_, err := database.ExecContext(t.Context(), "CREATE TABLE parent (id INTEGER PRIMARY KEY)")
	require.NoError(t, err)
	_, err = database.ExecContext(
		t.Context(),
		"CREATE TABLE child (parent_id INTEGER NOT NULL REFERENCES parent(id))",
	)
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), "INSERT INTO child (parent_id) VALUES (1)")
	require.Error(t, err, "a child row without a parent must be rejected")
}

func TestOpenCapsPoolAtOneConnection(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	assert.Equal(t, 1, database.Stats().MaxOpenConnections)
}

func TestOpenCreatesMissingDirectory(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "data", "parlay.db")
	database, err := db.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })

	_, err = os.Stat(path)
	require.NoError(t, err, "the database file must exist after Open")
}

func TestOpenAcceptsRelativePath(t *testing.T) {
	t.Parallel()

	abs := filepath.Join(t.TempDir(), "data", "parlay.db")
	cwd, err := os.Getwd()
	require.NoError(t, err)
	rel, err := filepath.Rel(cwd, abs)
	require.NoError(t, err)

	database, err := db.Open(rel)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })

	_, err = os.Stat(abs)
	require.NoError(t, err, "the database must land at the path Open was given")
}

func TestOpenFailsWhenDirectoryCannotBeCreated(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("not a directory"), 0o600))

	_, err := db.Open(filepath.Join(blocker, "parlay.db"))
	require.Error(t, err)
}

func TestStoreOpensReadPoolForFileDB(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	readDB := store.ReadDB()
	require.NotSame(t, database, readDB, "file-backed store must use a separate read pool")
	assert.Equal(t, 4, readDB.Stats().MaxOpenConnections)

	var queryOnly string
	require.NoError(t, readDB.QueryRowContext(t.Context(), "PRAGMA query_only").Scan(&queryOnly))
	assert.Equal(t, "1", queryOnly)

	var busyTimeout string
	require.NoError(t, readDB.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&busyTimeout))
	assert.Equal(t, "30000", busyTimeout)

	_, err := readDB.ExecContext(t.Context(), "CREATE TABLE should_fail (id INTEGER PRIMARY KEY)")
	require.Error(t, err, "read pool must reject writes")
}

func TestStoreFallsBackToSingleHandleForMemoryDB(t *testing.T) {
	t.Parallel()

	database, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	require.NoError(t, db.Migrate(t.Context(), database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	assert.Same(t, database, store.ReadDB(), "in-memory store must reuse the single handle")
	assert.Equal(t, 1, store.ReadDB().Stats().MaxOpenConnections)

	week, err := store.UpsertWeek(t.Context(), 2026, 2, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID:       "mem-game-1",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	changed, err := store.UpsertOdds(t.Context(), []db.Odds{{
		GameID:     "mem-game-1",
		Book:       "draftkings",
		MarketType: "spread",
		Team:       "BUF",
		Side:       "home",
		Price:      -110,
		FetchedAt:  time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC),
	}})
	require.NoError(t, err)
	assert.True(t, changed)

	got, err := store.OddsForWeek(t.Context(), week.ID)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, -110, got[0].Price)
}

func TestConcurrentReadsDuringWrite(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	week, err := store.UpsertWeek(t.Context(), 2026, 2, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(t.Context(), db.Game{
		ID:       "wal-game-1",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Kickoff:  time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	initialFetchedAt := time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC)
	changed, err := store.UpsertOdds(t.Context(), []db.Odds{{
		GameID:     "wal-game-1",
		Book:       "draftkings",
		MarketType: "spread",
		Team:       "BUF",
		Side:       "home",
		Price:      -110,
		FetchedAt:  initialFetchedAt,
	}})
	require.NoError(t, err)
	require.True(t, changed)

	txStarted := make(chan struct{})
	releaseTx := make(chan struct{})
	txDone := make(chan error, 1)

	go func() {
		txDone <- store.Tx(t.Context(), func(tx *db.Store) error {
			_, err := tx.UpsertOdds(t.Context(), []db.Odds{{
				GameID:     "wal-game-1",
				Book:       "draftkings",
				MarketType: "spread",
				Team:       "BUF",
				Side:       "home",
				Price:      -115,
				FetchedAt:  initialFetchedAt.Add(time.Minute),
			}})
			close(txStarted)
			<-releaseTx
			return err
		})
	}()

	<-txStarted

	// Parallel reads must complete without waiting for the open write tx.
	const readers = 8
	var wg sync.WaitGroup
	readErrs := make(chan error, readers)
	readPrices := make(chan int, readers)

	readCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	for range readers {
		wg.Go(func() {
			rows, err := store.OddsForWeek(readCtx, week.ID)
			if err != nil {
				readErrs <- err
				return
			}
			if len(rows) != 1 {
				readErrs <- assert.AnError
				return
			}
			readPrices <- rows[0].Price
		})
	}

	wg.Wait()
	close(readErrs)
	close(readPrices)

	for err := range readErrs {
		require.NoError(t, err)
	}
	for price := range readPrices {
		assert.Equal(t, -110, price, "readers must see the committed pre-tx snapshot")
	}

	close(releaseTx)
	require.NoError(t, <-txDone)

	after, err := store.OddsForWeek(t.Context(), week.ID)
	require.NoError(t, err)
	require.Len(t, after, 1)
	assert.Equal(t, -115, after[0].Price, "readers must see the new price once committed")
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestTxNamedLogsSlowWaitAndExec(t *testing.T) {
	t.Parallel()

	var logBuf syncBuffer
	logger := zerolog.New(&logBuf)
	store := db.NewStore(openTestDB(t)).WithLogger(logger)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	holderStarted := make(chan struct{})
	holderDone := make(chan error, 1)
	go func() {
		holderDone <- store.TxNamed(t.Context(), "holder_op", func(_ *db.Store) error {
			close(holderStarted)
			time.Sleep(140 * time.Millisecond)
			return nil
		})
	}()

	<-holderStarted
	require.NoError(t, store.TxNamed(t.Context(), "waiter_op", func(_ *db.Store) error {
		return nil
	}))
	require.NoError(t, <-holderDone)

	type logEntry struct {
		Level      string  `json:"level"`
		Msg        string  `json:"message"`
		Op         string  `json:"op"`
		DurationMS float64 `json:"duration_ms"`
		WaitMS     float64 `json:"wait_ms"`
		ExecMS     float64 `json:"exec_ms"`
	}

	entries := make(map[string]logEntry)
	for line := range strings.SplitSeq(strings.TrimSpace(logBuf.String()), "\n") {
		if line == "" {
			continue
		}
		var e logEntry
		require.NoError(t, json.Unmarshal([]byte(line), &e))
		if e.Msg == "slow sqlite tx" {
			entries[e.Op] = e
		}
	}

	holder, ok := entries["holder_op"]
	require.True(t, ok, "expected slow sqlite tx log for holder_op, got: %s", logBuf.String())
	assert.Equal(t, "warn", holder.Level)
	assert.GreaterOrEqual(t, holder.ExecMS, 100.0)
	assert.Less(t, holder.WaitMS, holder.ExecMS)
	assert.InDelta(t, holder.WaitMS+holder.ExecMS, holder.DurationMS, 0.01)

	waiter, ok := entries["waiter_op"]
	require.True(t, ok, "expected slow sqlite tx log for waiter_op, got: %s", logBuf.String())
	assert.Equal(t, "warn", waiter.Level)
	assert.GreaterOrEqual(t, waiter.WaitMS, 80.0)
	assert.Less(t, waiter.ExecMS, waiter.WaitMS)
	assert.InDelta(t, waiter.WaitMS+waiter.ExecMS, waiter.DurationMS, 0.01)
}
