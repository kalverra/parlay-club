-- Record an optional short movement-cause note on live hit-chance snapshots.
ALTER TABLE live_prob_snapshots ADD COLUMN event_note TEXT;
