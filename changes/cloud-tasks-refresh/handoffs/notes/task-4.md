## Done

- Refactored [cloud_tasks.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/cloud-tasks-refresh/internal/reminders/cloud_tasks.go) to delegate HTTP enqueueing, queue path validation, deterministic task naming, and metadata token caching to `internal/cloudtasks.Client`.
- Preserved reminder task keys (`slip-<id>-<unix>-<lead>m`), callback URLs (`/internal/reminders?slip=...&start=...&lead=...`), `ErrAlreadyExists` mapping, and `reminders:`-prefixed config/validation error messages.
- Updated `CloudTasksOption` functions (`WithTasksEndpoint`, `WithMetadataURL`, `WithHTTPClient`) to forward options to `cloudtasks.Client`.
- Updated `TestCloudTasksRefreshesAnExpiredToken` (using `expires_in: 30` below the 1-minute refresh margin) and `TestCloudTasksTaskNamesAreStable` (verifying names through `Enqueue`) in [cloud_tasks_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/cloud-tasks-refresh/internal/reminders/cloud_tasks_test.go) since `internal/cloudtasks.Client` does not expose internal test hooks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can add `RunKick(ctx context.Context) error` to `internal/refresh/refresh.go` and wire `internal/cloudtasks.Client` into `cmd/server` for on-demand refresh dispatch.

## Commit

refactor(reminders): delegate Cloud Tasks client

Remove the duplicated REST client, metadata token cache, and task naming code from internal/reminders so both reminders and on-demand refreshes share internal/cloudtasks.
