package prodclone

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
)

func TestParseClockLabel(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		period  int
		seconds int
		ok      bool
	}{
		"Q3 4:12":  {period: 3, seconds: 252, ok: true},
		"Q1 15:00": {period: 1, seconds: 900, ok: true},
		"Q4 0:00":  {period: 4, seconds: 0, ok: true},
		"Final":    {ok: false},
		"Q1 16:00": {ok: false},
		"Q0 1:00":  {ok: false},
		"":         {ok: false},
	}
	for label, want := range cases {
		period, seconds, ok := parseClockLabel(label)
		assert.Equal(t, want.ok, ok, "label %q", label)
		if want.ok {
			assert.Equal(t, want.period, period, "label %q", label)
			assert.Equal(t, want.seconds, seconds, "label %q", label)
		}
	}
}

func TestModelClock(t *testing.T) {
	t.Parallel()

	period, seconds := modelClock(10 * time.Minute)
	assert.Equal(t, 1, period)
	assert.Less(t, seconds, 900)
	assert.Positive(t, seconds)

	period, _ = modelClock(60 * time.Minute)
	assert.Equal(t, 2, period)

	// Halftime shows the start of the third quarter.
	period, seconds = modelClock(85 * time.Minute)
	assert.Equal(t, 3, period)
	assert.Equal(t, 900, seconds)

	period, _ = modelClock(150 * time.Minute)
	assert.Equal(t, 4, period)

	period, seconds = modelClock(200 * time.Minute)
	assert.Equal(t, 4, period)
	assert.Equal(t, 0, seconds)
}

func TestDefaultInstantsUsesTheMainSlate(t *testing.T) {
	t.Parallel()

	kickoffs := []time.Time{
		mustTime(t, "2026-12-25T18:00:00Z"),
		mustTime(t, "2026-12-27T18:00:00Z"),
		mustTime(t, "2026-12-27T18:00:00Z"),
		mustTime(t, "2026-12-27T18:00:00Z"),
		mustTime(t, "2026-12-27T21:25:00Z"),
		mustTime(t, "2026-12-29T01:15:00Z"),
	}
	before, during, after := defaultInstants(kickoffs)

	assert.Equal(t, "2026-12-27T17:00:00Z", before.Format(time.RFC3339))
	assert.Equal(t, "2026-12-27T20:30:00Z", during.Format(time.RFC3339))
	assert.Equal(t, "2026-12-29T13:15:00Z", after.Format(time.RFC3339))
}

func TestLegResultFromSnapshot(t *testing.T) {
	t.Parallel()

	result, decided := legResultFromSnapshot("CASHED")
	assert.True(t, decided)
	assert.Equal(t, "WON", result)

	result, decided = legResultFromSnapshot("BUSTED")
	assert.True(t, decided)
	assert.Equal(t, "LOST", result)

	result, decided = legResultFromSnapshot("LIVE")
	assert.False(t, decided)
	assert.Equal(t, "PENDING", result)
}

func TestGradeRewoundSlip(t *testing.T) {
	t.Parallel()

	members := []int64{1, 2}
	kickoff := mustTime(t, "2026-12-27T18:00:00Z")
	after := mustTime(t, "2026-12-27T20:30:00Z")
	before := mustTime(t, "2026-12-27T17:00:00Z")

	slip := slipRow{
		id: 1, status: "GRADED", legsPerMember: 1, members: members,
		legs: []slipLegRow{
			{userID: 1, result: "PENDING", kickoff: kickoff},
			{userID: 2, result: "WON", kickoff: kickoff},
		},
	}

	status, result := gradeRewoundSlip(slip, after)
	assert.Equal(t, "LOCKED", status)
	assert.Equal(t, "PENDING", result)

	status, result = gradeRewoundSlip(slip, before)
	assert.Equal(t, "OPEN", status)
	assert.Equal(t, "PENDING", result)

	// A lost leg settles the slip even while other legs are undecided.
	slip.legs[0].result = "LOST"
	status, result = gradeRewoundSlip(slip, after)
	assert.Equal(t, "GRADED", status)
	assert.Equal(t, "LOST", result)

	// Every leg decided and none lost is a win.
	slip.legs[0].result = "WON"
	status, result = gradeRewoundSlip(slip, after)
	assert.Equal(t, "GRADED", status)
	assert.Equal(t, "WON", result)

	// A member who still owes a pick keeps a started slip open.
	slip.legs = slip.legs[:1]
	slip.legs[0].result = "PENDING"
	status, result = gradeRewoundSlip(slip, after)
	assert.Equal(t, "OPEN", status)
	assert.Equal(t, "PENDING", result)

	// A slip with no picks stays open rather than settling as a push.
	status, result = gradeRewoundSlip(slipRow{id: 2, status: "OPEN", legsPerMember: 1}, after)
	assert.Equal(t, "OPEN", status)
	assert.Equal(t, "PENDING", result)
}

