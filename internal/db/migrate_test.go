package db_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

// latestSchemaVersion is the version the last migration records.
const latestSchemaVersion = 55

func TestMigrateFreshDatabase(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))
	assert.ElementsMatch(t, []string{
		"activity",
		"api_bodies",
		"api_responses",
		"bankroll_entries",
		"bankroll_settings",
		"bug_reports",
		"games",
		"group_members",
		"group_slip_schedule_skips",
		"group_slip_schedules",
		"groups",
		"historical_lines",
		"leg_placement_snapshots",
		"leg_votes",
		"legs",
		"live_prob_snapshots",
		"nflverse_player_aliases",
		"nflverse_player_ids",
		"nflverse_player_weeks",
		"nflverse_team_weeks",
		"notification_prefs",
		"odds",
		"odds_history",
		"pickem_picks",
		"player_gamelogs",
		"player_matches",
		"push_log",
		"push_subscriptions",
		"reminder_tasks",
		"result_checks",
		"roster_players",
		"slip_games",
		"slip_members",
		"slip_risk_votes",
		"slips",
		"sync_state",
		"users",
		"wagers",
		"weeks",
	}, tableNames(t, database))
}

func TestMigrateRerunKeepsVersionAndData(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))
	_, err := database.ExecContext(t.Context(), "INSERT INTO users (name, avatar_color) VALUES ('Ada', 'sky')")
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))

	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))
	assert.Equal(t, 1, userCount(t, database))
}

func TestMigration0009MultiSlipEvents(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	// Create group, week, and slip without specifying slate_scope.
	_, err := database.ExecContext(t.Context(),
		"INSERT INTO groups (id, name, invite_token) VALUES (10, 'Club 10', 'token-10')")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026201, 2026, 2, 1)")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO slips (id, group_id, week_id, name) VALUES (100, 10, 2026201, 'Week 1 Slip')")
	require.NoError(t, err)

	// slate_scope must default to 'sunday_main'.
	var slateScope string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT slate_scope FROM slips WHERE id = 100").Scan(&slateScope))
	assert.Equal(t, "sunday_main", slateScope)

	// Inserting custom slate_scope on slips works.
	_, err = database.ExecContext(
		t.Context(),
		"INSERT INTO slips (id, group_id, week_id, name, slate_scope) VALUES (101, 10, 2026201, 'Thursday Slip', 'thursday')",
	)
	require.NoError(t, err)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT slate_scope FROM slips WHERE id = 101").Scan(&slateScope))
	assert.Equal(t, "thursday", slateScope)

	// Insert into group_slip_schedules.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO group_slip_schedules (group_id, name, slate_scope, legs_per_member, is_active)
		VALUES (10, 'Main Sunday Slip', 'sunday_main', 2, 1)`)
	require.NoError(t, err)

	// UNIQUE (group_id, name) constraint prevents duplicate names.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO group_slip_schedules (group_id, name, slate_scope, legs_per_member, is_active)
		VALUES (10, 'Main Sunday Slip', 'sunday_main', 2, 1)`)
	require.Error(t, err, "duplicate schedule name in same group must fail")

	// legs_per_member CHECK constraint (1 to 5).
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO group_slip_schedules (group_id, name, slate_scope, legs_per_member, is_active)
		VALUES (10, 'Too Few Legs', 'sunday_main', 0, 1)`)
	require.Error(t, err, "legs_per_member < 1 must violate CHECK")

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO group_slip_schedules (group_id, name, slate_scope, legs_per_member, is_active)
		VALUES (10, 'Too Many Legs', 'sunday_main', 6, 1)`)
	require.Error(t, err, "legs_per_member > 5 must violate CHECK")

	// is_active CHECK constraint (0 or 1).
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO group_slip_schedules (group_id, name, slate_scope, legs_per_member, is_active)
		VALUES (10, 'Invalid Active', 'sunday_main', 2, 2)`)
	require.Error(t, err, "is_active not in (0, 1) must violate CHECK")

	// CASCADE on group delete.
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO groups (id, name, invite_token) VALUES (11, 'Club 11', 'token-11')")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO group_slip_schedules (group_id, name, slate_scope, legs_per_member, is_active)
		VALUES (11, 'Club 11 Schedule', 'sunday_main', 2, 1)`)
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), "DELETE FROM groups WHERE id = 11")
	require.NoError(t, err)

	var schedCount int
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT count(*) FROM group_slip_schedules WHERE group_id = 11").Scan(&schedCount))
	assert.Equal(t, 0, schedCount, "deleting group must cascade to schedules")
}

