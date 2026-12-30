// Package prodclone turns a verified production backup into frozen, offline
// sandbox databases for one week: a "before" view, a "during" view, and the
// settled "after" view the backup already holds.
//
// Every stage is a plain copy of the backup with three changes:
//
//   - credentials are scrubbed (Google subjects, real emails, profile pictures,
//     and Web Push keys go away; names, slips, picks, and wagers stay);
//   - rewound stages drop rows that did not exist yet at the stage clock and
//     put games, legs, and slips back to the state the app would have shown at
//     that instant;
//   - a rewound stage rehydrates its pick board from the provider responses
//     production archived at or before the stage clock.
//
// Nothing here calls a provider. Every price, score, and live chance comes from
// rows the running app already stored.
package prodclone

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/db"
)

// Stage names. The name is also the output file name.
const (
	StageBefore = "before"
	StageDuring = "during"
	StageAfter  = "after"
)

// Stage is one frozen view of the clone.
type Stage struct {
	Name string
	Now  time.Time
	// Rewind is true for the stages that walk the backup back to Now. The
	// after stage keeps production's settled state and only scrubs it.
	Rewind bool
}

// Options configures Build.
type Options struct {
	// Source is the path to a verified production backup.
	Source string
	// OutDir receives one database file per stage.
	OutDir string
	// WeekID is the week to rewind, such as 2026216.
	WeekID int64
	// Before, During, and After override the derived stage clocks. A zero
	// value derives the clock from the week's kickoffs.
	Before time.Time
	During time.Time
	After  time.Time
	Logger zerolog.Logger
}

// Person is one scrubbed clone account, printed so a tester knows which
// synthetic email signs in as which real person.
type Person struct {
	ID     int64
	Name   string
	Email  string
	Groups []string
}

// StageReport summarizes one built stage.
type StageReport struct {
	Stage     string
	Path      string
	Now       time.Time
	Slips     int
	Legs      int
	OddsRows  int
	Snapshots int
	Scheduled int
	Live      int
	Final     int
	// ProdClocks counts live games whose clock came from production's own
	// recorded live-chance snapshots.
	ProdClocks int
	// ModelClocks counts live games whose clock came from the elapsed-time
	// model, because nobody had a pick on that game.
	ModelClocks int
}

// Report is what Build produced.
type Report struct {
	WeekID int64
	Source string
	Stages []StageReport
	People []Person
}

// Build writes one database per stage into opts.OutDir and reports what each
// one holds. It never writes to opts.Source.
func Build(ctx context.Context, opts Options) (Report, error) {
	if opts.Source == "" {
		return Report{}, errors.New("prodclone: source backup path is required")
	}
	if opts.OutDir == "" {
		return Report{}, errors.New("prodclone: output directory is required")
	}
	if opts.WeekID == 0 {
		return Report{}, errors.New("prodclone: week ID is required")
	}

	stages, err := planStages(ctx, opts)
	if err != nil {
		return Report{}, err
	}
	if err := os.MkdirAll(opts.OutDir, 0o750); err != nil {
		return Report{}, fmt.Errorf("prodclone: create %s: %w", opts.OutDir, err)
	}

	report := Report{WeekID: opts.WeekID, Source: opts.Source}
	for _, stage := range stages {
		path := filepath.Join(opts.OutDir, stage.Name+".db")
		if err := copyDatabase(ctx, opts.Source, path); err != nil {
			return Report{}, err
		}
		stageReport, people, err := prepare(ctx, path, opts.WeekID, stage, opts.Logger)
		if err != nil {
			return Report{}, fmt.Errorf("prodclone: %s stage: %w", stage.Name, err)
		}
		report.Stages = append(report.Stages, stageReport)
		if report.People == nil {
			report.People = people
		}
	}
	return report, nil
}

