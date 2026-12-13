-- Track the original line on a leg when an unplaced consensus line move updates it.
ALTER TABLE legs ADD COLUMN original_line REAL;
