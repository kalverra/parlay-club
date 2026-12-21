# Phase 1: Phase 1: Extract `internal/oddsync` port, test adapter, and pure mapping

## Done

### Task 1: Create `internal/oddsync` with the unified `Provider` interface (plus compile-time…

- Added [provider.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/provider.go) with the unified `Provider` interface, compile-time checks for `*odds.Client` and `*MemoryProvider`, credit-floor constants (`LinesFloor`, `PropsFloor`, `EnrichFloor`, `FallbackFloor`), `EnrichBookmakers`, and `sync_state`/archive source-key constants and helpers.
- Added [memory.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/memory.go) with the thread-safe `MemoryProvider` test adapter, fixture slice cloning, per-method error overrides, hook callbacks invoked outside the lock, and call/scoped-request recording (`Calls`, `ScopedLineReqs`, `ScopedPropReqs`).
- Added [provider_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/provider_test.go) verifying constants, source keys, fixture cloning, scoped request recording, error overrides, hook overrides, and deadlock-free concurrent hooks under `-race`.

### Task 2: Implement `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, `MapProps`…

- Added [map.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/map.go) with `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, and `MapProps`.
- Added [merge.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/merge.go) with `MergeOdds`, `MergeEnrichedOdds`, and `dropAltRowsMatchingPrimary`.
- Added [map_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/map_test.go) covering ML/spread/total mapping, started-game filtering, DraftKings team-total subjects, player-candidate deduplication, FanDuel `42.*` link priority, `EventSid` backfill, and `IsAlt` collision dropping.
- Verified with `go test -race ./internal/oddsync/... && golangci-lint run ./internal/oddsync/...` (passing, 0 issues).

## Deviations

### Task 2

- `MapLine` guards `line.Team != ""` before matching `game.HomeTeam`/`game.AwayTeam` so an empty team string cannot match an unpopulated team field.
- `MapProps` handles a nil `resolver` by keeping `prop.PlayerName` unlinked rather than panicking.

## Open issues

None.

## Next-phase notes

### Task 1

Implement `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, `MapProps`, `MergeOdds`, and `MergeEnrichedOdds` in `internal/oddsync` alongside their unit tests.

### Task 2

Implement `oddsync.Coordinator` (`SyncWeekLines`, `SyncGameProps`, `PrefillGameProps`, `FetchEnrichMatches`, `EnrichWeekLines`, `EnrichGameProps`) using the pure mapping and merge helpers from `internal/oddsync/map.go` and `internal/oddsync/merge.go`.

## Files touched

- `internal/oddsync/map.go`
- `internal/oddsync/map_test.go`
- `internal/oddsync/memory.go`
- `internal/oddsync/merge.go`
- `internal/oddsync/provider.go`
- `internal/oddsync/provider_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint 1.3s, test 700ms, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