// planStages resolves the three stage clocks, deriving any the caller left
// unset from the week's kickoffs.
func planStages(ctx context.Context, opts Options) ([]Stage, error) {
	kickoffs, err := weekKickoffs(ctx, opts.Source, opts.WeekID)
	if err != nil {
		return nil, err
	}
	before, during, after := defaultInstants(kickoffs)
	if !opts.Before.IsZero() {
		before = opts.Before
	}
	if !opts.During.IsZero() {
		during = opts.During
	}
	if !opts.After.IsZero() {
		after = opts.After
	}
	if !before.Before(during) || !during.Before(after) {
		return nil, fmt.Errorf(
			"prodclone: stage clocks must increase, got before %s, during %s, after %s",
			before.Format(time.RFC3339), during.Format(time.RFC3339), after.Format(time.RFC3339),
		)
	}
	return []Stage{
		{Name: StageBefore, Now: before, Rewind: true},
		{Name: StageDuring, Now: during, Rewind: true},
		{Name: StageAfter, Now: after},
	}, nil
}

// weekKickoffs reads the week's kickoff times straight from the backup, so a
// missing week fails before any file is written.
func weekKickoffs(ctx context.Context, source string, weekID int64) ([]time.Time, error) {
	database, err := db.OpenReadOnly(source)
	if err != nil {
		return nil, fmt.Errorf("prodclone: open source: %w", err)
	}
	defer func() { _ = database.Close() }()

	rows, err := database.QueryContext(ctx, `SELECT kickoff_utc FROM games WHERE week_id = ?`, weekID)
	if err != nil {
		return nil, fmt.Errorf("prodclone: read week %d kickoffs: %w", weekID, err)
	}
	defer func() { _ = rows.Close() }()

	var kickoffs []time.Time
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("prodclone: scan kickoff: %w", err)
		}
		kickoff, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, fmt.Errorf("prodclone: parse kickoff %q: %w", raw, err)
		}
		kickoffs = append(kickoffs, kickoff.UTC())
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("prodclone: read kickoffs: %w", err)
	}
	if len(kickoffs) == 0 {
		return nil, fmt.Errorf("prodclone: week %d has no games in %s", weekID, source)
	}
	sort.Slice(kickoffs, func(i, j int) bool { return kickoffs[i].Before(kickoffs[j]) })
	return kickoffs, nil
}

// defaultInstants derives the three stage clocks from a week's kickoffs. The
// main slate is the kickoff time shared by the most games, which is the Sunday
// afternoon window the app is built around.
func defaultInstants(kickoffs []time.Time) (before, during, after time.Time) {
	counts := make(map[time.Time]int, len(kickoffs))
	best, bestCount := kickoffs[0], 0
	for _, kickoff := range kickoffs {
		slot := kickoff.Truncate(time.Minute)
		counts[slot]++
		if counts[slot] > bestCount || (counts[slot] == bestCount && slot.Before(best)) {
			best, bestCount = slot, counts[slot]
		}
	}
	latest := kickoffs[len(kickoffs)-1]
	return best.Add(-time.Hour), best.Add(150 * time.Minute), latest.Add(12 * time.Hour)
}

// copyDatabase checkpoints the backup's write-ahead log and copies the single
// file, so a stage never inherits a half-written WAL from the source.
func copyDatabase(ctx context.Context, source, target string) error {
	database, err := db.Open(source)
	if err != nil {
		return fmt.Errorf("prodclone: open source: %w", err)
	}
	if _, err := database.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		_ = database.Close()
		return fmt.Errorf("prodclone: checkpoint source: %w", err)
	}
	if err := database.Close(); err != nil {
		return fmt.Errorf("prodclone: close source: %w", err)
	}

	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(target + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("prodclone: remove %s: %w", target+suffix, err)
		}
	}

	// #nosec G304 -- source is a path the operator passed in.
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("prodclone: open source file: %w", err)
	}
	defer func() { _ = in.Close() }()

	// #nosec G304 -- target is derived from the operator's output directory.
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("prodclone: create %s: %w", target, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("prodclone: copy database: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("prodclone: close %s: %w", target, err)
	}
	return nil
}

