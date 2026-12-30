package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// ErrLegNotFound is returned when a leg lookup matches no row.
var ErrLegNotFound = errors.New("leg not found")

// ErrLegResultInvalid is returned when a leg result is not one the schema
// allows.
var ErrLegResultInvalid = errors.New("that result isn't valid")

// DefaultLegOdds is the American price the leg form starts with.
const DefaultLegOdds = -110

// Leg is one pick on a slip.
type Leg struct {
	ID             int64
	SlipID         int64
	UserID         int64
	GameID         *string
	MarketType     string
	Selection      string
	Team           *string
	PlayerName     *string
	PlayerID       *string
	Side           *string
	Line           *float64
	OriginalLine   *float64
	IsAlt          bool
	Odds           int
	PickHitPct     *int
	ConvictionTier string
	EstHitPct      *int
	VegasHitPct    *int
	ReasonTags     string
	RiskTag        string
	Take           string
	Result         parlay.Result
	GradedBy       *string
	CreatedAt      time.Time
}

// LegReasoning holds the optional pick conviction, estimate, tags, risk, and
// take stored on a leg.
type LegReasoning struct {
	ConvictionTier string
	EstHitPct      *int
	VegasHitPct    *int
	ReasonTags     string
	RiskTag        string
	Take           string
}

// Reasoning returns the leg's optional reasoning fields.
func (l Leg) Reasoning() LegReasoning {
	return LegReasoning{
		ConvictionTier: l.ConvictionTier,
		EstHitPct:      l.EstHitPct,
		VegasHitPct:    l.VegasHitPct,
		ReasonTags:     l.ReasonTags,
		RiskTag:        l.RiskTag,
		Take:           l.Take,
	}
}

// legColumns is the column list every leg query scans, in scanLeg order.
const legColumns = `
	id, slip_id, user_id, game_id, market_type, selection, team, player_name,
	player_id, side, line, original_line, is_alt, odds, pick_hit_pct,
	conviction_tier, est_hit_pct, vegas_hit_pct, reason_tags, risk_tag, take,
	result, graded_by, created_at`

// NormalizeLegAlt returns the leg with IsAlt forced on when the pick is a
// multi-touchdown tier (an ANYTIME_TD line that needs 2 or more TDs). Those
// legs bind to their exact line, so every write path stores them as alt legs.
func NormalizeLegAlt(leg Leg) Leg {
	if leg.MarketType == "ANYTIME_TD" && leg.Line != nil && TDTarget(leg.Line) >= 2 {
		leg.IsAlt = true
	}
	return leg
}

