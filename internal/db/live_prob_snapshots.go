package db

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"
)

const liveProbDeadbandBps = 100 // 1.0 percentage point

// LiveProbSnapshot is one persisted hit-chance point for a slip or one of its
// legs.
type LiveProbSnapshot struct {
	ID         int64
	SlipID     int64
	LegID      *int64 // nil for the combined slip series
	RecordedAt time.Time
	ProbBps    int    // 0..10000 (basis points, 10000 = 100.00%)
	State      string // SCHEDULED, LIVE, CASHED, BUSTED, PUSH, VOID
	ClockLabel string
	EventNote  string
}

// Prob returns ProbBps normalized to [0, 1].
func (s LiveProbSnapshot) Prob() float64 {
	return float64(s.ProbBps) / 10000.0
}

// LiveProbSeriesSample describes the current evaluated probability and pre-game
// baseline for either the combined slip (LegID == nil) or one counting leg.
type LiveProbSeriesSample struct {
	LegID       *int64
	PreGameProb float64   // 0..1; used when seeding the initial SCHEDULED anchor
	AnchorAt    time.Time // optional pre-game anchor timestamp (clamped < now)
	Prob        float64   // 0..1 current evaluated hit chance
	State       string    // SCHEDULED, LIVE, CASHED, BUSTED, PUSH, VOID
	ClockLabel  string
	EventNote   string
}

type liveProbSeriesKey struct {
	hasLeg bool
	legID  int64
}

type liveProbLastPoint struct {
	probBps int
	state   string
}

func makeLiveProbSeriesKey(legID *int64) liveProbSeriesKey {
	if legID == nil {
		return liveProbSeriesKey{}
	}
	return liveProbSeriesKey{hasLeg: true, legID: *legID}
}

func probToBps(prob float64) int {
	if math.IsNaN(prob) || prob <= 0 {
		return 0
	}
	if prob >= 1 {
		return 10000
	}
	bps := int(math.Round(prob * 10000))
	if bps < 0 {
		return 0
	}
	if bps > 10000 {
		return 10000
	}
	return bps
}

func clampAnchorTime(anchorAt, now time.Time) time.Time {
	nowSec := now.UTC().Truncate(time.Second)
	if anchorAt.IsZero() {
		return nowSec.Add(-time.Second)
	}
	anchorSec := anchorAt.UTC().Truncate(time.Second)
	if !anchorSec.Before(nowSec) {
		return nowSec.Add(-time.Second)
	}
	return anchorAt.UTC()
}

