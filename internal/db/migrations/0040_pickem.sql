-- Straight-up weekly Pick-Em picks scoped to a group, game, and user.
CREATE TABLE pickem_picks (
  id          INTEGER PRIMARY KEY,
  group_id    INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  week_id     INTEGER NOT NULL REFERENCES weeks(id),
  game_id     TEXT NOT NULL REFERENCES games(id),
  user_id     INTEGER NOT NULL REFERENCES users(id),
  picked_team TEXT NOT NULL,
  result      TEXT NOT NULL DEFAULT 'PENDING' CHECK (result IN ('PENDING', 'WON', 'LOST', 'PUSH')),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  UNIQUE (group_id, game_id, user_id)
);
CREATE INDEX idx_pickem_picks_group_week ON pickem_picks(group_id, week_id);
CREATE INDEX idx_pickem_picks_group_result ON pickem_picks(group_id, result);
