-- Optional one-line slip pitch shown on the slip header and share card.
ALTER TABLE slips ADD COLUMN pitch TEXT NOT NULL DEFAULT '';