// prepare migrates one copied stage database, scrubs it, rewinds it when the
// stage asks for it, and records the stage clock for the server to read.
func prepare(
	ctx context.Context,
	path string,
	weekID int64,
	stage Stage,
	logger zerolog.Logger,
) (StageReport, []Person, error) {
	database, err := db.Open(path)
	if err != nil {
		return StageReport{}, nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = database.Close() }()

	if err := db.Migrate(ctx, database); err != nil {
		return StageReport{}, nil, fmt.Errorf("migrate: %w", err)
	}
	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	if err := scrub(ctx, database); err != nil {
		return StageReport{}, nil, fmt.Errorf("scrub credentials: %w", err)
	}
	people, err := loadPeople(ctx, database)
	if err != nil {
		return StageReport{}, nil, fmt.Errorf("load people: %w", err)
	}

	report := StageReport{Stage: stage.Name, Path: path, Now: stage.Now}
	if stage.Rewind {
		counts, err := rewind(ctx, database, store, weekID, stage.Now, logger)
		if err != nil {
			return StageReport{}, nil, err
		}
		report.Scheduled = counts.scheduled
		report.Live = counts.live
		report.Final = counts.final
		report.ProdClocks = counts.prodClocks
		report.ModelClocks = counts.modelClocks
	}

	if err := writeState(ctx, database, weekID, stage); err != nil {
		return StageReport{}, nil, fmt.Errorf("record stage: %w", err)
	}
	if err := summarize(ctx, database, weekID, &report); err != nil {
		return StageReport{}, nil, fmt.Errorf("summarize: %w", err)
	}
	if _, err := database.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return StageReport{}, nil, fmt.Errorf("checkpoint %s: %w", path, err)
	}
	return report, people, nil
}

// scrub removes credentials and keeps everything a tester wants to look at.
// Real names, slip names, picks, activity, wagers, and bug reports stay.
func scrub(ctx context.Context, database *sql.DB) error {
	statements := []string{
		// A clone account signs in through the dev form, so the real address
		// goes away and a stable synthetic one takes its place.
		`UPDATE users
		 SET google_sub = NULL,
		     picture_url = NULL,
		     email = 'clone-' || id || '@clone.test'`,
		// Web Push endpoints and keys are live credentials.
		`DELETE FROM push_subscriptions`,
		`DELETE FROM push_log`,
		// Litestream's bookkeeping tables mean nothing in a copy.
		`DROP TABLE IF EXISTS _litestream_lock`,
		`DROP TABLE IF EXISTS _litestream_seq`,
	}
	for _, statement := range statements {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("%s: %w", firstLine(statement), err)
		}
	}
	return nil
}

