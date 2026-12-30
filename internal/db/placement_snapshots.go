package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// LegPlacementSnapshot is the quote one member placed for one leg when they
// marked the slip placed or saved a wager.
type LegPlacementSnapshot struct {
	SlipID   int64
	UserID   int64
	LegID    int64
	Book     string
	Line     *float64
	Price    int
	HitPct   *int
	PlacedAt time.Time
}

const placementSnapshotColumns = `
	slip_id, user_id, leg_id, book, line, price, hit_pct, placed_at`

// UpsertLegPlacementSnapshots replaces the placement snapshot for each leg in
// snapshots for one member on one slip. A zero PlacedAt stamps the current
// UTC time. Calling it inside an outer transaction reuses that transaction.
func (s *Store) UpsertLegPlacementSnapshots(
	ctx context.Context,
	slipID, userID int64,
	snapshots []LegPlacementSnapshot,
) error {
	if len(snapshots) == 0 {
		return nil
	}
	now := time.Now().UTC()
	return s.TxNamed(ctx, "upsert_leg_placement_snapshots", func(tx *Store) error {
		stmt, err := tx.conn().PrepareContext(ctx, `
			INSERT INTO leg_placement_snapshots (
				slip_id, user_id, leg_id, book, line, price, hit_pct, placed_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (slip_id, user_id, leg_id) DO UPDATE SET
				book = excluded.book,
				line = excluded.line,
				price = excluded.price,
				hit_pct = excluded.hit_pct,
				placed_at = excluded.placed_at`)
		if err != nil {
			return fmt.Errorf("prepare leg placement snapshot: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		for _, snapshot := range snapshots {
			placedAt := snapshot.PlacedAt
			if placedAt.IsZero() {
				placedAt = now
			}
			if _, err := stmt.ExecContext(ctx,
				slipID,
				userID,
				snapshot.LegID,
				snapshot.Book,
				nullableFloat(snapshot.Line),
				snapshot.Price,
				nullableInt(snapshot.HitPct),
				formatTimestamp(placedAt),
			); err != nil {
				return fmt.Errorf(
					"upsert leg placement snapshot slip %d user %d leg %d: %w",
					slipID, userID, snapshot.LegID, err,
				)
			}
		}
		return nil
	})
}

// LegPlacementSnapshotsForSlipUser returns one member's placement snapshots
// on a slip, keyed by leg ID.
func (s *Store) LegPlacementSnapshotsForSlipUser(
	ctx context.Context,
	slipID, userID int64,
) (map[int64]LegPlacementSnapshot, error) {
	rows, err := s.readConn().QueryContext(ctx, "SELECT"+placementSnapshotColumns+`
		FROM leg_placement_snapshots
		WHERE slip_id = ? AND user_id = ?
		ORDER BY leg_id`, slipID, userID)
	if err != nil {
		return nil, fmt.Errorf(
			"list leg placement snapshots slip %d user %d: %w", slipID, userID, err,
		)
	}
	defer func() { _ = rows.Close() }()

	snapshots := make(map[int64]LegPlacementSnapshot)
	for rows.Next() {
		snapshot, err := scanLegPlacementSnapshot(rows)
		if err != nil {
			return nil, fmt.Errorf(
				"list leg placement snapshots slip %d user %d: %w", slipID, userID, err,
			)
		}
		snapshots[snapshot.LegID] = snapshot
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate leg placement snapshots slip %d user %d: %w", slipID, userID, err,
		)
	}
	return snapshots, nil
}

// DeleteLegPlacementSnapshots removes one member's placement snapshots on a
// slip, such as when they unmark the slip placed.
func (s *Store) DeleteLegPlacementSnapshots(ctx context.Context, slipID, userID int64) error {
	if _, err := s.conn().ExecContext(ctx, `
		DELETE FROM leg_placement_snapshots
		WHERE slip_id = ? AND user_id = ?`, slipID, userID); err != nil {
		return fmt.Errorf(
			"delete leg placement snapshots slip %d user %d: %w", slipID, userID, err,
		)
	}
	return nil
}

// DeleteLegPlacementSnapshotsForSlip removes every member's placement
// snapshots on a slip, such as when a Co-Op leg edit clears placement.
func (s *Store) DeleteLegPlacementSnapshotsForSlip(ctx context.Context, slipID int64) error {
	if _, err := s.conn().ExecContext(ctx,
		`DELETE FROM leg_placement_snapshots WHERE slip_id = ?`, slipID); err != nil {
		return fmt.Errorf("delete leg placement snapshots slip %d: %w", slipID, err)
	}
	return nil
}

func scanLegPlacementSnapshot(row rowScanner) (LegPlacementSnapshot, error) {
	var (
		snapshot LegPlacementSnapshot
		line     sql.NullFloat64
		hitPct   sql.NullInt64
		placedAt string
	)
	if err := row.Scan(
		&snapshot.SlipID,
		&snapshot.UserID,
		&snapshot.LegID,
		&snapshot.Book,
		&line,
		&snapshot.Price,
		&hitPct,
		&placedAt,
	); err != nil {
		return LegPlacementSnapshot{}, err
	}
	parsed, err := scanTimestamp(placedAt)
	if err != nil {
		return LegPlacementSnapshot{}, err
	}
	snapshot.Line = nullableFloatPtr(line)
	if hitPct.Valid {
		value := int(hitPct.Int64)
		snapshot.HitPct = &value
	}
	snapshot.PlacedAt = parsed
	return snapshot, nil
}
