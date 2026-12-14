---
slug: eval-snapshot-contention
run: 20261214-171422-eval-snapshot-contention
outcome: done
generated: 2026-12-14T17:25:01Z
---

# Run summary: eval-snapshot-contention

## Outcome

- Status: done
- Branch: eval-snapshot-contention
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 9m48s
- Cost: $—
- Fresh input tokens: 675151
- Cache read tokens: 2983550
- Cache write tokens: 0
- Output tokens: 49375

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 2605621 | $— |
| gemini-4-neon-medium | 1102455 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 7m2s | 72% |
| Gate checks | 8s | 1% |
| Review | 1m55s | 20% |
| Other | 42s | 7% |

## Phases

### Phase 1: Scope eval watermark to player-alias changes

Tasks:

- [x] Update `Store.EvalWatermark` in `internal/db/eval_snapshots.go` to fingerprint `nflverse_player_aliases` (`COUNT(*)` and `COALESCE(MAX(espn_id || ':' || norm_name), '')`) instead of `sync_state` nflverse `fetched_at`, and update `internal/db/eval_snapshots_test.go` to verify unchanged nflverse syncs do not advance the watermark while alias additions, new final games, and replaced final summaries do.

Phase totals: 1 checkpoints, 2m17s, $—, 872298 input / 9578 output / 744805 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Update `Store.EvalWatermark` in `internal/db/eval_snapshots.go` to fingerprint…

- Updated `Store.EvalWatermark` in `internal/db/eval_snapshots.go` to fingerprint `nflverse_player_aliases` using `COUNT(*)` and `COALESCE(MAX(espn_id || ':' || norm_name), '')` in place of `sync_state` `fetched_at`, formatting the watermark as `final=%d:%s|aliases=%d:%s|espn=%d`.
- Updated `TestEvalWatermarkChangesOnSettledInputs` in `internal/db/eval_snapshots_test.go` to verify that repeated `nflverse:season:*` `RecordSync` calls leave the watermark unchanged while new `UpsertNFLversePlayerAliases` rows advance it and duplicate alias upserts do not.
- Updated `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` in `internal/refresh/eval_snapshot_test.go` so an unchanged nflverse sync preserves the cached snapshot and a subsequent sync adding a player alias advances the watermark and rebuilds.

### Phase 2: Pace archive replay and run eval refresh asynchronously

Tasks:

- [x] Add `GamePace time.Duration` to `eval.Filter` and `SnapshotCache` (`WithGamePace` option), check `ctx.Err()` at week and game boundaries, and sleep with context-aware timer between final games in `internal/eval/loader.go` and `internal/eval/cache.go`; wire a small default pace (e.g. `15 * time.Millisecond`) in `cmd/server/main.go` and add cancellation/pacing tests in `internal/eval/`.
- [x] Switch `refresh.Service` (`internal/refresh/refresh.go`) to trigger `refreshEvalSnapshot` asynchronously using `evalRunning atomic.Bool`, `s.wg`, and `s.stopCtx` with `evalSnapshotTimeout`, and add tests in `internal/refresh/` proving `kick()` and `notifyAfterPass` do not wait for eval replay, concurrent kicks coalesce, and `Shutdown()` cancels and drains an in-flight eval cleanly.

Phase totals: 3 checkpoints, 6m52s, $—, 2634126 input / 36242 output / 2124421 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `GamePace time.Duration` to `eval.Filter` and `SnapshotCache` (`WithGamePace`…

- Added `GamePace time.Duration` to `eval.Filter` in `internal/eval/types.go`.
- Updated `eval.LoadMarketSlate` in `internal/eval/loader.go` to check `ctx.Err()` at week and game boundaries and pause for `filter.GamePace` with a context-aware timer (`sleepGamePace`) after each final game.
- Added `GamePace`, `SnapshotCacheOption`, `WithGamePace`, and `NewSnapshotCache` to `internal/eval/cache.go`, forwarding `c.GamePace` into `Filter` on `RefreshIfStale`.
- Wired `eval.NewSnapshotCache(eval.WithGamePace(15 * time.Millisecond))` in `cmd/server/main.go`.
- Added `TestLoadMarketSlatePacingAndCancellation` in `internal/eval/eval_test.go` and `TestNewSnapshotCacheWithGamePace` in `internal/eval/cache_test.go`.

### Task 3: Switch `refresh.Service` (`internal/refresh/refresh.go`) to trigger…

- Added `evalRunning atomic.Bool` and `triggerEvalSnapshot` to `refresh.Service` (`internal/refresh/refresh.go`), launching `refreshEvalSnapshot(s.stopCtx, now)` in a goroutine tracked by `s.wg`, bounded by `evalSnapshotTimeout`, and deduplicated via `evalRunning.CompareAndSwap(false, true)`.
- Updated `Service.kick` to call `triggerEvalSnapshot(now)` instead of blocking synchronously on `refreshEvalSnapshot`, while keeping `RunOnce` synchronous.
- Added `TestKickAndNotifyAfterPassDoNotWaitForEvalReplay` and `TestShutdownCancelsAndDrainsInFlightEval` in `internal/refresh/eval_snapshot_test.go` (using a package-internal `refreshEval` test hook on `Service`).

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
