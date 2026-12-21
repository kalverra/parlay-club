# Phase 1: Phase 1: Deepen slip review in `internal/analyzer`

## Done

### Task 1: Add `ReviewedSlip`, `ReviewSlipFromStore`, `ReviewedSlip.ForViewer`, and…

- Added `ReviewedSlip` and `ReviewedSlip.ForViewer` in `internal/analyzer/parlay.go` (importing `internal/db`), keeping matching legs in slip order, filtering `Review.Lints` to findings mentioning at least one viewer leg, preserving shared `Parlay`, `Pacing`, and `Legs` reports, and returning zero `ReviewedSlip` when no legs match.
- Added `ReviewSlipFromStore` in `internal/analyzer/signals.go` composing `LoadSlipSignals`, `LegFromDB`, `FillPositions`, and `ReviewSlip`.
- Added `ReviewedSlip.ChanceBreakdown` in `internal/analyzer/breakdown.go` delegating to `BuildChanceBreakdown`.
- Added unit tests in `internal/analyzer/review_test.go` covering multi-member store-backed review, roster position filling, unlinked legs, viewer-scoped filtering, slip-order preservation, and empty/disjoint/zero-ID viewer subsets.

### Task 2: Rewire `buildSlipPage` in `internal/web/slips.go` and `pickDockData` in…

- Rewired `buildSlipPage` in `internal/web/slips.go` to call `analyzer.ReviewSlipFromStore` under `AddDBTiming`, passing `reviewed.Review` and `reviewed.Legs` to `newSlipReviewView`, `FairProbsFromReview`, and `attachSlipQuadrant`.
- Rewired `pickDockData` in `internal/web/pick.go` to call `analyzer.ReviewSlipFromStore` under `AddDBTiming`, then `reviewed.ForViewer(mine).ChanceBreakdown()` under `AddBoardTiming`.
- Removed `filterAnalyzerLegsByMine` and `filterRawReviewForBreakdown` from `internal/web/pick.go`.
- Kept `reviewForOwner` in `internal/web/review.go` so `pickDockData` continues preserving shared `Parlay` and `Pacing` with viewer-scoped `Lints` even when `mine` is empty.
- Verified `go test -short ./internal/web/...` passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

Task 2 can rewire `buildSlipPage` (`internal/web/slips.go`) and `pickDockData` (`internal/web/pick.go`) onto `analyzer.ReviewSlipFromStore`, `ReviewedSlip.ForViewer`, and `ReviewedSlip.ChanceBreakdown`, and remove `filterAnalyzerLegsByMine` and `filterRawReviewForBreakdown` from `internal/web/pick.go`.

### Task 2

Phase 2 can add `SlipEvaluation`/`EvaluateSlipFromGames` and `SlipCharts`/`BuildSlipChartsFromSnapshots` in `internal/progress`, then replace `evaluateSlipProgress` and `buildSlipLiveChartData` in `internal/web/slips.go` and the `evaluateSlipProgress` caller in `internal/web/home.go`.

## Files touched

- `internal/analyzer/breakdown.go`
- `internal/analyzer/parlay.go`
- `internal/analyzer/review_test.go`
- `internal/analyzer/signals.go`
- `internal/web/pick.go`
- `internal/web/slips.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint 5.9s, test 2.6s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
