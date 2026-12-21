## Done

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

Phase 2 can add `SlipEvaluation`/`EvaluateSlipFromGames` and `SlipCharts`/`BuildSlipChartsFromSnapshots` in `internal/progress`, then replace `evaluateSlipProgress` and `buildSlipLiveChartData` in `internal/web/slips.go` and the `evaluateSlipProgress` caller in `internal/web/home.go`.
