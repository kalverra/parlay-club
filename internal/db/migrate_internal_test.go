package db

import (
	"database/sql"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openTestDB opens a fresh database file under the test's temp dir with fsync
// disabled so migration tests avoid per-transaction disk flushes.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	database, err := Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	_, err = database.ExecContext(t.Context(), "PRAGMA synchronous = OFF")
	require.NoError(t, err)

	return database
}

func TestMigrateAppliesMigrationsInOrder(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	fsys := fstest.MapFS{
		"m/0001_one.sql": {Data: []byte("CREATE TABLE one (id INTEGER PRIMARY KEY);")},
		"m/0002_two.sql": {Data: []byte("CREATE TABLE two (id INTEGER PRIMARY KEY);")},
		"m/0003_three.sql": {Data: []byte(
			"CREATE TABLE three (id INTEGER PRIMARY KEY, two_id INTEGER REFERENCES two(id));",
		)},
	}

	require.NoError(t, migrate(t.Context(), database, fsys, "m"))

	// three has a foreign key to two, so it only applies after two.
	for _, table := range []string{"one", "two", "three"} {
		assert.True(t, hasTable(t, database, table), table)
	}
	assert.Equal(t, 3, userVersionOf(t, database))
}

func TestMigrateSkipsAppliedMigrations(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	setUserVersion(t, database, 1)
	fsys := fstest.MapFS{
		"m/0001_one.sql": {Data: []byte("CREATE TABLE one (id INTEGER PRIMARY KEY);")},
		"m/0002_two.sql": {Data: []byte("CREATE TABLE two (id INTEGER PRIMARY KEY);")},
	}

	require.NoError(t, migrate(t.Context(), database, fsys, "m"))

	assert.False(t, hasTable(t, database, "one"), "an applied migration must not run again")
	assert.True(t, hasTable(t, database, "two"))
	assert.Equal(t, 2, userVersionOf(t, database))
}

func TestMigrateRollsBackFailedMigration(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	fsys := fstest.MapFS{
		"m/0001_broken.sql": {Data: []byte(
			"CREATE TABLE half (id INTEGER PRIMARY KEY); THIS IS NOT SQL;",
		)},
	}

	require.Error(t, migrate(t.Context(), database, fsys, "m"))

	assert.False(t, hasTable(t, database, "half"), "a failed migration must leave no tables behind")
	assert.Equal(t, 0, userVersionOf(t, database))
}

