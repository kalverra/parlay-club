# Task 3

## Done

- Instrumented database and cache load blocks with `AddDBTiming` in `loadSlip`, `renderSlip`, `buildSlipPage`, `slipLiveGames`, and `slipSplitLinesForLegs` (`internal/web/slips.go`) and `exportView` (`internal/web/export.go`), excluding `board.BuildDualBook`, `export.Plan`, and template rendering.
- Switched `renderSlip`, `renderPanel`, `shareCard`, and `export` from `renderPage`/`renderPartial` to `renderPageCtx`/`renderPartialCtx` so `render_ms` is recorded on `r.Context()` alongside `db_ms`.
- Added `TestSlipRoutesRecordDBTiming` in `internal/web/slips_unit_test.go` verifying `timings.DB() > 0`, `timings.Render() > 0`, and `timings.DB() <= elapsed` across `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/share-card`, and `/slips/{id}/export`.

## Deviations

Also switched `renderSlip`, `renderPanel`, `shareCard`, and `export` to `renderPageCtx`/`renderPartialCtx` because `renderPage`/`renderPartial` passed `context.Background()` and dropped `render_ms` from the request `PhaseTimings`.

## Open issues

None.

## Next-phase notes

All Phase 2 tasks are complete.

## Commit

perf(web): record db_ms and render_ms on slip routes

Slip, panel, share-card, and export handlers previously omitted AddDBTiming calls and used non-context renderers, causing db_ms and render_ms to log as zero. Instrumenting the database load blocks and passing the request context to the renderer makes slip-route phase timings observable without double-counting board builds or template rendering.