func TestMigrationUpgradePathEnsureWeekSlipsSingleSlip(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0008 manually
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0009" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 8")
	require.NoError(t, err)

	// Seed pre-0009 data: group, user, week, and a slip with a differently-named slip "Week 9 Sandbox"
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color, active) VALUES (1, 'Ada', 'sky', 1);
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Sunday Club', 'token-1');
		INSERT INTO group_members (group_id, user_id) VALUES (1, 1);
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026209, 2026, 2, 9);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026209, 'Week 9 Sandbox');
		INSERT INTO slip_members (slip_id, user_id) VALUES (10, 1);
	`)
	require.NoError(t, err)

	// Run migration to apply 0009 and 0010
	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Verify backfilled schedule is created and linked to the existing slip
	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	schedules, err := store.GroupSlipSchedules(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, schedules, 1)
	assert.Equal(t, "Main Sunday Slip", schedules[0].Name)

	slip, err := store.SlipByID(t.Context(), 10)
	require.NoError(t, err)
	require.NotNil(t, slip.ScheduleID, "existing newest slip must be linked to backfilled schedule")
	assert.Equal(t, schedules[0].ID, *slip.ScheduleID)

	// Now run EnsureWeekSlips on the week
	slipsList, _, err := slips.EnsureWeekSlips(
		t.Context(),
		store,
		1,
		2026209,
		time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC),
	)
	require.NoError(t, err)
	assert.Len(t, slipsList, 1, "week must still have exactly one slip, no duplicate created")
	assert.Equal(t, int64(10), slipsList[0].ID)
	assert.Equal(t, "Week 9 Sandbox", slipsList[0].Name)
}

func TestMigration0010BugReports(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	// Insert user for foreign key
	_, err := database.ExecContext(t.Context(),
		"INSERT INTO users (id, name, avatar_color) VALUES (1, 'Ada', 'sky')")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO bug_reports (
			token, user_id, page_url, description, user_agent, screen_size, screenshot
		) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"0123456789abcdef0123456789abcdef",
		1,
		"https://example.com/slips/1",
		"Button does not respond",
		"Mozilla/5.0",
		"390x844",
		[]byte("fake-jpeg-bytes"),
	)
	require.NoError(t, err)

	var (
		token          string
		description    string
		screenshotMIME string
	)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT token, description, screenshot_mime FROM bug_reports WHERE user_id = 1").
		Scan(&token, &description, &screenshotMIME))

	assert.Equal(t, "0123456789abcdef0123456789abcdef", token)
	assert.Equal(t, "Button does not respond", description)
	assert.Equal(t, "image/jpeg", screenshotMIME)
}

func TestMigration0011LogosPortraits(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	_, err := database.ExecContext(t.Context(), `
		INSERT INTO weeks (id, season, season_type, week_num)
		VALUES (2026209, 2026, 2, 9);
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, home_logo, away_logo, kickoff_utc,
			status, is_indoor, updated_at
		) VALUES (
			'401772001', 2026209, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins',
			'2', '15', 'https://a.espncdn.com/buf.png', NULL, '2026-11-08T18:00:00Z',
			'SCHEDULED', 0, '2026-11-07T12:00:00Z'
		);
		INSERT INTO roster_players (
			athlete_id, team, espn_team_id, full_name, norm_name, position, updated_at
		) VALUES (
			'3918298', 'BUF', '2', 'Josh Allen', 'josh allen', 'QB', '2026-11-07T12:00:00Z'
		);`)
	require.NoError(t, err)

	var (
		homeLogo    sql.NullString
		awayLogo    sql.NullString
		headshotURL string
	)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT home_logo, away_logo FROM games WHERE id = '401772001'").
		Scan(&homeLogo, &awayLogo))
	assert.True(t, homeLogo.Valid)
	assert.Equal(t, "https://a.espncdn.com/buf.png", homeLogo.String)
	assert.False(t, awayLogo.Valid)

	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT headshot_url FROM roster_players WHERE athlete_id = '3918298'").
		Scan(&headshotURL))
	assert.Empty(t, headshotURL)
}

func TestMigration0013CanonicalPlayers(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0012 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0013" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 12")
	require.NoError(t, err)

	// Seed prod-shaped pre-0013 rows with colliding player name variants, stale
	// roster norm_name, and legs missing player_id/team.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color, active) VALUES (1, 'Ada', 'sky', 1);
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Sunday Club', 'token-1');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026209, 2026, 2, 9);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026209, 'Week 9 Slip');
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor, updated_at
		) VALUES (
			'g1', 2026209, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins',
			'2', '15', '2026-11-08T18:00:00Z', 'SCHEDULED', 0, '2026-11-07T12:00:00Z'
		);
		INSERT INTO roster_players (
			athlete_id, team, espn_team_id, full_name, norm_name, position, updated_at
		) VALUES
			('ollie-mia', 'MIA', '15', 'Ollie Gordon II', 'ollie gordon', 'RB', '2026-11-07T12:00:00Z'),
			('jose-mia', 'MIA', '15', 'José Alvarado', 'josé alvarado', 'WR', '2026-11-07T12:00:00Z');

		-- Colliding Bovada rows for Ollie Gordon: the (MIA) row has link+sid and should win.
		INSERT INTO odds (
			game_id, book, market_type, team, player_name, side, line, price, link, sid, fetched_at
		) VALUES (
			'g1', 'bovada', 'RUSH_YDS', '', 'Ollie Gordon II (MIA)', 'OVER',
			45.5, -110, 'https://bovada.lv/1', 'sid-1', '2026-11-08T10:00:00Z'
		);
		INSERT INTO odds (
			game_id, book, market_type, team, player_name, side, line, price, fetched_at
		) VALUES
			('g1', 'bovada', 'RUSH_YDS', 'MIA', 'Ollie Gordon II', 'OVER', 45.5, -112, '2026-11-08T09:00:00Z'),
			('g1', 'bovada', 'RUSH_YDS', '', 'Ollie Gordon', 'OVER', 45.5, -115, '2026-11-08T08:00:00Z'),
			('g1', 'sleeper', 'RUSH_YDS', '', 'Ollie Gordon', 'OVER', 46.5, -105, '2026-11-08T10:00:00Z'),
			('g1', 'draftkings', 'REC_YDS', '', 'DeMario Douglas', 'OVER', 35.5, -110, '2026-11-08T10:00:00Z'),
			('g1', 'fanduel', 'REC_YDS', '', 'Demario Douglas (MIA)', 'OVER', 35.5, -115, '2026-11-08T10:00:00Z'),
			('g1', 'draftkings', 'ML', 'BUF', '', 'TEAM', NULL, -140, '2026-11-08T10:00:00Z');

		INSERT INTO legs (id, slip_id, user_id, game_id, market_type, selection, team, player_name, side, line, odds)
		VALUES
			(1, 10, 1, 'g1', 'RUSH_YDS', 'Ollie Gordon II (MIA) Over 45.5', NULL, 'Ollie Gordon II (MIA)', 'OVER', 45.5, -110),
			(2, 10, 1, 'g1', 'RUSH_YDS', 'Ollie Gordon Over 46.5', '', 'Ollie Gordon', 'OVER', 46.5, -105),
			(3, 10, 1, NULL, 'REC_YDS', 'José Alvarado Over 25.5', NULL, 'José Alvarado', 'OVER', 25.5, -110);
		INSERT INTO legs (id, slip_id, user_id, game_id, market_type, selection, team, side, odds)
		VALUES (4, 10, 1, 'g1', 'ML', 'BUF ML', 'BUF', 'TEAM', -140);
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Verify roster norm_name accent folding was refreshed.
	var joseNorm string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT norm_name FROM roster_players WHERE athlete_id = 'jose-mia'").Scan(&joseNorm))
	assert.Equal(t, "jose alvarado", joseNorm)

	// Verify odds deduplication & canonicalization.
	var totalOdds int
	require.NoError(t, database.QueryRowContext(t.Context(), "SELECT count(*) FROM odds").Scan(&totalOdds))
	assert.Equal(t, 5, totalOdds, "3 colliding bovada rows must collapse to 1")

	var (
		bovadaTeam, bovadaPlayer string
		bovadaPrice              int
		bovadaLink               sql.NullString
	)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT team, player_name, price, link FROM odds WHERE book = 'bovada' AND market_type = 'RUSH_YDS'").
		Scan(&bovadaTeam, &bovadaPlayer, &bovadaPrice, &bovadaLink))
	assert.Equal(t, "MIA", bovadaTeam)
	assert.Equal(t, "Ollie Gordon II", bovadaPlayer)
	assert.Equal(t, -110, bovadaPrice, "richer row with link+sid must win")
	assert.Equal(t, "https://bovada.lv/1", bovadaLink.String)

	var sleeperTeam, sleeperPlayer string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT team, player_name FROM odds WHERE book = 'sleeper' AND market_type = 'RUSH_YDS'").
		Scan(&sleeperTeam, &sleeperPlayer))
	assert.Equal(t, "MIA", sleeperTeam)
	assert.Equal(t, "Ollie Gordon II", sleeperPlayer)

	var dkPlayer, fdTeam, fdPlayer string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT player_name FROM odds WHERE book = 'draftkings' AND market_type = 'REC_YDS'").
		Scan(&dkPlayer))
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT team, player_name FROM odds WHERE book = 'fanduel' AND market_type = 'REC_YDS'").
		Scan(&fdTeam, &fdPlayer))
	assert.Equal(t, "DeMario Douglas", dkPlayer)
	assert.Equal(t, "MIA", fdTeam)
	assert.Equal(t, dkPlayer, fdPlayer, "unmatched casing variants must unify across books")

	// Verify legs backfill.
	type legRow struct {
		team, playerName, playerID sql.NullString
	}
	readLeg := func(id int64) legRow {
		var r legRow
		require.NoError(t, database.QueryRowContext(t.Context(),
			"SELECT team, player_name, player_id FROM legs WHERE id = ?", id).
			Scan(&r.team, &r.playerName, &r.playerID))
		return r
	}

	leg1 := readLeg(1)
	assert.Equal(t, "MIA", leg1.team.String)
	assert.Equal(t, "Ollie Gordon II", leg1.playerName.String)
	assert.Equal(t, "ollie-mia", leg1.playerID.String)

	leg2 := readLeg(2)
	assert.Equal(t, "MIA", leg2.team.String)
	assert.Equal(t, "Ollie Gordon II", leg2.playerName.String)
	assert.Equal(t, "ollie-mia", leg2.playerID.String)

	leg3 := readLeg(3)
	assert.Equal(t, "MIA", leg3.team.String)
	assert.Equal(t, "José Alvarado", leg3.playerName.String)
	assert.Equal(t, "jose-mia", leg3.playerID.String)

	leg4 := readLeg(4)
	assert.Equal(t, "BUF", leg4.team.String)
	assert.False(t, leg4.playerName.Valid)
	assert.False(t, leg4.playerID.Valid)

	// Re-running BackfillCanonicalPlayers directly must be idempotent.
	require.NoError(t, db.BackfillCanonicalPlayers(t.Context(), database))
	require.NoError(t, database.QueryRowContext(t.Context(), "SELECT count(*) FROM odds").Scan(&totalOdds))
	assert.Equal(t, 5, totalOdds)
}

func TestMigration0014RosterInjuries(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0013 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0014" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 13")
	require.NoError(t, err)

	// Seed a pre-0014 roster player.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO roster_players (
			athlete_id, team, espn_team_id, full_name, norm_name, position, updated_at
		) VALUES (
			'4385690', 'BUF', '2', 'Dalton Kincaid', 'dalton kincaid', 'TE', '2026-11-07T12:00:00Z'
		)`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Existing row must default both injury columns to ''.
	var status, date string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT injury_status, injury_date FROM roster_players WHERE athlete_id = '4385690'").
		Scan(&status, &date))
	assert.Empty(t, status)
	assert.Empty(t, date)

	// Inserting a row with injury_status and injury_date works.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO roster_players (
			athlete_id, team, espn_team_id, full_name, norm_name, position,
			injury_status, injury_date, updated_at
		) VALUES (
			'3918298', 'BUF', '2', 'Josh Allen', 'josh allen', 'QB',
			'Questionable', '2026-11-08T12:00:00Z', '2026-11-08T12:00:00Z'
		)`)
	require.NoError(t, err)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT injury_status, injury_date FROM roster_players WHERE athlete_id = '3918298'").
		Scan(&status, &date))
	assert.Equal(t, "Questionable", status)
	assert.Equal(t, "2026-11-08T12:00:00Z", date)
}

func TestMigration0015ResearchContext(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	_, err := database.ExecContext(t.Context(), `
		INSERT INTO player_gamelogs (athlete_id, games_played, stats_json, updated_at)
		VALUES ('3918298', 1, '{}', '2026-11-08T12:00:00Z')`)
	require.NoError(t, err)

	var gamesJSON string
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT games_json FROM player_gamelogs WHERE athlete_id = '3918298'").Scan(&gamesJSON))
	assert.JSONEq(t, "[]", gamesJSON)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO nflverse_player_weeks (
			espn_id, season, season_type, week_num, team,
			offense_snaps, offense_pct, target_share, air_yards_share, wopr,
			carries, targets, total_epa, rz_opps, updated_at
		) VALUES (
			'4362628', 2026, 2, 9, 'CIN',
			50, 0.9, 0.3, 0.4, 0.7,
			0, 10, 5.2, 2, '2026-11-08T12:00:00Z'
		)`)
	require.NoError(t, err)

	var (
		opponent   string
		playerName string
		position   string
		recYds     int
		kickerPts  int
	)
	require.NoError(t, database.QueryRowContext(t.Context(),
		`SELECT opponent, player_name, position, rec_yds, kicker_pts
		 FROM nflverse_player_weeks WHERE espn_id = '4362628'`).
		Scan(&opponent, &playerName, &position, &recYds, &kickerPts))
	assert.Empty(t, opponent)
	assert.Empty(t, playerName)
	assert.Empty(t, position)
	assert.Zero(t, recYds)
	assert.Zero(t, kickerPts)

	var idxName string
	require.NoError(t, database.QueryRowContext(t.Context(),
		`SELECT name FROM sqlite_master
		 WHERE type = 'index' AND name = 'idx_nflverse_player_weeks_opp_pos'`).
		Scan(&idxName))
	assert.Equal(t, "idx_nflverse_player_weeks_opp_pos", idxName)
}

