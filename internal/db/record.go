package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// Period selects all time or one NFL season for Record Book queries. A
// non-positive Season means all time.
type Period struct {
	Season int
}

// IsAllTime reports whether p covers every season.
func (p Period) IsAllTime() bool { return p.Season <= 0 }

// GradedSlip is a GRADED slip paired with its week coordinates for season
// ordering in the Record Book.
type GradedSlip struct {
	Slip Slip
	Week Week
}

// Seasons returns every NFL season that has at least one Co-Op slip across all
// groups, newest first.
func (s *Store) Seasons(ctx context.Context) ([]int, error) {
	return s.seasons(ctx, 0, false, SlipModeCoOp)
}

// GradedSeasons returns every NFL season that has at least one GRADED Co-Op
// slip across all groups, newest first.
func (s *Store) GradedSeasons(ctx context.Context) ([]int, error) {
	return s.seasons(ctx, 0, true, SlipModeCoOp)
}

// SeasonsForGroup returns every NFL season that has at least one Co-Op slip in
// groupID, newest first.
func (s *Store) SeasonsForGroup(ctx context.Context, groupID int64) ([]int, error) {
	return s.seasons(ctx, groupID, false, SlipModeCoOp)
}

// GradedSeasonsForGroup returns every NFL season that has at least one GRADED
// Co-Op slip in groupID, newest first.
func (s *Store) GradedSeasonsForGroup(ctx context.Context, groupID int64) ([]int, error) {
	return s.seasons(ctx, groupID, true, SlipModeCoOp)
}

// VersusSeasonsForGroup returns every NFL season that has at least one Versus
// slip in groupID, newest first.
func (s *Store) VersusSeasonsForGroup(ctx context.Context, groupID int64) ([]int, error) {
	return s.seasons(ctx, groupID, false, SlipModeVersus)
}

// GradedVersusSeasonsForGroup returns every NFL season that has at least one
// GRADED Versus slip in groupID, newest first.
func (s *Store) GradedVersusSeasonsForGroup(ctx context.Context, groupID int64) ([]int, error) {
	return s.seasons(ctx, groupID, true, SlipModeVersus)
}

// SettledWeeksForGroup returns weeks (newest first) that have at least one
// GRADED slip (Co-Op or Versus) or at least one decided pickem_picks row in
// groupID.
func (s *Store) SettledWeeksForGroup(ctx context.Context, groupID int64) ([]Week, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT wk.id, wk.season, wk.season_type, wk.week_num
		FROM weeks wk
		WHERE wk.id IN (
			SELECT s.week_id
			FROM slips s
			WHERE s.group_id = ? AND s.status = ?
			UNION
			SELECT p.week_id
			FROM pickem_picks p
			WHERE p.group_id = ? AND p.result IN (?, ?, ?)
		)
		ORDER BY wk.season DESC, wk.season_type DESC, wk.week_num DESC, wk.id DESC`,
		groupID, string(SlipGraded),
		groupID, string(parlay.Won), string(parlay.Lost), string(parlay.Push),
	)
	if err != nil {
		return nil, fmt.Errorf("list settled weeks for group %d: %w", groupID, err)
	}
	defer func() { _ = rows.Close() }()

	weeks := make([]Week, 0)
	for rows.Next() {
		var wk Week
		if err := rows.Scan(&wk.ID, &wk.Season, &wk.SeasonType, &wk.WeekNum); err != nil {
			return nil, fmt.Errorf("list settled weeks for group %d: %w", groupID, err)
		}
		weeks = append(weeks, wk)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list settled weeks for group %d: %w", groupID, err)
	}
	return weeks, nil
}

// FinalSeasons returns every NFL season that has at least one FINAL game,
// newest first.
func (s *Store) FinalSeasons(ctx context.Context) ([]int, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT DISTINCT wk.season
		FROM games g
		JOIN weeks wk ON wk.id = g.week_id
		WHERE g.status = ?
		ORDER BY wk.season DESC`,
		string(GameFinal))
	if err != nil {
		return nil, fmt.Errorf("list final seasons: %w", err)
	}
	defer func() { _ = rows.Close() }()

	seasons := make([]int, 0)
	for rows.Next() {
		var season int
		if err := rows.Scan(&season); err != nil {
			return nil, fmt.Errorf("list final seasons: %w", err)
		}
		seasons = append(seasons, season)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list final seasons: %w", err)
	}
	return seasons, nil
}