func isTerminalLiveProbState(state string) bool {
	switch state {
	case "CASHED", "BUSTED", "PUSH", "VOID":
		return true
	default:
		return false
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// RecordLiveProbSnapshots persists deduplicated hit-chance snapshots for a slip
// and its counting legs in a single transaction.
//
// For any series (combined slip or individual leg) with no existing rows, it
// first seeds a SCHEDULED pre-game anchor row at sample.AnchorAt (clamped to
// at least 1 second before now). A current snapshot at now is then inserted
// only when |prob_bps - last_bps| >= 100 (1.0 percentage point) or
// state != last_state, and terminal settled states are never duplicated.
func (s *Store) RecordLiveProbSnapshots(
	ctx context.Context,
	slipID int64,
	now time.Time,
	samples []LiveProbSeriesSample,
) error {
	if len(samples) == 0 {
		return nil
	}

	return s.TxNamed(ctx, "record_live_prob_snapshots", func(tx *Store) error {
		latest, err := tx.latestLiveProbBySeries(ctx, slipID)
		if err != nil {
			return err
		}

		stmt, err := tx.conn().PrepareContext(ctx, `
			INSERT INTO live_prob_snapshots (slip_id, leg_id, recorded_at, prob_bps, state, clock_label, event_note)
			VALUES (?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare live prob snapshot insert: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		nowUTC := now.UTC()
		for _, sample := range samples {
			key := makeLiveProbSeriesKey(sample.LegID)
			var legArg any
			if sample.LegID != nil {
				legArg = *sample.LegID
			}

			last, exists := latest[key]
			if !exists {
				anchorBps := probToBps(sample.PreGameProb)
				anchorAt := clampAnchorTime(sample.AnchorAt, nowUTC)
				if _, err := stmt.ExecContext(
					ctx,
					slipID,
					legArg,
					formatTimestamp(anchorAt),
					anchorBps,
					"SCHEDULED",
					"",
					nil,
				); err != nil {
					return fmt.Errorf("insert live prob anchor for slip %d: %w", slipID, err)
				}
				last = liveProbLastPoint{probBps: anchorBps, state: "SCHEDULED"}
				latest[key] = last
			}

			if isTerminalLiveProbState(last.state) && sample.State == last.state {
				continue
			}

			currBps := probToBps(sample.Prob)
			if absInt(currBps-last.probBps) < liveProbDeadbandBps && sample.State == last.state {
				continue
			}

			if _, err := stmt.ExecContext(
				ctx,
				slipID,
				legArg,
				formatTimestamp(nowUTC),
				currBps,
				sample.State,
				sample.ClockLabel,
				nullableStringValue(sample.EventNote),
			); err != nil {
				return fmt.Errorf("insert live prob snapshot for slip %d: %w", slipID, err)
			}
			latest[key] = liveProbLastPoint{probBps: currBps, state: sample.State}
		}
		return nil
	})
}

func (s *Store) latestLiveProbBySeries(
	ctx context.Context,
	slipID int64,
) (map[liveProbSeriesKey]liveProbLastPoint, error) {
	rows, err := s.conn().QueryContext(ctx, `
		SELECT leg_id, prob_bps, state
		FROM live_prob_snapshots
		WHERE slip_id = ?
		ORDER BY recorded_at ASC, id ASC`,
		slipID,
	)
	if err != nil {
		return nil, fmt.Errorf("query latest live prob snapshots for slip %d: %w", slipID, err)
	}
	defer func() { _ = rows.Close() }()

	latest := make(map[liveProbSeriesKey]liveProbLastPoint)
	for rows.Next() {
		var (
			legID   sql.NullInt64
			probBps int
			state   string
		)
		if err := rows.Scan(&legID, &probBps, &state); err != nil {
			return nil, fmt.Errorf("scan latest live prob snapshot: %w", err)
		}
		var key liveProbSeriesKey
		if legID.Valid {
			key = liveProbSeriesKey{hasLeg: true, legID: legID.Int64}
		}
		latest[key] = liveProbLastPoint{probBps: probBps, state: state}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest live prob snapshots: %w", err)
	}
	return latest, nil
}

// LiveProbSnapshotsForSlip returns all persisted hit-chance snapshots for
// slipID ordered chronologically by recorded_at and row id.
func (s *Store) LiveProbSnapshotsForSlip(ctx context.Context, slipID int64) ([]LiveProbSnapshot, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT id, slip_id, leg_id, recorded_at, prob_bps, state, clock_label, event_note
		FROM live_prob_snapshots
		WHERE slip_id = ?
		ORDER BY recorded_at ASC, id ASC`,
		slipID,
	)
	if err != nil {
		return nil, fmt.Errorf("live prob snapshots for slip %d: %w", slipID, err)
	}
	defer func() { _ = rows.Close() }()

	var out []LiveProbSnapshot
	for rows.Next() {
		snap, err := scanLiveProbSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate live prob snapshots: %w", err)
	}
	return out, nil
}

// LiveProbSnapshotsForSlips returns all persisted hit-chance snapshots for the
// given slipIDs grouped by slip ID, with each slice ordered by
// (recorded_at ASC, id ASC).
func (s *Store) LiveProbSnapshotsForSlips(
	ctx context.Context,
	slipIDs []int64,
) (map[int64][]LiveProbSnapshot, error) {
	out := make(map[int64][]LiveProbSnapshot)
	if len(slipIDs) == 0 {
		return out, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(slipIDs)), ",")
	args := make([]any, len(slipIDs))
	for i, id := range slipIDs {
		args[i] = id
	}

	query := `
		SELECT id, slip_id, leg_id, recorded_at, prob_bps, state, clock_label, event_note
		FROM live_prob_snapshots
		WHERE slip_id IN (` + placeholders + `)
		ORDER BY slip_id ASC, recorded_at ASC, id ASC`

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("live prob snapshots for slips: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		snap, err := scanLiveProbSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out[snap.SlipID] = append(out[snap.SlipID], snap)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate live prob snapshots for slips: %w", err)
	}
	return out, nil
}

// LiveProbPeakPctForSlips returns each slip's highest live combined Hit chance
// as a whole percent, only for slips with usable whole-slip history: at least
// two whole-slip rows and at least one live row (not SCHEDULED or a terminal
// state). The peak ignores SCHEDULED and terminal rows, matching
// progress.BuildSweatAutopsy. Slips without usable history are omitted.
func (s *Store) LiveProbPeakPctForSlips(
	ctx context.Context,
	slipIDs []int64,
) (map[int64]int, error) {
	out := make(map[int64]int)
	if len(slipIDs) == 0 {
		return out, nil
	}

	unique := make([]int64, 0, len(slipIDs))
	seen := make(map[int64]struct{}, len(slipIDs))
	for _, id := range slipIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return out, nil
	}

	const liveStateFilter = `state NOT IN ('SCHEDULED', 'CASHED', 'BUSTED', 'PUSH', 'VOID')`
	const chunkSize = 500
	for start := 0; start < len(unique); start += chunkSize {
		end := min(start+chunkSize, len(unique))
		chunk := unique[start:end]
		placeholders := strings.Repeat("?,", len(chunk))
		placeholders = placeholders[:len(placeholders)-1]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}

		query := `
			SELECT slip_id,
				MAX(CASE WHEN ` + liveStateFilter + ` THEN prob_bps ELSE 0 END),
				COUNT(*),
				SUM(CASE WHEN ` + liveStateFilter + ` THEN 1 ELSE 0 END)
			FROM live_prob_snapshots
			WHERE leg_id IS NULL AND slip_id IN (` + placeholders + `)
			GROUP BY slip_id
			HAVING COUNT(*) >= 2
				AND SUM(CASE WHEN ` + liveStateFilter + ` THEN 1 ELSE 0 END) > 0`
		rows, err := s.readConn().QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("live prob peaks for slips: %w", err)
		}
		for rows.Next() {
			var (
				slipID  int64
				peakBps int
				total   int
				live    int
			)
			if err := rows.Scan(&slipID, &peakBps, &total, &live); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan live prob peak: %w", err)
			}
			out[slipID] = livePeakBpsToPct(peakBps)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("iterate live prob peaks: %w", err)
		}
		_ = rows.Close()
	}
	return out, nil
}

