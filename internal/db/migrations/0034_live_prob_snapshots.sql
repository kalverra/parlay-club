-- Live hit-chance history per slip and leg for the live chart and sparklines.
CREATE TABLE live_prob_snapshots (
  id          INTEGER PRIMARY KEY,
  slip_id     INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  leg_id      INTEGER REFERENCES legs(id) ON DELETE CASCADE, -- NULL for combined slip
  recorded_at TEXT NOT NULL,                                 -- RFC 3339 UTC
  prob_bps    INTEGER NOT NULL CHECK (prob_bps BETWEEN 0 AND 10000),
  state       TEXT NOT NULL,                                 -- SCHEDULED, LIVE, CASHED, BUSTED, PUSH, VOID
  clock_label TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_live_prob_snapshots_slip_time
  ON live_prob_snapshots (slip_id, recorded_at, id);