func TestMigration0018LiveGameState(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	_, err := database.ExecContext(t.Context(),
		"INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026209, 2026, 2, 9)")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor, updated_at
		) VALUES (
			'401772001', 2026209, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins',
			'2', '15', '2026-11-08T18:00:00Z', 'SCHEDULED', 0, '2026-11-07T12:00:00Z'
		)`)
	require.NoError(t, err)

	var (
		period   sql.NullInt64
		clock    sql.NullString
		boxscore sql.NullString
	)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT period, clock, boxscore_json FROM games WHERE id = '401772001'").
		Scan(&period, &clock, &boxscore))
	assert.False(t, period.Valid)
	assert.False(t, clock.Valid)
	assert.False(t, boxscore.Valid)

	_, err = database.ExecContext(t.Context(), `
		UPDATE games
		SET period = 3, clock = '8:42', boxscore_json = '{"hasStats":true}'
		WHERE id = '401772001'`)
	require.NoError(t, err)

	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT period, clock, boxscore_json FROM games WHERE id = '401772001'").
		Scan(&period, &clock, &boxscore))
	assert.True(t, period.Valid)
	assert.Equal(t, int64(3), period.Int64)
	assert.Equal(t, "8:42", clock.String)
	assert.Equal(t, `{"hasStats":true}`, boxscore.String)
}

func TestMigration0019V2OpportunitySignals(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)
	require.NoError(t, db.Migrate(t.Context(), database))

	_, err := database.ExecContext(t.Context(), `
		INSERT INTO nflverse_player_weeks (
			espn_id, season, season_type, week_num, team,
			offense_snaps, offense_pct, target_share, air_yards_share, wopr,
			carries, targets, total_epa, rz_opps, updated_at
		) VALUES (
			'4362628', 2026, 2, 9, 'CIN',
			50, 0.9, 0.3, 0.4, 0.7,
			1, 10, 5.2, 2, '2026-11-08T12:00:00Z'
		)`)
	require.NoError(t, err)

	var (
		expPassYds, expRushYds, expRecYds, expReceptions float64
		expPassTDs, expRushTDs, expRecTDs                float64
		carryShare, cpoe                                 float64
	)
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT exp_pass_yds, exp_rush_yds, exp_rec_yds, exp_receptions,
		       exp_pass_tds, exp_rush_tds, exp_rec_tds, carry_share, cpoe
		FROM nflverse_player_weeks WHERE espn_id = '4362628'`).
		Scan(
			&expPassYds, &expRushYds, &expRecYds, &expReceptions,
			&expPassTDs, &expRushTDs, &expRecTDs, &carryShare, &cpoe,
		))
	assert.Zero(t, expPassYds)
	assert.Zero(t, expRushYds)
	assert.Zero(t, expRecYds)
	assert.Zero(t, expReceptions)
	assert.Zero(t, expPassTDs)
	assert.Zero(t, expRushTDs)
	assert.Zero(t, expRecTDs)
	assert.Zero(t, carryShare)
	assert.Zero(t, cpoe)
}

func TestMigration0022PruneBulkArchive(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0021 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0022" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 21")
	require.NoError(t, err)

	// Seed api_bodies and api_responses across kept and pruned sources,
	// including a shared body referenced by both espn and nfelo.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO api_bodies (sha256, encoding, size, body) VALUES
			('sha-espn', 'gzip', 100, X'1f8b0800'),
			('sha-odds', 'gzip', 120, X'1f8b0801'),
			('sha-weather', 'gzip', 80, X'1f8b0802'),
			('sha-shared', 'gzip', 50, X'1f8b0803'),
			('sha-nflverse', 'gzip', 5000, X'1f8b0804'),
			('sha-nfelo', 'gzip', 2000, X'1f8b0805');

		INSERT INTO api_responses (
			source, key, method, url, status, fetched_at, duration_ms, body_sha256
		) VALUES
			('espn', 'espn:summary:401', 'GET', 'https://site.api.espn.com/summary', 200, '2026-11-08T17:00:00Z', 40, 'sha-espn'),
			('espn', 'espn:roster:buf', 'GET', 'https://site.api.espn.com/roster', 200, '2026-11-08T17:01:00Z', 35, 'sha-shared'),
			('odds', 'odds:lines', 'GET', 'https://api.the-odds-api.com/v4/sports/americanfootball_nfl/odds', 200, '2026-11-08T17:02:00Z', 55, 'sha-odds'),
			('weather', 'weather:buf', 'GET', 'https://api.open-meteo.com/v1/forecast', 200, '2026-11-08T17:03:00Z', 25, 'sha-weather'),
			('nflverse', 'nflverse:player_stats:2026', 'GET', 'https://github.com/nflverse/nflverse-data/releases', 200, '2026-11-08T17:04:00Z', 300, 'sha-nflverse'),
			('nfelo', 'nfelo:projections', 'GET', 'https://raw.githubusercontent.com/greerreNFL/nfelo/main/nfelo.csv', 200, '2026-11-08T17:05:00Z', 150, 'sha-nfelo'),
			('nfelo', 'nfelo:dup', 'GET', 'https://raw.githubusercontent.com/greerreNFL/nfelo/main/dup.csv', 200, '2026-11-08T17:06:00Z', 90, 'sha-shared');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Pruned sources must be gone from api_responses.
	var prunedCount int
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT count(*) FROM api_responses WHERE source IN ('nflverse', 'nfelo')").Scan(&prunedCount))
	assert.Zero(t, prunedCount)

	// Kept sources must survive intact. Weather is absent because migration
	// 0033 later retires the whole source as unread.
	var keptSources []string
	rows, err := database.QueryContext(t.Context(),
		"SELECT source || ':' || key || ':' || body_sha256 FROM api_responses ORDER BY id")
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()
	for rows.Next() {
		var entry string
		require.NoError(t, rows.Scan(&entry))
		keptSources = append(keptSources, entry)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{
		"espn:espn:summary:401:sha-espn",
		"espn:espn:roster:buf:sha-shared",
		"odds:odds:lines:sha-odds",
	}, keptSources)

	// Only unreferenced bodies are removed; shared body referenced by espn survives.
	var keptBodies []string
	bodyRows, err := database.QueryContext(t.Context(),
		"SELECT sha256 FROM api_bodies ORDER BY sha256")
	require.NoError(t, err)
	defer func() { assert.NoError(t, bodyRows.Close()) }()
	for bodyRows.Next() {
		var sha string
		require.NoError(t, bodyRows.Scan(&sha))
		keptBodies = append(keptBodies, sha)
	}
	require.NoError(t, bodyRows.Err())
	assert.Equal(t, []string{
		"sha-espn",
		"sha-odds",
		"sha-shared",
	}, keptBodies)
}

