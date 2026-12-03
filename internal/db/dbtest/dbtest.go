// Package dbtest provides fast, isolated, pre-migrated SQLite databases for tests.
package dbtest

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

var snapshotBytes = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "parlay-dbtest-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	path := filepath.Join(dir, "template.db")
	database, err := db.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open template db: %w", err)
	}
	if err := db.Migrate(context.Background(), database); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("migrate template db: %w", err)
	}
	if _, err := database.ExecContext(context.Background(), "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("checkpoint template db: %w", err)
	}
	if err := database.Close(); err != nil {
		return nil, fmt.Errorf("close template db: %w", err)
	}

	// #nosec G304 -- path is created by os.MkdirTemp in this function.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read template db: %w", err)
	}
	return data, nil
})

// Open writes a fresh copy of the pre-migrated SQLite database into t.TempDir()
// and opens it with db.Open, registering cleanup on t.
func Open(t *testing.T) *sql.DB {
	t.Helper()

	data, err := snapshotBytes()
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "parlay.db")
	require.NoError(t, os.WriteFile(path, data, 0o600))

	database, err := db.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	_, err = database.ExecContext(t.Context(), "PRAGMA synchronous = OFF")
	require.NoError(t, err)
	return database
}

// OpenStore opens a pre-migrated database via Open and wraps it in a db.Store,
// registering cleanup on t.
func OpenStore(t *testing.T) (*db.Store, *sql.DB) {
	t.Helper()

	database := Open(t)
	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	return store, database
}
