# Phase 2: Phase 2: Move odds coordination into `oddsync.Coordinator` and wire `refresh` and `server`

## Done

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

## Deviations

### Task 4

- Added a temporary `internal/refresh/test_odds_test.go` adapter (`adaptPrimary`/`adaptFallback`) to keep legacy split refresh test stubs compiling and passing `go test -short ./...` without preempting Task 5's full migration to `oddsync.MemoryProvider`.
- Updated `internal/refresh/prefill_test.go` (`TestKickMultiDayHolidayPrefillIdempotencyAndCreditConservation`, `TestRunPrefillNonGameDayFallsBackToAllUpcomingWeekGames`, and `TestKickGameDayPrefillHaltsPropsBelowCreditFloor`) with valid lines for `evt-bf-1` (`Kansas City Chiefs`) and `evt-sun-1` (`Buffalo Bills`) so `SyncWeekLines` does not trigger fallback on empty rows after the primary game kicks off.
- Updated `internal/refresh/pick_test.go` (`blockingPropsClient` sites) to set `eventsCredits: odds.Credits{Remaining: 400}` so `SyncWeekLines` sharing the unified provider does not overwrite the pre-seeded balance with `0`.

## Open issues

### Task 4

- Task 5 should remove `internal/refresh/test_odds_test.go` and the remaining unused fake structs in `internal/web/pick_test.go` (`fakePickLinesClient`, `fakePickPropsClient`, `blockingPickLinesClient`, `blockingPickPropsClient`) as part of migrating all `internal/refresh/*_test.go` and `internal/web/*_test.go` odds stubs to `oddsync.MemoryProvider`.

## Next-phase notes

### Task 3

- Wire `internal/refresh` (`Deps`, `New`, `sources.go`, `research.go`, `refresh.go`) to replace the six odds interfaces and runtime type assertions with `PrimaryOdds`/`FallbackOdds` (`oddsync.Provider`) delegating to `*oddsync.Coordinator`, and update `cmd/server/main.go` and `cmd/server/sandbox.go`.
- `refresh.Service` keeps scheduling, staleness windows, singleflight, failure backoff, pre-prop roster sync, `syncUnplacedLegLines`, and `publishWeek` when `s.odds` reports `changed == true`.

### Task 4

- Migrate the remaining legacy refresh test stubs (`fakeLines`, `fakePropsClient`, `fakeFallbackPropsClient`, `blockingLinesClient`, `blockingPropsClient`, `partialErrPropsClient`, `recordingPropsClient`) to `oddsync.MemoryProvider` and delete `internal/refresh/test_odds_test.go`.
- Remove the now-unused `fakePickLinesClient`, `fakePickPropsClient`, `blockingPickLinesClient`, and `blockingPickPropsClient` helpers in `internal/web/pick_test.go`.

### Task 5

- Replace `mapLineToDBOdds` and `mapPropsToArchivedOdds` in `internal/replay/replay.go` with `oddsync.MapLine` and `oddsync.MapProps`.
- Add a replay test verifying DraftKings team-total subjects (such as `"PHI Eagles"`) map identically to live sync.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/sandbox.go`
- `internal/oddsync/coordinator.go`
- `internal/oddsync/coordinator_test.go`
- `internal/oddsync/enrich.go`
- `internal/refresh/leg_lines_test.go`
- `internal/refresh/live_snapshots_test.go`
- `internal/refresh/live_test.go`
- `internal/refresh/pick_test.go`
- `internal/refresh/prefill_test.go`
- `internal/refresh/prune_test.go`
- `internal/refresh/publish_test.go`
- `internal/refresh/refresh.go`
- `internal/refresh/refresh_test.go`
- `internal/refresh/research.go`
- `internal/refresh/research_test.go`
- `internal/refresh/run_test.go`
- `internal/refresh/sources.go`
- `internal/refresh/sources_test.go`
- `internal/web/export_test.go`
- `internal/web/pick_test.go`
- `internal/web/pregame_events_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: generate 600ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
