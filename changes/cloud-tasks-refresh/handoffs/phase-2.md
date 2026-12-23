# Phase 2: Phase 2: Extract shared Cloud Tasks client

## Done

### Task 3: Create `internal/cloudtasks` with `Client`, `TaskSpec`, deterministic hashed task…

- Created `internal/cloudtasks/cloudtasks.go` with `Client`, `TaskSpec`, `Option` helpers (`WithTasksEndpoint`, `WithMetadataURL`, `WithHTTPClient`), `New`, `Enqueue`, `ValidQueuePath`, `ErrAlreadyExists`, deterministic 4-hex FNV-1a task naming, protobuf-duration `DispatchDeadline` formatting, and `metadataTokenCache`.
- Created `internal/cloudtasks/cloudtasks_test.go` covering immediate tasks (omitting `scheduleTime`), scheduled tasks (omitting `dispatchDeadline` and empty `headers`), metadata token caching and expiry refresh, HTTP 409 → `ErrAlreadyExists`, HTTP 503 and metadata failures, spec/queue validation, deterministic task names, and `WithHTTPClient`.
- Verified with `go test -race -v ./internal/cloudtasks/...` and `golangci-lint run ./internal/cloudtasks/...`.

### Task 4: Refactor `internal/reminders/cloud_tasks.go` to delegate to…

- Refactored [cloud_tasks.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/cloud-tasks-refresh/internal/reminders/cloud_tasks.go) to delegate HTTP enqueueing, queue path validation, deterministic task naming, and metadata token caching to `internal/cloudtasks.Client`.
- Preserved reminder task keys (`slip-<id>-<unix>-<lead>m`), callback URLs (`/internal/reminders?slip=...&start=...&lead=...`), `ErrAlreadyExists` mapping, and `reminders:`-prefixed config/validation error messages.
- Updated `CloudTasksOption` functions (`WithTasksEndpoint`, `WithMetadataURL`, `WithHTTPClient`) to forward options to `cloudtasks.Client`.
- Updated `TestCloudTasksRefreshesAnExpiredToken` (using `expires_in: 30` below the 1-minute refresh margin) and `TestCloudTasksTaskNamesAreStable` (verifying names through `Enqueue`) in [cloud_tasks_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/cloud-tasks-refresh/internal/reminders/cloud_tasks_test.go) since `internal/cloudtasks.Client` does not expose internal test hooks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- Task 4 can refactor `internal/reminders/cloud_tasks.go` to wrap `cloudtasks.Client`, mapping `cloudtasks.ErrAlreadyExists` to `reminders.ErrAlreadyExists` and preserving reminder-specific error prefixes and task keys (`slip-<id>-<unix>-<lead>m`).

### Task 4

Phase 3 can add `RunKick(ctx context.Context) error` to `internal/refresh/refresh.go` and wire `internal/cloudtasks.Client` into `cmd/server` for on-demand refresh dispatch.

## Files touched

- `internal/cloudtasks/cloudtasks.go`
- `internal/cloudtasks/cloudtasks_test.go`
- `internal/reminders/cloud_tasks.go`
- `internal/reminders/cloud_tasks_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 400ms, mod 0s, lint 3.5s, test 1.6s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
