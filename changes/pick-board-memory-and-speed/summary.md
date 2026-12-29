---
slug: pick-board-memory-and-speed
run: 20261229-031700-pick-board-memory-and-speed
outcome: done
generated: 2026-12-29T03:50:42Z
---

# Run summary: pick-board-memory-and-speed

## Outcome

- Status: done
- Branch: pick-board-memory-and-speed
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 31m51s
- Cost: $—
- Fresh input tokens: 1439745
- Cache read tokens: 15668355
- Cache write tokens: 0
- Output tokens: 182187

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 10891941 | $— |
| gemini-4-neon-medium | 6398346 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 19m12s | 60% |
| Gate checks | 2m56s | 9% |
| Review | 7m39s | 24% |
| Other | 2m4s | 6% |

## Phases

### Phase 1: Bound container memory and prune stale odds

Tasks:

- [x] Set `GOMEMLIMIT=700MiB` in `Dockerfile`, remove the `slices.Clone` allocation in `oddsCache.get` (`internal/db/store.go`) after auditing `OddsForWeek` callers for read-only use, and add race tests covering concurrent `OddsForWeek` reads and invalidations.
- [x] Add `Store.PruneSupersededOdds` (`internal/db/odds.go`), wire full-bucket lines and game-props syncs in `internal/oddsync` to prune older `fetched_at` rows per touched `(game_id, is_prop)` bucket while keeping partial-market enrichments untouched, and add migration `0044_prune_stale_odds.sql` with migration and sync tests.

Phase totals: 2 checkpoints, 6m32s, $—, 3771592 input / 35279 output / 3480586 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Set `GOMEMLIMIT=700MiB` in `Dockerfile`, remove the `slices.Clone` allocation in…

- Set `GOMEMLIMIT=700MiB` in `Dockerfile` `ENV` block alongside `APP_ENV`, `DB_PATH`, and `PORT`.
- Audited all non-test `Store.OddsForWeek` callers (`internal/oddsync/enrich.go`, `internal/board/loader.go`, `internal/analyzer/signals.go`, `internal/refresh/leg_lines.go`, `internal/refresh/live_snapshots.go`, `internal/web/live.go`, `internal/web/slips.go`, `internal/web/pickem.go`, and `internal/web/home.go`) and confirmed all treat the returned slice as read-only.
- Removed `slices.Clone` from `oddsCache.get` in `internal/db/store.go` (keeping `slices.Clone` on `oddsCache.set`) and documented the read-only contract on `Store.OddsForWeek` in `internal/db/odds.go`.
- Added `TestOddsForWeekCacheZeroCopyAndReadOnlyContract` and extended `TestOddsForWeekCacheConcurrent` in `internal/db/odds_test.go` to cover zero-copy backing-array reuse and concurrent reads against week-scoped (`UpsertOdds`) and global (`SaveManualPlayerMatch`) invalidations.

### Task 2: Add `Store.PruneSupersededOdds` (`internal/db/odds.go`), wire full-bucket lines and…

- Added `Store.PruneSupersededOdds` (`internal/db/odds.go`) using the exact `market.IsProp` / `player_name != ''` bucket boundary as `db.CurrentOdds`, deleting rows strictly older than `keepFetchedAt` and invalidating the affected week's odds cache.
- Wired `oddsync.Coordinator.writeOdds` and `writeOddsProps` (`internal/oddsync/coordinator.go`) to prune superseded rows per touched `(game_id, is_prop)` bucket after full-bucket lines and game-props syncs while leaving partial-market enrichments (`EnrichWeekLines`, `EnrichGameProps`) untouched.
- Added migration `internal/db/migrations/0044_prune_stale_odds.sql` to delete existing superseded odds rows per `(game_id, is_prop)` bucket using a single-pass temp table.
- Bumped `latestSchemaVersion` to 44 in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Added `TestPruneSupersededOdds` (`internal/db/odds_test.go`), `TestMigration0044PruneStaleOdds` (`internal/db/migrate_test.go`), and `TestFullSyncPrunesSupersededOddsAndEnrichDoesNot` (`internal/oddsync/coordinator_test.go`).

### Phase 2: Cache per-game board and signals across prop-tab switches

Tasks:

