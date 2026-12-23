# Phase 1: Phase 1: Raise SQLite busy timeout and deduplicate singleflight failure logs

## Done

### Task 1: Raise `busy_timeout` from `5000` to `30000` in `internal/db/db.go` (`pragmas` and…

- Raised `busy_timeout` from `5000` to `30000` in both `pragmas` and `readPragmas` in `internal/db/db.go`.
- Updated `TestOpenAppliesPragmas` in `internal/db/db_test.go` to expect `busy_timeout` of `30000`.
- Added a `PRAGMA busy_timeout` assertion expecting `30000` in `TestStoreOpensReadPoolForFileDB` to cover `readPragmas`.
- Verified `go test -short ./internal/db/...` passes.

### Task 2: Move `"refresh failed"` logging, `backOff`, and `clearBackoff` inside the `s.flight.Do`…

- Moved `"refresh failed"` error logging, `s.backOff`, and `s.clearBackoff` inside the `s.flight.Do` callback in `refreshSyncReport` and `runFlightEnrich` in `internal/refresh/refresh.go`, keeping shutdown cancellations silent and un-paused.
- Added `TestSingleflightFailureLogsOnce` in `internal/refresh/refresh_test.go` covering 3 concurrent callers for both `refreshSyncReport` and `runFlightEnrich`, asserting one run, one `"refresh failed"` log entry, and backoff recorded.
- Verified with `go test -short -race -run TestSingleflightFailureLogsOnce -count=10 ./internal/refresh/...`.

## Deviations

None.

## Open issues

### Task 1

- `docs/reference/schema.md` (lines 29, 34) and `docs/concepts/persistence.md` (line 31) still state `busy_timeout(5000)` and were not listed in this task; consider updating them during the Phase 3 docs task.

### Task 2

- None for this task. (From Task 1: `docs/reference/schema.md` and `docs/concepts/persistence.md` still state `busy_timeout(5000)` and can be updated during the Phase 3 docs task.)

## Next-phase notes

### Task 2

- Phase 2 starts by extracting the Cloud Tasks REST client from `internal/reminders/cloud_tasks.go` into `internal/cloudtasks`.

## Files touched

- `internal/db/db.go`
- `internal/db/db_test.go`
- `internal/refresh/refresh.go`
- `internal/refresh/refresh_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint 4.9s, test 2.8s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