func TestScoreAtClockUsesOnlyPlaysThatHappened(t *testing.T) {
	t.Parallel()

	database := dbtestDatabase(t)
	store := db.NewStore(database)
	require.NoError(t, store.SaveAPIResponse(t.Context(), archive.Record{
		Source:    "espn",
		Key:       db.ArchiveSummaryKey("game1"),
		Method:    "GET",
		URL:       "https://site.api.espn.com/apis/site/v2/sports/football/nfl/summary?event=game1",
		Status:    200,
		FetchedAt: mustTime(t, "2026-12-27T23:00:00Z"),
		Body:      []byte(summaryBody(mustTime(t, "2026-12-27T23:00:00Z"))),
	}))

	home, away, err := scoreAtClock(t.Context(), store, "game1", 3, 252)
	require.NoError(t, err)
	assert.Equal(t, 10, home)
	assert.Equal(t, 14, away)

	// Before any scoring play the game is scoreless.
	home, away, err = scoreAtClock(t.Context(), store, "game1", 1, 900)
	require.NoError(t, err)
	assert.Equal(t, 0, home)
	assert.Equal(t, 0, away)

	// A game with no archived summary scores 0-0 rather than failing.
	home, away, err = scoreAtClock(t.Context(), store, "missing", 2, 300)
	require.NoError(t, err)
	assert.Equal(t, 0, home)
	assert.Equal(t, 0, away)
}

