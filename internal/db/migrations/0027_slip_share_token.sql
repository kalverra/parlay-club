-- Stable per-slip capability token for public read-only sharing.
ALTER TABLE slips ADD COLUMN share_token TEXT;
CREATE UNIQUE INDEX idx_slips_share_token ON slips(share_token) WHERE share_token IS NOT NULL;
