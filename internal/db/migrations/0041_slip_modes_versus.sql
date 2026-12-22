-- Add slip mode and Versus rule settings to slips and recurring schedules,
-- per-member readiness to slip_members, and pick-time hit probability to legs.
ALTER TABLE slips ADD COLUMN mode TEXT NOT NULL DEFAULT 'coop'
  CHECK (mode IN ('coop', 'versus'));
ALTER TABLE slips ADD COLUMN chance_rule TEXT NOT NULL DEFAULT 'none'
  CHECK (chance_rule IN ('none', 'per_leg', 'ticket'));
ALTER TABLE slips ADD COLUMN chance_min_pct INTEGER
  CHECK (chance_min_pct IS NULL OR (chance_min_pct BETWEEN 1 AND 99));
ALTER TABLE slips ADD COLUMN chance_max_pct INTEGER
  CHECK (chance_max_pct IS NULL OR (chance_max_pct BETWEEN 1 AND 99));

ALTER TABLE group_slip_schedules ADD COLUMN mode TEXT NOT NULL DEFAULT 'coop'
  CHECK (mode IN ('coop', 'versus'));
ALTER TABLE group_slip_schedules ADD COLUMN chance_rule TEXT NOT NULL DEFAULT 'none'
  CHECK (chance_rule IN ('none', 'per_leg', 'ticket'));
ALTER TABLE group_slip_schedules ADD COLUMN chance_min_pct INTEGER
  CHECK (chance_min_pct IS NULL OR (chance_min_pct BETWEEN 1 AND 99));
ALTER TABLE group_slip_schedules ADD COLUMN chance_max_pct INTEGER
  CHECK (chance_max_pct IS NULL OR (chance_max_pct BETWEEN 1 AND 99));

ALTER TABLE slip_members ADD COLUMN ready_at TEXT;
ALTER TABLE legs ADD COLUMN pick_hit_pct INTEGER
  CHECK (pick_hit_pct IS NULL OR (pick_hit_pct BETWEEN 1 AND 99));