func TestBuildRewindsOneWeekIntoThreeStages(t *testing.T) {
	t.Parallel()

	source := filepath.Join(t.TempDir(), "prod.db")
	writeSyntheticBackup(t, source)

	out := filepath.Join(t.TempDir(), "stages")
	report, err := Build(t.Context(), Options{
		Source: source,
		OutDir: out,
		WeekID: 2026216,
		Before: mustTime(t, "2026-12-27T17:00:00Z"),
		During: mustTime(t, "2026-12-27T20:30:00Z"),
		After:  mustTime(t, "2026-12-29T13:15:00Z"),
		Logger: zerolog.Nop(),
	})
	require.NoError(t, err)
	require.Len(t, report.Stages, 3)
	require.Len(t, report.People, 2)
	assert.Equal(t, "clone-1@clone.test", report.People[0].Email)
	assert.Equal(t, []string{"Test Group"}, report.People[0].Groups)

	// The source backup is never rewritten.
	sourceDB := openReadOnly(t, source)
	assert.Equal(t, "adam@example.com", scalarString(t, sourceDB, `SELECT email FROM users WHERE id = 1`))
	require.NoError(t, sourceDB.Close())

	during := openReadOnly(t, filepath.Join(out, StageDuring+".db"))
	t.Cleanup(func() { _ = during.Close() })

	state, err := LoadState(t.Context(), during)
	require.NoError(t, err)
	assert.Equal(t, StageDuring, state.Stage)
	assert.Equal(t, mustTime(t, "2026-12-27T20:30:00Z"), state.Now)
	assert.Equal(t, int64(2026216), state.WeekID)

	// A settled game keeps production's final row, scores and box score.
	assert.Equal(t, "FINAL", scalarString(t, during, `SELECT status FROM games WHERE id = 'finished'`))
	assert.Equal(t, 27, scalarInt(t, during, `SELECT home_score FROM games WHERE id = 'finished'`))
	assert.Equal(t, 1, scalarInt(t, during,
		`SELECT COUNT(*) FROM games WHERE id = 'finished' AND boxscore_json IS NOT NULL`))

	// A game in play shows the recorded clock and the score at that clock.
	assert.Equal(t, "LIVE", scalarString(t, during, `SELECT status FROM games WHERE id = 'live'`))
	assert.Equal(t, 3, scalarInt(t, during, `SELECT period FROM games WHERE id = 'live'`))
	assert.Equal(t, "4:12", scalarString(t, during, `SELECT clock FROM games WHERE id = 'live'`))
	assert.Equal(t, 14, scalarInt(t, during, `SELECT away_score FROM games WHERE id = 'live'`))
	assert.Equal(t, 10, scalarInt(t, during, `SELECT home_score FROM games WHERE id = 'live'`))

	// A game that had not kicked off shows no score.
	assert.Equal(t, "SCHEDULED", scalarString(t, during, `SELECT status FROM games WHERE id = 'upcoming'`))
	assert.Equal(t, 1, scalarInt(t, during,
		`SELECT COUNT(*) FROM games WHERE id = 'upcoming' AND home_score IS NULL AND clock IS NULL`))

	// A later week production had not synced yet is gone, so the app's home
	// page names this week as the current one.
	assert.Equal(t, 1, scalarInt(t, during, `SELECT COUNT(*) FROM weeks`))

	// Legs go back to what production showed at the stage clock.
	assert.Equal(t, "WON", scalarString(t, during, `SELECT result FROM legs WHERE id = 1`))
	assert.Equal(t, "LOST", scalarString(t, during, `SELECT result FROM legs WHERE id = 2`))
	assert.Equal(t, "auto", scalarString(t, during, `SELECT graded_by FROM legs WHERE id = 2`))
	assert.Equal(t, "PENDING", scalarString(t, during, `SELECT result FROM legs WHERE id = 3`))
	assert.Equal(t, 1, scalarInt(t, during, `SELECT COUNT(*) FROM legs WHERE id = 3 AND graded_by IS NULL`))
	assert.Equal(t, 0, scalarInt(t, during, `SELECT COUNT(*) FROM legs WHERE id = 4`))

	// The slip settles from its rewound legs.
	assert.Equal(t, "GRADED", scalarString(t, during, `SELECT status FROM slips WHERE id = 1`))
	assert.Equal(t, "LOST", scalarString(t, during, `SELECT result FROM slips WHERE id = 1`))

	// The board is rebuilt from the responses captured by the stage clock.
	assert.Equal(t, 0, scalarInt(t, during,
		`SELECT COUNT(*) FROM odds WHERE fetched_at = '2026-12-27T21:00:00Z'`))
	assert.Positive(t, scalarInt(t, during, `SELECT COUNT(*) FROM odds WHERE game_id = 'live'`))
	assert.GreaterOrEqual(t, scalarInt(t, during,
		`SELECT COUNT(*) FROM odds WHERE market_type = 'PASS_YDS' AND game_id = 'live'`), 1)

	// Live snapshots from after the stage clock are gone.
	assert.Equal(t, 0, scalarInt(t, during,
		`SELECT COUNT(*) FROM live_prob_snapshots WHERE recorded_at > '2026-12-27T20:30:00Z'`))

	// Odds history drops future snapshots and the unsynced next-week slate.
	assert.Equal(t, 1, scalarInt(t, during,
		`SELECT COUNT(*) FROM odds_history
		 WHERE game_id = 'live' AND market_type = 'SPREAD' AND price = -110
		   AND recorded_at = '2026-12-27T16:00:00Z'`))
	assert.Equal(t, 0, scalarInt(t, during,
		`SELECT COUNT(*) FROM odds_history WHERE recorded_at > '2026-12-27T20:30:00Z'`))
	assert.Equal(t, 0, scalarInt(t, during,
		`SELECT COUNT(*) FROM odds_history WHERE game_id = 'next-week'`))

	// Placement snapshots survive only when both the leg and placement predate
	// the stage clock.
	assert.Equal(t, 1, scalarInt(t, during,
		`SELECT COUNT(*) FROM leg_placement_snapshots WHERE leg_id = 1 AND user_id = 1`))
	assert.Equal(t, 1, scalarInt(t, during,
		`SELECT COUNT(*) FROM leg_placement_snapshots WHERE leg_id = 3 AND user_id = 1`))
	assert.Equal(t, 0, scalarInt(t, during,
		`SELECT COUNT(*) FROM leg_placement_snapshots WHERE leg_id = 4`))

	// Credentials are gone; names stay.
	assert.Equal(t, "clone-1@clone.test", scalarString(t, during, `SELECT email FROM users WHERE id = 1`))
	assert.Equal(t, "Adam", scalarString(t, during, `SELECT name FROM users WHERE id = 1`))
	assert.Equal(t, 2, scalarInt(t, during,
		`SELECT COUNT(*) FROM users WHERE google_sub IS NULL AND picture_url IS NULL`))
	assert.Equal(t, 0, scalarInt(t, during, `SELECT COUNT(*) FROM push_subscriptions`))

	before := openReadOnly(t, filepath.Join(out, StageBefore+".db"))
	t.Cleanup(func() { _ = before.Close() })
	assert.Equal(t, "SCHEDULED", scalarString(t, before, `SELECT status FROM games WHERE id = 'live'`))
	assert.Equal(t, "PENDING", scalarString(t, before, `SELECT result FROM legs WHERE id = 2`))
	assert.Equal(t, "LOCKED", scalarString(t, before, `SELECT status FROM slips WHERE id = 1`))
	assert.Equal(t, 2, scalarInt(t, before,
		`SELECT COUNT(*) FROM slip_members WHERE locked_at IS NULL AND placed_at IS NULL`))
	// The 17:40 placement snapshot happened after the 17:00 stage clock.
	assert.Equal(t, 0, scalarInt(t, before,
		`SELECT COUNT(*) FROM leg_placement_snapshots WHERE leg_id = 1`))
	assert.Equal(t, 1, scalarInt(t, before,
		`SELECT COUNT(*) FROM leg_placement_snapshots WHERE leg_id = 3`))

	after := openReadOnly(t, filepath.Join(out, StageAfter+".db"))
	t.Cleanup(func() { _ = after.Close() })
	assert.Equal(t, 2, scalarInt(t, after, `SELECT COUNT(*) FROM weeks`))
	assert.Equal(t, "WON", scalarString(t, after, `SELECT result FROM legs WHERE id = 2`))
	assert.Equal(t, 1, scalarInt(t, after, `SELECT COUNT(*) FROM legs WHERE id = 4`))
	assert.Equal(t, "GRADED", scalarString(t, after, `SELECT status FROM slips WHERE id = 1`))
	// Snapshots written after the during clock belong to the later stage.
	assert.Positive(t, scalarInt(t, after,
		`SELECT COUNT(*) FROM odds_history
		 WHERE game_id = 'live' AND price = -400 AND recorded_at = '2026-12-27T21:00:00Z'`))
	assert.Equal(t, 1, scalarInt(t, after,
		`SELECT COUNT(*) FROM leg_placement_snapshots
		 WHERE leg_id = 4 AND user_id = 2 AND placed_at = '2026-12-28T12:00:00Z'`))
}