// CreateLeg adds one pick to a slip. An odds value of 0 takes DefaultLegOdds,
// and a new leg always starts PENDING. The returned leg has its stored ID and
// creation time. Multi-TD legs are stored as alt legs (see NormalizeLegAlt).
func (s *Store) CreateLeg(ctx context.Context, leg Leg) (Leg, error) {
	leg = NormalizeLegAlt(leg)
	odds := leg.Odds
	if odds == 0 {
		odds = DefaultLegOdds
	}

	result, err := s.conn().ExecContext(ctx, `
		INSERT INTO legs (
			slip_id, user_id, game_id, market_type, selection, team, player_name,
			player_id, side, line, original_line, is_alt, odds, pick_hit_pct
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		leg.SlipID,
		leg.UserID,
		nullableString(leg.GameID),
		leg.MarketType,
		leg.Selection,
		nullableString(leg.Team),
		nullableString(leg.PlayerName),
		nullableString(leg.PlayerID),
		nullableString(leg.Side),
		nullableFloat(leg.Line),
		nullableFloat(leg.OriginalLine),
		boolToInt(leg.IsAlt),
		odds,
		nullableInt(leg.PickHitPct),
	)
	if err != nil {
		return Leg{}, fmt.Errorf("insert leg on slip %d: %w", leg.SlipID, err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Leg{}, fmt.Errorf("insert leg on slip %d: %w", leg.SlipID, err)
	}
	return s.LegByID(ctx, id)
}

// LegByID returns the leg with the given ID. A missing row wraps
// ErrLegNotFound.
func (s *Store) LegByID(ctx context.Context, id int64) (Leg, error) {
	leg, err := scanLeg(s.readConn().QueryRowContext(ctx,
		"SELECT"+legColumns+" FROM legs WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Leg{}, fmt.Errorf("leg %d: %w", id, ErrLegNotFound)
	}
	if err != nil {
		return Leg{}, fmt.Errorf("leg %d: %w", id, err)
	}
	return leg, nil
}

// LegsForSlip returns a slip's legs in the order they were added.
func (s *Store) LegsForSlip(ctx context.Context, slipID int64) ([]Leg, error) {
	rows, err := s.readConn().QueryContext(ctx,
		"SELECT"+legColumns+" FROM legs WHERE slip_id = ? ORDER BY id", slipID)
	if err != nil {
		return nil, fmt.Errorf("list legs of slip %d: %w", slipID, err)
	}
	defer func() { _ = rows.Close() }()

	legs := make([]Leg, 0)
	for rows.Next() {
		leg, err := scanLeg(rows)
		if err != nil {
			return nil, fmt.Errorf("list legs of slip %d: %w", slipID, err)
		}
		legs = append(legs, leg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list legs of slip %d: %w", slipID, err)
	}
	return legs, nil
}

// LegsForSlips returns legs keyed by slip ID in added order for every slip in
// slipIDs. An empty slice returns an empty map without querying.
func (s *Store) LegsForSlips(ctx context.Context, slipIDs []int64) (map[int64][]Leg, error) {
	out := make(map[int64][]Leg, len(slipIDs))
	if len(slipIDs) == 0 {
		return out, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(slipIDs)), ",")
	args := make([]any, len(slipIDs))
	for i, id := range slipIDs {
		args[i] = id
	}

	// #nosec G202 -- placeholders contains only static "?,..." tokens.
	query := "SELECT" + legColumns + " FROM legs WHERE slip_id IN (" + placeholders + ") ORDER BY slip_id, id"
	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list legs for %d slips: %w", len(slipIDs), err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		leg, err := scanLeg(rows)
		if err != nil {
			return nil, fmt.Errorf("list legs for %d slips: %w", len(slipIDs), err)
		}
		out[leg.SlipID] = append(out[leg.SlipID], leg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list legs for %d slips: %w", len(slipIDs), err)
	}
	return out, nil
}

// UpdateLeg changes a leg's pick fields and clears any prior original_line.
// The owner, slip, result, and graded_by stay put. A missing leg wraps ErrLegNotFound.
func (s *Store) UpdateLeg(ctx context.Context, leg Leg) (Leg, error) {
	leg = NormalizeLegAlt(leg)
	result, err := s.conn().ExecContext(ctx, `
		UPDATE legs SET
			game_id = ?, market_type = ?, selection = ?, team = ?, player_name = ?,
			player_id = ?, side = ?, line = ?, original_line = NULL, is_alt = ?, odds = ?, pick_hit_pct = ?
		WHERE id = ?`,
		nullableString(leg.GameID),
		leg.MarketType,
		leg.Selection,
		nullableString(leg.Team),
		nullableString(leg.PlayerName),
		nullableString(leg.PlayerID),
		nullableString(leg.Side),
		nullableFloat(leg.Line),
		boolToInt(leg.IsAlt),
		leg.Odds,
		nullableInt(leg.PickHitPct),
		leg.ID,
	)
	if err != nil {
		return Leg{}, fmt.Errorf("update leg %d: %w", leg.ID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Leg{}, fmt.Errorf("update leg %d: %w", leg.ID, err)
	}
	if affected == 0 {
		return Leg{}, fmt.Errorf("update leg %d: %w", leg.ID, ErrLegNotFound)
	}
	return s.LegByID(ctx, leg.ID)
}

// UpdateLegReasoning replaces only a leg's reasoning fields. Votes, placed_at,
// activity, results, and pick fields stay untouched. A missing leg wraps
// ErrLegNotFound.
func (s *Store) UpdateLegReasoning(
	ctx context.Context,
	legID int64,
	reasoning LegReasoning,
) (Leg, error) {
	result, err := s.conn().ExecContext(ctx, `
		UPDATE legs SET
			conviction_tier = ?, est_hit_pct = ?, vegas_hit_pct = ?,
			reason_tags = ?, risk_tag = ?, take = ?
		WHERE id = ?`,
		reasoning.ConvictionTier,
		nullableInt(reasoning.EstHitPct),
		nullableInt(reasoning.VegasHitPct),
		reasoning.ReasonTags,
		reasoning.RiskTag,
		reasoning.Take,
		legID,
	)
	if err != nil {
		return Leg{}, fmt.Errorf("update leg %d reasoning: %w", legID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Leg{}, fmt.Errorf("update leg %d reasoning: %w", legID, err)
	}
	if affected == 0 {
		return Leg{}, fmt.Errorf("update leg %d reasoning: %w", legID, ErrLegNotFound)
	}
	return s.LegByID(ctx, legID)
}

// SyncLegLine updates a leg's line, selection, odds, and original_line after
// an unplaced consensus line move without touching result, graded_by, or votes.
// A missing leg wraps ErrLegNotFound.
func (s *Store) SyncLegLine(
	ctx context.Context,
	legID int64,
	line float64,
	selection string,
	odds int,
	originalLine *float64,
) error {
	result, err := s.conn().ExecContext(ctx, `
		UPDATE legs SET
			line = ?, selection = ?, odds = ?, original_line = ?
		WHERE id = ?`,
		line,
		selection,
		odds,
		nullableFloat(originalLine),
		legID,
	)
	if err != nil {
		return fmt.Errorf("sync leg line %d: %w", legID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("sync leg line %d: %w", legID, err)
	}
	if affected == 0 {
		return fmt.Errorf("sync leg line %d: %w", legID, ErrLegNotFound)
	}
	return nil
}

// PendingFinalLeg pairs a PENDING leg with the FINAL game it belongs to.
type PendingFinalLeg struct {
	Leg       Leg
	GameID    string
	HomeTeam  string
	AwayTeam  string
	HomeScore *int
	AwayScore *int
}

// PendingLegsOnFinalGames returns every PENDING leg whose game is FINAL,
// ordered by game ID then leg ID.
func (s *Store) PendingLegsOnFinalGames(ctx context.Context) ([]PendingFinalLeg, error) {
	return s.pendingLegsOnFinalGames(ctx, nil)
}

// PendingLegsOnFinalGamesForKickoff returns every PENDING leg whose game is
// FINAL and kicks off at kickoff, ordered by game ID then leg ID.
func (s *Store) PendingLegsOnFinalGamesForKickoff(
	ctx context.Context,
	kickoff time.Time,
) ([]PendingFinalLeg, error) {
	return s.pendingLegsOnFinalGames(ctx, &kickoff)
}

// HasPendingLegsForKickoff reports whether any PENDING leg on a non-DRAFT
// slip belongs to a game kicking off at kickoff.
func (s *Store) HasPendingLegsForKickoff(ctx context.Context, kickoff time.Time) (bool, error) {
	var exists int
	err := s.readConn().QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM legs l
			JOIN slips s ON s.id = l.slip_id
			JOIN games g ON g.id = l.game_id
			WHERE g.kickoff_utc = ? AND l.result = ? AND s.status != ?
		)`,
		formatTimestamp(kickoff), string(parlay.Pending), string(SlipDraft),
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check pending legs for kickoff %s: %w", formatTimestamp(kickoff), err)
	}
	return exists != 0, nil
}

