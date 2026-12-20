# Phase 1: Phase 1: Split replay/save timeouts and add eval failure backoff

## Done

### Task 1: Add `WithReplayTimeout` (default 90s) and `WithSaveTimeout` (default 10s) to…

- Added `ReplayTimeout` (default `90s`), `SaveTimeout` (default `10s`), `WithReplayTimeout`, and `WithSaveTimeout` to `eval.SnapshotCache` in `internal/eval/cache.go` (ignoring non-positive values).
- Split `RefreshIfStale` into a replay context (`context.WithTimeout(ctx, c.replayTimeout())`, canceled after `loadSlate`) and a separate save context (`context.WithTimeout(ctx, c.saveTimeout())`) derived from the caller's shutdown-aware `ctx`, checking `ctx.Err()` before starting the upsert.
- Added an unexported `saveSnapshot` test hook on `SnapshotCache` (matching `loadSlate`) and unit tests in `internal/eval/cache_test.go` covering defaults/options, save survival after replay deadline expiry, and parent-context cancellation before and during save.

### Task 2: Add `EvalSnapshotSource = "eval:snapshot"` and 5-minute failure backoff to…

- Added `EvalSnapshotSource = "eval:snapshot"` and raised `evalSnapshotTimeout` to `90 * time.Second` in `internal/refresh/refresh.go`.
- Checked `s.paused(EvalSnapshotSource, now)` in `triggerEvalSnapshot` before acquiring `stopMu` or spawning a goroutine, passed a shutdown-aware context detached from request cancellation into `evalCache.RefreshIfStale` (keeping `evalSnapshotTimeout` on the `refreshEval` test hook), recorded `s.backOff(EvalSnapshotSource, s.now())` on non-shutdown errors, and cleared backoff on success.
- Added failure backoff, recovery, `ClearBackoff()`, and shutdown no-backoff tests/assertions in `internal/refresh/eval_snapshot_test.go`.
- Updated step 6 under `## One pass` in `docs/concepts/data-refresh.md` for the 90s replay / 10s save timeouts and 5-minute `eval:snapshot` failure backoff.

## Deviations

### Task 1

Added the unexported `saveSnapshot` hook on `SnapshotCache` so the save-after-replay-deadline and shutdown-cancellation tests are deterministic under `-race` without risking timing flakes.

## Open issues

None.

## Next-phase notes

### Task 1

Task 2 can pass a shutdown-aware context detached from request cancellation into `RefreshIfStale` and wire `EvalSnapshotSource` 5-minute failure backoff in `internal/refresh/refresh.go` plus `docs/concepts/data-refresh.md`.

### Task 2

Phase 2 can add the `parlay_eval_snapshot_failures` log-based metric matching `jsonPayload.message="eval snapshot refresh failed"` (preserved verbatim in `refreshEvalSnapshot`) and both Cloud Monitoring alert policies in `deploy/monitoring/apply.sh` with manifest tests in `deploy/monitoring/monitoring_test.go`.

## Files touched

- `docs/concepts/data-refresh.md`
- `internal/eval/cache.go`
- `internal/eval/cache_test.go`
- `internal/refresh/eval_snapshot_test.go`
- `internal/refresh/refresh.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix changed: docs/concepts/data-refresh.md, generate 400ms, mod 0s, lint 4.8s, test 2.4s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