func TestMigration0023ReminderCheckpoints(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0022 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0023" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 22")
	require.NoError(t, err)

	// Seed a slip and a legacy 20-minute reminder_tasks row.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026201, 2026, 2, 1);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026201, 'Week 1');
		INSERT INTO reminder_tasks (slip_id, start_utc, scheduled_at)
			VALUES (10, '2026-09-13T17:00:00Z', '2026-09-13T16:40:00Z');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Legacy 20-minute rows are dropped on upgrade so Sync schedules the new checkpoints.
	var count int
	require.NoError(t, database.QueryRowContext(t.Context(), "SELECT count(*) FROM reminder_tasks").Scan(&count))
	assert.Zero(t, count)

	// Composite primary key (slip_id, lead_minutes) allows multiple checkpoints per slip.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO reminder_tasks (slip_id, lead_minutes, start_utc, scheduled_at) VALUES
			(10, 15, '2026-09-13T17:00:00Z', '2026-09-13T16:45:00Z'),
			(10, 5, '2026-09-13T17:00:00Z', '2026-09-13T16:55:00Z');
	`)
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO reminder_tasks (slip_id, lead_minutes, start_utc, scheduled_at)
			VALUES (10, 15, '2026-09-13T17:00:00Z', '2026-09-13T16:45:00Z');
	`)
	require.Error(t, err, "duplicate (slip_id, lead_minutes) must violate the primary key")
}

func TestMigration0025DropNfelo(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0024 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0025" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 24")
	require.NoError(t, err)

	// Seed the nfelo table and its sync row alongside a source that must stay.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026209, 2026, 2, 9);
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor, updated_at
		) VALUES (
			'401', 2026209, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins',
			'2', '15', '2026-11-08T18:00:00Z', 'SCHEDULED', 0, '2026-11-08T12:00:00Z'
		);
		INSERT INTO nfelo_games (
			game_id, home_spread, home_win_prob, home_qb, away_qb,
			home_qb_adj, away_qb_adj, updated_at
		) VALUES (
			'401', -3.5, 0.62, 'Josh Allen', 'Tua Tagovailoa',
			0, 0, '2026-11-08T12:00:00Z'
		);
		INSERT INTO sync_state (source, fetched_at) VALUES
			('nfelo:projections', '2026-11-08T12:00:00Z'),
			('espn:scoreboard', '2026-11-08T12:00:00Z');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	var tables int
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'nfelo_games'").Scan(&tables))
	assert.Zero(t, tables, "the nfelo table is gone")

	var sources []string
	rows, err := database.QueryContext(t.Context(), "SELECT source FROM sync_state ORDER BY source")
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()
	for rows.Next() {
		var source string
		require.NoError(t, rows.Scan(&source))
		sources = append(sources, source)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"espn:scoreboard"}, sources, "only the nfelo sync row is removed")
}

func TestMigration0024WagerProtectionFee(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0023 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0024" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 23")
	require.NoError(t, err)

	// Seed a pre-0024 wager row without protection_fee_pct.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color) VALUES (1, 'Ada', 'sky');
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026201, 2026, 2, 1);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026201, 'Week 1');
		INSERT INTO wagers (slip_id, user_id, book, stake, odds, boost_pct)
			VALUES (10, 1, 'FanDuel', 20, 400, 0);
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Existing wager defaults protection_fee_pct to 0.
	var feePct float64
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT protection_fee_pct FROM wagers WHERE slip_id = 10 AND user_id = 1").Scan(&feePct))
	assert.Zero(t, feePct)

	// Updating protection_fee_pct persists non-zero values.
	_, err = database.ExecContext(t.Context(),
		"UPDATE wagers SET protection_fee_pct = 3 WHERE slip_id = 10 AND user_id = 1")
	require.NoError(t, err)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT protection_fee_pct FROM wagers WHERE slip_id = 10 AND user_id = 1").Scan(&feePct))
	assert.InDelta(t, 3.0, feePct, 0.001)
}

func TestMigration0026SlipPlaced(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0025 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0026" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 25")
	require.NoError(t, err)

	// Seed a pre-0026 slip_members row without placed_at.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color) VALUES (1, 'Ada', 'sky');
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026201, 2026, 2, 1);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026201, 'Week 1');
		INSERT INTO slip_members (slip_id, user_id) VALUES (10, 1);
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Existing slip_members row defaults placed_at to NULL.
	var placedAt sql.NullString
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT placed_at FROM slip_members WHERE slip_id = 10 AND user_id = 1").Scan(&placedAt))
	assert.False(t, placedAt.Valid)

	// Updating placed_at persists timestamps.
	_, err = database.ExecContext(t.Context(),
		"UPDATE slip_members SET placed_at = '2026-11-07T17:30:00Z' WHERE slip_id = 10 AND user_id = 1")
	require.NoError(t, err)
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT placed_at FROM slip_members WHERE slip_id = 10 AND user_id = 1").Scan(&placedAt))
	assert.True(t, placedAt.Valid)
	assert.Equal(t, "2026-11-07T17:30:00Z", placedAt.String)
}

func TestMigration0027SlipShareToken(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0026 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0027" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 26")
	require.NoError(t, err)

	// Seed pre-0027 slips without share_token.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color) VALUES (1, 'Ada', 'sky');
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026201, 2026, 2, 1);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026201, 'Week 1');
		INSERT INTO slips (id, group_id, week_id, name) VALUES (11, 1, 2026201, 'Week 1b');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Existing slips default share_token to NULL, and multiple NULLs are allowed.
	var token sql.NullString
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT share_token FROM slips WHERE id = 10").Scan(&token))
	assert.False(t, token.Valid)

	// Unique partial index rejects duplicate non-NULL tokens.
	_, err = database.ExecContext(t.Context(),
		"UPDATE slips SET share_token = 'abc123' WHERE id = 10")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"UPDATE slips SET share_token = 'abc123' WHERE id = 11")
	require.Error(t, err)
}