// TestMigration0002PreservesData applies 0001, seeds every table that points at
// users, then runs the real migrations. The users rebuild must keep rows and
// foreign keys intact.
func TestMigration0002PreservesData(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	script, err := fs.ReadFile(migrations, path.Join(migrationsDir, "0001_init.sql"))
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), string(script))
	require.NoError(t, err)
	setUserVersion(t, database, 1)

	_, err = database.ExecContext(t.Context(), seed0001Data)
	require.NoError(t, err)

	require.NoError(t, Migrate(t.Context(), database))

	assert.Equal(t, 49, userVersionOf(t, database))
	counts := map[string]int{
		"SELECT count(*) FROM users":                2,
		"SELECT count(*) FROM groups":               1,
		"SELECT count(*) FROM group_members":        2,
		"SELECT count(*) FROM group_slip_schedules": 1,
		"SELECT count(*) FROM weeks":                1,
		"SELECT count(*) FROM games":                1,
		"SELECT count(*) FROM slips":                1,
		"SELECT count(*) FROM slip_members":         2,
		"SELECT count(*) FROM legs":                 2,
		"SELECT count(*) FROM wagers":               2,
		"SELECT count(*) FROM activity":             2,
	}
	for query, want := range counts {
		assert.Equal(t, want, countRows(t, database, query), query)
	}

	var (
		name      string
		color     string
		homeBook  sql.NullString
		active    bool
		createdAt string
		googleSub sql.NullString
		email     sql.NullString
		picture   sql.NullString
	)
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT name, avatar_color, home_book, active, created_at, google_sub, email, picture_url
		FROM users
		WHERE id = 1`).Scan(
		&name, &color, &homeBook, &active, &createdAt, &googleSub, &email, &picture,
	))
	assert.Equal(t, "Ada", name)
	assert.Equal(t, "sky", color)
	assert.False(t, homeBook.Valid)
	assert.True(t, active)
	assert.Equal(t, "2026-01-02T03:04:05Z", createdAt)
	assert.False(t, googleSub.Valid)
	assert.False(t, email.Valid)
	assert.False(t, picture.Valid)

	var selection string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT selection FROM legs WHERE id = 2").Scan(&selection))
	assert.Equal(t, "OVER 44.5", selection)

	var stake, boost float64
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT stake, boost_pct FROM wagers WHERE slip_id = 1 AND user_id = 2").Scan(&stake, &boost))
	assert.InDelta(t, 25.0, stake, 0)
	assert.InDelta(t, 10.0, boost, 0)

	var message string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT message FROM activity WHERE user_id IS NULL").Scan(&message))
	assert.Equal(t, "system note", message)

	var slateScope string
	var scheduleID sql.NullInt64
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT slate_scope, schedule_id FROM slips WHERE id = 1").Scan(&slateScope, &scheduleID))
	assert.Equal(t, "sunday_main", slateScope)
	assert.True(t, scheduleID.Valid, "backfill must link existing slip to schedule")

	var schedName, schedScope string
	var schedLegs, schedActive int
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT name, slate_scope, legs_per_member, is_active FROM group_slip_schedules WHERE group_id = 1").Scan(
		&schedName, &schedScope, &schedLegs, &schedActive,
	))
	assert.Equal(t, "Main Sunday Slip", schedName)
	assert.Equal(t, "sunday_main", schedScope)
	assert.Equal(t, 2, schedLegs)
	assert.Equal(t, 1, schedActive)

	assert.Empty(t, foreignKeyProblems(t, database), "the rebuild must keep every foreign key valid")

	_, err = database.ExecContext(t.Context(),
		"INSERT INTO users (name, avatar_color) VALUES ('ada', 'amber')")
	require.NoError(t, err, "display names may now repeat, ignoring case")

	_, err = database.ExecContext(t.Context(),
		"UPDATE users SET google_sub = 'google-1' WHERE id = 1")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"UPDATE users SET google_sub = 'google-1' WHERE id = 2")
	require.Error(t, err, "google_sub is unique")

	_, err = database.ExecContext(t.Context(), "UPDATE users SET email = 'ada@example.com' WHERE id = 1")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), "UPDATE users SET email = 'ADA@EXAMPLE.COM' WHERE id = 2")
	require.Error(t, err, "email is unique ignoring case")
}

func TestMigrateDisableFKRollsBackOnViolationAndRestoresPragma(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	fsys := fstest.MapFS{
		"m/0001_init.sql": {Data: []byte(`
			CREATE TABLE parents (id INTEGER PRIMARY KEY);
			CREATE TABLE children (id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL REFERENCES parents(id));
			INSERT INTO parents (id) VALUES (1);
			INSERT INTO children (id, parent_id) VALUES (10, 1);
		`)},
		"m/0002_break_fk.sql": {Data: []byte(`
			DROP TABLE parents;
			CREATE TABLE parents (id INTEGER PRIMARY KEY);
		`)},
	}

	fsysInit := fstest.MapFS{
		"m/0001_init.sql": fsys["m/0001_init.sql"],
	}
	require.NoError(t, migrateWithOptions(t.Context(), database, fsysInit, "m", nil, nil))
	err := migrateWithOptions(t.Context(), database, fsys, "m", nil, map[int]bool{2: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "foreign key check")

	assert.Equal(t, 1, userVersionOf(t, database))
	assert.Equal(t, 1, countRows(t, database, "SELECT count(*) FROM parents"))
	assert.Equal(t, 1, countRows(t, database, "SELECT count(*) FROM children"))

	var fkEnabled int
	require.NoError(t, database.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&fkEnabled))
	assert.Equal(t, 1, fkEnabled)
}

func TestMigration0045WidensLegsPerMemberAndPreservesChildren(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	// Apply all migrations up through 44.
	list, err := migrationList(migrations, migrationsDir)
	require.NoError(t, err)
	for _, m := range list {
		if m.version >= 45 {
			continue
		}
		require.NoError(t, apply(t.Context(), database, migrations, migrationsDir, m, nil, false))
	}
	assert.Equal(t, 44, userVersionOf(t, database))

	// Seed parent rows, a slip with non-default columns, and every child table
	// referencing slips (plus leg_votes referencing legs).
	_, err = database.ExecContext(t.Context(), seed0044SlipData)
	require.NoError(t, err)

	require.NoError(t, Migrate(t.Context(), database))

	assert.Equal(t, 49, userVersionOf(t, database))
	assert.Empty(t, foreignKeyProblems(t, database))

	var fkEnabled int
	require.NoError(t, database.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&fkEnabled))
	assert.Equal(t, 1, fkEnabled)

	counts := map[string]int{
		"SELECT count(*) FROM slips":               1,
		"SELECT count(*) FROM slip_members":        2,
		"SELECT count(*) FROM legs":                2,
		"SELECT count(*) FROM leg_votes":           1,
		"SELECT count(*) FROM wagers":              2,
		"SELECT count(*) FROM activity":            2,
		"SELECT count(*) FROM slip_games":          1,
		"SELECT count(*) FROM reminder_tasks":      1,
		"SELECT count(*) FROM slip_risk_votes":     1,
		"SELECT count(*) FROM live_prob_snapshots": 1,
	}
	for query, want := range counts {
		assert.Equal(t, want, countRows(t, database, query), query)
	}

	// Verify every preserved slip column.
	var (
		name         string
		legsPerMem   int
		status       string
		result       string
		slateScope   string
		scheduleID   sql.NullInt64
		shareToken   sql.NullString
		mode         string
		chanceRule   string
		chanceMinPct sql.NullInt64
		chanceMaxPct sql.NullInt64
	)
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT name, legs_per_member, status, result, slate_scope, schedule_id,
		       share_token, mode, chance_rule, chance_min_pct, chance_max_pct
		FROM slips WHERE id = 1
	`).Scan(&name, &legsPerMem, &status, &result, &slateScope, &scheduleID,
		&shareToken, &mode, &chanceRule, &chanceMinPct, &chanceMaxPct))
	assert.Equal(t, "Sunday Six", name)
	assert.Equal(t, 3, legsPerMem)
	assert.Equal(t, "OPEN", status)
	assert.Equal(t, "PENDING", result)
	assert.Equal(t, "custom", slateScope)
	assert.True(t, scheduleID.Valid)
	assert.Equal(t, int64(1), scheduleID.Int64)
	assert.True(t, shareToken.Valid)
	assert.Equal(t, "tok-abc", shareToken.String)
	assert.Equal(t, "versus", mode)
	assert.Equal(t, "per_leg", chanceRule)
	assert.Equal(t, int64(25), chanceMinPct.Int64)
	assert.Equal(t, int64(75), chanceMaxPct.Int64)

	// Verify widened legs_per_member CHECK constraint accepts 1..20 and rejects 0 and 21.
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO slips (id, group_id, week_id, name, legs_per_member) VALUES (2, 1, 2026001, 'Ten Legger', 10)")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO slips (id, group_id, week_id, name, legs_per_member) VALUES (3, 1, 2026001, 'Twenty Legger', 20)")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO slips (id, group_id, week_id, name, legs_per_member) VALUES (4, 1, 2026001, 'Zero Legger', 0)")
	require.Error(t, err)
	_, err = database.ExecContext(
		t.Context(),
		"INSERT INTO slips (id, group_id, week_id, name, legs_per_member) VALUES (5, 1, 2026001, 'Twenty One Legger', 21)",
	)
	require.Error(t, err)

	// Verify recreated indexes exist and unique share_token is enforced.
	assert.Equal(t, 2, countRows(t, database, `
		SELECT count(*) FROM sqlite_master
		WHERE type = 'index' AND tbl_name = 'slips'
		  AND name IN ('idx_slips_schedule_id', 'idx_slips_share_token')
	`))
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO slips (id, group_id, week_id, name, share_token) VALUES (6, 1, 2026001, 'Dup Token', 'tok-abc')")
	require.Error(t, err)
}

