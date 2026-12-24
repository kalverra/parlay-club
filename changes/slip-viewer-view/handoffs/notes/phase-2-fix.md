## Done

- Removed `PlayerLinesReport.AllGames` and its assignment, and reworded the struct comment to describe only the dual-book rows.
- Dropped the two `AllGames` assertions from `player_lines_test.go`.
- Removed the `stepIsPick` parameter from `slipBoardRows`, its unreachable `LegCount == 0 && !stepIsPick` clause, and the now-unused `LegCount` literal in `slips_unit_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

refactor(research): drop dead player lines and board row fields

The player page now reads week games from `slips.View`, so `PlayerLinesReport.AllGames` and the `stepIsPick` flag on `slipBoardRows` no longer have callers or effect. Removing both keeps the reshaped signatures honest before later phases build on them.
