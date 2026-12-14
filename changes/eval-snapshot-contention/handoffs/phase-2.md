# Phase 2: Phase 2: Pace archive replay and run eval refresh asynchronously

## Done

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

## Deviations

### Task 3

- Used an unexported `refreshEval` hook on `refresh.Service` instead of stubbing `eval.SnapshotCache.loadSlate` from `package refresh`, because `loadSlate` is unexported in `package eval`.

## Open issues

None.

## Next-phase notes

### Task 2

- `SnapshotCache.RefreshIfStale` now respects context cancellation and yields between final games when configured with `WithGamePace`, so the async eval goroutine in `refresh.Service` can cancel cleanly on `Shutdown`.

## Files touched

- `cmd/server/main.go`
- `internal/eval/cache.go`
- `internal/eval/cache_test.go`
- `internal/eval/eval_test.go`
- `internal/eval/loader.go`
- `internal/eval/types.go`
- `internal/refresh/eval_snapshot_test.go`
- `internal/refresh/refresh.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: generate 600ms, format reused, changed: internal/refresh/refresh.go, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
