-- Tracks recurring group slip schedules explicitly deleted for a specific week
-- so EnsureWeekSlips does not regenerate them in the same week while future
-- weeks continue normally.
CREATE TABLE group_slip_schedule_skips (
  schedule_id INTEGER NOT NULL REFERENCES group_slip_schedules(id) ON DELETE CASCADE,
  week_id     INTEGER NOT NULL REFERENCES weeks(id) ON DELETE CASCADE,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  PRIMARY KEY (schedule_id, week_id)
);

CREATE INDEX idx_schedule_skips_week_id ON group_slip_schedule_skips(week_id);