func TestMigration0028PlayerNameAliases(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping historical migration test in -short mode")
	}
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0027 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0028" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 27")
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Multiple aliases for one espn_id and shared norm_name across espn_ids are allowed.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO nflverse_player_aliases (espn_id, norm_name, updated_at) VALUES
			('4360635', 'chig okonkwo', '2026-11-08T12:00:00Z'),
			('4360635', 'chigoziem okonkwo', '2026-11-08T12:00:00Z'),
			('9999999', 'chig okonkwo', '2026-11-08T12:00:00Z')`)
	require.NoError(t, err)

	// Duplicate (espn_id, norm_name) violates primary key.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO nflverse_player_aliases (espn_id, norm_name, updated_at)
		VALUES ('4360635', 'chig okonkwo', '2026-11-08T12:00:00Z')`)
	require.Error(t, err)

	// idx_nflverse_player_aliases_norm exists.
	var indexCount int
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT count(*) FROM sqlite_master
		WHERE type = 'index' AND name = 'idx_nflverse_player_aliases_norm'`).Scan(&indexCount))
	assert.Equal(t, 1, indexCount)
}

func TestMigration0033CompactArchiveAndSettledData(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0032 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0033" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 32")
	require.NoError(t, err)

	// Week 2026201 is a prior week holding one FINAL and one open game; 2026209
	// is the current week, so MAX(weeks.id) marks the line. Kickoffs are RFC 3339
	// UTC strings, which sort the same as the times they hold.
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO weeks (id, season, season_type, week_num) VALUES
			(2026201, 2026, 2, 1),
			(2026209, 2026, 2, 9);

		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor,
			injuries_json, boxscore_json, updated_at
		) VALUES
			('g-old-settled', 2026201, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins',
			 '2', '15', '2026-11-01T18:00:00Z', 'FINAL', 0,
			 '[{"team":"BUF"}]', '{"hasStats":true}', '2026-11-01T21:00:00Z'),
			('g-old-open', 2026201, 'PHI', 'DAL', 'Philadelphia Eagles', 'Dallas Cowboys',
			 '21', '6', '2026-11-01T21:00:00Z', 'SCHEDULED', 0,
			 '[{"team":"PHI"}]', NULL, '2026-11-01T12:00:00Z'),
			('g-new', 2026209, 'CIN', 'DAL', 'Cincinnati Bengals', 'Dallas Cowboys',
			 '4', '6', '2026-11-15T18:00:00Z', 'SCHEDULED', 0,
			 '[{"team":"CIN"}]', NULL, '2026-11-14T12:00:00Z');

		INSERT INTO api_bodies (sha256, encoding, size, body) VALUES
			('sha-scoreboard', 'gzip', 100, X'1f8b0800'),
			('sha-gamelog', 'gzip', 100, X'1f8b0801'),
			('sha-weather', 'gzip', 100, X'1f8b0802'),
			('sha-lines', 'gzip', 100, X'1f8b0803'),
			('sha-props', 'gzip', 100, X'1f8b0804'),
			('sha-summary-1', 'gzip', 100, X'1f8b0805'),
			('sha-summary-2', 'gzip', 100, X'1f8b0806'),
			('sha-summary-new', 'gzip', 100, X'1f8b0807'),
			('sha-r2-early', 'gzip', 100, X'1f8b0808'),
			('sha-r2-late', 'gzip', 100, X'1f8b0809'),
			('sha-r2-post', 'gzip', 100, X'1f8b080a'),
			('sha-r15', 'gzip', 100, X'1f8b080b'),
			('sha-r99-early', 'gzip', 100, X'1f8b080c'),
			('sha-r99-late', 'gzip', 100, X'1f8b080d'),
			('sha-r21-pre', 'gzip', 100, X'1f8b080e'),
			('sha-r21-post', 'gzip', 100, X'1f8b080f'),
			('sha-r6-pre', 'gzip', 100, X'1f8b0815'),
			('sha-r6-kickoff', 'gzip', 100, X'1f8b0810'),
			('sha-r6-late', 'gzip', 100, X'1f8b0811'),
			('sha-rBUF-pre', 'gzip', 100, X'1f8b0812'),
			('sha-rBUF-post', 'gzip', 100, X'1f8b0813'),
			('sha-orphan', 'gzip', 100, X'1f8b0814');

		INSERT INTO api_responses (
			source, key, method, url, status, fetched_at, duration_ms, body_sha256
		) VALUES
			-- Unread sources: the scoreboard row shares its body with odds:lines.
			('espn', 'espn:scoreboard', 'GET', 'https://site.api.espn.com/scoreboard', 200,
			 '2026-11-01T12:00:00Z', 40, 'sha-lines'),
			('espn', 'espn:gamelog:3918298', 'GET', 'https://site.api.espn.com/gamelog', 200,
			 '2026-11-01T12:00:00Z', 40, 'sha-gamelog'),
			('weather', 'weather:40.71,-74.01', 'GET', 'https://api.open-meteo.com/v1/forecast', 200,
			 '2026-11-01T12:00:00Z', 25, 'sha-weather'),
			-- Bodies every reader still opens.
			('odds', 'odds:lines', 'GET', 'https://api.the-odds-api.com/v4/sports/americanfootball_nfl/odds', 200,
			 '2026-11-01T12:00:00Z', 55, 'sha-lines'),
			('odds', 'odds:props:g-old-settled', 'GET', 'https://api.the-odds-api.com/v4/sports/americanfootball_nfl/events/1/odds', 200,
			 '2026-11-01T12:00:00Z', 55, 'sha-props'),
			-- Summaries: only the newest per game survives.
			('espn', 'espn:summary:g-old-settled', 'GET', 'https://site.api.espn.com/summary', 200,
			 '2026-11-01T17:00:00Z', 40, 'sha-summary-1'),
			('espn', 'espn:summary:g-old-settled', 'GET', 'https://site.api.espn.com/summary', 200,
			 '2026-11-01T18:30:00Z', 40, 'sha-summary-2'),
			('espn', 'espn:summary:g-new', 'GET', 'https://site.api.espn.com/summary', 200,
			 '2026-11-15T17:00:00Z', 40, 'sha-summary-new'),
			-- Rosters: the newest per team plus the newest pre-kickoff per game.
			('espn', 'espn:roster:2', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-01T15:00:00Z', 35, 'sha-r2-early'),
			('espn', 'espn:roster:2', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-01T17:00:00Z', 35, 'sha-r2-late'),
			('espn', 'espn:roster:2', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-01T19:00:00Z', 35, 'sha-r2-post'),
			('espn', 'espn:roster:15', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-01T16:00:00Z', 35, 'sha-r15'),
			-- A team with no game keeps only its newest snapshot.
			('espn', 'espn:roster:99', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-01T00:00:00Z', 35, 'sha-r99-early'),
			('espn', 'espn:roster:99', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-02T00:00:00Z', 35, 'sha-r99-late'),
			-- A later game's teams keep their own pre-kickoff snapshot.
			('espn', 'espn:roster:21', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-01T18:00:00Z', 35, 'sha-r21-pre'),
			('espn', 'espn:roster:21', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-03T18:00:00Z', 35, 'sha-r21-post'),
			-- A snapshot fetched strictly before kickoff survives; an at-kickoff
			-- snapshot does not satisfy replay's beforeKickoff check and is pruned.
			('espn', 'espn:roster:6', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-15T17:00:00Z', 35, 'sha-r6-pre'),
			('espn', 'espn:roster:6', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-15T18:00:00Z', 35, 'sha-r6-kickoff'),
			('espn', 'espn:roster:6', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-16T00:00:00Z', 35, 'sha-r6-late'),
			-- Older snapshots keyed by team abbreviation keep the same rule.
			('espn', 'espn:roster:BUF', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-01T15:00:00Z', 35, 'sha-rBUF-pre'),
			('espn', 'espn:roster:BUF', 'GET', 'https://site.api.espn.com/roster', 200,
			 '2026-11-02T00:00:00Z', 35, 'sha-rBUF-post');

		INSERT INTO odds (game_id, book, market_type, team, side, price, fetched_at) VALUES
			('g-old-settled', 'bovada', 'ML', 'BUF', 'TEAM', -140, '2026-11-01T12:00:00Z'),
			('g-old-open', 'bovada', 'ML', 'PHI', 'TEAM', -120, '2026-11-01T12:00:00Z'),
			('g-new', 'bovada', 'ML', 'CIN', 'TEAM', -110, '2026-11-14T12:00:00Z');

		CREATE TABLE lost_and_found (id INTEGER PRIMARY KEY, note TEXT);
		INSERT INTO lost_and_found (note) VALUES ('Nov 30 recovery row');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Only the rows a reader opens survive, and pruning is by row not by key.
	assert.Equal(t, []string{
		"odds:lines:sha-lines",
		"odds:props:g-old-settled:sha-props",
		"espn:summary:g-old-settled:sha-summary-2",
		"espn:summary:g-new:sha-summary-new",
		"espn:roster:2:sha-r2-late",
		"espn:roster:2:sha-r2-post",
		"espn:roster:15:sha-r15",
		"espn:roster:99:sha-r99-late",
		"espn:roster:21:sha-r21-pre",
		"espn:roster:21:sha-r21-post",
		"espn:roster:6:sha-r6-pre",
		"espn:roster:6:sha-r6-late",
		"espn:roster:BUF:sha-rBUF-pre",
		"espn:roster:BUF:sha-rBUF-post",
	}, archivedResponses(t, database))

	// Bodies no surviving row points at are gone; the shared odds body stays.
	assert.Equal(t, []string{
		"sha-lines",
		"sha-props",
		"sha-r15",
		"sha-r2-late",
		"sha-r2-post",
		"sha-r21-post",
		"sha-r21-pre",
		"sha-r6-late",
		"sha-r6-pre",
		"sha-r99-late",
		"sha-rBUF-post",
		"sha-rBUF-pre",
		"sha-summary-2",
		"sha-summary-new",
	}, archivedBodies(t, database))

	// Settled prices and injury blocks go; an open prior-week game keeps both.
	var gameIDs []string
	rows, err := database.QueryContext(t.Context(),
		"SELECT DISTINCT game_id FROM odds ORDER BY game_id")
	require.NoError(t, err)
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		gameIDs = append(gameIDs, id)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	assert.Equal(t, []string{"g-new", "g-old-open"}, gameIDs)

	type injuryRow struct {
		injuries, boxscore sql.NullString
	}
	readGame := func(id string) injuryRow {
		var row injuryRow
		require.NoError(t, database.QueryRowContext(t.Context(),
			"SELECT injuries_json, boxscore_json FROM games WHERE id = ?", id).
			Scan(&row.injuries, &row.boxscore))
		return row
	}
	assert.False(t, readGame("g-old-settled").injuries.Valid, "settled game loses its injury block")
	assert.Equal(t, `{"hasStats":true}`, readGame("g-old-settled").boxscore.String,
		"the box score stays for the Record Book")
	assert.True(t, readGame("g-old-open").injuries.Valid, "an open game in a prior week keeps its injury block")
	assert.True(t, readGame("g-new").injuries.Valid, "the current week keeps its injury block")

	var leftover int
	require.NoError(t, database.QueryRowContext(t.Context(),
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'lost_and_found'").
		Scan(&leftover))
	assert.Zero(t, leftover, "the leftover recovery table is gone")

	// Running the script again prunes nothing more.
	script, err := os.ReadFile(filepath.Join("migrations", "0033_compact_archive_and_settled_data.sql"))
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), string(script))
	require.NoError(t, err)
	assert.Len(t, archivedResponses(t, database), 14)
	assert.Len(t, archivedBodies(t, database), 14)
}

// archivedResponses lists the surviving archive rows as key:body pairs in id
// order, so a test can name exactly which rows a migration kept.
func archivedResponses(t *testing.T, database *sql.DB) []string {
	t.Helper()

	rows, err := database.QueryContext(t.Context(),
		"SELECT key || ':' || body_sha256 FROM api_responses ORDER BY id")
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()

	var entries []string
	for rows.Next() {
		var entry string
		require.NoError(t, rows.Scan(&entry))
		entries = append(entries, entry)
	}
	require.NoError(t, rows.Err())
	return entries
}

// archivedBodies lists the surviving bodies in sha256 order.
func archivedBodies(t *testing.T, database *sql.DB) []string {
	t.Helper()

	rows, err := database.QueryContext(t.Context(),
		"SELECT sha256 FROM api_bodies ORDER BY sha256")
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()

	var bodies []string
	for rows.Next() {
		var sha string
		require.NoError(t, rows.Scan(&sha))
		bodies = append(bodies, sha)
	}
	require.NoError(t, rows.Err())
	return bodies
}

// schemaVersion reads PRAGMA user_version, the migration runner's record of the
// schema it applied.
func schemaVersion(t *testing.T, database *sql.DB) int {
	t.Helper()

	var version int
	require.NoError(t, database.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version))
	return version
}

func tableNames(t *testing.T, database *sql.DB) []string {
	t.Helper()

	rows, err := database.QueryContext(t.Context(), `
		SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
		ORDER BY name`)
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()

	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	return names
}

func TestMigration0038AltLines(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0037 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0038" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 37")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color) VALUES (10, 'Ada', 'sky');
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok1');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026210, 2026, 2, 10);
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor, updated_at
		) VALUES (
			'g1', 2026210, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins',
			'2', '15', '2026-11-15T18:00:00Z', 'SCHEDULED', 0, '2026-11-14T12:00:00Z'
		);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (20, 1, 2026210, 'Week 10');
		INSERT INTO legs (id, slip_id, user_id, game_id, market_type, selection, team, side, odds)
		VALUES (30, 20, 10, 'g1', 'ML', 'BUF ML', 'BUF', 'TEAM', -140);

		INSERT INTO odds (
			game_id, book, market_type, team, player_name, side, line, price, fetched_at, link, sid, event_sid
		) VALUES
			('g1', 'draftkings', 'ML', 'BUF', '', 'TEAM', NULL, -140, '2026-11-14T12:00:00Z', 'https://dk/ml', 'ml1', 'ev1'),
			('g1', 'draftkings', 'ANYTIME_TD', 'BUF', 'Josh Allen', 'YES', NULL, 120, '2026-11-14T12:00:00Z', 'https://dk/atd', 'atd1', 'ev1');

		INSERT INTO odds (
			game_id, book, market_type, team, player_name, side, line, price, fetched_at
		) VALUES
			('g1', 'draftkings', 'SPREAD', 'BUF', '', 'TEAM', -3.5, -110, '2026-11-14T12:00:00Z'),
			('g1', 'draftkings', 'PASS_YDS', 'BUF', 'Josh Allen', 'OVER', 250.0, -115, '2026-11-14T12:00:00Z'),
			('g1', 'fanduel', 'PASS_YDS', 'BUF', 'Josh Allen', 'OVER', 250.5, -112, '2026-11-14T12:00:00Z');

		INSERT INTO odds (
			game_id, book, market_type, side, line, price, fetched_at
		) VALUES
			('g1', 'draftkings', 'TOTAL', 'OVER', 0.0, -110, '2026-11-14T12:00:00Z');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	// Existing legs receive is_alt = 0.
	var legIsAlt int
	require.NoError(t, database.QueryRowContext(t.Context(), `SELECT is_alt FROM legs WHERE id = 30`).Scan(&legIsAlt))
	assert.Equal(t, 0, legIsAlt)

	// Existing odds rows receive is_alt = 0 and canonical line_key values.
	rows, err := database.QueryContext(t.Context(), `
		SELECT book, market_type, line_key, is_alt, COALESCE(link, '')
		FROM odds
		ORDER BY book, market_type`)
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()

	type rowSummary struct {
		book, market, lineKey, link string
		isAlt                       int
	}
	var got []rowSummary
	for rows.Next() {
		var r rowSummary
		require.NoError(t, rows.Scan(&r.book, &r.market, &r.lineKey, &r.isAlt, &r.link))
		got = append(got, r)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []rowSummary{
		{book: "draftkings", market: "ANYTIME_TD", lineKey: "", isAlt: 0, link: "https://dk/atd"},
		{book: "draftkings", market: "ML", lineKey: "", isAlt: 0, link: "https://dk/ml"},
		{book: "draftkings", market: "PASS_YDS", lineKey: "250", isAlt: 0, link: ""},
		{book: "draftkings", market: "SPREAD", lineKey: "-3.5", isAlt: 0, link: ""},
		{book: "draftkings", market: "TOTAL", lineKey: "0", isAlt: 0, link: ""},
		{book: "fanduel", market: "PASS_YDS", lineKey: "250.5", isAlt: 0, link: ""},
	}, got)

	// Re-upserting NULL-line ML and ANYTIME_TD conflicts cleanly without duplicates.
	store := db.NewStore(database)
	tNext := time.Date(2026, 11, 14, 12, 5, 0, 0, time.UTC)
	changed, err := store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: "g1", Book: "draftkings", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -145, FetchedAt: tNext,
		},
		{
			GameID: "g1", Book: "draftkings", MarketType: "ANYTIME_TD", Team: "BUF",
			PlayerName: "Josh Allen", Side: "YES", Price: 125, FetchedAt: tNext,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	var mlCount, atdCount int
	require.NoError(t, database.QueryRowContext(t.Context(),
		`SELECT count(*) FROM odds WHERE book = 'draftkings' AND market_type = 'ML'`).Scan(&mlCount))
	require.NoError(t, database.QueryRowContext(t.Context(),
		`SELECT count(*) FROM odds WHERE book = 'draftkings' AND market_type = 'ANYTIME_TD'`).Scan(&atdCount))
	assert.Equal(t, 1, mlCount)
	assert.Equal(t, 1, atdCount)
}

func TestMigration0041SlipModesVersus(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0040 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0041" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 40")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color, active) VALUES (10, 'Ada', 'sky', 1);
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok-41');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026210, 2026, 2, 10);
		INSERT INTO group_slip_schedules (id, group_id, name, slate_scope, legs_per_member, is_active)
		VALUES (5, 1, 'Main Sunday', 'sunday_main', 2, 1);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (20, 1, 2026210, 'Week 10');
		INSERT INTO slip_members (slip_id, user_id) VALUES (20, 10);
		INSERT INTO legs (id, slip_id, user_id, market_type, selection, odds)
		VALUES (30, 20, 10, 'OTHER', 'Bills ML', -140);
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	slip, err := store.SlipByID(t.Context(), 20)
	require.NoError(t, err)
	assert.Equal(t, db.SlipModeCoOp, slip.Mode)
	assert.Equal(t, db.ChanceRuleNone, slip.Rules.ChanceRule)
	assert.Nil(t, slip.Rules.MinPct)
	assert.Nil(t, slip.Rules.MaxPct)

	sched, err := store.GroupSlipScheduleByID(t.Context(), 5)
	require.NoError(t, err)
	assert.Equal(t, db.SlipModeCoOp, sched.Mode)
	assert.Equal(t, db.ChanceRuleNone, sched.Rules.ChanceRule)
	assert.Nil(t, sched.Rules.MinPct)
	assert.Nil(t, sched.Rules.MaxPct)

	members, err := store.SlipMembers(t.Context(), 20)
	require.NoError(t, err)
	require.Len(t, members, 1)
	assert.Nil(t, members[0].ReadyAt)

	leg, err := store.LegByID(t.Context(), 30)
	require.NoError(t, err)
	assert.Nil(t, leg.PickHitPct)

	// CHECK constraints reject invalid mode, chance_rule, and out-of-range pct.
	_, err = database.ExecContext(t.Context(),
		`INSERT INTO slips (group_id, week_id, name, mode) VALUES (1, 2026210, 'Bad Mode', 'ffa')`)
	require.Error(t, err)
	_, err = database.ExecContext(t.Context(),
		`INSERT INTO slips (group_id, week_id, name, chance_rule) VALUES (1, 2026210, 'Bad Rule', 'exact')`)
	require.Error(t, err)
	_, err = database.ExecContext(t.Context(),
		`INSERT INTO slips (group_id, week_id, name, chance_min_pct) VALUES (1, 2026210, 'Bad Min', 0)`)
	require.Error(t, err)
	_, err = database.ExecContext(
		t.Context(),
		`INSERT INTO legs (slip_id, user_id, market_type, selection, odds, pick_hit_pct) VALUES (20, 10, 'OTHER', 'X', -110, 100)`,
	)
	require.Error(t, err)
}

func TestMigration0044PruneStaleOdds(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0043 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0044" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 43")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026214, 2026, 2, 14);
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor, updated_at
		) VALUES
			('g1', 2026214, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins',
			 '2', '15', '2026-12-06T18:00:00Z', 'SCHEDULED', 0, '2026-12-06T10:00:00Z'),
			('g2', 2026214, 'KC', 'LV', 'Kansas City Chiefs', 'Las Vegas Raiders',
			 '12', '13', '2026-12-06T18:00:00Z', 'SCHEDULED', 0, '2026-12-06T10:00:00Z');
		INSERT INTO odds (game_id, book, market_type, team, player_name, side, line, line_key, is_alt, price, fetched_at)
		VALUES
			-- g1 stale and current game lines
			('g1', 'draftkings', 'SPREAD', 'BUF', '', 'TEAM', -3.5, '-3.5', 0, -110, '2026-12-06T10:00:00Z'),
			('g1', 'draftkings', 'SPREAD', 'BUF', '', 'TEAM', -4.5, '-4.5', 0, -110, '2026-12-06T12:00:00Z'),
			-- g1 stale team total and current player prop (different bucket from game lines)
			('g1', 'draftkings', 'TEAM_TOTAL', 'BUF', '', 'OVER', 23.5, '23.5', 0, -110, '2026-12-06T11:00:00Z'),
			('g1', 'draftkings', 'PASS_YDS', 'BUF', 'Josh Allen', 'OVER', 250.5, '250.5', 0, -110, '2026-12-06T13:00:00Z'),
			-- g2 older timestamps survive because they are newest for g2
			('g2', 'draftkings', 'ML', 'KC', '', 'TEAM', NULL, '', 0, -180, '2026-12-06T09:00:00Z'),
			('g2', 'draftkings', 'PASS_YDS', 'KC', 'Patrick Mahomes', 'OVER', 265.5, '265.5', 0, -110, '2026-12-06T09:30:00Z');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	rows, err := database.QueryContext(t.Context(), `
		SELECT game_id, market_type, fetched_at
		FROM odds
		ORDER BY game_id, market_type, fetched_at`)
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()

	type rowSummary struct{ gameID, market, fetchedAt string }
	var got []rowSummary
	for rows.Next() {
		var r rowSummary
		require.NoError(t, rows.Scan(&r.gameID, &r.market, &r.fetchedAt))
		got = append(got, r)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []rowSummary{
		{gameID: "g1", market: "PASS_YDS", fetchedAt: "2026-12-06T13:00:00Z"},
		{gameID: "g1", market: "SPREAD", fetchedAt: "2026-12-06T12:00:00Z"},
		{gameID: "g2", market: "ML", fetchedAt: "2026-12-06T09:00:00Z"},
		{gameID: "g2", market: "PASS_YDS", fetchedAt: "2026-12-06T09:30:00Z"},
	}, got)
}

func TestMigration0049LegReasoning(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0048 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0049" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 48")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color) VALUES (10, 'Ada', 'sky');
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok-49');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026210, 2026, 2, 10);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (20, 1, 2026210, 'Week 10');
		INSERT INTO legs (id, slip_id, user_id, market_type, selection, odds)
		VALUES (30, 20, 10, 'ML', 'BUF ML', -140);
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	var (
		tier, tags, risk, take string
		est, vegas             sql.NullInt64
	)
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT conviction_tier, est_hit_pct, vegas_hit_pct, reason_tags, risk_tag, take
		FROM legs WHERE id = 30`).Scan(&tier, &est, &vegas, &tags, &risk, &take))
	assert.Empty(t, tier)
	assert.False(t, est.Valid)
	assert.False(t, vegas.Valid)
	assert.Empty(t, tags)
	assert.Empty(t, risk)
	assert.Empty(t, take)

	// Valid reasoning writes and all CHECK constraints hold.
	_, err = database.ExecContext(t.Context(), `
		UPDATE legs
		SET conviction_tier = 'custom', est_hit_pct = 64, vegas_hit_pct = 52,
		    reason_tags = 'matchup,volume', risk_tag = 'blowout', take = 'Best look.'
		WHERE id = 30`)
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(),
		`UPDATE legs SET conviction_tier = 'nope' WHERE id = 30`)
	require.Error(t, err)
	_, err = database.ExecContext(t.Context(),
		`UPDATE legs SET est_hit_pct = 100 WHERE id = 30`)
	require.Error(t, err)
	_, err = database.ExecContext(t.Context(),
		`UPDATE legs SET vegas_hit_pct = 0 WHERE id = 30`)
	require.Error(t, err)
	_, err = database.ExecContext(t.Context(),
		`UPDATE legs SET risk_tag = 'weather' WHERE id = 30`)
	require.Error(t, err)
	_, err = database.ExecContext(t.Context(),
		`UPDATE legs SET take = ? WHERE id = 30`, strings.Repeat("a", 141))
	require.Error(t, err)
}

