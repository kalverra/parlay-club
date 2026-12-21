## Done

- Added `internal/board/loader.go` implementing `board.Loader` (`NewLoader`, `LoadWeek`, `LoadGame`, `CacheStats`).
- Cached viewer-independent base rows keyed by `(weekID, homeBook, includeAlts)` and invalidated via `Store.OddsVersion()`, with a version recheck before writing so stale concurrent builds never overwrite newer versions.
- Isolated viewers by filtering cached base rows into a fresh slice before calling `OverlayMine` and optional `ScoreRows`.
- Added `LoadGame` with scoped `GameByID` (skipped when `req.Game != nil`), `OddsForGame`, and two-team `RosterForTeams` reads, bypassing the week cache and forwarding `SignalGames` + `SlipLegs` player IDs to `analyzer.LoadBoardSignals`.
- Added unit and `-race` tests in `internal/board/loader_test.go` covering cache sharing, invalidation, alt separation, viewer isolation, subset filtering, scoped single-game loading with cross-game signals, and concurrent refresh safety.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `board.Loader` is ready for `web.Dependencies` wiring in Phase 2 once `board.Suggestions` lands in Task 2.
- `weekBoardCache.set` uses `existing.version >= version` to guard against an older goroutine overwriting a newer cached version.
