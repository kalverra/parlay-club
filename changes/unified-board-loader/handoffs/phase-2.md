# Phase 2: Phase 2: Wire `board.Loader` into `internal/web` and migrate Pick Board and Slip handlers

## Done

### Task 3: Add `Board *board.Loader` to `web.Dependencies` (auto-initialized in `NewWithDeps` when…

- Added `Board *board.Loader` to `web.Dependencies` in `internal/web/routes.go` and auto-initialized it in `NewWithDeps` when `Store != nil`.
- Removed `boardCache pickBoardCache` from `slipHandlers` in `internal/web/slips.go` and deleted `pickBoardCache`, `pickBoardCacheKey`, `pickBoardCacheEntry`, `pickBoardRows`, and `filterBoardRows` (plus unused `sync`/`sync/atomic` imports) from `internal/web/pick.go`.
- Migrated `pickPageData`, `pickSlateData`, and `pickDockData` to `deps.Board.LoadWeek`, `pickDetailData` and `pickPairRow` to `deps.Board.LoadGame` (preserving scoped single-game reads and cross-game `SignalGames`/`SlipLegs` on `pickDetailData`), and `gameHighlightsView` to `board.Suggestions`.
- Wired `Board: board.NewLoader(store)` into `newPartialEquivalenceHandler` and `TestPickBoardCacheReuseInvalidationAndMineOverlay` in `internal/web/slips_unit_test.go`, updating cache hit/miss/invalidation assertions to use `h.deps.Board.CacheStats()`.
- Verified `go test -race -short ./internal/web/...` passes.

### Task 4: Migrate `slipBoardRows`, `slipSplitLinesForLegs`, and `slipHighlights` in…

- Migrated `slipBoardRows` and `slipSplitLinesForLegs` in `internal/web/slips.go` to `h.deps.Board.LoadWeek`, passing `AllGames: allWeekGames` so scoped slip/leg subsets never poison the shared week cache.
- Migrated `slipHighlights` in `internal/web/slips.go` from the `if targetLegs > 0` branch to `board.Suggestions`.
- Updated `TestSlipAndExportWarmOddsCache` in `internal/web/slips_unit_test.go` for the new `allWeekGames` parameter on `slipSplitLinesForLegs` and clarified the comment distinguishing `board.Loader` from `weekOddsByGame`.
- Added `TestSlipViewsReusePickBoardCacheWithoutExtraOddsReads` in `internal/web/slips_unit_test.go` confirming `slipBoardRows` and `slipSplitLinesForLegs` hit the week board warmed by `pickPageData` with zero extra `OddsForWeek` reads even after dropping the `odds` table.
- Initialized `publicDeps.Board = board.NewLoader(publicDeps.Store)` when nil in `NewShareHandler` (`internal/web/share.go`), matching `ReplayCache` and `Record`, fixing the nil-pointer panic in `TestShareHandlerOpenSlip`.
- Verified `good-vibes verify test` passes (`go test -short ./...`).

## Deviations

### Task 4

- Added `allWeekGames []db.Game` parameter to `slipBoardRows` and `slipSplitLinesForLegs` so callers that already loaded the week's games pass them through directly, avoiding an extra `GamesForWeek` query and preventing a subset `games` slice from poisoning the week cache.
- Kept `loadBoardSignalsForRows` in `internal/web/pick.go` because `highlights` (`gameID != ""` path) and `slipHighlights` in `internal/web/slips.go` still call it on already-loaded rows.

## Open issues

### Task 3

- `loadBoardSignalsForRows` remains in `internal/web/pick.go` until Task 4 migrates its remaining callers in `internal/web/slips.go`.
- In `pickDetailData`, `LoadGame` loads analyzer signals when `WithSignals` is true before `board.Slates` checks whether the game is still open/in-window.

### Task 4

- `loadBoardSignalsForRows` remains in `internal/web/pick.go` for `highlights` (`gameID != ""`) and `slipHighlights` in `internal/web/slips.go`.

## Next-phase notes

### Task 3

- Task 4 can migrate `slipBoardRows`, `slipSplitLinesForLegs`, and `slipHighlights` in `internal/web/slips.go` to `deps.Board.LoadWeek` and `board.Suggestions`, then remove `loadBoardSignalsForRows` if no callers remain.

### Task 4

- Phase 3 can migrate `buildExplore` and `loadBetResearch` in `internal/web/research.go`, `props` in `internal/web/games.go`, `loadStandaloneBody` and `loadSlipPlayer` in `internal/web/player.go` (`IncludeAlts: true`, `WithSignals: true`), and `pickSuggest` / `researchSuggest` in `internal/web/suggest.go` to `deps.Board`.

## Files touched

- `internal/web/pick.go`
- `internal/web/routes.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 400ms, mod 0s, lint 5.3s, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
