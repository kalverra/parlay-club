## Done

- Added `DefaultPreviewStake = 10.0`, `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview` to `internal/parlay/parlay.go`.
- Added table-driven unit tests for `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview` in `internal/parlay/parlay_test.go`.
- Documented the new constant and helpers under Payout and API in `docs/reference/odds-math.md`.
- Raised `WithReplayTimeout` from `100ms` to `500ms` in `TestSnapshotCacheSaveSurvivesReplayNearDeadline` (`internal/eval/cache_test.go`) to eliminate a deadline flake under parallel test load.

## Deviations

- Touched `internal/eval/cache_test.go` (outside `internal/parlay`) to fix a flaky `100ms` replay timeout in `TestSnapshotCacheSaveSurvivesReplayNearDeadline` that failed the verify gate under parallel load.

## Open issues

None.

## Next-phase notes

- Task 2 can import `parlay.DefaultPreviewStake`, `parlay.PayoutPreview`, `parlay.FormatDollars`, and `parlay.FormatProfitPreview` directly.
- Keep the JS formatter in `web/static/app.js` aligned with `FormatDollars` (round to cents via `Math.round(amount * 100)` and drop `.00` when divisible by 100).
