## Done

- Added `ReviewedSlip` and `ReviewedSlip.ForViewer` in `internal/analyzer/parlay.go` (importing `internal/db`), keeping matching legs in slip order, filtering `Review.Lints` to findings mentioning at least one viewer leg, preserving shared `Parlay`, `Pacing`, and `Legs` reports, and returning zero `ReviewedSlip` when no legs match.
- Added `ReviewSlipFromStore` in `internal/analyzer/signals.go` composing `LoadSlipSignals`, `LegFromDB`, `FillPositions`, and `ReviewSlip`.
- Added `ReviewedSlip.ChanceBreakdown` in `internal/analyzer/breakdown.go` delegating to `BuildChanceBreakdown`.
- Added unit tests in `internal/analyzer/review_test.go` covering multi-member store-backed review, roster position filling, unlinked legs, viewer-scoped filtering, slip-order preservation, and empty/disjoint/zero-ID viewer subsets.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 2 can rewire `buildSlipPage` (`internal/web/slips.go`) and `pickDockData` (`internal/web/pick.go`) onto `analyzer.ReviewSlipFromStore`, `ReviewedSlip.ForViewer`, and `ReviewedSlip.ChanceBreakdown`, and remove `filterAnalyzerLegsByMine` and `filterRawReviewForBreakdown` from `internal/web/pick.go`.
