# Phase 1: Phase 1: Add `board.Loader` and unified `board.Suggestions`

## Done

### Task 1: Implement `board.Loader` (`NewLoader`, `LoadWeek`, `LoadGame`, `CacheStats`) in…

- Added `internal/board/loader.go` implementing `board.Loader` (`NewLoader`, `LoadWeek`, `LoadGame`, `CacheStats`).
- Cached viewer-independent base rows keyed by `(weekID, homeBook, includeAlts)` and invalidated via `Store.OddsVersion()`, with a version recheck before writing so stale concurrent builds never overwrite newer versions.
- Isolated viewers by filtering cached base rows into a fresh slice before calling `OverlayMine` and optional `ScoreRows`.
- Added `LoadGame` with scoped `GameByID` (skipped when `req.Game != nil`), `OddsForGame`, and two-team `RosterForTeams` reads, bypassing the week cache and forwarding `SignalGames` + `SlipLegs` player IDs to `analyzer.LoadBoardSignals`.
- Added unit and `-race` tests in `internal/board/loader_test.go` covering cache sharing, invalidation, alt separation, viewer isolation, subset filtering, scoped single-game loading with cross-game signals, and concurrent refresh safety.

### Task 2: Implement `board.Suggestions` and `SuggestionOptions` in…

- Added `board.SuggestionOptions` and `board.Suggestions` in `internal/board/suggestions.go` dispatching to `OptimizeParlays` when `TargetLegs > 0` and to `SelectHighlights` otherwise.
- Added `internal/board/suggestions_test.go` covering auto highlights across risk modes, fit-ranked highlights with `SlipLegs`, same-game highlights, 2–6 leg parlay optimization, and out-of-range `TargetLegs`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `board.Loader` is ready for `web.Dependencies` wiring in Phase 2 once `board.Suggestions` lands in Task 2.
- `weekBoardCache.set` uses `existing.version >= version` to guard against an older goroutine overwriting a newer cached version.

### Task 2

- Phase 2 can wire `board.Loader` onto `web.Dependencies` and replace the `if targetLegs > 0` branch in `internal/web/slips.go` (`slipHighlights`) and the `SelectHighlights` call in `internal/web/pick.go` (`gameHighlightsView`) with `board.Suggestions`.

## Files touched

- `internal/board/loader.go`
- `internal/board/loader_test.go`
- `internal/board/suggestions.go`
- `internal/board/suggestions_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint 8.5s, test 2.8s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
