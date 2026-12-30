package prodclone

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/db"
)

// rewindCounts is what one rewound stage ended up with.
type rewindCounts struct {
	scheduled   int
	live        int
	final       int
	prodClocks  int
	modelClocks int
}

// rewind walks a copied backup back to the stage clock: rows created after it
// go away, games return to the state they were in, legs and slips go back to
// what production showed then, and the week's pick board is rebuilt from the
// responses production archived by then.
func rewind(
	ctx context.Context,
	database *sql.DB,
	store *db.Store,
	weekID int64,
	now time.Time,
	logger zerolog.Logger,
) (rewindCounts, error) {
	var counts rewindCounts

	games, err := store.GamesForWeek(ctx, weekID)
	if err != nil {
		return counts, fmt.Errorf("load week %d games: %w", weekID, err)
	}
	if len(games) == 0 {
		return counts, fmt.Errorf("week %d has no games", weekID)
	}

	states := make(map[string]gameState, len(games))
	for _, game := range games {
		state, err := deriveGameState(ctx, database, store, game, now)
		if err != nil {
			return counts, fmt.Errorf("place game %s at %s: %w", game.ID, stamp(now), err)
		}
		states[game.ID] = state
	}

	if err := dropRowsAfter(ctx, database, now); err != nil {
		return counts, err
	}
	if err := dropUnsyncedSlate(ctx, database, weekID, now); err != nil {
		return counts, err
	}
	if err := rewindOtherWeeks(ctx, database, weekID, now); err != nil {
		return counts, err
	}

	// The board sync only writes lines for games that have not kicked off, so
	// a game that is still to come, or in play at the stage clock, starts
	// scheduled and gets its real state applied afterwards. A game that had
	// already settled keeps production's final row, scores and box score.
	if err := scheduleWeek(ctx, database, games, states, now); err != nil {
		return counts, err
	}
	scheduled, err := store.GamesForWeek(ctx, weekID)
	if err != nil {
		return counts, fmt.Errorf("reload week %d games: %w", weekID, err)
	}
	if _, err := hydrateWeek(ctx, store, scheduled, now, logger); err != nil {
		return counts, fmt.Errorf("rebuild the pick board: %w", err)
	}

	counts, err = applyGameStates(ctx, database, games, states, now)
	if err != nil {
		return counts, err
	}

	phases, err := phasesForAllGames(ctx, database, weekID, states, now)
	if err != nil {
		return counts, err
	}
	if err := rewindLegs(ctx, database, phases, now); err != nil {
		return counts, err
	}
	if err := rewindSlips(ctx, database, now); err != nil {
		return counts, err
	}
	if err := rewindPickem(ctx, database, phases); err != nil {
		return counts, err
	}
	if err := clearCaches(ctx, database, now); err != nil {
		return counts, err
	}
	return counts, nil
}