func livePeakBpsToPct(bps int) int {
	if bps <= 0 {
		return 0
	}
	if bps >= 10000 {
		return 100
	}
	return int(math.Round(float64(bps) / 100.0))
}

func scanLiveProbSnapshot(row rowScanner) (LiveProbSnapshot, error) {
	var (
		snap       LiveProbSnapshot
		legID      sql.NullInt64
		recordedAt string
		eventNote  sql.NullString
	)
	if err := row.Scan(
		&snap.ID,
		&snap.SlipID,
		&legID,
		&recordedAt,
		&snap.ProbBps,
		&snap.State,
		&snap.ClockLabel,
		&eventNote,
	); err != nil {
		return LiveProbSnapshot{}, fmt.Errorf("scan live prob snapshot: %w", err)
	}
	if legID.Valid {
		id := legID.Int64
		snap.LegID = &id
	}
	if eventNote.Valid {
		snap.EventNote = eventNote.String
	}
	parsed, err := scanTimestamp(recordedAt)
	if err != nil {
		return LiveProbSnapshot{}, fmt.Errorf("parse live prob snapshot recorded_at: %w", err)
	}
	snap.RecordedAt = parsed
	return snap, nil
}

// DeleteLiveProbSnapshotsForSlip removes all persisted hit-chance snapshots for
// slipID. Used when re-seeding deterministic sandbox stages.
func (s *Store) DeleteLiveProbSnapshotsForSlip(ctx context.Context, slipID int64) error {
	if _, err := s.conn().ExecContext(ctx, `DELETE FROM live_prob_snapshots WHERE slip_id = ?`, slipID); err != nil {
		return fmt.Errorf("delete live prob snapshots for slip %d: %w", slipID, err)
	}
	return nil
}
