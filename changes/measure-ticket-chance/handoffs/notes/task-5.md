# Task 5 note

## Done

- The CLI pair discovery heading now prints `min_games`, and each candidate row prints its game count (`Games`) and shrunk lift (`ShrunkLift%`) beside the raw lift and 95% interval.
- Added `TestWritePairDiscovery` covering the heading and new columns.
- Rewrote the pair correlation discovery bullet in `docs/concepts/analyzer.md` to describe per-relationship shrinkage, leave-one-game-out jackknife intervals, the 20-game floor, candidate views, chance ranges, and linter coverage.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `docs/concepts/analyzer.md` is 333 body lines, leaving 7 lines before the 340-line budget; Phase 3's ticket calibration bullet will need matching trims.
- The pair table's `95% CI` column is around `ShrunkLift%`, matching the `LiftCILowPct` and `LiftCIHighPct` fields.

## Commit

feat(eval): print games and shrunk pair lift

The pair section now shows the game count behind each interval and the shrunk lift the interval describes.
