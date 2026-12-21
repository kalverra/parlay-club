---
slug: odds-sync-coordinator
run: 20261221-220627-odds-sync-coordinator
outcome: done
generated: 2026-12-21T22:32:19Z
---

# Run summary: odds-sync-coordinator

## Outcome

- Status: done
- Branch: odds-sync-coordinator
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 24m23s
- Cost: $—
- Fresh input tokens: 1298082
- Cache read tokens: 20781821
- Cache write tokens: 0
- Output tokens: 254149

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 19605565 | $— |
| gemini-4-neon-medium | 2728487 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 20m45s | 85% |
| Gate checks | 34s | 2% |
| Review | 2m23s | 10% |
| Other | 41s | 3% |

## Phases

### Phase 1: Extract `internal/oddsync` port, test adapter, and pure mapping

Tasks:

- [x] Create `internal/oddsync` with the unified `Provider` interface (plus compile-time `*odds.Client` check), exported credit-floor and source-key constants, and the shared `MemoryProvider` test adapter with call recording and hook callbacks, verified by unit tests.
- [x] Implement `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, `MapProps`, `MergeOdds`, and `MergeEnrichedOdds` in `internal/oddsync` with unit tests covering ML/spread/total mapping, DraftKings team-total subjects, player-candidate deduplication, FanDuel `42.*` link priority, and `IsAlt` collision dropping.

Phase totals: 2 checkpoints, 3m8s, $—, 1359291 input / 30297 output / 1195631 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Create `internal/oddsync` with the unified `Provider` interface (plus compile-time…

- Added [provider.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/provider.go) with the unified `Provider` interface, compile-time checks for `*odds.Client` and `*MemoryProvider`, credit-floor constants (`LinesFloor`, `PropsFloor`, `EnrichFloor`, `FallbackFloor`), `EnrichBookmakers`, and `sync_state`/archive source-key constants and helpers.
- Added [memory.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/memory.go) with the thread-safe `MemoryProvider` test adapter, fixture slice cloning, per-method error overrides, hook callbacks invoked outside the lock, and call/scoped-request recording (`Calls`, `ScopedLineReqs`, `ScopedPropReqs`).
- Added [provider_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/provider_test.go) verifying constants, source keys, fixture cloning, scoped request recording, error overrides, hook overrides, and deadlock-free concurrent hooks under `-race`.

### Task 2: Implement `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, `MapProps`…

- Added [map.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/map.go) with `MatchGames`, `MapLine`, `MapLines`, `MatchTeamTotalSubject`, and `MapProps`.
- Added [merge.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/merge.go) with `MergeOdds`, `MergeEnrichedOdds`, and `dropAltRowsMatchingPrimary`.
- Added [map_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/odds-sync-coordinator/internal/oddsync/map_test.go) covering ML/spread/total mapping, started-game filtering, DraftKings team-total subjects, player-candidate deduplication, FanDuel `42.*` link priority, `EventSid` backfill, and `IsAlt` collision dropping.
- Verified with `go test -race ./internal/oddsync/... && golangci-lint run ./internal/oddsync/...` (passing, 0 issues).

### Phase 2: Move odds coordination into `oddsync.Coordinator` and wire `refresh` and `server`

Tasks:

- [x] Implement `oddsync.Coordinator` (`SyncWeekLines`, `SyncGameProps`, `PrefillGameProps`, `FetchEnrichMatches`, `EnrichWeekLines`, `EnrichGameProps`) with unit tests verifying all four credit floors, fallback triggers, Parlay-only pre-fill, `OddsEventID` preservation, and `sync_state`/archive key writes.
- [x] Replace the six odds interfaces and runtime type assertions in `internal/refresh` (`Deps`, `New`, `sources.go`, `research.go`, `refresh.go`) with `PrimaryOdds`/`FallbackOdds` (`oddsync.Provider`) delegating to `*oddsync.Coordinator`, and update `cmd/server/main.go` and `cmd/server/sandbox.go`.
- [x] Migrate `internal/refresh/*_test.go` and `internal/web/*_test.go` odds stubs to `oddsync.MemoryProvider`, keeping all concurrency, pre-fill, pick-refresh, and export-enrichment assertions passing.

