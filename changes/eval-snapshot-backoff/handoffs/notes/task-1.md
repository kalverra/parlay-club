## Done

- Added `ReplayTimeout` (default `90s`), `SaveTimeout` (default `10s`), `WithReplayTimeout`, and `WithSaveTimeout` to `eval.SnapshotCache` in `internal/eval/cache.go` (ignoring non-positive values).
- Split `RefreshIfStale` into a replay context (`context.WithTimeout(ctx, c.replayTimeout())`, canceled after `loadSlate`) and a separate save context (`context.WithTimeout(ctx, c.saveTimeout())`) derived from the caller's shutdown-aware `ctx`, checking `ctx.Err()` before starting the upsert.
- Added an unexported `saveSnapshot` test hook on `SnapshotCache` (matching `loadSlate`) and unit tests in `internal/eval/cache_test.go` covering defaults/options, save survival after replay deadline expiry, and parent-context cancellation before and during save.

## Deviations

Added the unexported `saveSnapshot` hook on `SnapshotCache` so the save-after-replay-deadline and shutdown-cancellation tests are deterministic under `-race` without risking timing flakes.

## Open issues

None.

## Next-phase notes

Task 2 can pass a shutdown-aware context detached from request cancellation into `RefreshIfStale` and wire `EvalSnapshotSource` 5-minute failure backoff in `internal/refresh/refresh.go` plus `docs/concepts/data-refresh.md`.
