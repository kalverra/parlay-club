-- Deduplicated pre-kickoff primary odds snapshots for line movement.
CREATE TABLE odds_history (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  book        TEXT NOT NULL,
  market_type TEXT NOT NULL,
  team        TEXT NOT NULL DEFAULT '',
  player_name TEXT NOT NULL DEFAULT '',
  side        TEXT NOT NULL,
  line_key    TEXT NOT NULL DEFAULT '',
  line        REAL,
  price       INTEGER NOT NULL,
  recorded_at TEXT NOT NULL
);
CREATE INDEX idx_odds_history_lookup
  ON odds_history (game_id, book, market_type, team, player_name, side, line_key, id);
CREATE INDEX idx_odds_history_game_time
  ON odds_history (game_id, recorded_at);

-- Per-member snapshot of the quote placed for each leg.
CREATE TABLE leg_placement_snapshots (
  slip_id     INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  leg_id      INTEGER NOT NULL REFERENCES legs(id) ON DELETE CASCADE,
  book        TEXT NOT NULL DEFAULT '',
  line        REAL,
  price       INTEGER NOT NULL,
  hit_pct     INTEGER CHECK (hit_pct IS NULL OR (hit_pct BETWEEN 1 AND 99)),
  placed_at   TEXT NOT NULL,
  PRIMARY KEY (slip_id, user_id, leg_id)
);
CREATE INDEX idx_leg_placement_snapshots_user_slip
  ON leg_placement_snapshots (slip_id, user_id);
