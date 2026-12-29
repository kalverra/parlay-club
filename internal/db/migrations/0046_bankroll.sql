-- Personal bankroll settings, manual ledger entries, and wager timestamps.
-- Wagers created before this migration keep empty timestamps so they stay
-- outside tracked bankroll balances.
CREATE TABLE bankroll_settings (
  user_id        INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  sizing_mode    TEXT NOT NULL DEFAULT 'kelly'
    CHECK (sizing_mode IN ('kelly', 'horizon')),
  base_unit_pct  REAL NOT NULL DEFAULT 5.0
    CHECK (base_unit_pct BETWEEN 1 AND 25),
  horizon_period TEXT NOT NULL DEFAULT 'week'
    CHECK (horizon_period IN ('week', 'month', 'season')),
  bets_per_week  INTEGER NOT NULL DEFAULT 2
    CHECK (bets_per_week BETWEEN 1 AND 20),
  limit_period   TEXT NOT NULL DEFAULT 'none'
    CHECK (limit_period IN ('none', 'week', 'month', 'season')),
  limit_kind     TEXT NOT NULL DEFAULT 'spend'
    CHECK (limit_kind IN ('spend', 'loss')),
  limit_amount   REAL CHECK (limit_amount IS NULL OR limit_amount > 0),
  tracked_since  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  updated_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE bankroll_entries (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('deposit', 'withdrawal', 'adjustment')),
  amount     REAL NOT NULL CHECK (
    (kind = 'deposit' AND amount > 0) OR
    (kind = 'withdrawal' AND amount < 0) OR
    (kind = 'adjustment' AND amount != 0)
  ),
  note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 120),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_bankroll_entries_user ON bankroll_entries(user_id, created_at DESC, id DESC);

ALTER TABLE wagers ADD COLUMN created_at TEXT NOT NULL DEFAULT '';
ALTER TABLE wagers ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_wagers_user ON wagers(user_id);
