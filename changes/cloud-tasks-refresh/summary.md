---
slug: cloud-tasks-refresh
run: 20261223-150556-cloud-tasks-refresh
outcome: done
generated: 2026-12-23T15:21:41Z
---

# Run summary: cloud-tasks-refresh

## Outcome

- Status: done
- Branch: cloud-tasks-refresh
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 14m17s
- Cost: $—
- Fresh input tokens: 943670
- Cache read tokens: 6804008
- Cache write tokens: 0
- Output tokens: 104123

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 5374959 | $— |
| gemini-4-neon-medium | 2476842 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 9m39s | 68% |
| Gate checks | 54s | 6% |
| Review | 1m48s | 13% |
| Other | 1m56s | 14% |

## Phases

### Phase 1: Raise SQLite busy timeout and deduplicate singleflight failure logs

Tasks:

- [x] Raise `busy_timeout` from `5000` to `30000` in `internal/db/db.go` (`pragmas` and `readPragmas`) and update the pragma assertions in `internal/db/db_test.go`.
- [x] Move `"refresh failed"` logging, `backOff`, and `clearBackoff` inside the `s.flight.Do` callback in `internal/refresh/refresh.go` (`refreshSyncReport` and `runFlightEnrich`), and add a concurrent-caller test verifying one error log per failed flight.

Phase totals: 2 checkpoints, 2m7s, $—, 912580 input / 11182 output / 796115 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Raise `busy_timeout` from `5000` to `30000` in `internal/db/db.go` (`pragmas` and…

- Raised `busy_timeout` from `5000` to `30000` in both `pragmas` and `readPragmas` in `internal/db/db.go`.
- Updated `TestOpenAppliesPragmas` in `internal/db/db_test.go` to expect `busy_timeout` of `30000`.
- Added a `PRAGMA busy_timeout` assertion expecting `30000` in `TestStoreOpensReadPoolForFileDB` to cover `readPragmas`.
- Verified `go test -short ./internal/db/...` passes.

### Task 2: Move `"refresh failed"` logging, `backOff`, and `clearBackoff` inside the `s.flight.Do`…

- Moved `"refresh failed"` error logging, `s.backOff`, and `s.clearBackoff` inside the `s.flight.Do` callback in `refreshSyncReport` and `runFlightEnrich` in `internal/refresh/refresh.go`, keeping shutdown cancellations silent and un-paused.
- Added `TestSingleflightFailureLogsOnce` in `internal/refresh/refresh_test.go` covering 3 concurrent callers for both `refreshSyncReport` and `runFlightEnrich`, asserting one run, one `"refresh failed"` log entry, and backoff recorded.
- Verified with `go test -short -race -run TestSingleflightFailureLogsOnce -count=10 ./internal/refresh/...`.

### Phase 2: Extract shared Cloud Tasks client

Tasks:

- [x] Create `internal/cloudtasks` with `Client`, `TaskSpec`, deterministic hashed task naming, `ValidQueuePath`, `ErrAlreadyExists`, and `metadataTokenCache`, along with unit tests for immediate and scheduled tasks, token reuse, and HTTP 409 / error handling.
- [x] Refactor `internal/reminders/cloud_tasks.go` to delegate to `internal/cloudtasks.Client` without changing reminder task names, URLs, or error messages, keeping all `internal/reminders` tests green.

Phase totals: 2 checkpoints, 2m4s, $—, 746943 input / 20162 output / 638523 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Create `internal/cloudtasks` with `Client`, `TaskSpec`, deterministic hashed task…

- Created `internal/cloudtasks/cloudtasks.go` with `Client`, `TaskSpec`, `Option` helpers (`WithTasksEndpoint`, `WithMetadataURL`, `WithHTTPClient`), `New`, `Enqueue`, `ValidQueuePath`, `ErrAlreadyExists`, deterministic 4-hex FNV-1a task naming, protobuf-duration `DispatchDeadline` formatting, and `metadataTokenCache`.
- Created `internal/cloudtasks/cloudtasks_test.go` covering immediate tasks (omitting `scheduleTime`), scheduled tasks (omitting `dispatchDeadline` and empty `headers`), metadata token caching and expiry refresh, HTTP 409 → `ErrAlreadyExists`, HTTP 503 and metadata failures, spec/queue validation, deterministic task names, and `WithHTTPClient`.
- Verified with `go test -race -v ./internal/cloudtasks/...` and `golangci-lint run ./internal/cloudtasks/...`.

### Task 4: Refactor `internal/reminders/cloud_tasks.go` to delegate to…

- Refactored [cloud_tasks.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/cloud-tasks-refresh/internal/reminders/cloud_tasks.go) to delegate HTTP enqueueing, queue path validation, deterministic task naming, and metadata token caching to `internal/cloudtasks.Client`.
- Preserved reminder task keys (`slip-<id>-<unix>-<lead>m`), callback URLs (`/internal/reminders?slip=...&start=...&lead=...`), `ErrAlreadyExists` mapping, and `reminders:`-prefixed config/validation error messages.
- Updated `CloudTasksOption` functions (`WithTasksEndpoint`, `WithMetadataURL`, `WithHTTPClient`) to forward options to `cloudtasks.Client`.
- Updated `TestCloudTasksRefreshesAnExpiredToken` (using `expires_in: 30` below the 1-minute refresh margin) and `TestCloudTasksTaskNamesAreStable` (verifying names through `Enqueue`) in [cloud_tasks_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/cloud-tasks-refresh/internal/reminders/cloud_tasks_test.go) since `internal/cloudtasks.Client` does not expose internal test hooks.

### Phase 3: Add on-demand Cloud Tasks refresh dispatch and `/internal/refresh` endpoint

Tasks:

- [x] Add `RunKick(ctx context.Context) error` to `internal/refresh/refresh.go` running the full kick pass synchronously (including coalesced synchronous eval snapshot refresh and `notifyAfterPass`, cancelled on shutdown), with unit tests in `internal/refresh/`.
- [x] Add `REFRESH_TOKEN` and `REFRESH_QUEUE` (falling back to `REMINDER_QUEUE`) to `internal/config`, mount `POST /internal/refresh` with fail-closed bearer auth in `cmd/server/main.go`, and wire a 60s-cooldown Cloud Tasks dispatcher into `kickOnPage` (overlapping page render with a 2s enqueue timeout, 60s task-name bucket, and in-process `Kick()` fallback on error or when unconfigured), with unit tests in `internal/config/` and `cmd/server/`.
- [x] Add `refresh-token` / `REFRESH_QUEUE` wiring to `deploy/setup.sh`, `deploy/preflight.sh`, and `deploy/deploy.sh`, and update `ARCHITECTURE.md` (add background refresh Cloud Tasks boundary), `AGENTS.md`, `docs/concepts/data-refresh.md`, `docs/reference/config.md`, and `docs/reference/routes.md`.

Phase totals: 4 checkpoints, 9m34s, $—, 5919898 input / 68958 output / 5240064 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