func (s *Store) seasons(ctx context.Context, groupID int64, gradedOnly bool, mode SlipMode) ([]int, error) {
	query := `
		SELECT DISTINCT wk.season
		FROM slips s
		JOIN weeks wk ON wk.id = s.week_id`
	clauses := []string{"s.mode = ?"}
	args := []any{string(mode)}
	if groupID > 0 {
		clauses = append(clauses, "s.group_id = ?")
		args = append(args, groupID)
	}
	if gradedOnly {
		clauses = append(clauses, "s.status = ?")
		args = append(args, string(SlipGraded))
	}
	query += "\n\t\tWHERE " + strings.Join(clauses, " AND ")
	query += " ORDER BY wk.season DESC"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list seasons for group %d: %w", groupID, err)
	}
	defer func() { _ = rows.Close() }()

	seasons := make([]int, 0)
	for rows.Next() {
		var season int
		if err := rows.Scan(&season); err != nil {
			return nil, fmt.Errorf("list seasons for group %d: %w", groupID, err)
		}
		seasons = append(seasons, season)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list seasons for group %d: %w", groupID, err)
	}
	return seasons, nil
}

// GradedSlipsForGroupPeriod returns every GRADED Co-Op slip in groupID for
// period, ordered chronologically by week, creation time, and slip ID.
func (s *Store) GradedSlipsForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]GradedSlip, error) {
	return s.gradedSlipsForGroupPeriod(ctx, groupID, period, SlipModeCoOp)
}

// GradedSlipsForGroupSeason returns every GRADED Co-Op slip in groupID for
// season.
func (s *Store) GradedSlipsForGroupSeason(ctx context.Context, groupID int64, season int) ([]GradedSlip, error) {
	return s.GradedSlipsForGroupPeriod(ctx, groupID, Period{Season: season})
}

// GradedVersusSlipsForGroupPeriod returns every GRADED Versus slip in groupID
// for period, ordered chronologically by week, creation time, and slip ID.
func (s *Store) GradedVersusSlipsForGroupPeriod(
	ctx context.Context,
	groupID int64,
	period Period,
) ([]GradedSlip, error) {
	return s.gradedSlipsForGroupPeriod(ctx, groupID, period, SlipModeVersus)
}

// GradedVersusSlipsForGroupSeason returns every GRADED Versus slip in groupID
// for season.
func (s *Store) GradedVersusSlipsForGroupSeason(ctx context.Context, groupID int64, season int) ([]GradedSlip, error) {
	return s.GradedVersusSlipsForGroupPeriod(ctx, groupID, Period{Season: season})
}

func (s *Store) gradedSlipsForGroupPeriod(
	ctx context.Context,
	groupID int64,
	period Period,
	mode SlipMode,
) ([]GradedSlip, error) {
	query := `
		SELECT ` + prefixedSlipColumns("s") + `,
			wk.id, wk.season, wk.season_type, wk.week_num
		FROM slips s
		JOIN weeks wk ON wk.id = s.week_id
		WHERE s.group_id = ? AND s.status = ? AND s.mode = ?`
	args := []any{groupID, string(SlipGraded), string(mode)}
	if !period.IsAllTime() {
		query += " AND wk.season = ?"
		args = append(args, period.Season)
	}
	query += " ORDER BY wk.season ASC, wk.season_type ASC, wk.week_num ASC, s.created_at ASC, s.id ASC"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list graded slips for group %d period %d: %w", groupID, period.Season, err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]GradedSlip, 0)
	for rows.Next() {
		gs, err := scanGradedSlip(rows)
		if err != nil {
			return nil, fmt.Errorf("list graded slips for group %d period %d: %w", groupID, period.Season, err)
		}
		out = append(out, gs)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list graded slips for group %d period %d: %w", groupID, period.Season, err)
	}
	return out, nil
}

// GradedLegsForGroupPeriod returns every leg on GRADED Co-Op slips in groupID
// for period, ordered by slip ID and leg ID.
func (s *Store) GradedLegsForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]Leg, error) {
	return s.gradedLegsForGroupPeriod(ctx, groupID, period, SlipModeCoOp)
}