func (s *Store) pendingLegsOnFinalGames(ctx context.Context, kickoff *time.Time) ([]PendingFinalLeg, error) {
	query := `
		SELECT
			l.id, l.slip_id, l.user_id, l.game_id, l.market_type, l.selection, l.team,
			l.player_name, l.player_id, l.side, l.line, l.original_line, l.is_alt, l.odds, l.pick_hit_pct,
			l.conviction_tier, l.est_hit_pct, l.vegas_hit_pct, l.reason_tags, l.risk_tag, l.take,
			l.result, l.graded_by, l.created_at,
			g.id, g.home_team, g.away_team, g.home_score, g.away_score
		FROM legs l
		JOIN slips s ON s.id = l.slip_id
		JOIN games g ON g.id = l.game_id
		WHERE g.status = ? AND l.result = ? AND s.status != ?`
	args := []any{string(GameFinal), string(parlay.Pending), string(SlipDraft)}
	if kickoff != nil {
		query += " AND g.kickoff_utc = ?"
		args = append(args, formatTimestamp(*kickoff))
	}
	query += " ORDER BY g.id, l.id"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pending legs on final games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]PendingFinalLeg, 0)
	for rows.Next() {
		var (
			item         PendingFinalLeg
			gameID       sql.NullString
			team         sql.NullString
			player       sql.NullString
			playerID     sql.NullString
			side         sql.NullString
			line         sql.NullFloat64
			originalLine sql.NullFloat64
			isAlt        int
			pickHitPct   sql.NullInt64
			estHitPct    sql.NullInt64
			vegasHitPct  sql.NullInt64
			result       string
			gradedBy     sql.NullString
			createdAt    string
			homeScore    sql.NullInt64
			awayScore    sql.NullInt64
		)
		if err := rows.Scan(
			&item.Leg.ID,
			&item.Leg.SlipID,
			&item.Leg.UserID,
			&gameID,
			&item.Leg.MarketType,
			&item.Leg.Selection,
			&team,
			&player,
			&playerID,
			&side,
			&line,
			&originalLine,
			&isAlt,
			&item.Leg.Odds,
			&pickHitPct,
			&item.Leg.ConvictionTier,
			&estHitPct,
			&vegasHitPct,
			&item.Leg.ReasonTags,
			&item.Leg.RiskTag,
			&item.Leg.Take,
			&result,
			&gradedBy,
			&createdAt,
			&item.GameID,
			&item.HomeTeam,
			&item.AwayTeam,
			&homeScore,
			&awayScore,
		); err != nil {
			return nil, fmt.Errorf("scan pending leg on final game: %w", err)
		}

		parsed, err := scanTimestamp(createdAt)
		if err != nil {
			return nil, fmt.Errorf("scan pending leg on final game: %w", err)
		}
		item.Leg.GameID = nullableStringPtr(gameID)
		item.Leg.Team = nullableStringPtr(team)
		item.Leg.PlayerName = nullableStringPtr(player)
		item.Leg.PlayerID = nullableStringPtr(playerID)
		item.Leg.Side = nullableStringPtr(side)
		if line.Valid {
			item.Leg.Line = &line.Float64
		}
		item.Leg.OriginalLine = nullableFloatPtr(originalLine)
		item.Leg.IsAlt = isAlt != 0
		item.Leg.PickHitPct = nullableIntPtr(pickHitPct)
		item.Leg.EstHitPct = nullableIntPtr(estHitPct)
		item.Leg.VegasHitPct = nullableIntPtr(vegasHitPct)
		item.Leg.Result = parlay.Result(result)
		item.Leg.GradedBy = nullableStringPtr(gradedBy)
		item.Leg.CreatedAt = parsed
		item.HomeScore = nullableIntPtr(homeScore)
		item.AwayScore = nullableIntPtr(awayScore)
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pending legs on final games: %w", err)
	}
	return out, nil
}

