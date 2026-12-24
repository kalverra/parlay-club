package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// ErrPickEmResultInvalid is returned when a Pick-Em grade result is not one of
// WON, LOST, or PUSH.
var ErrPickEmResultInvalid = errors.New("that pick-em result isn't valid")

// PickEmPick is one straight-up winner selection in a group's Pick-Em pool.
type PickEmPick struct {
	ID         int64
	GroupID    int64
	WeekID     int64
	GameID     string
	UserID     int64
	PickedTeam string
	Result     parlay.Result
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// SeasonPickEmPick pairs a PickEmPick with its week coordinates for Record Book
// ordering and grouping.
type SeasonPickEmPick struct {
	Pick PickEmPick
	Week Week
}

// PendingFinalPickEm pairs a PENDING PickEmPick with its FINAL game's teams
// and scores for zero-API auto-grading.
type PendingFinalPickEm struct {
	Pick      PickEmPick
	HomeTeam  string
	AwayTeam  string
	HomeScore *int
	AwayScore *int
}

// PickEmGradeUpdate is a single PENDING -> WON/LOST/PUSH transition for
// GradePickEmPicks.
type PickEmGradeUpdate struct {
	ID     int64
	Result parlay.Result
}

const pickEmColumns = `
	id, group_id, week_id, game_id, user_id, picked_team, result, created_at, updated_at`

func prefixedPickEmColumns(alias string) string {
	return alias + ".id, " + alias + ".group_id, " + alias + ".week_id, " +
		alias + ".game_id, " + alias + ".user_id, " + alias + ".picked_team, " +
		alias + ".result, " + alias + ".created_at, " + alias + ".updated_at"
}

// UpsertPickEmPick inserts or switches a member's straight-up winner pick for
// one game in a group using a single atomic upsert.
func (s *Store) UpsertPickEmPick(
	ctx context.Context,
	groupID, weekID int64,
	gameID string,
	userID int64,
	pickedTeam string,
	now time.Time,
) (PickEmPick, error) {
	ts := formatTimestamp(now.UTC())
	var pick PickEmPick
	err := s.withWriteLock(ctx, func() error {
		var scanErr error
		pick, scanErr = scanPickEmPick(s.conn().QueryRowContext(ctx, `
		INSERT INTO pickem_picks (
			group_id, week_id, game_id, user_id, picked_team, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (group_id, game_id, user_id) DO UPDATE SET
			picked_team = excluded.picked_team,
			updated_at  = excluded.updated_at
		RETURNING `+pickEmColumns,
			groupID, weekID, gameID, userID, pickedTeam, ts, ts,
		))
		return scanErr
	})
	if err != nil {
		return PickEmPick{}, fmt.Errorf("upsert pick-em pick (group %d, game %s, user %d): %w",
			groupID, gameID, userID, err)
	}
	return pick, nil
}

// DeletePickEmPick removes a member's Pick-Em pick for one game in a group,
// returning true when a row was deleted.
func (s *Store) DeletePickEmPick(ctx context.Context, groupID int64, gameID string, userID int64) (bool, error) {
	exec, err := s.conn().ExecContext(ctx,
		`DELETE FROM pickem_picks WHERE group_id = ? AND game_id = ? AND user_id = ?`,
		groupID, gameID, userID,
	)
	if err != nil {
		return false, fmt.Errorf("delete pick-em pick (group %d, game %s, user %d): %w",
			groupID, gameID, userID, err)
	}
	affected, err := exec.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete pick-em pick (group %d, game %s, user %d): %w",
			groupID, gameID, userID, err)
	}
	return affected > 0, nil
}

