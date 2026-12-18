-- Rebuild odds with canonical line_key in the primary key and an is_alt flag
-- so multiple alternate player prop lines and 2+/3+ TD thresholds coexist per
-- book and player without colliding on NULL-line markets. Also add is_alt to
-- legs so intentional alternate/multi-TD picks stay exact-line bound.
PRAGMA defer_foreign_keys = ON;

CREATE TEMP TABLE odds_0038_backup AS
SELECT game_id, book, market_type, team, player_name, side, line, price, fetched_at, link, sid, event_sid
FROM odds;

CREATE TABLE odds_new (
  game_id     TEXT NOT NULL REFERENCES games(id),
  book        TEXT NOT NULL,
  market_type TEXT NOT NULL,
  team        TEXT NOT NULL DEFAULT '',
  player_name TEXT NOT NULL DEFAULT '',
  side        TEXT NOT NULL,
  line        REAL,
  line_key    TEXT NOT NULL DEFAULT '',
  is_alt      INTEGER NOT NULL DEFAULT 0,
  price       INTEGER NOT NULL,
  fetched_at  TEXT NOT NULL,
  link        TEXT,
  sid         TEXT,
  event_sid   TEXT,
  PRIMARY KEY (game_id, book, market_type, team, player_name, side, line_key)
);

DELETE FROM odds;
DROP TABLE odds;

ALTER TABLE odds_new RENAME TO odds;

INSERT INTO odds (
  game_id, book, market_type, team, player_name, side, line, line_key, is_alt,
  price, fetched_at, link, sid, event_sid
)
SELECT
  game_id,
  book,
  market_type,
  team,
  player_name,
  side,
  line,
  CASE
    WHEN line IS NULL THEN ''
    WHEN line = CAST(line AS INTEGER) THEN CAST(CAST(line AS INTEGER) AS TEXT)
    ELSE CAST(line AS TEXT)
  END,
  0,
  price,
  fetched_at,
  link,
  sid,
  event_sid
FROM odds_0038_backup;

DROP TABLE odds_0038_backup;

ALTER TABLE legs ADD COLUMN is_alt INTEGER NOT NULL DEFAULT 0;