// GradedLegsForGroupSeason returns every leg on GRADED Co-Op slips in groupID
// for season.
func (s *Store) GradedLegsForGroupSeason(ctx context.Context, groupID int64, season int) ([]Leg, error) {
	return s.GradedLegsForGroupPeriod(ctx, groupID, Period{Season: season})
}

// GradedVersusLegsForGroupPeriod returns every leg on GRADED Versus slips in
// groupID for period, ordered by slip ID and leg ID.
func (s *Store) GradedVersusLegsForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]Leg, error) {
	return s.gradedLegsForGroupPeriod(ctx, groupID, period, SlipModeVersus)
}

// GradedVersusLegsForGroupSeason returns every leg on GRADED Versus slips in
// groupID for season.
func (s *Store) GradedVersusLegsForGroupSeason(ctx context.Context, groupID int64, season int) ([]Leg, error) {
	return s.GradedVersusLegsForGroupPeriod(ctx, groupID, Period{Season: season})
}

func (s *Store) gradedLegsForGroupPeriod(
	ctx context.Context,
	groupID int64,
	period Period,
	mode SlipMode,
) ([]Leg, error) {
	query := `
		SELECT ` + prefixedLegColumns("l") + `
		FROM legs l
		JOIN slips s ON s.id = l.slip_id
		JOIN weeks wk ON wk.id = s.week_id
		WHERE s.group_id = ? AND s.status = ? AND s.mode = ?`
	args := []any{groupID, string(SlipGraded), string(mode)}
	if !period.IsAllTime() {
		query += " AND wk.season = ?"
		args = append(args, period.Season)
	}
	query += " ORDER BY l.slip_id ASC, l.id ASC"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list graded legs for group %d period %d: %w", groupID, period.Season, err)
	}
	defer func() { _ = rows.Close() }()

	legs := make([]Leg, 0)
	for rows.Next() {
		leg, err := scanLeg(rows)
		if err != nil {
			return nil, fmt.Errorf("list graded legs for group %d period %d: %w", groupID, period.Season, err)
		}
		legs = append(legs, leg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list graded legs for group %d period %d: %w", groupID, period.Season, err)
	}
	return legs, nil
}

// VotesForGroupPeriod returns the net vote tally (sum of +1/-1 votes) per leg
// ID for every leg on a GRADED Co-Op slip in groupID during period.
func (s *Store) VotesForGroupPeriod(ctx context.Context, groupID int64, period Period) (map[int64]int, error) {
	query := `
		SELECT v.leg_id, COALESCE(SUM(v.value), 0)
		FROM leg_votes v
		JOIN legs l ON l.id = v.leg_id
		JOIN slips s ON s.id = l.slip_id
		JOIN weeks wk ON wk.id = s.week_id
		WHERE s.group_id = ? AND s.status = ? AND s.mode = ?`
	args := []any{groupID, string(SlipGraded), string(SlipModeCoOp)}
	if !period.IsAllTime() {
		query += " AND wk.season = ?"
		args = append(args, period.Season)
	}
	query += " GROUP BY v.leg_id"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sum votes for group %d period %d: %w", groupID, period.Season, err)
	}
	defer func() { _ = rows.Close() }()

	votes := make(map[int64]int)
	for rows.Next() {
		var legID int64
		var net int
		if err := rows.Scan(&legID, &net); err != nil {
			return nil, fmt.Errorf("sum votes for group %d period %d: %w", groupID, period.Season, err)
		}
		votes[legID] = net
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sum votes for group %d period %d: %w", groupID, period.Season, err)
	}
	return votes, nil
}

// VotesForGroupSeason returns the net vote tally per leg ID for one season.
func (s *Store) VotesForGroupSeason(ctx context.Context, groupID int64, season int) (map[int64]int, error) {
	return s.VotesForGroupPeriod(ctx, groupID, Period{Season: season})
}

// RecordUsersForGroupPeriod returns every user who is a member of groupID or
// who authored a leg on a GRADED Co-Op slip in groupID during period.
func (s *Store) RecordUsersForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]User, error) {
	return s.recordUsersForGroupPeriod(ctx, groupID, period, SlipModeCoOp)
}