func TestMigration0050DropEvalCacheTables(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0049 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0050" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 49")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO eval_game_cache (game_id, version, fingerprint, payload_gzip, updated_at)
		VALUES ('g1', 'v2', 'fp', X'1f8b', '2026-12-29T00:00:00Z');
		INSERT INTO eval_snapshots (scope_key, watermark, version, payload_json, computed_at)
		VALUES ('market:all', 'wm', 'v2', '{}', '2026-12-29T00:00:00Z');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	for _, table := range []string{"eval_game_cache", "eval_snapshots"} {
		var count int
		require.NoError(t, database.QueryRowContext(t.Context(),
			"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count))
		assert.Zero(t, count, "%s must be dropped", table)
	}
}

func TestMigration0051ResearchAdvancedStats(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	// Apply migrations 0001 through 0050 manually.
	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0051" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 50")
	require.NoError(t, err)

	_, err = database.ExecContext(t.Context(), `
		INSERT INTO nflverse_team_weeks (
			season, season_type, week_num, team, off_pass_epa, off_rush_epa,
			def_pass_epa_allowed, def_rush_epa_allowed, plays_per_game, pass_rate, updated_at
		) VALUES (2026, 2, 9, 'BUF', 1.0, 2.0, 3.0, 4.0, 60.0, 0.55, '2026-12-29T00:00:00Z');
		INSERT INTO nflverse_player_weeks (
			espn_id, season, season_type, week_num, team, offense_snaps, offense_pct,
			target_share, air_yards_share, wopr, carries, targets, total_epa, updated_at
		) VALUES ('4362628', 2026, 2, 9, 'CIN', 60, 0.9, 0.3, 0.4, 0.7, 0, 10, 8.0, '2026-12-29T00:00:00Z');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	var (
		sacksSuffered, defQBHits                     int
		defSacks                                     float64
		defenseSnaps, pass20, rush20, rec20, rec40   int
		defensePct, expPassInts                      float64
		ngsTimeToThrow, ngsAggression, ngsSeparation sql.NullFloat64
	)
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT sacks_suffered, def_sacks, def_qb_hits
		FROM nflverse_team_weeks WHERE season = 2026 AND season_type = 2 AND week_num = 9 AND team = 'BUF'`).Scan(
		&sacksSuffered, &defSacks, &defQBHits,
	))
	assert.Zero(t, sacksSuffered)
	assert.Zero(t, defSacks)
	assert.Zero(t, defQBHits)

	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT defense_snaps, defense_pct, exp_pass_ints, pass_20, rush_20, rec_20, rec_40,
		       ngs_time_to_throw, ngs_aggressiveness, ngs_avg_separation
		FROM nflverse_player_weeks WHERE espn_id = '4362628' AND season = 2026`).Scan(
		&defenseSnaps, &defensePct, &expPassInts, &pass20, &rush20, &rec20, &rec40,
		&ngsTimeToThrow, &ngsAggression, &ngsSeparation,
	))
	assert.Zero(t, defenseSnaps)
	assert.Zero(t, defensePct)
	assert.Zero(t, expPassInts)
	assert.Zero(t, pass20)
	assert.Zero(t, rush20)
	assert.Zero(t, rec20)
	assert.Zero(t, rec40)
	assert.False(t, ngsTimeToThrow.Valid)
	assert.False(t, ngsAggression.Valid)
	assert.False(t, ngsSeparation.Valid)

	_, err = database.ExecContext(t.Context(), `
		UPDATE nflverse_player_weeks
		SET ngs_time_to_throw = 2.65, ngs_avg_separation = 3.1
		WHERE espn_id = '4362628' AND season = 2026`)
	require.NoError(t, err)
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT ngs_time_to_throw, ngs_avg_separation
		FROM nflverse_player_weeks WHERE espn_id = '4362628' AND season = 2026`).Scan(
		&ngsTimeToThrow, &ngsSeparation,
	))
	require.True(t, ngsTimeToThrow.Valid)
	assert.InDelta(t, 2.65, ngsTimeToThrow.Float64, 1e-9)
	require.True(t, ngsSeparation.Valid)
	assert.InDelta(t, 3.1, ngsSeparation.Float64, 1e-9)
}