// writeSyntheticBackup builds a small database shaped like a production
// backup: one settled game, one game in play at the during clock, one game
// still to come, a later week, real-shaped archives, and a shared slip.
func writeSyntheticBackup(t *testing.T, path string) {
	t.Helper()

	database, err := db.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { _ = store.Close() })

	exec := func(query string, args ...any) {
		t.Helper()
		_, err := database.ExecContext(t.Context(), query, args...)
		require.NoError(t, err, query)
	}

	exec(`INSERT INTO weeks (id, season, season_type, week_num) VALUES (2026216, 2026, 2, 16),
		(2026217, 2026, 2, 17)`)

	insertGame := func(id string, weekID int64, away, home, awayName, homeName, kickoff, status string) {
		exec(`INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, '1', '2', ?, ?, 0, ?)`,
			id, weekID, home, away, homeName, awayName, kickoff, status, kickoff)
	}
	insertGame("finished", 2026216, "PHI", "HOU", "Philadelphia Eagles", "Houston Texans",
		"2026-12-25T18:00:00Z", "FINAL")
	insertGame("live", 2026216, "ATL", "TB", "Atlanta Falcons", "Tampa Bay Buccaneers",
		"2026-12-27T18:00:00Z", "FINAL")
	insertGame("upcoming", 2026216, "KC", "SF", "Kansas City Chiefs", "San Francisco 49ers",
		"2026-12-27T21:25:00Z", "SCHEDULED")
	insertGame("next-week", 2026217, "BUF", "MIA", "Buffalo Bills", "Miami Dolphins",
		"2027-01-03T18:00:00Z", "SCHEDULED")

	exec(`UPDATE games SET home_score = 27, away_score = 20, boxscore_json = '{"Completed":true}'
		WHERE id = 'finished'`)
	exec(`UPDATE games SET home_score = 24, away_score = 30, updated_at = '2026-12-27T23:00:00Z'
		WHERE id = 'live'`)
	exec(`UPDATE games SET updated_at = '2026-12-29T04:23:05Z' WHERE id = 'next-week'`)

	exec(`INSERT INTO users (id, name, avatar_color, google_sub, email, picture_url)
		VALUES (1, 'Adam', 'sky', 'google-1', 'adam@example.com', 'https://example.com/a.jpg'),
		       (2, 'Bob', 'rose', 'google-2', 'bob@example.com', 'https://example.com/b.jpg')`)
	exec(`INSERT INTO groups (id, name, invite_token, created_at)
		VALUES (1, 'Test Group', 'token-1', '2026-11-01T00:00:00Z')`)
	exec(`INSERT INTO group_members (group_id, user_id, joined_at) VALUES (1, 1, '2026-11-01T00:00:00Z'),
		(1, 2, '2026-11-02T00:00:00Z')`)
	exec(`INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth)
		VALUES (1, 1, 'https://push.example.com/1', 'key', 'secret')`)

	exec(`INSERT INTO slips (id, group_id, week_id, name, legs_per_member, status, result, created_at, mode)
		VALUES (1, 1, 2026216, 'Sunday', 1, 'GRADED', 'LOST', '2026-12-24T12:00:00Z', 'coop')`)
	exec(`INSERT INTO slip_members (slip_id, user_id, locked_at, placed_at)
		VALUES (1, 1, '2026-12-27T17:30:00Z', '2026-12-27T17:40:00Z'),
		       (1, 2, '2026-12-27T17:45:00Z', NULL)`)

	insertLeg := func(id, userID int64, gameID, market, selection, result, createdAt string) {
		exec(`INSERT INTO legs (id, slip_id, user_id, game_id, market_type, selection, result, graded_by, created_at)
			VALUES (?, 1, ?, ?, ?, ?, ?, 'auto', ?)`,
			id, userID, gameID, market, selection, result, createdAt)
	}
	insertLeg(1, 1, "finished", "ML", "HOU ML", "WON", "2026-12-25T12:00:00Z")
	insertLeg(2, 2, "live", "REC_YDS", "Mike Evans Over 60.5 Rec Yds", "WON", "2026-12-26T12:00:00Z")
	insertLeg(3, 1, "upcoming", "ML", "SF ML", "WON", "2026-12-26T13:00:00Z")
	// Added after the during clock, so a rewound stage must not show it.
	insertLeg(4, 2, "upcoming", "SPREAD", "KC -3", "LOST", "2026-12-28T12:00:00Z")

	insertSnapshot := func(legID sql.NullInt64, recordedAt, state, clockLabel string) {
		exec(`INSERT INTO live_prob_snapshots (slip_id, leg_id, recorded_at, prob_bps, state, clock_label)
			VALUES (1, ?, ?, 5000, ?, ?)`, legID, recordedAt, state, clockLabel)
	}
	insertSnapshot(sql.NullInt64{Int64: 2, Valid: true}, "2026-12-27T19:00:00Z", "LIVE", "Q2 5:00")
	// The leg had already busted two minutes before the during clock.
	insertSnapshot(sql.NullInt64{Int64: 2, Valid: true}, "2026-12-27T20:28:00Z", "BUSTED", "Q3 4:12")
	insertSnapshot(sql.NullInt64{}, "2026-12-27T20:28:00Z", "LIVE", "Q3 4:12")
	// Written after the during clock, so a rewound stage must drop it.
	insertSnapshot(sql.NullInt64{Int64: 2, Valid: true}, "2026-12-27T22:00:00Z", "CASHED", "Q4 2:00")

	exec(`INSERT INTO odds_history (
		game_id, book, market_type, team, side, line_key, line, price, recorded_at
	) VALUES
		('live', 'draftkings', 'SPREAD', 'TB', 'TEAM', '-3.5', -3.5, -110, '2026-12-27T16:00:00Z'),
		('live', 'draftkings', 'SPREAD', 'TB', 'TEAM', '-3.5', -3.5, -400, '2026-12-27T21:00:00Z'),
		('next-week', 'draftkings', 'ML', 'BUF', 'TEAM', '', NULL, -110, '2026-12-27T16:00:00Z')`)

	exec(`INSERT INTO leg_placement_snapshots (
		slip_id, user_id, leg_id, book, line, price, hit_pct, placed_at
	) VALUES
		(1, 1, 1, 'draftkings', NULL, -110, 55, '2026-12-27T17:40:00Z'),
		(1, 1, 3, 'draftkings', NULL, -110, 52, '2026-12-27T16:00:00Z'),
		(1, 1, 4, 'draftkings', -3, -110, 50, '2026-12-26T12:00:00Z'),
		(1, 2, 4, 'draftkings', -3, -110, 50, '2026-12-28T12:00:00Z')`)

	save := func(source, key, url string, fetchedAt time.Time, body string) {
		t.Helper()
		require.NoError(t, store.SaveAPIResponse(t.Context(), archive.Record{
			Source:    source,
			Key:       key,
			Method:    "GET",
			URL:       url,
			Status:    200,
			FetchedAt: fetchedAt,
			Body:      []byte(body),
		}))
	}
	const linesURL = "https://parlay-api.com/v1/sports/americanfootball_nfl/odds?apiKey=REDACTED&markets=h2h"
	save("espn", db.ArchiveSummaryKey("live"),
		"https://site.api.espn.com/apis/site/v2/sports/football/nfl/summary?event=live",
		mustTime(t, "2026-12-27T23:00:00Z"), summaryBody(mustTime(t, "2026-12-27T23:00:00Z")))
	save("odds", db.ArchiveOddsLinesKey, linesURL,
		mustTime(t, "2026-12-27T16:44:00Z"), linesBody(-110))
	// Captured after the during clock, so it must not reach a rewound board.
	save("odds", db.ArchiveOddsLinesKey, linesURL,
		mustTime(t, "2026-12-27T21:00:00Z"), linesBody(-400))
	save("odds", db.ArchiveOddsPropsKey("live"),
		"https://parlay-api.com/v1/sports/americanfootball_nfl/props?eventId=event-live",
		mustTime(t, "2026-12-27T16:00:00Z"), propsBody())
}