// dropRowsAfter removes everything production wrote after the stage clock, so
// a rewound stage never shows a pick, a vote, or a price from the future.
func dropRowsAfter(ctx context.Context, database *sql.DB, now time.Time) error {
	at := stamp(now)
	statements := []struct {
		statement string
		args      []any
	}{
		{`DELETE FROM activity WHERE created_at > ?`, []any{at}},
		{`DELETE FROM leg_votes WHERE updated_at > ?`, []any{at}},
		{`DELETE FROM slip_risk_votes WHERE updated_at > ?`, []any{at}},
		{`DELETE FROM live_prob_snapshots WHERE recorded_at > ?`, []any{at}},
		{`DELETE FROM leg_placement_snapshots WHERE placed_at > ?`, []any{at}},
		{`DELETE FROM pickem_picks WHERE created_at > ?`, []any{at}},
		{`DELETE FROM odds WHERE fetched_at > ?`, []any{at}},
		{`DELETE FROM odds_history WHERE recorded_at > ?`, []any{at}},
		{`DELETE FROM slip_members WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{`DELETE FROM slip_games WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{`DELETE FROM wagers WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{`DELETE FROM reminder_tasks WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{`DELETE FROM activity WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{`DELETE FROM live_prob_snapshots WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{`DELETE FROM leg_placement_snapshots WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{
			`DELETE FROM leg_votes WHERE leg_id IN (
				SELECT id FROM legs WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)
			)`,
			[]any{at},
		},
		{`DELETE FROM legs WHERE slip_id IN (SELECT id FROM slips WHERE created_at > ?)`, []any{at}},
		{
			`DELETE FROM leg_placement_snapshots WHERE leg_id IN (SELECT id FROM legs WHERE created_at > ?)`,
			[]any{at},
		},
		{`DELETE FROM legs WHERE created_at > ?`, []any{at}},
		{`DELETE FROM slips WHERE created_at > ?`, []any{at}},
		{`UPDATE slip_members SET locked_at = NULL WHERE locked_at > ?`, []any{at}},
		{`UPDATE slip_members SET placed_at = NULL WHERE placed_at > ?`, []any{at}},
		{`UPDATE slip_members SET ready_at = NULL WHERE ready_at > ?`, []any{at}},
	}
	for _, step := range statements {
		if _, err := database.ExecContext(ctx, step.statement, step.args...); err != nil {
			return fmt.Errorf("%s: %w", firstLine(step.statement), err)
		}
	}
	return nil
}

// dropUnsyncedSlate removes a later week's slate that production had not synced
// yet at the stage clock. Without it the app's home page would name that later
// week as the current one and show no slips, because the newest week on record
// wins when a page wants "this week".
//
// A week counts as not yet synced when every one of its games kicks off after
// the stage clock and every row was last written after it. A week that is
// partly settled survives, so this only ever drops a slate that had not started.
func dropUnsyncedSlate(ctx context.Context, database *sql.DB, weekID int64, now time.Time) error {
	at := stamp(now)
	statements := []struct {
		statement string
		args      []any
	}{
		{
			`CREATE TEMP TABLE dropped_weeks AS
				SELECT week_id FROM games
				WHERE week_id != ?
				GROUP BY week_id
				HAVING MIN(kickoff_utc) > ? AND MIN(updated_at) > ?`,
			[]any{weekID, at, at},
		},
		{
			`CREATE TEMP TABLE dropped_games AS SELECT id FROM games WHERE week_id IN (SELECT week_id FROM dropped_weeks)`,
			nil,
		},
		{`DELETE FROM pickem_picks WHERE game_id IN (SELECT id FROM dropped_games)`, nil},
		{`DELETE FROM slip_games WHERE game_id IN (SELECT id FROM dropped_games)`, nil},
		{
			`DELETE FROM leg_votes WHERE leg_id IN (SELECT id FROM legs WHERE game_id IN (SELECT id FROM dropped_games))`,
			nil,
		},
		{
			`DELETE FROM leg_placement_snapshots WHERE leg_id IN (
				SELECT id FROM legs WHERE game_id IN (SELECT id FROM dropped_games)
			)`,
			nil,
		},
		{`DELETE FROM legs WHERE game_id IN (SELECT id FROM dropped_games)`, nil},
		{`DELETE FROM odds WHERE game_id IN (SELECT id FROM dropped_games)`, nil},
		{`DELETE FROM odds_history WHERE game_id IN (SELECT id FROM dropped_games)`, nil},
		{`DELETE FROM games WHERE id IN (SELECT id FROM dropped_games)`, nil},
		// Slips for a week that no longer exists go with it.
		{
			`DELETE FROM slip_members WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))`,
			nil,
		},
		{
			`DELETE FROM slip_games WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))`,
			nil,
		},
		{
			`DELETE FROM wagers WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))`,
			nil,
		},
		{
			`DELETE FROM reminder_tasks WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))`,
			nil,
		},
		{
			`DELETE FROM activity WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))`,
			nil,
		},
		{
			`DELETE FROM live_prob_snapshots WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))`,
			nil,
		},
		{
			`DELETE FROM leg_placement_snapshots WHERE slip_id IN (
				SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks)
			)`,
			nil,
		},
		{
			`DELETE FROM leg_votes WHERE leg_id IN (
				SELECT id FROM legs WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))
			)`,
			nil,
		},
		{
			`DELETE FROM leg_placement_snapshots WHERE leg_id IN (
				SELECT id FROM legs WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))
			)`,
			nil,
		},
		{
			`DELETE FROM legs WHERE slip_id IN (SELECT id FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks))`,
			nil,
		},
		{`DELETE FROM slips WHERE week_id IN (SELECT week_id FROM dropped_weeks)`, nil},
		{`DELETE FROM weeks WHERE id IN (SELECT week_id FROM dropped_weeks)`, nil},
		{`DROP TABLE dropped_games`, nil},
		{`DROP TABLE dropped_weeks`, nil},
	}
	for _, step := range statements {
		if _, err := database.ExecContext(ctx, step.statement, step.args...); err != nil {
			return fmt.Errorf("%s: %w", firstLine(step.statement), err)
		}
	}
	return nil
}

// rewindOtherWeeks puts games outside the rewound week back to their boundary
// state. An earlier week is already settled and stays as it is. A later week
// has not kicked off yet, so its scores come off.
func rewindOtherWeeks(ctx context.Context, database *sql.DB, weekID int64, now time.Time) error {
	rows, err := database.QueryContext(ctx, `
		SELECT id, kickoff_utc FROM games WHERE week_id != ?`, weekID)
	if err != nil {
		return fmt.Errorf("load other weeks' games: %w", err)
	}
	type game struct {
		id      string
		kickoff time.Time
	}
	var others []game
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan other game: %w", err)
		}
		kickoff, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			_ = rows.Close()
			return fmt.Errorf("parse kickoff %q: %w", raw, err)
		}
		others = append(others, game{id: id, kickoff: kickoff.UTC()})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("read other weeks' games: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close other weeks' games: %w", err)
	}

	for _, other := range others {
		if !now.Before(other.kickoff) {
			continue // finished or in play: production's row stands
		}
		if err := scheduleGame(ctx, database, other.id, now); err != nil {
			return err
		}
	}
	return nil
}

// scheduleWeek clears every score and in-game detail from the games that had
// not settled by the stage clock.
func scheduleWeek(
	ctx context.Context,
	database *sql.DB,
	games []db.Game,
	states map[string]gameState,
	now time.Time,
) error {
	for _, game := range games {
		if states[game.ID].Phase == phaseFinal {
			continue
		}
		if err := scheduleGame(ctx, database, game.ID, now); err != nil {
			return err
		}
	}
	return nil
}

func scheduleGame(ctx context.Context, database *sql.DB, gameID string, now time.Time) error {
	_, err := database.ExecContext(ctx, `
		UPDATE games
		SET status = 'SCHEDULED',
			home_score = NULL,
			away_score = NULL,
			period = NULL,
			clock = NULL,
			situation = NULL,
			home_timeouts = NULL,
			away_timeouts = NULL,
			boxscore_json = NULL,
			updated_at = ?
		WHERE id = ?`, stamp(now), gameID)
	if err != nil {
		return fmt.Errorf("schedule game %s: %w", gameID, err)
	}
	return nil
}

// applyGameStates writes the state each game of the week had at the stage
// clock. A settled game keeps production's final row untouched.
func applyGameStates(
	ctx context.Context,
	database *sql.DB,
	games []db.Game,
	states map[string]gameState,
	now time.Time,
) (rewindCounts, error) {
	var counts rewindCounts
	for _, game := range games {
		state := states[game.ID]
		switch state.Phase {
		case phaseScheduled:
			counts.scheduled++
		case phaseFinal:
			counts.final++
		case phaseLive:
			counts.live++
			switch state.ClockSource {
			case "prod":
				counts.prodClocks++
			case "model":
				counts.modelClocks++
			}
			if err := writeLiveGame(ctx, database, game.ID, state, now); err != nil {
				return counts, err
			}
		case phaseUnchanged:
			// Only games outside the rewound week land here, and rewind keeps
			// their rows as production left them.
		}
	}
	return counts, nil
}

func writeLiveGame(
	ctx context.Context,
	database *sql.DB,
	gameID string,
	state gameState,
	now time.Time,
) error {
	_, err := database.ExecContext(ctx, `
		UPDATE games
		SET status = 'LIVE',
			home_score = ?,
			away_score = ?,
			period = ?,
			clock = ?,
			situation = NULL,
			home_timeouts = NULL,
			away_timeouts = NULL,
			boxscore_json = NULL,
			updated_at = ?
		WHERE id = ?`,
		state.HomeScore, state.AwayScore, state.Period, state.Clock, stamp(now), gameID)
	if err != nil {
		return fmt.Errorf("write live game %s: %w", gameID, err)
	}
	return nil
}

// phasesForAllGames reports where every game sat at the stage clock, so legs
// outside the rewound week rewind too.
func phasesForAllGames(
	ctx context.Context,
	database *sql.DB,
	weekID int64,
	states map[string]gameState,
	now time.Time,
) (map[string]gamePhase, error) {
	phases := make(map[string]gamePhase, len(states))
	for id, state := range states {
		phases[id] = state.Phase
	}

	rows, err := database.QueryContext(ctx, `
		SELECT id, kickoff_utc FROM games WHERE week_id != ?`, weekID)
	if err != nil {
		return nil, fmt.Errorf("load games outside the week: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("scan game outside the week: %w", err)
		}
		kickoff, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, fmt.Errorf("parse kickoff %q: %w", raw, err)
		}
		switch {
		case now.Before(kickoff):
			phases[id] = phaseScheduled
		case !now.Before(kickoff.Add(gameLength)):
			phases[id] = phaseFinal
		default:
			phases[id] = phaseUnchanged
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read games outside the week: %w", err)
	}
	return phases, nil
}

// rewindLegs puts each leg back to the result it had at the stage clock. A leg
// on a settled game keeps production's grade. A leg on a live game takes the
// result production's own live snapshots recorded by then.
func rewindLegs(
	ctx context.Context,
	database *sql.DB,
	phases map[string]gamePhase,
	now time.Time,
) error {
	recorded, err := legStatesByLeg(ctx, database, now)
	if err != nil {
		return err
	}

	rows, err := database.QueryContext(ctx, `SELECT id, game_id FROM legs WHERE game_id IS NOT NULL`)
	if err != nil {
		return fmt.Errorf("load legs: %w", err)
	}
	type leg struct {
		id     int64
		gameID string
	}
	var legs []leg
	for rows.Next() {
		var id int64
		var gameID sql.NullString
		if err := rows.Scan(&id, &gameID); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan leg: %w", err)
		}
		if gameID.Valid {
			legs = append(legs, leg{id: id, gameID: gameID.String})
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("read legs: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close legs: %w", err)
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin leg rewind: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, item := range legs {
		result, grader := "PENDING", any(nil)
		switch phases[item.gameID] {
		case phaseFinal, phaseUnchanged:
			continue
		case phaseScheduled:
		case phaseLive:
			if decided, ok := legResultFromSnapshot(recorded[item.id]); ok {
				result, grader = decided, "auto"
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE legs SET result = ?, graded_by = ? WHERE id = ?`,
			result, grader, item.id); err != nil {
			return fmt.Errorf("rewind leg %d: %w", item.id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit leg rewind: %w", err)
	}
	return nil
}

