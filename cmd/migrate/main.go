// Command migrate brings one SQLite database up to the newest embedded schema
// version and prints the version it reached.
//
// A tool that reads an older database with current code needs this first: a
// restored production replica predates the migrations in the commit that reads
// it, and the read-only readers (cmd/eval, internal/prodclone) never migrate.
// Run it on a throwaway copy, never on a live database:
//
//	cp replica.db scratch.db
//	go run ./cmd/migrate --db scratch.db
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("db", "", "path to an existing SQLite database, migrated in place")
	if err := fs.Parse(args); err != nil {
		return err
	}

	dbPath := strings.TrimSpace(*path)
	if dbPath == "" {
		return errors.New("--db is required")
	}
	// db.Open creates a missing file and migrates it to an empty schema, which
	// would turn a typo into a successful run against the wrong database.
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	ctx := context.Background()
	database, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = database.Close() }()

	before, err := schemaVersion(ctx, database)
	if err != nil {
		return err
	}
	if err := db.Migrate(ctx, database); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	after, err := schemaVersion(ctx, database)
	if err != nil {
		return err
	}
	// Callers hand the result to a read-only reader, which cannot replay a hot
	// write-ahead log, so leave a self-contained file behind.
	if _, err := database.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fmt.Errorf("checkpoint %s: %w", dbPath, err)
	}

	if _, err := fmt.Fprintf(stdout, "migrated %s: schema %d -> %d\n", dbPath, before, after); err != nil {
		return fmt.Errorf("write result: %w", err)
	}
	return nil
}

// schemaVersion reads the version SQLite keeps in the database header, which is
// where internal/db records the last migration it applied.
func schemaVersion(ctx context.Context, database *sql.DB) (int, error) {
	var version int
	if err := database.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}
