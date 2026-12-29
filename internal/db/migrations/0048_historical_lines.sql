-- Compact primary closing lines kept after settled weeks drop raw odds.
CREATE TABLE historical_lines (
  game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  market_type TEXT NOT NULL,
  team        TEXT NOT NULL DEFAULT '',
  player_id   TEXT NOT NULL DEFAULT '',
  player_name TEXT NOT NULL DEFAULT '',
  line        REAL NOT NULL,
  dk_line     REAL,
  fd_line     REAL,
  captured_at TEXT NOT NULL,
  PRIMARY KEY (game_id, market_type, team, player_name)
);

CREATE INDEX idx_historical_lines_game_market
  ON historical_lines (game_id, market_type);
