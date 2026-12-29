-- Rebuild slips to widen legs_per_member from 1..5 to 1..20 for Single-Player
-- draft slips. Runs with PRAGMA foreign_keys = OFF on a single connection
-- (configured in internal/db/migrate.go) so child tables referencing slips(id)
-- are never cascade-deleted or left pointing at a dropped table.
CREATE TABLE slips_new (
  id              INTEGER PRIMARY KEY,
  group_id        INTEGER NOT NULL REFERENCES groups(id),
  week_id         INTEGER NOT NULL REFERENCES weeks(id),
  name            TEXT NOT NULL,
  legs_per_member INTEGER NOT NULL DEFAULT 2 CHECK (legs_per_member BETWEEN 1 AND 20),
  status          TEXT NOT NULL DEFAULT 'OPEN',     -- DRAFT, OPEN, LOCKED, GRADED
  result          TEXT NOT NULL DEFAULT 'PENDING',  -- PENDING, WON, LOST, PUSH
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  slate_scope     TEXT NOT NULL DEFAULT 'sunday_main',
  schedule_id     INTEGER REFERENCES group_slip_schedules(id) ON DELETE SET NULL,
  share_token     TEXT,
  mode            TEXT NOT NULL DEFAULT 'coop'
    CHECK (mode IN ('coop', 'versus')),
  chance_rule     TEXT NOT NULL DEFAULT 'none'
    CHECK (chance_rule IN ('none', 'per_leg', 'ticket')),
  chance_min_pct  INTEGER
    CHECK (chance_min_pct IS NULL OR (chance_min_pct BETWEEN 1 AND 99)),
  chance_max_pct  INTEGER
    CHECK (chance_max_pct IS NULL OR (chance_max_pct BETWEEN 1 AND 99)),
  UNIQUE (group_id, week_id, name)
);

INSERT INTO slips_new (
  id, group_id, week_id, name, legs_per_member, status, result, created_at,
  slate_scope, schedule_id, share_token, mode, chance_rule, chance_min_pct, chance_max_pct
)
SELECT
  id, group_id, week_id, name, legs_per_member, status, result, created_at,
  slate_scope, schedule_id, share_token, mode, chance_rule, chance_min_pct, chance_max_pct
FROM slips;

DROP TABLE slips;
ALTER TABLE slips_new RENAME TO slips;

CREATE INDEX idx_slips_schedule_id ON slips(schedule_id);
CREATE UNIQUE INDEX idx_slips_share_token ON slips(share_token) WHERE share_token IS NOT NULL;
