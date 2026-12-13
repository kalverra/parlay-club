package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrEvalSnapshotNotFound is returned when no eval snapshot exists for a scope key.
var ErrEvalSnapshotNotFound = errors.New("eval snapshot not found")

// EvalSnapshotRow is one persisted market-wide evaluation report snapshot.
type EvalSnapshotRow struct {
	ScopeKey    string
	Watermark   string
	Version     string
	PayloadJSON string
	ComputedAt  time.Time
}

// EvalWatermark returns a compact fingerprint of settled game, nflverse, and
// archived boxscore state so background refreshes can detect stale snapshots
// without scanning the archive.
//
// The ESPN component scopes to final games and uses MAX(id), not COUNT(*):
// upcoming-game summary refreshes must not invalidate the settled eval
// snapshot, while a replaced final summary row keeps the same count and takes a
// larger row id.
func (s *Store) EvalWatermark(ctx context.Context) (string, error) {
	var (
		finalCount      int
		maxFinalID      string
		nflverseFetched string
		espnSummaryID   int64
	)
	err := s.readConn().QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM games WHERE status = ?),
			COALESCE((SELECT MAX(id) FROM games WHERE status = ?), ''),
			COALESCE((SELECT MAX(fetched_at) FROM sync_state WHERE source LIKE 'nflverse:season:%'), ''),
			COALESCE((
				SELECT MAX(r.id)
				FROM api_responses r
				JOIN games g ON r.key = 'espn:summary:' || g.id
				WHERE g.status = ?
				  AND r.key >= 'espn:summary:' AND r.key < 'espn:summary;'
			), 0)`,
		GameFinal, GameFinal, GameFinal,
	).Scan(&finalCount, &maxFinalID, &nflverseFetched, &espnSummaryID)
	if err != nil {
		return "", fmt.Errorf("eval watermark: %w", err)
	}
	return fmt.Sprintf(
		"final=%d:%s|nflverse=%s|espn=%d",
		finalCount,
		maxFinalID,
		nflverseFetched,
		espnSummaryID,
	), nil
}

// EvalSnapshot returns the persisted snapshot for scopeKey. Missing rows wrap
// ErrEvalSnapshotNotFound.
func (s *Store) EvalSnapshot(ctx context.Context, scopeKey string) (EvalSnapshotRow, error) {
	var (
		row        EvalSnapshotRow
		computedAt string
	)
	err := s.readConn().QueryRowContext(ctx, `
		SELECT scope_key, watermark, version, payload_json, computed_at
		FROM eval_snapshots
		WHERE scope_key = ?`, scopeKey,
	).Scan(&row.ScopeKey, &row.Watermark, &row.Version, &row.PayloadJSON, &computedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return EvalSnapshotRow{}, fmt.Errorf("eval snapshot %s: %w", scopeKey, ErrEvalSnapshotNotFound)
	}
	if err != nil {
		return EvalSnapshotRow{}, fmt.Errorf("eval snapshot %s: %w", scopeKey, err)
	}
	parsed, err := scanTimestamp(computedAt)
	if err != nil {
		return EvalSnapshotRow{}, fmt.Errorf("eval snapshot %s: %w", scopeKey, err)
	}
	row.ComputedAt = parsed
	return row, nil
}

// UpsertEvalSnapshot inserts or replaces the persisted snapshot for row.ScopeKey.
func (s *Store) UpsertEvalSnapshot(ctx context.Context, row EvalSnapshotRow) error {
	_, err := s.conn().ExecContext(ctx, `
		INSERT INTO eval_snapshots (scope_key, watermark, version, payload_json, computed_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (scope_key) DO UPDATE SET
			watermark = excluded.watermark,
			version = excluded.version,
			payload_json = excluded.payload_json,
			computed_at = excluded.computed_at`,
		row.ScopeKey,
		row.Watermark,
		row.Version,
		row.PayloadJSON,
		formatTimestamp(row.ComputedAt),
	)
	if err != nil {
		return fmt.Errorf("upsert eval snapshot %s: %w", row.ScopeKey, err)
	}
	return nil
}
