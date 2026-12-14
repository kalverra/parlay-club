# Phase 1: Phase 1: Target player-week lookup and reuse weekly odds cache in analyzer signals

## Done

### Task 1: Update `loadSignals` in `internal/analyzer/signals.go` to call…

- Updated `loadSignals` in `internal/analyzer/signals.go` to call `store.NFLversePlayerWeeksForPlayersTypes` for active `athleteIDs` instead of scanning the full season via `NFLversePlayerWeeksForSeasonTypes`.
- Added `loadGamesOdds` and `filterOddsByGameID` in `internal/analyzer/signals.go` so `loadSignals` reads `store.OddsForWeek(ctx, weekID)` and filters to requested games in memory, falling back to `OddsForGames` only when `weekID <= 0` or any game has `WeekID != weekID`.
- Added `TestLoadSignalsReusesOddsForWeekCache` and `TestLoadSignalsTargetsActivePlayerWeeksAndCrossWeekFallback` in `internal/analyzer/signals_test.go` proving warm-cache reuse (with `odds` table dropped), targeted player-week usage/position parity, and cross-week / non-positive `weekID` fallback.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

Phase 2 can reuse the same `OddsForWeek` in-memory filtering pattern in `internal/web/slips.go` and `internal/web/export.go` and add `AddDBTiming` instrumentation around slip/panel/share-card/export DB reads.

## Files touched

- `internal/analyzer/signals.go`
- `internal/analyzer/signals_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 700ms, format 5.8s, lint reused, changed: internal/analyzer/signals_test.go, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
