-- Track per-member bet placement independently of slip finalization.
ALTER TABLE slip_members ADD COLUMN placed_at TEXT;
