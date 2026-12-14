# Task 1

## Done

- Updated `loadSignals` in `internal/analyzer/signals.go` to call `store.NFLversePlayerWeeksForPlayersTypes` for active `athleteIDs` instead of scanning the full season via `NFLversePlayerWeeksForSeasonTypes`.
- Added `loadGamesOdds` and `filterOddsByGameID` in `internal/analyzer/signals.go` so `loadSignals` reads `store.OddsForWeek(ctx, weekID)` and filters to requested games in memory, falling back to `OddsForGames` only when `weekID <= 0` or any game has `WeekID != weekID`.
- Added `TestLoadSignalsReusesOddsForWeekCache` and `TestLoadSignalsTargetsActivePlayerWeeksAndCrossWeekFallback` in `internal/analyzer/signals_test.go` proving warm-cache reuse (with `odds` table dropped), targeted player-week usage/position parity, and cross-week / non-positive `weekID` fallback.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 can reuse the same `OddsForWeek` in-memory filtering pattern in `internal/web/slips.go` and `internal/web/export.go` and add `AddDBTiming` instrumentation around slip/panel/share-card/export DB reads.

## Commit

perf(analyzer): reuse odds cache and target player-weeks

Avoids full-season nflverse player-week scans and uncached per-game SQLite odds scans on slip and pick board signal loads. Filtering the in-memory weekly odds cache and querying only active athlete IDs removes redundant SQLite I/O without changing analyzer outputs.