// PickEmPicksForGroupWeek returns every Pick-Em pick in groupID for weekID,
// ordered by game ID then user ID.
func (s *Store) PickEmPicksForGroupWeek(ctx context.Context, groupID, weekID int64) ([]PickEmPick, error) {
	rows, err := s.readConn().QueryContext(ctx,
		`SELECT `+pickEmColumns+`
		FROM pickem_picks
		WHERE group_id = ? AND week_id = ?
		ORDER BY game_id, user_id`,
		groupID, weekID,
	)
	if err != nil {
		return nil, fmt.Errorf("list pick-em picks (group %d, week %d): %w", groupID, weekID, err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PickEmPick, 0)
	for rows.Next() {
		pick, err := scanPickEmPick(rows)
		if err != nil {
			return nil, fmt.Errorf("list pick-em picks (group %d, week %d): %w", groupID, weekID, err)
		}
		out = append(out, pick)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pick-em picks (group %d, week %d): %w", groupID, weekID, err)
	}
	return out, nil
}

// PickEmPicksForGroupPeriod returns every Pick-Em pick in groupID for period,
// ordered chronologically by week, game ID, and user ID.
func (s *Store) PickEmPicksForGroupPeriod(
	ctx context.Context,
	groupID int64,
	period Period,
) ([]SeasonPickEmPick, error) {
	query := `
		SELECT ` + prefixedPickEmColumns("p") + `,
			wk.id, wk.season, wk.season_type, wk.week_num
		FROM pickem_picks p
		JOIN weeks wk ON wk.id = p.week_id
		WHERE p.group_id = ?`
	args := []any{groupID}
	if !period.IsAllTime() {
		query += " AND wk.season = ?"
		args = append(args, period.Season)
	}
	query += " ORDER BY wk.season, wk.season_type, wk.week_num, p.game_id, p.user_id"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pick-em picks (group %d, period %d): %w", groupID, period.Season, err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]SeasonPickEmPick, 0)
	for rows.Next() {
		var (
			item      SeasonPickEmPick
			result    string
			createdAt string
			updatedAt string
		)
		if err := rows.Scan(
			&item.Pick.ID,
			&item.Pick.GroupID,
			&item.Pick.WeekID,
			&item.Pick.GameID,
			&item.Pick.UserID,
			&item.Pick.PickedTeam,
			&result,
			&createdAt,
			&updatedAt,
			&item.Week.ID,
			&item.Week.Season,
			&item.Week.SeasonType,
			&item.Week.WeekNum,
		); err != nil {
			return nil, fmt.Errorf("scan pick-em pick (group %d, period %d): %w", groupID, period.Season, err)
		}
		var err error
		item.Pick.Result = parlay.Result(result)
		if item.Pick.CreatedAt, err = scanTimestamp(createdAt); err != nil {
			return nil, fmt.Errorf("scan pick-em pick created_at: %w", err)
		}
		if item.Pick.UpdatedAt, err = scanTimestamp(updatedAt); err != nil {
			return nil, fmt.Errorf("scan pick-em pick updated_at: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pick-em picks (group %d, period %d): %w", groupID, period.Season, err)
	}
	return out, nil
}

// PickEmPicksForGroupSeason returns every Pick-Em pick in groupID for season.
func (s *Store) PickEmPicksForGroupSeason(
	ctx context.Context,
	groupID int64,
	season int,
) ([]SeasonPickEmPick, error) {
	return s.PickEmPicksForGroupPeriod(ctx, groupID, Period{Season: season})
}

// PickEmSeasonsForGroup returns every NFL season that has at least one Pick-Em
// pick in groupID, newest first.
func (s *Store) PickEmSeasonsForGroup(ctx context.Context, groupID int64) ([]int, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT DISTINCT wk.season
		FROM pickem_picks p
		JOIN weeks wk ON wk.id = p.week_id
		WHERE p.group_id = ?
		ORDER BY wk.season DESC`,
		groupID,
	)
	if err != nil {
		return nil, fmt.Errorf("list pick-em seasons for group %d: %w", groupID, err)
	}
	defer func() { _ = rows.Close() }()

	seasons := make([]int, 0)
	for rows.Next() {
		var season int
		if err := rows.Scan(&season); err != nil {
			return nil, fmt.Errorf("list pick-em seasons for group %d: %w", groupID, err)
		}
		seasons = append(seasons, season)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pick-em seasons for group %d: %w", groupID, err)
	}
	return seasons, nil
}

// PickEmUsersForGroupPeriod returns every user who is a current member of
// groupID or who made a Pick-Em pick in groupID during period, ordered by user
// ID.
func (s *Store) PickEmUsersForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]User, error) {
	query := `
		SELECT u.id, u.name, u.avatar_color, u.home_book, u.active, u.email, u.picture_url
		FROM users u
		WHERE u.id IN (
			SELECT user_id FROM group_members WHERE group_id = ?
			UNION
			SELECT p.user_id
			FROM pickem_picks p
			JOIN weeks wk ON wk.id = p.week_id
			WHERE p.group_id = ?`
	args := []any{groupID, groupID}
	if !period.IsAllTime() {
		query += " AND wk.season = ?"
		args = append(args, period.Season)
	}
	query += "\n\t\t)\n\t\tORDER BY u.id"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pick-em users for group %d period %d: %w", groupID, period.Season, err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("list pick-em users for group %d period %d: %w", groupID, period.Season, err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pick-em users for group %d period %d: %w", groupID, period.Season, err)
	}
	return users, nil
}

// PickEmUsersForGroupSeason returns every user who is a current member of
// groupID or who made a Pick-Em pick in groupID during season.
func (s *Store) PickEmUsersForGroupSeason(ctx context.Context, groupID int64, season int) ([]User, error) {
	return s.PickEmUsersForGroupPeriod(ctx, groupID, Period{Season: season})
}

// PendingPickEmOnFinalGames returns every PENDING Pick-Em pick whose game is
// FINAL, ordered by game ID then pick ID.
func (s *Store) PendingPickEmOnFinalGames(ctx context.Context) ([]PendingFinalPickEm, error) {
	return s.pendingPickEmOnFinalGames(ctx, nil)
}

// PendingPickEmOnFinalGamesForKickoff returns every PENDING Pick-Em pick whose
// game is FINAL and kicks off at kickoff, ordered by game ID then pick ID.
func (s *Store) PendingPickEmOnFinalGamesForKickoff(
	ctx context.Context,
	kickoff time.Time,
) ([]PendingFinalPickEm, error) {
	return s.pendingPickEmOnFinalGames(ctx, &kickoff)
}

func (s *Store) pendingPickEmOnFinalGames(
	ctx context.Context,
	kickoff *time.Time,
) ([]PendingFinalPickEm, error) {
	query := `
		SELECT ` + prefixedPickEmColumns("p") + `,
			g.home_team, g.away_team, g.home_score, g.away_score
		FROM pickem_picks p
		JOIN games g ON g.id = p.game_id
		WHERE g.status = ? AND p.result = ?`
	args := []any{string(GameFinal), string(parlay.Pending)}
	if kickoff != nil {
		query += " AND g.kickoff_utc = ?"
		args = append(args, formatTimestamp(*kickoff))
	}
	query += " ORDER BY g.id, p.id"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pending pick-em picks on final games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PendingFinalPickEm, 0)
	for rows.Next() {
		var (
			item      PendingFinalPickEm
			result    string
			createdAt string
			updatedAt string
			homeScore sql.NullInt64
			awayScore sql.NullInt64
		)
		if err := rows.Scan(
			&item.Pick.ID,
			&item.Pick.GroupID,
			&item.Pick.WeekID,
			&item.Pick.GameID,
			&item.Pick.UserID,
			&item.Pick.PickedTeam,
			&result,
			&createdAt,
			&updatedAt,
			&item.HomeTeam,
			&item.AwayTeam,
			&homeScore,
			&awayScore,
		); err != nil {
			return nil, fmt.Errorf("scan pending pick-em pick on final game: %w", err)
		}
		var err error
		item.Pick.Result = parlay.Result(result)
		if item.Pick.CreatedAt, err = scanTimestamp(createdAt); err != nil {
			return nil, fmt.Errorf("scan pending pick-em created_at: %w", err)
		}
		if item.Pick.UpdatedAt, err = scanTimestamp(updatedAt); err != nil {
			return nil, fmt.Errorf("scan pending pick-em updated_at: %w", err)
		}
		item.HomeScore = nullableIntPtr(homeScore)
		item.AwayScore = nullableIntPtr(awayScore)
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending pick-em picks on final games: %w", err)
	}
	return out, nil
}

// GradePickEmPicks updates PENDING Pick-Em picks to WON, LOST, or PUSH in a
// single transaction, returning the number of rows actually graded.
func (s *Store) GradePickEmPicks(ctx context.Context, updates []PickEmGradeUpdate) (int, error) {
	if len(updates) == 0 {
		return 0, nil
	}
	for _, u := range updates {
		if !isPickEmGradeResult(u.Result) {
			return 0, fmt.Errorf("grade pick-em pick %d (%q): %w", u.ID, u.Result, ErrPickEmResultInvalid)
		}
	}

	graded := 0
	err := s.TxNamed(ctx, "grade_pickem_picks", func(tx *Store) error {
		stmt, err := tx.conn().PrepareContext(ctx,
			`UPDATE pickem_picks SET result = ? WHERE id = ? AND result = ?`,
		)
		if err != nil {
			return fmt.Errorf("prepare pick-em grade update: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		for _, u := range updates {
			exec, err := stmt.ExecContext(ctx, string(u.Result), u.ID, string(parlay.Pending))
			if err != nil {
				return fmt.Errorf("grade pick-em pick %d: %w", u.ID, err)
			}
			affected, err := exec.RowsAffected()
			if err != nil {
				return fmt.Errorf("grade pick-em pick %d: %w", u.ID, err)
			}
			graded += int(affected)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return graded, nil
}

func isPickEmGradeResult(r parlay.Result) bool {
	return r == parlay.Won || r == parlay.Lost || r == parlay.Push
}

type pickEmScanner interface {
	Scan(dest ...any) error
}

func scanPickEmPick(row pickEmScanner) (PickEmPick, error) {
	var (
		pick      PickEmPick
		result    string
		createdAt string
		updatedAt string
	)
	if err := row.Scan(
		&pick.ID,
		&pick.GroupID,
		&pick.WeekID,
		&pick.GameID,
		&pick.UserID,
		&pick.PickedTeam,
		&result,
		&createdAt,
		&updatedAt,
	); err != nil {
		return PickEmPick{}, err
	}
	var err error
	pick.Result = parlay.Result(result)
	if pick.CreatedAt, err = scanTimestamp(createdAt); err != nil {
		return PickEmPick{}, err
	}
	if pick.UpdatedAt, err = scanTimestamp(updatedAt); err != nil {
		return PickEmPick{}, err
	}
	return pick, nil
}
