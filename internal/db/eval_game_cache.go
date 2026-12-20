package db

import (
	"context"
	"fmt"
	"time"
)

// EvalGameCacheRow is one cached per-game evaluation payload.
type EvalGameCacheRow struct {
	GameID      string
	Version     string
	Fingerprint string
	PayloadGzip []byte
	UpdatedAt   time.Time
}

// EvalGameInputState holds the database-side invalidation inputs used to
// validate cached per-game evaluation rows in a single query.
type EvalGameInputState struct {
	AliasFingerprint string
	SummaryIDByGame  map[string]int64
}

// EvalGameCacheEntries returns every cached per-game evaluation row keyed by
// game ID.
func (s *Store) EvalGameCacheEntries(ctx context.Context) (map[string]EvalGameCacheRow, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT game_id, version, fingerprint, payload_gzip, updated_at
		FROM eval_game_cache`)
	if err != nil {
		return nil, fmt.Errorf("eval game cache entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	entries := make(map[string]EvalGameCacheRow)
	for rows.Next() {
		var (
			row       EvalGameCacheRow
			updatedAt string
		)
		if err := rows.Scan(
			&row.GameID,
			&row.Version,
			&row.Fingerprint,
			&row.PayloadGzip,
			&updatedAt,
		); err != nil {
			return nil, fmt.Errorf("eval game cache entries: scan: %w", err)
		}
		parsed, err := scanTimestamp(updatedAt)
		if err != nil {
			return nil, fmt.Errorf("eval game cache entries %s: %w", row.GameID, err)
		}
		row.UpdatedAt = parsed
		entries[row.GameID] = row
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("eval game cache entries: rows: %w", err)
	}
	return entries, nil
}

// UpsertEvalGameCache inserts or replaces the cached evaluation payload for
// row.GameID.
func (s *Store) UpsertEvalGameCache(ctx context.Context, row EvalGameCacheRow) error {
	_, err := s.conn().ExecContext(ctx, `
		INSERT INTO eval_game_cache (game_id, version, fingerprint, payload_gzip, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (game_id) DO UPDATE SET
			version = excluded.version,
			fingerprint = excluded.fingerprint,
			payload_gzip = excluded.payload_gzip,
			updated_at = excluded.updated_at`,
		row.GameID,
		row.Version,
		row.Fingerprint,
		row.PayloadGzip,
		formatTimestamp(row.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("upsert eval game cache %s: %w", row.GameID, err)
	}
	return nil
}

// EvalGameInputs loads the player-alias fingerprint and the latest archived
// espn:summary:* row id for every final game in one query.
func (s *Store) EvalGameInputs(ctx context.Context) (EvalGameInputState, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT 0 AS kind, '' AS game_id, COUNT(*) AS num,
		       COALESCE(MAX(espn_id || ':' || norm_name), '') AS text_val
		FROM nflverse_player_aliases
		UNION ALL
		SELECT 1 AS kind, g.id AS game_id, MAX(r.id) AS num, '' AS text_val
		FROM api_responses r
		JOIN games g ON r.key = 'espn:summary:' || g.id
		WHERE g.status = ?
		  AND r.key >= 'espn:summary:' AND r.key < 'espn:summary;'
		GROUP BY g.id`,
		GameFinal,
	)
	if err != nil {
		return EvalGameInputState{}, fmt.Errorf("eval game inputs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	state := EvalGameInputState{
		SummaryIDByGame: make(map[string]int64),
	}
	for rows.Next() {
		var (
			kind    int
			gameID  string
			num     int64
			textVal string
		)
		if err := rows.Scan(&kind, &gameID, &num, &textVal); err != nil {
			return EvalGameInputState{}, fmt.Errorf("eval game inputs: scan: %w", err)
		}
		if kind == 0 {
			state.AliasFingerprint = fmt.Sprintf("%d:%s", num, textVal)
			continue
		}
		state.SummaryIDByGame[gameID] = num
	}
	if err := rows.Err(); err != nil {
		return EvalGameInputState{}, fmt.Errorf("eval game inputs: rows: %w", err)
	}
	return state, nil
}
