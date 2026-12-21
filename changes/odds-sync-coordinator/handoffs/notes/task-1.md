## Done

- Added [provider.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/provider.go) with the unified `Provider` interface, compile-time checks for `*odds.Client` and `*MemoryProvider`, credit-floor constants (`LinesFloor`, `PropsFloor`, `EnrichFloor`, `FallbackFloor`), `EnrichBookmakers`, and `sync_state`/archive source-key constants and helpers.
- Added [memory.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/memory.go) with the thread-safe `MemoryProvider` test adapter, fixture slice cloning, per-method error overrides, hook callbacks invoked outside the lock, and call/scoped-request recording (`Calls`, `ScopedLineReqs`, `ScopedPropReqs`).
- Added [provider_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/provider_test.go) verifying constants, source keys, fixture cloning, scoped request recording, error overrides, hook overrides, and deadlock-free concurrent hooks under `-race`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Implement `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, `MapProps`, `MergeOdds`, and `MergeEnrichedOdds` in `internal/oddsync` alongside their unit tests.