// slipRow is the state one slip needs to recompute its grade.
type slipRow struct {
	id            int64
	status        string
	legsPerMember int
	members       []int64
	legs          []slipLegRow
}

// slipLegRow is one leg's contribution to a slip's grade.
type slipLegRow struct {
	userID  int64
	gameID  string
	result  string
	kickoff time.Time
}

// rewindSlips recomputes every slip's status and result from its rewound legs,
// using the app's own rule: a lost leg settles the slip at once, and a slip
// with undecided legs stays open until its first kickoff has passed and every
// member has made their picks.
func rewindSlips(ctx context.Context, database *sql.DB, now time.Time) error {
	slips, err := loadSlips(ctx, database)
	if err != nil {
		return err
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin slip rewind: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, slip := range slips {
		status, result := gradeRewoundSlip(slip, now)
		if _, err := tx.ExecContext(ctx,
			`UPDATE slips SET status = ?, result = ? WHERE id = ?`,
			status, result, slip.id); err != nil {
			return fmt.Errorf("rewind slip %d: %w", slip.id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit slip rewind: %w", err)
	}
	return nil
}

// loadSlips reads every slip with the legs and members its grade depends on.
func loadSlips(ctx context.Context, database *sql.DB) ([]slipRow, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT id, status, legs_per_member FROM slips ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("load slips: %w", err)
	}
	defer func() { _ = rows.Close() }()

	byID := make(map[int64]*slipRow)
	var order []int64
	for rows.Next() {
		var slip slipRow
		if err := rows.Scan(&slip.id, &slip.status, &slip.legsPerMember); err != nil {
			return nil, fmt.Errorf("scan slip: %w", err)
		}
		byID[slip.id] = &slip
		order = append(order, slip.id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read slips: %w", err)
	}

	members, err := loadSlipMembers(ctx, database)
	if err != nil {
		return nil, err
	}
	legs, err := loadSlipLegs(ctx, database)
	if err != nil {
		return nil, err
	}

	slips := make([]slipRow, 0, len(order))
	for _, id := range order {
		slip := byID[id]
		slip.members = members[id]
		slip.legs = legs[id]
		slips = append(slips, *slip)
	}
	return slips, nil
}

func loadSlipMembers(ctx context.Context, database *sql.DB) (map[int64][]int64, error) {
	rows, err := database.QueryContext(ctx, `SELECT slip_id, user_id FROM slip_members`)
	if err != nil {
		return nil, fmt.Errorf("load slip members: %w", err)
	}
	defer func() { _ = rows.Close() }()

	members := make(map[int64][]int64)
	for rows.Next() {
		var slipID, userID int64
		if err := rows.Scan(&slipID, &userID); err != nil {
			return nil, fmt.Errorf("scan slip member: %w", err)
		}
		members[slipID] = append(members[slipID], userID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read slip members: %w", err)
	}
	return members, nil
}

func loadSlipLegs(ctx context.Context, database *sql.DB) (map[int64][]slipLegRow, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT l.slip_id, l.user_id, COALESCE(l.game_id, ''), l.result, COALESCE(g.kickoff_utc, '')
		FROM legs l
		LEFT JOIN games g ON g.id = l.game_id`)
	if err != nil {
		return nil, fmt.Errorf("load slip legs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	legs := make(map[int64][]slipLegRow)
	for rows.Next() {
		var slipID, userID int64
		var gameID, result, kickoffRaw string
		if err := rows.Scan(&slipID, &userID, &gameID, &result, &kickoffRaw); err != nil {
			return nil, fmt.Errorf("scan slip leg: %w", err)
		}
		leg := slipLegRow{userID: userID, gameID: gameID, result: result}
		if kickoffRaw != "" {
			kickoff, err := time.Parse(time.RFC3339, kickoffRaw)
			if err != nil {
				return nil, fmt.Errorf("parse kickoff %q: %w", kickoffRaw, err)
			}
			leg.kickoff = kickoff.UTC()
		}
		legs[slipID] = append(legs[slipID], leg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read slip legs: %w", err)
	}
	return legs, nil
}

// gradeRewoundSlip mirrors the app's slip rule for a rewound slip.
func gradeRewoundSlip(slip slipRow, now time.Time) (status, result string) {
	if strings.EqualFold(slip.status, "DRAFT") {
		return "DRAFT", "PENDING"
	}
	if len(slip.legs) == 0 {
		// A slip with no picks yet is still open, not a settled push.
		return "OPEN", "PENDING"
	}

	result = slipResult(slip.legs)
	if result != "PENDING" {
		return "GRADED", result
	}
	if !started(slip.legs, now) {
		return "OPEN", result
	}
	if membersShort(slip) > 0 {
		return "OPEN", result
	}
	return "LOCKED", result
}

// slipResult is the app's rule for a slip's result from its legs.
func slipResult(legs []slipLegRow) string {
	pending, counted := false, false
	for _, leg := range legs {
		switch leg.result {
		case "LOST":
			return "LOST"
		case "PENDING", "NEEDS_GRADING":
			pending = true
		}
		if leg.result != "PUSH" && leg.result != "VOID" {
			counted = true
		}
	}
	switch {
	case pending:
		return "PENDING"
	case !counted:
		return "PUSH"
	default:
		return "WON"
	}
}

// started reports whether the slip's first kickoff has passed.
func started(legs []slipLegRow, now time.Time) bool {
	earliest := time.Time{}
	for _, leg := range legs {
		if leg.kickoff.IsZero() {
			continue
		}
		if earliest.IsZero() || leg.kickoff.Before(earliest) {
			earliest = leg.kickoff
		}
	}
	return !earliest.IsZero() && !now.Before(earliest)
}

// membersShort counts members who still owe picks.
func membersShort(slip slipRow) int {
	byUser := make(map[int64]int, len(slip.members))
	for _, leg := range slip.legs {
		byUser[leg.userID]++
	}
	short := 0
	for _, userID := range slip.members {
		if byUser[userID] < slip.legsPerMember {
			short++
		}
	}
	return short
}

// rewindPickem clears pick'em results for games that had not settled.
func rewindPickem(ctx context.Context, database *sql.DB, phases map[string]gamePhase) error {
	open := make([]string, 0, len(phases))
	for id, phase := range phases {
		if phase == phaseScheduled || phase == phaseLive {
			open = append(open, id)
		}
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin pick'em rewind: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, id := range open {
		if _, err := tx.ExecContext(ctx,
			`UPDATE pickem_picks SET result = 'PENDING' WHERE game_id = ?`, id); err != nil {
			return fmt.Errorf("rewind pick'em results for %s: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit pick'em rewind: %w", err)
	}
	return nil
}

// clearCaches drops scheduler rows a clone never runs.
func clearCaches(ctx context.Context, database *sql.DB, now time.Time) error {
	statements := []string{
		`DELETE FROM reminder_tasks`,
		`DELETE FROM result_checks`,
	}
	for _, statement := range statements {
		if _, err := database.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("%s: %w", firstLine(statement), err)
		}
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM sync_state WHERE fetched_at > ?`, stamp(now)); err != nil {
		return fmt.Errorf("drop sync markers from after the stage clock: %w", err)
	}
	return nil
}