// SetLegResultIfPending updates a leg's result and grader only when the leg is
// still PENDING, returning true if the row was updated.
func (s *Store) SetLegResultIfPending(
	ctx context.Context,
	legID int64,
	result parlay.Result,
	gradedBy string,
) (bool, error) {
	if !result.IsLegResult() {
		return false, fmt.Errorf("set result on leg %d: %w", legID, ErrLegResultInvalid)
	}

	exec, err := s.conn().ExecContext(ctx,
		"UPDATE legs SET result = ?, graded_by = ? WHERE id = ? AND result = ?",
		string(result), gradedBy, legID, string(parlay.Pending),
	)
	if err != nil {
		return false, fmt.Errorf("set result on leg %d: %w", legID, err)
	}
	affected, err := exec.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set result on leg %d: %w", legID, err)
	}
	return affected > 0, nil
}

// SetLegResult writes one leg's result and the name of who graded it. A
// result the schema does not allow returns ErrLegResultInvalid, and a missing
// leg wraps ErrLegNotFound.
func (s *Store) SetLegResult(
	ctx context.Context,
	legID int64,
	result parlay.Result,
	gradedBy string,
) error {
	if !result.IsLegResult() {
		return fmt.Errorf("set result on leg %d: %w", legID, ErrLegResultInvalid)
	}

	exec, err := s.conn().ExecContext(ctx,
		"UPDATE legs SET result = ?, graded_by = ? WHERE id = ?", string(result), gradedBy, legID)
	if err != nil {
		return fmt.Errorf("set result on leg %d: %w", legID, err)
	}
	affected, err := exec.RowsAffected()
	if err != nil {
		return fmt.Errorf("set result on leg %d: %w", legID, err)
	}
	if affected == 0 {
		return fmt.Errorf("set result on leg %d: %w", legID, ErrLegNotFound)
	}
	return nil
}