Phase totals: 3 checkpoints, 15m19s, $—, 16380457 input / 189531 output / 15719005 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Implement `oddsync.Coordinator` (`SyncWeekLines`, `SyncGameProps`, `PrefillGameProps`…

- Added `internal/oddsync/coordinator.go` implementing `Config`, `Coordinator`, `New`, capability helpers (`HasLinesProvider`, `HasPropsProvider`, `HasFallback`), `SyncWeekLines`, `SyncGameProps`, and `PrefillGameProps`.
- Added `internal/oddsync/enrich.go` implementing `FetchEnrichMatches`, `EnrichWeekLines`, and `EnrichGameProps` for lock-only market-scoped fallback enrichment.
- Added `internal/oddsync/coordinator_test.go` verifying capabilities, all four credit floors (`LinesFloor`, `PropsFloor`, `FallbackFloor`, `EnrichFloor`), fallback triggers (nil, `odds.ErrNoAPIKey`, error, below floor, zero rows), Parlay-only `PrefillGameProps`, `OddsEventID` preservation, started-game immutability, FanDuel `42.*` link preservation, `archive.WithKey(ctx, TheOddsAPISource)`, and `sync_state` writes without bumping `OddsPropsSource` on market enrichment.
- Verified `golangci-lint run ./internal/oddsync/... --fix` (0 issues) and `go test -race ./internal/oddsync/...` (pass).

### Task 4: Replace the six odds interfaces and runtime type assertions in `internal/refresh`…

- Replaced `LinesClient`, `PropsClient`, `FallbackPropsClient`, `marketLinesClient`, `marketPropsClient`, and the inline `enrichEventsClient` interface (plus the `New` and enrichment runtime type assertions) in `internal/refresh/refresh.go` with `Deps.PrimaryOdds`/`Deps.FallbackOdds` (`oddsync.Provider`) backed by `s.odds *oddsync.Coordinator`, re-exporting `oddsync`'s source-key and credit-floor constants.
- Slimmed `internal/refresh/sources.go` and `internal/refresh/research.go` to delegate `syncOdds`, `syncOddsProps`, and `prefillProps` to `s.odds` and removed the duplicated mapping, merging, and `sync_state` write helpers. Added `afterOddsChange` to keep `syncUnplacedLegLines` and `publishWeek` inside `internal/refresh`.
- Updated `cmd/server/main.go` (`PrimaryOdds`/`FallbackOdds`), `cmd/server/sandbox.go` (`PrimaryOdds`), and `cmd/server/main_test.go` (`PrimaryOdds`).
- Migrated `internal/web/export_test.go`, `internal/web/pregame_events_test.go`, `internal/web/pick_test.go`, and the simpler `internal/refresh/*_test.go` call sites to `oddsync.MemoryProvider` / `oddsync.*` helpers, and added a temporary `internal/refresh/test_odds_test.go` adapter so the remaining legacy refresh tests compile and pass until Task 5 migrates them.
- Verified `good-vibes verify lint` (0 issues) and `good-vibes verify test` (all packages pass).

### Task 5: Migrate `internal/refresh/*_test.go` and `internal/web/*_test.go` odds stubs to…

- Deleted `internal/refresh/test_odds_test.go` (`adaptPrimary`/`adaptFallback`) and migrated all remaining legacy odds test stubs in `internal/refresh/sources_test.go`, `internal/refresh/refresh_test.go`, `internal/refresh/research_test.go`, `internal/refresh/prefill_test.go`, and `internal/refresh/pick_test.go` to `*oddsync.MemoryProvider` (plus `countCalls`, `recordingMemoryProvider`, `oddsync.ScopedLineRequest`, and `oddsync.ScopedPropRequest`).
- Removed the unused `fakePickLinesClient`, `fakePickPropsClient`, `blockingPickLinesClient`, and `blockingPickPropsClient` helpers from `internal/web/pick_test.go` and wired the two tests directly to `*oddsync.MemoryProvider`.
- Preserved all concurrency barriers, singleflight coalescing, credit-floor, pre-fill, pick-refresh, and export-enrichment assertions; set `PropsErr: odds.ErrNoAPIKey` in `TestKickGameDayPrefillZeroProgressBackoffAndFallback` and `LinesForMarketsErr: odds.ErrNoAPIKey` in `TestKickSlipExportEnrich` so the unified `MemoryProvider` matches the original unconfigured-method behavior.
- Verified `good-vibes verify lint` (0 issues), `good-vibes verify test` (all packages pass), and `go test -race ./internal/refresh/... ./internal/web/...` (pass).

### Phase 3: Share pure row mapping with `internal/replay`

Tasks:

- [x] Replace `mapLineToDBOdds` and `mapPropsToArchivedOdds` in `internal/replay/replay.go` with `oddsync.MapLine` and `oddsync.MapProps`, and add a replay test confirming DraftKings team-total subjects (such as `"PHI Eagles"`) map identically to live sync.

Phase totals: 2 checkpoints, 5m34s, $—, 4205457 input / 32338 output / 3768265 cache read / 0 cache write tokens

Checkpoints: task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Replace `mapLineToDBOdds` and `mapPropsToArchivedOdds` in `internal/replay/replay.go`…

- Replaced `mapLineToDBOdds` in `internal/replay/replay.go` with `oddsync.MapLine`.
- Replaced `mapPropsToArchivedOdds` in `internal/replay/replay.go` with `oddsync.MapProps` and deleted both duplicate local helpers.
- Added `TestLoadPreKickoffGameOddsMapsDraftKingsTeamTotalsLikeLiveSync` in `internal/replay/replay_test.go` verifying DraftKings `<ABBR> <Mascot>` team-total labels (`"PHI Eagles"`, `"DAL Cowboys"`) map identically to `oddsync.MapProps` while dropping unmatched subjects (`"NYG Giants"`).
- Verified `go test -short ./internal/replay/... ./internal/oddsync/...` passes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
