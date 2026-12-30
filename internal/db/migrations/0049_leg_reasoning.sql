-- Optional pre-kickoff pick conviction, estimated chance, tags, and take.
ALTER TABLE legs ADD COLUMN conviction_tier TEXT NOT NULL DEFAULT ''
  CHECK (conviction_tier IN ('', 'vibes', 'less', 'same', 'slight', 'strong', 'custom'));
ALTER TABLE legs ADD COLUMN est_hit_pct INTEGER
  CHECK (est_hit_pct IS NULL OR (est_hit_pct BETWEEN 1 AND 99));
ALTER TABLE legs ADD COLUMN vegas_hit_pct INTEGER
  CHECK (vegas_hit_pct IS NULL OR (vegas_hit_pct BETWEEN 1 AND 99));
ALTER TABLE legs ADD COLUMN reason_tags TEXT NOT NULL DEFAULT '';
ALTER TABLE legs ADD COLUMN risk_tag TEXT NOT NULL DEFAULT ''
  CHECK (risk_tag IN ('', 'blowout', 'script', 'defense', 'injury_snap', 'td_variance'));
ALTER TABLE legs ADD COLUMN take TEXT NOT NULL DEFAULT ''
  CHECK (length(take) <= 140);
