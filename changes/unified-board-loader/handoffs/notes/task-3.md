## Done

- Added `Board *board.Loader` to `web.Dependencies` in `internal/web/routes.go` and auto-initialized it in `NewWithDeps` when `Store != nil`.
- Removed `boardCache pickBoardCache` from `slipHandlers` in `internal/web/slips.go` and deleted `pickBoardCache`, `pickBoardCacheKey`, `pickBoardCacheEntry`, `pickBoardRows`, and `filterBoardRows` (plus unused `sync`/`sync/atomic` imports) from `internal/web/pick.go`.
- Migrated `pickPageData`, `pickSlateData`, and `pickDockData` to `deps.Board.LoadWeek`, `pickDetailData` and `pickPairRow` to `deps.Board.LoadGame` (preserving scoped single-game reads and cross-game `SignalGames`/`SlipLegs` on `pickDetailData`), and `gameHighlightsView` to `board.Suggestions`.
- Wired `Board: board.NewLoader(store)` into `newPartialEquivalenceHandler` and `TestPickBoardCacheReuseInvalidationAndMineOverlay` in `internal/web/slips_unit_test.go`, updating cache hit/miss/invalidation assertions to use `h.deps.Board.CacheStats()`.
- Verified `go test -race -short ./internal/web/...` passes.

## Deviations

None.

## Open issues

- `loadBoardSignalsForRows` remains in `internal/web/pick.go` until Task 4 migrates its remaining callers in `internal/web/slips.go`.
- In `pickDetailData`, `LoadGame` loads analyzer signals when `WithSignals` is true before `board.Slates` checks whether the game is still open/in-window.

## Next-phase notes

- Task 4 can migrate `slipBoardRows`, `slipSplitLinesForLegs`, and `slipHighlights` in `internal/web/slips.go` to `deps.Board.LoadWeek` and `board.Suggestions`, then remove `loadBoardSignalsForRows` if no callers remain.