// summaryBody is an archived ESPN summary with one scoring play per quarter.
// The third-quarter play lands exactly on the during clock's game clock.
func summaryBody(_ time.Time) string {
	return `{"scoringPlays":[
		{"period":{"number":1},"clock":{"value":600,"displayValue":"10:00"},"awayScore":7,"homeScore":3},
		{"period":{"number":2},"clock":{"value":300,"displayValue":"5:00"},"awayScore":7,"homeScore":10},
		{"period":{"number":3},"clock":{"value":252,"displayValue":"4:12"},"awayScore":14,"homeScore":10},
		{"period":{"number":4},"clock":{"value":120,"displayValue":"2:00"},"awayScore":20,"homeScore":17}
	]}`
}

// linesBody is one archived week-wide line board for the two games that had
// not settled, priced at price.
func linesBody(price int) string {
	type outcome struct {
		Name  string `json:"name"`
		Price int    `json:"price"`
	}
	type market struct {
		Key      string    `json:"key"`
		Outcomes []outcome `json:"outcomes"`
	}
	type book struct {
		Key     string   `json:"key"`
		Markets []market `json:"markets"`
	}
	type event struct {
		ID           string `json:"id"`
		CommenceTime string `json:"commence_time"`
		HomeTeam     string `json:"home_team"`
		AwayTeam     string `json:"away_team"`
		Bookmakers   []book `json:"bookmakers"`
	}
	body, err := json.Marshal([]event{
		{
			ID: "event-live", CommenceTime: "2026-12-27T18:00:00Z",
			HomeTeam: "Tampa Bay Buccaneers", AwayTeam: "Atlanta Falcons",
			Bookmakers: []book{{Key: "draftkings", Markets: []market{{
				Key: "h2h",
				Outcomes: []outcome{
					{Name: "Tampa Bay Buccaneers", Price: price},
					{Name: "Atlanta Falcons", Price: price},
				},
			}}}},
		},
		{
			ID: "event-upcoming", CommenceTime: "2026-12-27T21:25:00Z",
			HomeTeam: "San Francisco 49ers", AwayTeam: "Kansas City Chiefs",
			Bookmakers: []book{{Key: "draftkings", Markets: []market{{
				Key: "h2h",
				Outcomes: []outcome{
					{Name: "San Francisco 49ers", Price: price},
					{Name: "Kansas City Chiefs", Price: price},
				},
			}}}},
		},
	})
	if err != nil {
		panic(err)
	}
	return string(body)
}

