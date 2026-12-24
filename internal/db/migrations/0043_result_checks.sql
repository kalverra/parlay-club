-- result_checks remembers each distinct kickoff time a results check was
-- accepted for. A row keeps a normal Sync pass down to reads instead of
-- enqueuing the same Cloud Tasks job again; a moved kickoff adds a new row and
-- the old task finds no pending legs and stops.
CREATE TABLE result_checks (
  kickoff_utc  TEXT PRIMARY KEY,              -- RFC 3339 UTC
  scheduled_at TEXT NOT NULL,                 -- RFC 3339 UTC; kickoff + first delay
  updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