// DeleteLeg removes one leg. A missing leg wraps ErrLegNotFound.
func (s *Store) DeleteLeg(ctx context.Context, id int64) error {
	result, err := s.conn().ExecContext(ctx, "DELETE FROM legs WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete leg %d: %w", id, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete leg %d: %w", id, err)
	}
	if affected == 0 {
		return fmt.Errorf("delete leg %d: %w", id, ErrLegNotFound)
	}
	return nil
}

// scanLeg reads the columns legColumns selects, in order.
func scanLeg(row rowScanner) (Leg, error) {
	var (
		leg          Leg
		gameID       sql.NullString
		team         sql.NullString
		player       sql.NullString
		playerID     sql.NullString
		side         sql.NullString
		line         sql.NullFloat64
		originalLine sql.NullFloat64
		isAlt        int
		pickHitPct   sql.NullInt64
		estHitPct    sql.NullInt64
		vegasHitPct  sql.NullInt64
		result       string
		gradedBy     sql.NullString
		createdAt    string
	)
	if err := row.Scan(
		&leg.ID,
		&leg.SlipID,
		&leg.UserID,
		&gameID,
		&leg.MarketType,
		&leg.Selection,
		&team,
		&player,
		&playerID,
		&side,
		&line,
		&originalLine,
		&isAlt,
		&leg.Odds,
		&pickHitPct,
		&leg.ConvictionTier,
		&estHitPct,
		&vegasHitPct,
		&leg.ReasonTags,
		&leg.RiskTag,
		&leg.Take,
		&result,
		&gradedBy,
		&createdAt,
	); err != nil {
		return Leg{}, err
	}

	parsed, err := scanTimestamp(createdAt)
	if err != nil {
		return Leg{}, err
	}
	leg.GameID = nullableStringPtr(gameID)
	leg.Team = nullableStringPtr(team)
	leg.PlayerName = nullableStringPtr(player)
	leg.PlayerID = nullableStringPtr(playerID)
	leg.Side = nullableStringPtr(side)
	if line.Valid {
		leg.Line = &line.Float64
	}
	leg.OriginalLine = nullableFloatPtr(originalLine)
	leg.IsAlt = isAlt != 0
	leg.PickHitPct = nullableIntPtr(pickHitPct)
	leg.EstHitPct = nullableIntPtr(estHitPct)
	leg.VegasHitPct = nullableIntPtr(vegasHitPct)
	leg.Result = parlay.Result(result)
	leg.GradedBy = nullableStringPtr(gradedBy)
	leg.CreatedAt = parsed
	return leg, nil
}

// nullableString turns a pointer into the value or NULL for a query argument.
func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// nullableFloat turns a pointer into the value or NULL for a query argument.
func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

// nullableStringPtr turns a scanned NULL-able string back into a pointer.
func nullableStringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
