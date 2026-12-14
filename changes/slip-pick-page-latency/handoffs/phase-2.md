# Phase 2: Phase 2: Reuse cached weekly odds in slip/export handlers and record `db_ms`

## Done

### Task 2: Replace per-game `OddsForGame` loops in `slipSplitLinesForLegs` and `prefillWagerOdds`…

- Added `weekOddsByGame` in `internal/web/slips.go` to load odds from `store.OddsForWeek(ctx, weekID)` and filter by requested game IDs in memory (falling back to `OddsForGame` only when `weekID <= 0`).
- Updated `slipSplitLinesForLegs` and `prefillWagerOdds` (`internal/web/slips.go`) and `exportView` (`internal/web/export.go`) to use `weekOddsByGame` instead of per-game `OddsForGame` loops.
- Added `TestSlipAndExportWarmOddsCache` in `internal/web/slips_unit_test.go` proving all three paths produce identical results after `DROP TABLE odds` once `OddsForWeek` is warm.

### Task 3: Instrument database load blocks with `AddDBTiming` in `slipPageData`/`renderSlip`…

- Instrumented database and cache load blocks with `AddDBTiming` in `loadSlip`, `renderSlip`, `buildSlipPage`, `slipLiveGames`, and `slipSplitLinesForLegs` (`internal/web/slips.go`) and `exportView` (`internal/web/export.go`), excluding `board.BuildDualBook`, `export.Plan`, and template rendering.
- Switched `renderSlip`, `renderPanel`, `shareCard`, and `export` from `renderPage`/`renderPartial` to `renderPageCtx`/`renderPartialCtx` so `render_ms` is recorded on `r.Context()` alongside `db_ms`.
- Added `TestSlipRoutesRecordDBTiming` in `internal/web/slips_unit_test.go` verifying `timings.DB() > 0`, `timings.Render() > 0`, and `timings.DB() <= elapsed` across `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/share-card`, and `/slips/{id}/export`.

## Deviations

### Task 3

Also switched `renderSlip`, `renderPanel`, `shareCard`, and `export` to `renderPageCtx`/`renderPartialCtx` because `renderPage`/`renderPartial` passed `context.Background()` and dropped `render_ms` from the request `PhaseTimings`.

## Open issues

None.

## Next-phase notes

### Task 2

Task 3 can now instrument database load blocks in `slipPageData`/`renderSlip`, `renderPanel`, `shareCardData`, and `export` with `AddDBTiming` without double-counting `board_ms` or `render_ms`.

### Task 3

All Phase 2 tasks are complete.

## Files touched

- `internal/web/export.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: generate 400ms, format reused, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
