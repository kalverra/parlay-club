-- Normalized nflverse name variants (legal first name, common first name,
-- football name, display name) keyed to ESPN athlete IDs for canonical player
-- matching.

CREATE TABLE nflverse_player_aliases (
  espn_id    TEXT NOT NULL,
  norm_name  TEXT NOT NULL,
  updated_at TEXT NOT NULL,                  -- RFC 3339 UTC
  PRIMARY KEY (espn_id, norm_name)
);

CREATE INDEX idx_nflverse_player_aliases_norm ON nflverse_player_aliases (norm_name);
