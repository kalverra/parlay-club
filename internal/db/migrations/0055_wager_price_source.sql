-- Record where each wager's price came from ('legacy', 'book', or 'unknown')
-- and freeze the straight-math baseline captured when the wager was saved.
ALTER TABLE wagers ADD COLUMN price_source TEXT NOT NULL DEFAULT 'legacy'
  CHECK (price_source IN ('legacy', 'book', 'unknown'));
ALTER TABLE wagers ADD COLUMN straight_decimal REAL;
ALTER TABLE wagers ADD COLUMN straight_key TEXT NOT NULL DEFAULT '';
