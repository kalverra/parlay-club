-- Add team colors captured from the ESPN scoreboard, used to tint player
-- portraits and jersey badges on leg rows.
ALTER TABLE games ADD COLUMN home_color TEXT;
ALTER TABLE games ADD COLUMN home_alt_color TEXT;
ALTER TABLE games ADD COLUMN away_color TEXT;
ALTER TABLE games ADD COLUMN away_alt_color TEXT;
