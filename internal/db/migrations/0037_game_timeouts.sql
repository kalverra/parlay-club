-- Add live remaining timeouts for home and away teams.
ALTER TABLE games ADD COLUMN home_timeouts INTEGER;
ALTER TABLE games ADD COLUMN away_timeouts INTEGER;