- [x] Add an `OddsVersion`-keyed (and TTL-bounded) per-game cache to `board.Loader.LoadGame` (`internal/board/loader.go`) that stores viewer-independent scored rows, `analyzer.Game`, `TeamEPA`, and `PlayerUsage`, overlays `req.Mine` on a shallow copy per request, and avoids `store.OddsForWeek` inside `analyzer.LoadBoardSignals` (`internal/analyzer/signals.go`) when only one game's odds are needed; include cache-hit, invalidation, and viewer-isolation tests.
- [x] Update `pickDetailData` and `buildPickDetail` (`internal/web/pick.go`) to reuse `loaded.Games`, `TeamEPA`, `PlayerUsage`, and `loaded.Roster` instead of calling `boardSignalsForGame` a second time, skip redundant highlight recomputation on narrowed category taps (while preserving `All` and `/highlights`), and add benchmarks plus tests verifying fast category switches.

Phase totals: 2 checkpoints, 9m30s, $—, 5598056 input / 66696 output / 5107780 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Bound market eval memory and CPU during background refresh

Tasks:

- [x] Audit `EvaluateSlate` (`internal/eval`) to drop unused sharp/quote maps from `cachedAnalyzerGame` / `EvaluatedGame` once a game is evaluated, add `EvaluateSlateWithContext` with per-game context checks and cooperative yields, and enforce one combined deadline across replay and aggregation in `SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`) with parity and cancellation tests.
- [x] Update `refresh.Service.RunKick` (`internal/refresh/refresh.go`) so a pass that ran `sync_nflverse` defers `refreshEvalSnapshotSync` to the next pass instead of stacking both memory peaks in one cold-start request, with unit tests and updated operational notes in `docs/concepts/data-refresh.md`.

Phase totals: 3 checkpoints, 14m52s, $—, 7594922 input / 75019 output / 6974507 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Audit `EvaluateSlate` (`internal/eval`) to drop unused sharp/quote maps from…

- Audited `EvaluateSlate` (`internal/eval`) and replaced `analyzer.ReviewSlip` / `analyzer.TicketHoldPct` calls in `parlays.go` and `policies.go` with `ticketHoldPctFromLegs` (reading precomputed `EvaluatedLeg.HoldPct` / baseline hold) plus `analyzer.Lint`, `analyzer.ScoreParlay`, and the new exported `analyzer.ParlayLetter`, keeping a narrow fallback to `analyzer.GradeLeg` only for ungraded synthetic test slates that still carry sharp/quote maps.
- Cleared `Game.Sharp`, `Game.SharpByLine`, and `Game.Quotes` at the end of `evaluateFinalGame` (`internal/eval/loader.go`) and removed those serialized map slices from `cachedAnalyzerGame` (`internal/eval/game_cache.go`) so neither RAM nor `eval_game_cache` retains decoded sharp/quote maps across the full slate.
- Added `EvaluateSlateWithContext` (`internal/eval/eval.go`) with per-game/per-week `ctx.Err()` checks and `runtime.Gosched()` cooperative yields across linter correlations, pair discovery, policy backtests, and parlay grade summaries.
- Extended `replayCtx` in `SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`) to cover both `loadSlate` and `EvaluateSlateWithContext` under one combined deadline while keeping `saveCtx` derived from the parent `ctx`, and scoped `slate` inside a closure so it can be collected before JSON marshaling and persistence.
- Updated `TestLoadMarketSlateCachedParity` and added `TestEvaluateSlateWithContextCancellation` and `TestSnapshotCacheCombinedReplayAndEvaluateDeadline` (`go test -race ./internal/eval ./internal/analyzer` passed).

### Task 6: Update `refresh.Service.RunKick` (`internal/refresh/refresh.go`) so a pass that ran…

- Added `trackNFLverseRun` and `maybeRefreshEval` in `internal/refresh/refresh.go` so `RunKick` records whether `nflverse:season:{year}` ran in the current pass (via an `atomic.Bool` wrapper on the source's `run` closure) and skips `refreshEvalSnapshotSync` on that pass, leaving async `Kick()` unchanged.
- Extracted unexported `runPrefill` returning `(PrefillReport, bool, error)` and updated `maybeRunGameDayPrefill` to return `(ran, nflverseRan)` so a `RunKick` pass that executes game-day pre-fill also defers `eval:snapshot` when pre-fill ran `nflverse`.
- Added `TestRunKickDefersEvalWhenNFLverseRuns` and `TestRunKickDefersEvalWhenPrefillRunsNFLverse` in `internal/refresh/run_test.go`.
- Updated `docs/concepts/data-refresh.md` to document that `RunKick` defers the eval snapshot refresh after an nflverse season sync pass.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
