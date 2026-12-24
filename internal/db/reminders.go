package db

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ReminderTaskKey identifies one scheduled reminder checkpoint for a slip.
type ReminderTaskKey struct {
	SlipID      int64
	LeadMinutes int
}

// ReminderTask is the slip start a reminder checkpoint was scheduled for. One
// row per (slip, lead_minutes) keeps a reconcile pass from enqueuing the same
// task again.
type ReminderTask struct {
	SlipID      int64
	LeadMinutes int
	Start       time.Time
	ScheduledAt time.Time
}

// OpenSlips returns every OPEN slip across all groups, oldest first. A custom
// slip carries its eligible game IDs, so the caller can find its first
// kickoff without another read.
func (s *Store) OpenSlips(ctx context.Context) ([]Slip, error) {
	return s.slipsWithStatuses(ctx, SlipOpen)
}

// OpenAndLockedSlips returns every OPEN or LOCKED slip across all groups,
// oldest first. A custom slip carries its eligible game IDs, so the caller can
// inspect its games without another read.
func (s *Store) OpenAndLockedSlips(ctx context.Context) ([]Slip, error) {
	return s.slipsWithStatuses(ctx, SlipOpen, SlipLocked)
}

// slipsWithStatuses returns every slip in one of statuses across all groups,
// oldest first, with custom game IDs hydrated.
func (s *Store) slipsWithStatuses(ctx context.Context, statuses ...SlipStatus) ([]Slip, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(statuses)), ",")
	args := make([]any, 0, len(statuses))
	for _, status := range statuses {
		args = append(args, string(status))
	}
	// #nosec G202 -- placeholders contains only static "?,..." tokens.
	query := "SELECT" + slipColumns + `
		FROM slips
		WHERE status IN (` + placeholders + `)
		ORDER BY id`
	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list slips by status: %w", err)
	}
	defer func() { _ = rows.Close() }()

	slips := make([]Slip, 0)
	for rows.Next() {
		slip, err := scanSlip(rows)
		if err != nil {
			return nil, fmt.Errorf("list slips by status: %w", err)
		}
		slips = append(slips, slip)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list slips by status: %w", err)
	}
	if err := s.hydrateSlipsGameIDs(ctx, slips); err != nil {
		return nil, fmt.Errorf("list slips by status: %w", err)
	}
	return slips, nil
}

// ReminderTasks returns the stored reminder start for every scheduled (slip,
// lead_minutes) checkpoint.
func (s *Store) ReminderTasks(ctx context.Context) (map[ReminderTaskKey]ReminderTask, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT slip_id, lead_minutes, start_utc, scheduled_at
		FROM reminder_tasks`)
	if err != nil {
		return nil, fmt.Errorf("list reminder tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	tasks := make(map[ReminderTaskKey]ReminderTask)
	for rows.Next() {
		var (
			task      ReminderTask
			start     string
			scheduled string
		)
		if err := rows.Scan(&task.SlipID, &task.LeadMinutes, &start, &scheduled); err != nil {
			return nil, fmt.Errorf("list reminder tasks: %w", err)
		}
		task.Start, err = scanTimestamp(start)
		if err != nil {
			return nil, fmt.Errorf("list reminder tasks: %w", err)
		}
		task.ScheduledAt, err = scanTimestamp(scheduled)
		if err != nil {
			return nil, fmt.Errorf("list reminder tasks: %w", err)
		}
		tasks[ReminderTaskKey{SlipID: task.SlipID, LeadMinutes: task.LeadMinutes}] = task
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list reminder tasks: %w", err)
	}
	return tasks, nil
}

// UpsertReminderTask records the start a slip's reminder checkpoint was
// scheduled for. Writing the same (slip, lead_minutes) again replaces the old
// start, which is what a moved kickoff produces.
func (s *Store) UpsertReminderTask(ctx context.Context, task ReminderTask) error {
	if _, err := s.conn().ExecContext(ctx, `
		INSERT INTO reminder_tasks (slip_id, lead_minutes, start_utc, scheduled_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(slip_id, lead_minutes) DO UPDATE SET
			start_utc    = excluded.start_utc,
			scheduled_at = excluded.scheduled_at,
			updated_at   = strftime('%Y-%m-%dT%H:%M:%SZ','now')`,
		task.SlipID,
		task.LeadMinutes,
		task.Start.UTC().Format(time.RFC3339),
		task.ScheduledAt.UTC().Format(time.RFC3339),
	); err != nil {
		return fmt.Errorf("save reminder task for slip %d (%dm): %w", task.SlipID, task.LeadMinutes, err)
	}
	return nil
}
