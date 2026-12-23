## Done

- Added `RunKick(ctx context.Context) error` to `internal/refresh/refresh.go`, registered with `s.wg` and linked to `s.stopCtx` via `context.AfterFunc` so `Shutdown` refuses new calls and cancels/drains in-flight passes.
- Extracted `runKickPass(ctx context.Context, syncEval bool) error` shared by `kick` (async `triggerEvalSnapshot`) and `RunKick` (synchronous `refreshEvalSnapshotSync`), keeping individual source failures fail-soft and returning an error only on `currentWeek` store failures or context cancellation/shutdown.
- Added `refreshEvalSnapshotSync` guarded by `s.evalRunning` and `EvalSnapshotSource` backoff so synchronous eval refreshes coalesce with concurrent passes and run before `notifyAfterPass`.
- Added an early `ctx.Err()` check after the scoreboard refresh in `runKickPass` to return `context.Canceled` cleanly on shutdown without logging a spurious `"read current games"` error.
- Added unit tests in `internal/refresh/run_test.go` covering synchronous pass ordering (eval before `notifyAfterPass`, omitting `odds:lines`), eval coalescing, eval backoff, shutdown cancellation (before and during flight), and store read failure.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 6 can wire `refresher.RunKick(ctx)` behind `POST /internal/refresh` and add the `refreshDispatcher` wrapper in `cmd/server` plus `REFRESH_TOKEN` and `REFRESH_QUEUE` in `internal/config`.
