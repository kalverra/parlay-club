package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// WagerPriceSource records where a wager's stored odds came from.
type WagerPriceSource string

// Valid values for Wager.PriceSource.
const (
	WagerPriceLegacy  WagerPriceSource = "legacy"
	WagerPriceBook    WagerPriceSource = "book"
	WagerPriceUnknown WagerPriceSource = "unknown"
)

// Wager is one group member's logged bet on a slip. CreatedAt and UpdatedAt
// are zero for wagers saved before migration 0046. PriceSource defaults to
// WagerPriceLegacy for rows saved before migration 0055.
type Wager struct {
	SlipID           int64
	UserID           int64
	Book             *string
	Stake            float64
	Odds             int
	BoostPct         float64
	ProtectionFeePct float64
	PriceSource      WagerPriceSource
	StraightDecimal  *float64
	StraightKey      string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

const wagerColumns = `
	slip_id, user_id, book, stake, odds, boost_pct, protection_fee_pct,
	price_source, straight_decimal, straight_key, created_at, updated_at`

// UpsertWager inserts or updates one member's logged bet on a slip. A new
// wager stamps CreatedAt and UpdatedAt from the caller's times when provided
// (falling back to wall-clock time); an edit preserves the original CreatedAt
// and moves only UpdatedAt.
func (s *Store) UpsertWager(ctx context.Context, wager Wager) (Wager, error) {
	wager.Book = normalizeOptionalText(wager.Book)
	if wager.PriceSource == "" {
		wager.PriceSource = WagerPriceLegacy
	}
	var straightDec any
	if wager.StraightDecimal != nil {
		straightDec = *wager.StraightDecimal
	}
	createdAt := wager.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	updatedAt := wager.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = createdAt
	}
	createdStamp := formatTimestamp(createdAt)
	updatedStamp := formatTimestamp(updatedAt)
	var stored Wager
	err := s.withWriteLock(ctx, func() error {
		var scanErr error
		stored, scanErr = scanWager(s.conn().QueryRowContext(ctx, `
		INSERT INTO wagers (
			slip_id, user_id, book, stake, odds, boost_pct, protection_fee_pct,
			price_source, straight_decimal, straight_key, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (slip_id, user_id) DO UPDATE SET
			book = excluded.book,
			stake = excluded.stake,
			odds = excluded.odds,
			boost_pct = excluded.boost_pct,
			protection_fee_pct = excluded.protection_fee_pct,
			price_source = excluded.price_source,
			straight_decimal = excluded.straight_decimal,
			straight_key = excluded.straight_key,
			updated_at = excluded.updated_at
		RETURNING `+wagerColumns,
			wager.SlipID, wager.UserID, wager.Book, wager.Stake, wager.Odds, wager.BoostPct,
			wager.ProtectionFeePct, string(wager.PriceSource), straightDec, wager.StraightKey,
			createdStamp, updatedStamp))
		return scanErr
	})
	if err != nil {
		return Wager{}, fmt.Errorf("upsert wager for slip %d user %d: %w", wager.SlipID, wager.UserID, err)
	}
	return stored, nil
}

// DeleteWager removes one member's logged bet on a slip. Removing a wager that
// does not exist changes nothing.
func (s *Store) DeleteWager(ctx context.Context, slipID, userID int64) error {
	_, err := s.conn().ExecContext(ctx,
		"DELETE FROM wagers WHERE slip_id = ? AND user_id = ?", slipID, userID)
	if err != nil {
		return fmt.Errorf("delete wager for slip %d user %d: %w", slipID, userID, err)
	}
	return nil
}

// WagerForUser returns one member's logged bet on a slip, and reports whether
// one exists.
func (s *Store) WagerForUser(ctx context.Context, slipID, userID int64) (Wager, bool, error) {
	row := s.readConn().QueryRowContext(ctx, `
		SELECT `+wagerColumns+`
		FROM wagers
		WHERE slip_id = ? AND user_id = ?`, slipID, userID)
	wager, err := scanWager(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Wager{}, false, nil
	}
	if err != nil {
		return Wager{}, false, fmt.Errorf("get wager for slip %d user %d: %w", slipID, userID, err)
	}
	return wager, true, nil
}

// LatestWagerForUser returns the user's most recently logged wager across
// slips (ordered by slip_id DESC), and reports whether one exists.
func (s *Store) LatestWagerForUser(ctx context.Context, userID int64) (Wager, bool, error) {
	row := s.readConn().QueryRowContext(ctx, `
		SELECT `+wagerColumns+`
		FROM wagers
		WHERE user_id = ?
		ORDER BY slip_id DESC
		LIMIT 1`, userID)
	wager, err := scanWager(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Wager{}, false, nil
	}
	if err != nil {
		return Wager{}, false, fmt.Errorf("get latest wager for user %d: %w", userID, err)
	}
	return wager, true, nil
}

