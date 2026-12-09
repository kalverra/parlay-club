# Phase 2: Phase 2: In-memory week odds and pick-board caching

## Done

### Task 3: Add a thread-safe in-memory `OddsForWeek` cache and `OddsVersion()` counter to…

- Added a pointer-backed thread-safe `oddsCache` and `OddsVersion()` to `Store` in `internal/db/store.go`, shared across `WithLogger` and `Tx` copies.
- Updated `Store.OddsForWeek` in `internal/db/odds.go` to serve cloned slices from the in-memory cache outside open transactions and bypass the cache when `s.tx != nil`.
- Wired `Store.UpsertOdds` and `Store.Tx` to track odds writes via `txOddsDirty` and invalidate `oddsCache` (bumping `OddsVersion`) only after `tx.Commit()` succeeds.
- Added `-race` unit tests in `internal/db/odds_test.go` (`TestOddsForWeekCacheHitInvalidationAndRollback` and `TestOddsForWeekCacheConcurrent`) covering cache hits, slice-mutation isolation, commit invalidation, transaction bypass, rollback safety, and concurrent reads/writes.

### Task 4: Add an in-memory `(weekID, homeBook, oddsVersion)` base board cache in…

- Extracted `board.OverlayMine` in `internal/board/board.go` so `BuildWithOptions` and the web cache share one pick/drift overlay path.
- Added a thread-safe `pickBoardCache` keyed by `(weekID, homeBook)` and validated against `Store.OddsVersion()` on `slipHandlers` in `internal/web/slips.go` and `internal/web/pick.go`.
- Updated `pickPageData` and `pickSlateData` (and `pickResults` via `pickPageData`) to reuse cached base board rows via `pickBoardRows`, filter to the slip's upcoming games at `now`, and overlay per-viewer `mine` legs in memory.
- Added `TestPickBoardCacheReuseInvalidationAndMineOverlay` in `internal/web/slips_unit_test.go` verifying cache reuse across `pickPageData`, `pickSlateData`, and `pickResults`, immediate reflection of leg adds/deletes, multi-user isolation, and `UpsertOdds` invalidation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- `Store.OddsVersion()` is available and lock-free for the pick-board cache in Task 4 (`(weekID, homeBook, oddsVersion)`).

## Files touched

- `internal/board/board.go`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/db/store.go`
- `internal/web/pick.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 500ms, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
