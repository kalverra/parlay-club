-- Add jersey number column on roster_players.
ALTER TABLE roster_players ADD COLUMN jersey TEXT NOT NULL DEFAULT '';
