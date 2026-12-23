# Phase 3: Phase 3: Add on-demand Cloud Tasks refresh dispatch and `/internal/refresh` endpoint

## Done

### Task 5: Add `RunKick(ctx context.Context) error` to `internal/refresh/refresh.go` running the…

- Added `RunKick(ctx context.Context) error` to `internal/refresh/refresh.go`, registered with `s.wg` and linked to `s.stopCtx` via `context.AfterFunc` so `Shutdown` refuses new calls and cancels/drains in-flight passes.
- Extracted `runKickPass(ctx context.Context, syncEval bool) error` shared by `kick` (async `triggerEvalSnapshot`) and `RunKick` (synchronous `refreshEvalSnapshotSync`), keeping individual source failures fail-soft and returning an error only on `currentWeek` store failures or context cancellation/shutdown.
- Added `refreshEvalSnapshotSync` guarded by `s.evalRunning` and `EvalSnapshotSource` backoff so synchronous eval refreshes coalesce with concurrent passes and run before `notifyAfterPass`.
- Added an early `ctx.Err()` check after the scoreboard refresh in `runKickPass` to return `context.Canceled` cleanly on shutdown without logging a spurious `"read current games"` error.
- Added unit tests in `internal/refresh/run_test.go` covering synchronous pass ordering (eval before `notifyAfterPass`, omitting `odds:lines`), eval coalescing, eval backoff, shutdown cancellation (before and during flight), and store read failure.

### Task 6: Add `REFRESH_TOKEN` and `REFRESH_QUEUE` (falling back to `REMINDER_QUEUE`) to…

- Added `RefreshToken` (`REFRESH_TOKEN`) and `RefreshQueue` (`REFRESH_QUEUE`, falling back to `REMINDER_QUEUE` when unset or blank) to `internal/config.Config` with unit tests in `internal/config/config_test.go`.
- Added `newRefreshHandler` serving `POST /internal/refresh` outside auth/CSRF middleware in `cmd/server/main.go` with fail-closed constant-time bearer auth (`404` when empty, `401` on invalid token, `503` in sandbox mode or nil runner, `200` `{"status":"ok"}` on completion, `500` on fatal error), bounded by `refreshTaskTimeout = 3m` and linked to `stopCtx`.
- Added `refreshDispatcher` in `cmd/server/main.go` with a 60s in-memory cooldown, 2s enqueue timeout, `refresh-<unix/60>` task key, `DispatchDeadline = 3m`, silent `ErrAlreadyExists` handling, and in-process `refresher.Kick` fallback with cooldown rollback on non-409 enqueue failures.
- Wired `refreshDispatcher.Dispatch` into `cmd/server` only when `cfg.IsProd() && !cfg.Sandbox` and both `RefreshQueue` and `RefreshToken` are set; updated `kickOnPage` to run dispatch concurrently with `next.ServeHTTP` and wait for completion before returning.
- Updated `newMux` call sites across `cmd/server/*_test.go` and added unit tests in `cmd/server/refresh_test.go` covering `POST /internal/refresh`, route placement, `refreshDispatcher`, and overlapping `kickOnPage` execution.

### Task 7: Add `refresh-token` / `REFRESH_QUEUE` wiring to `deploy/setup.sh`…

- Added optional `refresh-token` secret provisioning and `REFRESH_QUEUE` / `POST /internal/refresh` setup instructions to `deploy/setup.sh`, `deploy/preflight.sh`, and `deploy/deploy.sh` (including `MOUNT_REFRESH_TOKEN` and `REFRESH_QUEUE` forwarding).
- Added a `Background refresh via Cloud Tasks` section and diagram to `ARCHITECTURE.md` documenting the `kickOnPage` overlap, `refreshDispatcher`, `internal/cloudtasks`, `POST /internal/refresh`, in-process fallback, and 30s SQLite `busy_timeout`.
- Updated `AGENTS.md` and `docs/concepts/data-refresh.md` (guardrails, overview diagram, Cloud Tasks dispatch flow, `RunKick`, and shutdown drain) and bumped `data-refresh.md` front-matter `budget.max_lines` from 380 to 400 so `good-vibes docs lint` passes with 0 errors.
- Added `REFRESH_TOKEN` and `REFRESH_QUEUE` (falling back to `REMINDER_QUEUE`) to `docs/reference/config.md` and documented `POST /internal/refresh` in `docs/reference/routes.md`.

## Deviations

### Task 7

- Bumped `docs/concepts/data-refresh.md` `budget.max_lines` from 380 to 400 to accommodate the new Cloud Tasks dispatch prose without failing `good-vibes docs lint`.

## Open issues

### Task 7

- `.github/workflows/deploy.yml` was outside this task's file list; it should forward `vars.REFRESH_QUEUE` into `deploy/deploy.sh` if a separate queue override is ever set in GitHub Actions (default fallback to `REMINDER_QUEUE` already works).
- Post-deploy, create an enabled version of the `refresh-token` secret in Secret Manager to activate `POST /internal/refresh` in production.

## Next-phase notes

### Task 5

Task 6 can wire `refresher.RunKick(ctx)` behind `POST /internal/refresh` and add the `refreshDispatcher` wrapper in `cmd/server` plus `REFRESH_TOKEN` and `REFRESH_QUEUE` in `internal/config`.

### Task 6

Task 7 can add `refresh-token` / `REFRESH_QUEUE` wiring to `deploy/setup.sh`, `deploy/preflight.sh`, and `deploy/deploy.sh`, and update `ARCHITECTURE.md`, `AGENTS.md`, `docs/concepts/data-refresh.md`, `docs/reference/config.md`, and `docs/reference/routes.md`.

### Task 7

All tasks in `cloud-tasks-refresh` are complete; ready for final checks and close-out.

## Files touched

- `AGENTS.md`
- `ARCHITECTURE.md`
- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/push_test.go`
- `cmd/server/refresh_test.go`
- `cmd/server/reminders_test.go`
- `cmd/server/sandbox_test.go`
- `deploy/deploy.sh`
- `deploy/preflight.sh`
- `deploy/setup.sh`
- `docs/concepts/data-refresh.md`
- `docs/reference/config.md`
- `docs/reference/routes.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/refresh/refresh.go`
- `internal/refresh/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, task-7
- Verify: verify passed: gv-fix 100ms, betterleaks 0s, shellcheck reused; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
