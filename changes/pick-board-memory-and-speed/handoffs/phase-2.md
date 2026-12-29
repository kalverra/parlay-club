# Phase 2: Phase 2: Cache per-game board and signals across prop-tab switches

## Done

### Task 3: Add an `OddsVersion`-keyed (and TTL-bounded) per-game cache to `board.Loader.LoadGame`…

- Added `BoardSignals`, `BoardSignalsOptions`, and `LoadBoardSignalsDetailed` (`internal/analyzer/signals.go`) to return `TeamEPA` and `PlayerUsage` alongside `Games` and `Stats`, reuse caller-provided game `Odds` and `Roster`, and bypass `store.OddsForWeek` when `SkipWeekCache` is true and fewer than 4 games are requested.
- Added an `OddsVersion`-keyed, 5-minute TTL-bounded, 64-entry-capped `gameBoardCache` to `board.Loader.LoadGame` (`internal/board/loader.go`) storing viewer-independent scored rows, `analyzer.Game`, `TeamEPA`, and `PlayerUsage`, with `GameCacheStats()` observability.
- Checked `Status` and `UpdatedAt` freshness against `&game` on every `LoadGame` cache lookup (including `GameID`-only lookups) and allowed `gameBoardCache.set` to replace existing entries when game metadata changes at the same `cachedAt` timestamp.
- Updated `LoadGame` to filter by `req.Now` and run `OverlayMine` on a fresh shallow slice copy per request, and to merge cross-game `SignalGames`/`SlipLegs` into copied maps without mutating cached entries.
- Added unit and race tests in `internal/board/loader_test.go` and `internal/analyzer/signals_test.go` covering cache hits, `OddsVersion`/TTL/game-metadata invalidation and replacement hits, viewer and cross-game isolation, preloaded-odds zero-SQL loading, `SkipWeekCache: true` bypassing a warm `OddsForWeek` cache, and concurrent updates.

### Task 4: Update `pickDetailData` and `buildPickDetail` (`internal/web/pick.go`) to reuse…

- Added `boardSignalsFromPreloaded` in `internal/web/pick.go` and passed `loaded.Roster`, `loaded.TeamEPA`, and `loaded.PlayerUsage` from `pickDetailData` into `buildPickDetail` via `preloadedSignals`, eliminating the duplicate `boardSignalsForGame` SQL/nflverse pass on every `GET /slips/{id}/pick/detail` request.
- Updated `boardSignalsForGame` to reuse `boardSignalsFromPreloaded` and kept `pickPageData` passing `nil` so `LoadWeek`-backed full-page loads stay unchanged.
- Guarded `gameHighlightsView` in `buildPickDetail` with `state.Category == ""` so narrowed category taps (`passing`, `rushing`, `receiving`, etc.) skip redundant highlight recomputation while preserving the `All` overview and `/slips/{id}/highlights`.
- Exposed `board *board.Loader` on `slipFixture` in `internal/web/slips_test.go`, updated `TestPickBoardCollapsesPlayerPropRowsAndSwapsAcrossLines` to assert `Rushing Yards O/U` instead of the removed highlights text `Rush Yds`, and added `TestPickDetailCategorySwitchSkipsHighlightsAndReusesCache` plus `BenchmarkPickDetailCategorySwitch` (`~4.1 ms/op` on Apple M3 Max) in `internal/web/pick_test.go`.

## Deviations

### Task 3

Kept `loadGamesOdds` reusing `store.OddsForWeek` for `LoadBoardSignals`/`LoadSlipSignals` callers that do not set `SkipWeekCache` so `TestLoadSignalsReusesOddsForWeekCache` continues to pass (Task 1 removed `slices.Clone` from `oddsCache.get`). `LoadGame` passes preloaded single-game `Odds` and sets `SkipWeekCache: true` for `< 4` cross-game slip legs, so `LoadGame` never calls `OddsForWeek`.

## Open issues

None.

## Next-phase notes

### Task 3

`board.GameBoard` now exposes read-only `TeamEPA` and `PlayerUsage` maps populated on the same `LoadGame` signal pass; Task 4 (`internal/web/pick.go`) can pass them straight into `buildPickDetail` instead of calling `boardSignalsForGame`.

### Task 4

`pickDetailData` now reuses `GameBoard.Roster`, `TeamEPA`, and `PlayerUsage` with zero extra signal queries and skips highlight recomputation on narrowed category tabs. `BenchmarkPickDetailCategorySwitch` ran at ~4.1 ms/op (3.79 MB/op, 55,195 allocs/op) with 50 iterations.

## Files touched

- `internal/analyzer/signals.go`
- `internal/analyzer/signals_test.go`
- `internal/board/loader.go`
- `internal/board/loader_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/slips_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 400ms, mod 0s, lint 3.5s, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
