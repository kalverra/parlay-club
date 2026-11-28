-- Recreate reminder_tasks keyed by (slip_id, lead_minutes) so each open slip
-- can track independent staged kickoff checkpoints (15m, 5m, 2m, 1m).
-- Pre-migration 20-minute rows are dropped so the next Sync schedules the new
-- checkpoints cleanly.
DROP TABLE IF EXISTS reminder_tasks;

CREATE TABLE reminder_tasks (
  slip_id       INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  lead_minutes  INTEGER NOT NULL,
  start_utc     TEXT NOT NULL,              -- RFC 3339 UTC; the slip's first kickoff
  scheduled_at  TEXT NOT NULL,              -- RFC 3339 UTC; start minus the reminder lead
  updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  PRIMARY KEY (slip_id, lead_minutes)
);