// RecordUsersForGroupSeason returns every user who is a member of groupID or
// who authored a leg on a GRADED Co-Op slip in groupID during season.
func (s *Store) RecordUsersForGroupSeason(ctx context.Context, groupID int64, season int) ([]User, error) {
	return s.RecordUsersForGroupPeriod(ctx, groupID, Period{Season: season})
}

// VersusRecordUsersForGroupPeriod returns every user who is a member of
// groupID or who authored a leg on a GRADED Versus slip in groupID during
// period.
func (s *Store) VersusRecordUsersForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]User, error) {
	return s.recordUsersForGroupPeriod(ctx, groupID, period, SlipModeVersus)
}

// VersusRecordUsersForGroupSeason returns every user who is a member of
// groupID or who authored a leg on a GRADED Versus slip in groupID during
// season.
func (s *Store) VersusRecordUsersForGroupSeason(ctx context.Context, groupID int64, season int) ([]User, error) {
	return s.VersusRecordUsersForGroupPeriod(ctx, groupID, Period{Season: season})
}

func (s *Store) recordUsersForGroupPeriod(
	ctx context.Context,
	groupID int64,
	period Period,
	mode SlipMode,
) ([]User, error) {
	query := `
		SELECT u.id, u.name, u.avatar_color, u.home_book, u.active, u.email, u.picture_url
		FROM users u
		WHERE u.id IN (
			SELECT user_id FROM group_members WHERE group_id = ?
			UNION
			SELECT l.user_id
			FROM legs l
			JOIN slips s ON s.id = l.slip_id
			JOIN weeks wk ON wk.id = s.week_id
			WHERE s.group_id = ? AND s.status = ? AND s.mode = ?`
	args := []any{groupID, groupID, string(SlipGraded), string(mode)}
	if !period.IsAllTime() {
		query += " AND wk.season = ?"
		args = append(args, period.Season)
	}
	query += "\n\t\t)\n\t\tORDER BY u.id"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list record users for group %d period %d: %w", groupID, period.Season, err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("list record users for group %d period %d: %w", groupID, period.Season, err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list record users for group %d period %d: %w", groupID, period.Season, err)
	}
	return users, nil
}

func scanGradedSlip(row rowScanner) (GradedSlip, error) {
	var (
		gs         GradedSlip
		scheduleID sql.NullInt64
		slateScope string
		mode       string
		chanceRule string
		minPct     sql.NullInt64
		maxPct     sql.NullInt64
		status     string
		result     string
		createdAt  string
	)
	if err := row.Scan(
		&gs.Slip.ID,
		&gs.Slip.GroupID,
		&gs.Slip.WeekID,
		&scheduleID,
		&gs.Slip.Name,
		&slateScope,
		&gs.Slip.LegsPerMember,
		&mode,
		&chanceRule,
		&minPct,
		&maxPct,
		&status,
		&result,
		&createdAt,
		&gs.Week.ID,
		&gs.Week.Season,
		&gs.Week.SeasonType,
		&gs.Week.WeekNum,
	); err != nil {
		return GradedSlip{}, err
	}
	if scheduleID.Valid {
		gs.Slip.ScheduleID = &scheduleID.Int64
	}
	parsed, err := scanTimestamp(createdAt)
	if err != nil {
		return GradedSlip{}, err
	}
	gs.Slip.SlateScope = SlateScope(slateScope)
	gs.Slip.Mode = SlipMode(mode)
	gs.Slip.Rules = VersusRules{
		ChanceRule: ChanceRule(chanceRule),
		MinPct:     nullableIntPtr(minPct),
		MaxPct:     nullableIntPtr(maxPct),
	}
	gs.Slip.Status = SlipStatus(status)
	gs.Slip.Result = parlay.Result(result)
	gs.Slip.CreatedAt = parsed
	return gs, nil
}

func prefixedSlipColumns(alias string) string {
	return prefixColumns(slipColumns, alias)
}

func prefixedLegColumns(alias string) string {
	return prefixColumns(legColumns, alias)
}

func prefixColumns(cols, alias string) string {
	parts := strings.Split(cols, ",")
	for i, part := range parts {
		parts[i] = alias + "." + strings.TrimSpace(part)
	}
	return strings.Join(parts, ", ")
}
