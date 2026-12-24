package db

import (
	"context"
	"fmt"
	"time"
)

// ResultCheck is one kickoff time a results check was scheduled for. Kickoff is
// the key: a moved kickoff adds a new row while the old task finds nothing
// pending and stops.
type ResultCheck struct {
	Kickoff     time.Time
	ScheduledAt time.Time
}

// ResultChecks returns the stored results checks keyed by the kickoff's UTC unix
// timestamp.
func (s *Store) ResultChecks(ctx context.Context) (map[int64]ResultCheck, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT kickoff_utc, scheduled_at
		FROM result_checks`)
	if err != nil {
		return nil, fmt.Errorf("list result checks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	checks := make(map[int64]ResultCheck)
	for rows.Next() {
		var (
			check     ResultCheck
			kickoff   string
			scheduled string
		)
		if err := rows.Scan(&kickoff, &scheduled); err != nil {
			return nil, fmt.Errorf("list result checks: %w", err)
		}
		check.Kickoff, err = scanTimestamp(kickoff)
		if err != nil {
			return nil, fmt.Errorf("list result checks: %w", err)
		}
		check.ScheduledAt, err = scanTimestamp(scheduled)
		if err != nil {
			return nil, fmt.Errorf("list result checks: %w", err)
		}
		checks[check.Kickoff.UTC().Unix()] = check
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list result checks: %w", err)
	}
	return checks, nil
}

// UpsertResultCheck records that a results check for kickoff was accepted.
func (s *Store) UpsertResultCheck(ctx context.Context, check ResultCheck) error {
	if _, err := s.conn().ExecContext(ctx, `
		INSERT INTO result_checks (kickoff_utc, scheduled_at)
		VALUES (?, ?)
		ON CONFLICT(kickoff_utc) DO UPDATE SET
			scheduled_at = excluded.scheduled_at,
			updated_at   = strftime('%Y-%m-%dT%H:%M:%SZ','now')`,
		formatTimestamp(check.Kickoff),
		formatTimestamp(check.ScheduledAt),
	); err != nil {
		return fmt.Errorf("save result check for kickoff %s: %w", check.Kickoff.UTC().Format(time.RFC3339), err)
	}
	return nil
}
