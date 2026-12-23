## Done

- Created `internal/cloudtasks/cloudtasks.go` with `Client`, `TaskSpec`, `Option` helpers (`WithTasksEndpoint`, `WithMetadataURL`, `WithHTTPClient`), `New`, `Enqueue`, `ValidQueuePath`, `ErrAlreadyExists`, deterministic 4-hex FNV-1a task naming, protobuf-duration `DispatchDeadline` formatting, and `metadataTokenCache`.
- Created `internal/cloudtasks/cloudtasks_test.go` covering immediate tasks (omitting `scheduleTime`), scheduled tasks (omitting `dispatchDeadline` and empty `headers`), metadata token caching and expiry refresh, HTTP 409 → `ErrAlreadyExists`, HTTP 503 and metadata failures, spec/queue validation, deterministic task names, and `WithHTTPClient`.
- Verified with `go test -race -v ./internal/cloudtasks/...` and `golangci-lint run ./internal/cloudtasks/...`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 4 can refactor `internal/reminders/cloud_tasks.go` to wrap `cloudtasks.Client`, mapping `cloudtasks.ErrAlreadyExists` to `reminders.ErrAlreadyExists` and preserving reminder-specific error prefixes and task keys (`slip-<id>-<unix>-<lead>m`).