const seed0044SlipData = seed0001Data + `
INSERT INTO group_slip_schedules (id, group_id, name, slate_scope, legs_per_member, is_active)
VALUES (1, 1, 'Main Sunday Slip', 'sunday_main', 2, 1);

UPDATE slips
SET legs_per_member = 3,
    slate_scope = 'custom',
    schedule_id = 1,
    share_token = 'tok-abc',
    mode = 'versus',
    chance_rule = 'per_leg',
    chance_min_pct = 25,
    chance_max_pct = 75
WHERE id = 1;

INSERT INTO slip_games (slip_id, game_id) VALUES (1, 'game-1');
INSERT INTO leg_votes (leg_id, user_id, value, updated_at) VALUES (1, 2, 1, '2026-09-10T16:00:00Z');
INSERT INTO reminder_tasks (slip_id, lead_minutes, start_utc, scheduled_at)
VALUES (1, 15, '2026-09-10T17:00:00Z', '2026-09-10T16:45:00Z');
INSERT INTO slip_risk_votes (slip_id, user_id, risk_mode, updated_at)
VALUES (1, 1, 'balanced', '2026-09-10T16:00:00Z');
INSERT INTO live_prob_snapshots (slip_id, leg_id, recorded_at, prob_bps, state, clock_label)
VALUES (1, 1, '2026-09-10T17:05:00Z', 5200, 'LIVE', 'Q1 10:00');
`

