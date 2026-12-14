# Phase 1: Phase 1: Analyzer chance breakdown and pure-Go waterfall geometry

## Done

### Task 1: Add `BuildChanceBreakdown` and `PreviewChanceStep` in `internal/analyzer` (computing…

- Added `BuildChanceBreakdown` and `PreviewChanceStep` (with `ChanceBreakdown`, `ChanceStep`, and `ChancePreview`) in `internal/analyzer/breakdown.go` to compute cumulative hit-chance steps, fair vs. book-implied combined probabilities, steepest relative drop notes, and vig/lint driver counts.
- Added `ProbPct` and `PayoutSharePct` to `HitChanceView` in `internal/web/review.go`.
- Added `ChanceWaterfallView`, `ChanceWaterfallNode`, and `newChanceWaterfallView` in `internal/web/review.go` to generate `320x96` inline-SVG waterfall polyline/area coordinates and compact leg labels.
- Added unit tests in `internal/analyzer/breakdown_test.go` and `internal/web/review_test.go` covering 0- to 6-leg slips, unpriced legs, and edge cases; verified `format`, `lint`, and `test` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

Phase 2 can call `analyzer.BuildChanceBreakdown` and `newChanceWaterfallView` when building `PickDockView` in `internal/web/pick.go` and `internal/web/slips.go`, and `analyzer.PreviewChanceStep` for `pick-swap`.

## Files touched

- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/web/review.go`
- `internal/web/review_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 800ms, format 4.8s, lint reused, changed: internal/analyzer/breakdown_test.go, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
