# Task 3

## Done

- Added `evalRunning atomic.Bool` and `triggerEvalSnapshot` to `refresh.Service` (`internal/refresh/refresh.go`), launching `refreshEvalSnapshot(s.stopCtx, now)` in a goroutine tracked by `s.wg`, bounded by `evalSnapshotTimeout`, and deduplicated via `evalRunning.CompareAndSwap(false, true)`.
- Updated `Service.kick` to call `triggerEvalSnapshot(now)` instead of blocking synchronously on `refreshEvalSnapshot`, while keeping `RunOnce` synchronous.
- Added `TestKickAndNotifyAfterPassDoNotWaitForEvalReplay` and `TestShutdownCancelsAndDrainsInFlightEval` in `internal/refresh/eval_snapshot_test.go` (using a package-internal `refreshEval` test hook on `Service`).

## Deviations

- Used an unexported `refreshEval` hook on `refresh.Service` instead of stubbing `eval.SnapshotCache.loadSlate` from `package refresh`, because `loadSlate` is unexported in `package eval`.

## Open issues

None.

## Next-phase notes

None.

## Commit

perf(refresh): run eval snapshot refresh asynchronously

Running eval snapshot replay synchronously at the end of kick blocked notifyAfterPass and held the kick goroutine open across full-slate archive scans. Triggering it asynchronously with atomic coalescing and Shutdown cancellation keeps page-load kicks fast while draining cleanly on exit.