// propsBody is one archived prop board for the live game.
func propsBody() string {
	return `[{"event_id":"event-live","bookmaker":"draftkings","player":"Mike Evans",
		"market_key":"player_passing_yards","period":"FULL","line":250.5,
		"over_price":-115,"under_price":-105}]`
}

func dbtestDatabase(t *testing.T) *sql.DB {
	t.Helper()

	path := filepath.Join(t.TempDir(), "archive.db")
	database, err := db.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	require.NoError(t, db.Migrate(t.Context(), database))
	return database
}

func openReadOnly(t *testing.T, path string) *sql.DB {
	t.Helper()

	database, err := db.OpenReadOnly(path)
	require.NoError(t, err)
	return database
}

func scalarString(t *testing.T, database *sql.DB, query string) string {
	t.Helper()

	var value string
	require.NoError(t, database.QueryRowContext(t.Context(), query).Scan(&value))
	return value
}

func scalarInt(t *testing.T, database *sql.DB, query string) int {
	t.Helper()

	var value int
	require.NoError(t, database.QueryRowContext(t.Context(), query).Scan(&value))
	return value
}

func mustTime(t *testing.T, raw string) time.Time {
	t.Helper()

	value, err := time.Parse(time.RFC3339, raw)
	require.NoError(t, err)
	return value.UTC()
}