func TestMigration0053RenamesDefaultSoloGroup(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0053" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 52")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO groups (id, name, invite_token) VALUES
			(1, 'Just me', 'tok-1'),
			(2, 'Me', 'tok-2'),
			(3, 'Just me club', 'tok-3');
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	rows, err := database.QueryContext(t.Context(), "SELECT id, name FROM groups ORDER BY id")
	require.NoError(t, err)
	defer func() { assert.NoError(t, rows.Close()) }()
	names := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		require.NoError(t, rows.Scan(&id, &name))
		names[id] = name
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, "Me", names[1])
	assert.Equal(t, "Me", names[2])
	assert.Equal(t, "Just me club", names[3])
}

func TestMigration0055WagerPriceSource(t *testing.T) {
	t.Parallel()

	database := openTestDB(t)

	entries, err := os.ReadDir("migrations")
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Name() < "0055" && filepath.Ext(entry.Name()) == ".sql" {
			content, err := os.ReadFile(filepath.Join("migrations", entry.Name()))
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), string(content))
			require.NoError(t, err)
		}
	}
	_, err = database.ExecContext(t.Context(), "PRAGMA user_version = 54")
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), `
		INSERT INTO users (id, name, avatar_color) VALUES (1, 'Ada', 'sky');
		INSERT INTO groups (id, name, invite_token) VALUES (1, 'Club', 'tok');
		INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026201, 2026, 2, 1);
		INSERT INTO slips (id, group_id, week_id, name) VALUES (10, 1, 2026201, 'Week 1');
		INSERT INTO wagers (slip_id, user_id, book, stake, odds, boost_pct, protection_fee_pct)
			VALUES (10, 1, 'FanDuel', 20, 400, 10, 3);
	`)
	require.NoError(t, err)

	require.NoError(t, db.Migrate(t.Context(), database))
	assert.Equal(t, latestSchemaVersion, schemaVersion(t, database))

	var (
		book        string
		stake       float64
		odds        int
		boostPct    float64
		feePct      float64
		priceSource string
		straightDec sql.NullFloat64
		straightKey string
	)
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT book, stake, odds, boost_pct, protection_fee_pct,
			price_source, straight_decimal, straight_key
		FROM wagers WHERE slip_id = 10 AND user_id = 1
	`).Scan(&book, &stake, &odds, &boostPct, &feePct, &priceSource, &straightDec, &straightKey))
	assert.Equal(t, "FanDuel", book)
	assert.InDelta(t, 20.0, stake, 1e-9)
	assert.Equal(t, 400, odds)
	assert.InDelta(t, 10.0, boostPct, 1e-9)
	assert.InDelta(t, 3.0, feePct, 1e-9)
	assert.Equal(t, "legacy", priceSource)
	assert.False(t, straightDec.Valid)
	assert.Empty(t, straightKey)

	_, err = database.ExecContext(t.Context(),
		"UPDATE wagers SET price_source = 'guess' WHERE slip_id = 10 AND user_id = 1")
	require.Error(t, err)
}

func userCount(t *testing.T, database *sql.DB) int {
	t.Helper()

	var count int
	require.NoError(t, database.QueryRowContext(t.Context(), "SELECT count(*) FROM users").Scan(&count))
	return count
}
