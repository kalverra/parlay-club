package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestRunMigratesAnExistingDatabase(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "replica.db")
	require.NoError(t, os.WriteFile(path, nil, 0o600))

	var out bytes.Buffer
	require.NoError(t, run([]string{"--db", path}, &out, io.Discard))

	version := schemaVersionOf(t, path)
	assert.Positive(t, version)
	assert.Contains(t, out.String(), "schema 0 -> ")
}

func TestRunIsANoOpOnTheNewestSchema(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "replica.db")
	require.NoError(t, os.WriteFile(path, nil, 0o600))

	var first, second bytes.Buffer
	require.NoError(t, run([]string{"--db", path}, &first, io.Discard))
	require.NoError(t, run([]string{"--db", path}, &second, io.Discard))

	version := schemaVersionOf(t, path)
	assert.Contains(t, second.String(), "schema "+strconv.Itoa(version)+" -> "+strconv.Itoa(version))
}

func TestRunRequiresADBFlag(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	err := run(nil, &out, io.Discard)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--db is required")
}

func TestRunRefusesAMissingDatabase(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "typo.db")

	var out bytes.Buffer
	err := run([]string{"--db", path}, &out, io.Discard)

	require.Error(t, err)
	assert.NoFileExists(t, path, "a typo must not leave a fresh empty database behind")
}

func schemaVersionOf(t *testing.T, path string) int {
	t.Helper()

	database, err := db.OpenReadOnly(path)
	require.NoError(t, err)
	defer func() { _ = database.Close() }()

	version, err := schemaVersion(t.Context(), database)
	require.NoError(t, err)
	return version
}