// loadPeople lists the scrubbed accounts and the groups they belong to.
func loadPeople(ctx context.Context, database *sql.DB) ([]Person, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT u.id, u.name, u.email, g.name
		FROM users u
		LEFT JOIN group_members gm ON gm.user_id = u.id
		LEFT JOIN groups g ON g.id = gm.group_id
		ORDER BY u.id, g.name`)
	if err != nil {
		return nil, fmt.Errorf("query people: %w", err)
	}
	defer func() { _ = rows.Close() }()

	byID := make(map[int64]*Person)
	var order []int64
	for rows.Next() {
		var (
			id     int64
			name   string
			email  string
			group  sql.NullString
			person *Person
		)
		if err := rows.Scan(&id, &name, &email, &group); err != nil {
			return nil, fmt.Errorf("scan person: %w", err)
		}
		person, ok := byID[id]
		if !ok {
			person = &Person{ID: id, Name: name, Email: email}
			byID[id] = person
			order = append(order, id)
		}
		if group.Valid && group.String != "" {
			person.Groups = append(person.Groups, group.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read people: %w", err)
	}

	people := make([]Person, 0, len(order))
	for _, id := range order {
		people = append(people, *byID[id])
	}
	return people, nil
}

// writeState records the stage clock in a clone-only table the server reads at
// boot, so running a stage never needs the clock passed by hand.
func writeState(ctx context.Context, database *sql.DB, weekID int64, stage Stage) error {
	if _, err := database.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS prod_clone_state (
			id       INTEGER PRIMARY KEY CHECK (id = 1),
			stage    TEXT NOT NULL,
			now_utc  TEXT NOT NULL,
			week_id  INTEGER NOT NULL
		)`); err != nil {
		return fmt.Errorf("create state table: %w", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO prod_clone_state (id, stage, now_utc, week_id)
		VALUES (1, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET stage = excluded.stage, now_utc = excluded.now_utc, week_id = excluded.week_id`,
		stage.Name, stage.Now.UTC().Format(time.RFC3339), weekID,
	); err != nil {
		return fmt.Errorf("write state row: %w", err)
	}
	return nil
}

// State is the stage clock one clone database carries.
type State struct {
	Stage  string
	Now    time.Time
	WeekID int64
}

// ErrNoState reports that a database is not a clone stage.
var ErrNoState = errors.New("prodclone: no prod_clone_state row")

// LoadState reads the stage clock a clone database carries.
func LoadState(ctx context.Context, database *sql.DB) (State, error) {
	var (
		stage  string
		nowRaw string
		weekID int64
	)
	err := database.QueryRowContext(ctx, `SELECT stage, now_utc, week_id FROM prod_clone_state WHERE id = 1`).
		Scan(&stage, &nowRaw, &weekID)
	if errors.Is(err, sql.ErrNoRows) {
		return State{}, ErrNoState
	}
	if err != nil {
		return State{}, fmt.Errorf("read prod_clone_state: %w", err)
	}
	now, err := time.Parse(time.RFC3339, nowRaw)
	if err != nil {
		return State{}, fmt.Errorf("parse stage clock %q: %w", nowRaw, err)
	}
	return State{Stage: stage, Now: now.UTC(), WeekID: weekID}, nil
}

// summarize fills the row counts a report shows.
func summarize(ctx context.Context, database *sql.DB, weekID int64, report *StageReport) error {
	counts := []struct {
		query string
		args  []any
		into  *int
	}{
		{`SELECT COUNT(*) FROM slips WHERE week_id = ?`, []any{weekID}, &report.Slips},
		{
			`SELECT COUNT(*) FROM legs WHERE slip_id IN (SELECT id FROM slips WHERE week_id = ?)`,
			[]any{weekID},
			&report.Legs,
		},
		{
			`SELECT COUNT(*) FROM odds WHERE game_id IN (SELECT id FROM games WHERE week_id = ?)`,
			[]any{weekID},
			&report.OddsRows,
		},
		{
			`SELECT COUNT(*) FROM live_prob_snapshots
			 WHERE slip_id IN (SELECT id FROM slips WHERE week_id = ?)`,
			[]any{weekID},
			&report.Snapshots,
		},
	}
	for _, count := range counts {
		if err := database.QueryRowContext(ctx, count.query, count.args...).Scan(count.into); err != nil {
			return fmt.Errorf("count rows: %w", err)
		}
	}
	if report.Stage == StageAfter {
		// The after stage never rewinds, so count production's own game
		// states instead of the derived ones.
		rows, err := database.QueryContext(ctx,
			`SELECT status, COUNT(*) FROM games WHERE week_id = ? GROUP BY status`, weekID)
		if err != nil {
			return fmt.Errorf("count games: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var status string
			var n int
			if err := rows.Scan(&status, &n); err != nil {
				return fmt.Errorf("scan game status: %w", err)
			}
			switch status {
			case "SCHEDULED":
				report.Scheduled = n
			case "LIVE":
				report.Live = n
			case "FINAL":
				report.Final = n
			}
		}
		return rows.Err()
	}
	return nil
}

// firstLine returns the first line of a SQL statement, for error messages.
func firstLine(statement string) string {
	for i, r := range statement {
		if r == '\n' {
			return statement[:i]
		}
	}
	return statement
}
