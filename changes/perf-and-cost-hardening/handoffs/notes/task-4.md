# Task 4

## Done

- Extracted `board.OverlayMine` in `internal/board/board.go` so `BuildWithOptions` and the web cache share one pick/drift overlay path.
- Added a thread-safe `pickBoardCache` keyed by `(weekID, homeBook)` and validated against `Store.OddsVersion()` on `slipHandlers` in `internal/web/slips.go` and `internal/web/pick.go`.
- Updated `pickPageData` and `pickSlateData` (and `pickResults` via `pickPageData`) to reuse cached base board rows via `pickBoardRows`, filter to the slip's upcoming games at `now`, and overlay per-viewer `mine` legs in memory.
- Added `TestPickBoardCacheReuseInvalidationAndMineOverlay` in `internal/web/slips_unit_test.go` verifying cache reuse across `pickPageData`, `pickSlateData`, and `pickResults`, immediate reflection of leg adds/deletes, multi-user isolation, and `UpsertOdds` invalidation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

perf(web): cache dual-book pick board rows by odds version

Reuse viewer-independent dual-book board rows per week, home book, and odds version across pickPageData, pickSlateData, and pickResults, overlaying per-viewer legs in memory so leg adds and deletes reflect immediately without rebuilding the week's board.
