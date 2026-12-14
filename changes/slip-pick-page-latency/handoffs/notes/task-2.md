# Task 2

## Done

- Added `weekOddsByGame` in `internal/web/slips.go` to load odds from `store.OddsForWeek(ctx, weekID)` and filter by requested game IDs in memory (falling back to `OddsForGame` only when `weekID <= 0`).
- Updated `slipSplitLinesForLegs` and `prefillWagerOdds` (`internal/web/slips.go`) and `exportView` (`internal/web/export.go`) to use `weekOddsByGame` instead of per-game `OddsForGame` loops.
- Added `TestSlipAndExportWarmOddsCache` in `internal/web/slips_unit_test.go` proving all three paths produce identical results after `DROP TABLE odds` once `OddsForWeek` is warm.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 3 can now instrument database load blocks in `slipPageData`/`renderSlip`, `renderPanel`, `shareCardData`, and `export` with `AddDBTiming` without double-counting `board_ms` or `render_ms`.

## Commit

perf(web): reuse weekly odds cache in slip and export handlers

Replace per-game SQLite odds queries in slip split-line badges, wager odds prefill, and export card planning with in-memory filtering of the cached per-week odds list. This eliminates redundant SQLite scans on hot slip and export routes while preserving identical output.