// seed0001Data fills every table that references users so the rebuild has rows
// to preserve.
const seed0001Data = `
INSERT INTO users (id, name, avatar_color, home_book, active, created_at) VALUES
  (1, 'Ada', 'sky', NULL, 1, '2026-01-02T03:04:05Z'),
  (2, 'Bob', 'rose', 'draftkings', 0, '2026-01-03T04:05:06Z');

INSERT INTO groups (id, name, invite_token) VALUES
  (1, 'Sunday Parlay Club', '00112233445566778899aabbccddeeff');

INSERT INTO group_members (group_id, user_id) VALUES (1, 1), (1, 2);

INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026001, 2026, 2, 1);

INSERT INTO games (
  id, week_id, home_team, away_team, home_name, away_name, home_espn_id, away_espn_id,
  kickoff_utc, status, is_indoor, updated_at
) VALUES (
  'game-1', 2026001, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins', '2', '15',
  '2026-09-10T17:00:00Z', 'SCHEDULED', 1, '2026-09-01T00:00:00Z'
);

INSERT INTO slips (id, group_id, week_id, name) VALUES (1, 1, 2026001, 'Sunday Six');

INSERT INTO slip_members (slip_id, user_id, locked_at) VALUES
  (1, 1, '2026-09-10T16:00:00Z'),
  (1, 2, NULL);

INSERT INTO legs (id, slip_id, user_id, game_id, market_type, selection, odds) VALUES
  (1, 1, 1, 'game-1', 'MONEYLINE', 'BUF', -110),
  (2, 1, 2, 'game-1', 'TOTAL', 'OVER 44.5', -105);

INSERT INTO wagers (slip_id, user_id, book, stake, odds, boost_pct) VALUES
  (1, 1, 'draftkings', 50, -110, 0),
  (1, 2, NULL, 25, 105, 10);

INSERT INTO activity (slip_id, user_id, message) VALUES
  (1, 1, 'created the slip'),
  (1, NULL, 'system note');
`

// countRows runs a count query and returns its value.
func countRows(t *testing.T, database *sql.DB, query string) int {
	t.Helper()

	var count int
	require.NoError(t, database.QueryRowContext(t.Context(), query).Scan(&count))
	return count
}

// foreignKeyProblems returns every row PRAGMA foreign_key_check reports.
func foreignKeyProblems(t *testing.T, database *sql.DB) []string {
	t.Helper()

	rows, err := database.QueryContext(t.Context(), "PRAGMA foreign_key_check")
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()

	var problems []string
	for rows.Next() {
		var (
			table  string
			rowID  int64
			parent string
			fkID   int64
		)
		require.NoError(t, rows.Scan(&table, &rowID, &parent, &fkID))
		problems = append(problems, table)
	}
	require.NoError(t, rows.Err())
	return problems
}

func setUserVersion(t *testing.T, database *sql.DB, version int) {
	t.Helper()

	_, err := database.ExecContext(t.Context(), "PRAGMA user_version = "+strconv.Itoa(version))
	require.NoError(t, err)
}

func userVersionOf(t *testing.T, database *sql.DB) int {
	t.Helper()

	var version int
	require.NoError(t, database.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version))
	return version
}

func hasTable(t *testing.T, database *sql.DB, name string) bool {
	t.Helper()

	var count int
	err := database.QueryRowContext(
		t.Context(),
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?",
		name,
	).Scan(&count)
	require.NoError(t, err)
	return count == 1
}
