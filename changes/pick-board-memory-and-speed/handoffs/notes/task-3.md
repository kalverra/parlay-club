## Done

- Added `BoardSignals`, `BoardSignalsOptions`, and `LoadBoardSignalsDetailed` (`internal/analyzer/signals.go`) to return `TeamEPA` and `PlayerUsage` alongside `Games` and `Stats`, reuse caller-provided game `Odds` and `Roster`, and bypass `store.OddsForWeek` when `SkipWeekCache` is true and fewer than 4 games are requested.
- Added an `OddsVersion`-keyed, 5-minute TTL-bounded, 64-entry-capped `gameBoardCache` to `board.Loader.LoadGame` (`internal/board/loader.go`) storing viewer-independent scored rows, `analyzer.Game`, `TeamEPA`, and `PlayerUsage`, with `GameCacheStats()` observability.
- Checked `Status` and `UpdatedAt` freshness against `&game` on every `LoadGame` cache lookup (including `GameID`-only lookups) and allowed `gameBoardCache.set` to replace existing entries when game metadata changes at the same `cachedAt` timestamp.
- Updated `LoadGame` to filter by `req.Now` and run `OverlayMine` on a fresh shallow slice copy per request, and to merge cross-game `SignalGames`/`SlipLegs` into copied maps without mutating cached entries.
- Added unit and race tests in `internal/board/loader_test.go` and `internal/analyzer/signals_test.go` covering cache hits, `OddsVersion`/TTL/game-metadata invalidation and replacement hits, viewer and cross-game isolation, preloaded-odds zero-SQL loading, `SkipWeekCache: true` bypassing a warm `OddsForWeek` cache, and concurrent updates.

## Deviations

Kept `loadGamesOdds` reusing `store.OddsForWeek` for `LoadBoardSignals`/`LoadSlipSignals` callers that do not set `SkipWeekCache` so `TestLoadSignalsReusesOddsForWeekCache` continues to pass (Task 1 removed `slices.Clone` from `oddsCache.get`). `LoadGame` passes preloaded single-game `Odds` and sets `SkipWeekCache: true` for `< 4` cross-game slip legs, so `LoadGame` never calls `OddsForWeek`.

## Open issues

None.

## Next-phase notes

`board.GameBoard` now exposes read-only `TeamEPA` and `PlayerUsage` maps populated on the same `LoadGame` signal pass; Task 4 (`internal/web/pick.go`) can pass them straight into `buildPickDetail` instead of calling `boardSignalsForGame`.