// WagersForSlip returns every logged wager on a slip, ordered by user ID.
func (s *Store) WagersForSlip(ctx context.Context, slipID int64) ([]Wager, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT `+wagerColumns+`
		FROM wagers
		WHERE slip_id = ?
		ORDER BY user_id`, slipID)
	if err != nil {
		return nil, fmt.Errorf("list wagers for slip %d: %w", slipID, err)
	}
	defer func() { _ = rows.Close() }()

	wagers := make([]Wager, 0)
	for rows.Next() {
		wager, err := scanWager(rows)
		if err != nil {
			return nil, fmt.Errorf("list wagers for slip %d: %w", slipID, err)
		}
		wagers = append(wagers, wager)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list wagers for slip %d: %w", slipID, err)
	}
	return wagers, nil
}

// WagersForSlips returns every logged wager on slipIDs, grouped by slip and
// ordered by user ID within each slip.
func (s *Store) WagersForSlips(ctx context.Context, slipIDs []int64) (map[int64][]Wager, error) {
	out := make(map[int64][]Wager, len(slipIDs))
	if len(slipIDs) == 0 {
		return out, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(slipIDs)), ",")
	args := make([]any, len(slipIDs))
	for i, id := range slipIDs {
		args[i] = id
	}
	// #nosec G202 -- placeholders contains only static "?,..." tokens.
	query := "SELECT " + wagerColumns + " FROM wagers WHERE slip_id IN (" +
		placeholders + ") ORDER BY slip_id, user_id"
	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list wagers for %d slips: %w", len(slipIDs), err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		wager, err := scanWager(rows)
		if err != nil {
			return nil, fmt.Errorf("list wagers for %d slips: %w", len(slipIDs), err)
		}
		out[wager.SlipID] = append(out[wager.SlipID], wager)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list wagers for %d slips: %w", len(slipIDs), err)
	}
	return out, nil
}

// WagersForGroupPeriod returns every logged wager on Co-Op slips in groupID
// during period, ordered by slip ID and user ID.
func (s *Store) WagersForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]Wager, error) {
	return s.wagersForGroupPeriod(ctx, groupID, period, SlipModeCoOp)
}

// VersusWagersForGroupPeriod returns every logged wager on Versus slips in
// groupID during period, ordered by slip ID and user ID.
func (s *Store) VersusWagersForGroupPeriod(ctx context.Context, groupID int64, period Period) ([]Wager, error) {
	return s.wagersForGroupPeriod(ctx, groupID, period, SlipModeVersus)
}

func (s *Store) wagersForGroupPeriod(
	ctx context.Context,
	groupID int64,
	period Period,
	mode SlipMode,
) ([]Wager, error) {
	query := `
		SELECT ` + prefixColumns(wagerColumns, "w") + `
		FROM wagers w
		JOIN slips s ON s.id = w.slip_id
		JOIN weeks wk ON wk.id = s.week_id
		WHERE s.group_id = ? AND s.mode = ?`
	args := []any{groupID, string(mode)}
	if !period.IsAllTime() {
		query += " AND wk.season = ?"
		args = append(args, period.Season)
	}
	query += " ORDER BY w.slip_id, w.user_id"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list wagers for group %d period %d: %w", groupID, period.Season, err)
	}
	defer func() { _ = rows.Close() }()

	wagers := make([]Wager, 0)
	for rows.Next() {
		wager, err := scanWager(rows)
		if err != nil {
			return nil, fmt.Errorf("list wagers for group %d period %d: %w", groupID, period.Season, err)
		}
		wagers = append(wagers, wager)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list wagers for group %d period %d: %w", groupID, period.Season, err)
	}
	return wagers, nil
}

func scanWager(scanner interface{ Scan(...any) error }) (Wager, error) {
	var (
		wager       Wager
		book        sql.NullString
		priceSource string
		straightDec sql.NullFloat64
		createdAt   string
		updatedAt   string
	)
	if err := scanner.Scan(
		&wager.SlipID,
		&wager.UserID,
		&book,
		&wager.Stake,
		&wager.Odds,
		&wager.BoostPct,
		&wager.ProtectionFeePct,
		&priceSource,
		&straightDec,
		&wager.StraightKey,
		&createdAt,
		&updatedAt,
	); err != nil {
		return Wager{}, err
	}
	var err error
	if wager.CreatedAt, err = scanOptionalTimestamp(createdAt); err != nil {
		return Wager{}, err
	}
	if wager.UpdatedAt, err = scanOptionalTimestamp(updatedAt); err != nil {
		return Wager{}, err
	}
	wager.Book = nullableStringPtr(book)
	wager.PriceSource = WagerPriceSource(priceSource)
	if straightDec.Valid {
		v := straightDec.Float64
		wager.StraightDecimal = &v
	}
	return wager, nil
}

func normalizeOptionalText(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
