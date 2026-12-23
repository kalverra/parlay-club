## Done

- Moved `"refresh failed"` error logging, `s.backOff`, and `s.clearBackoff` inside the `s.flight.Do` callback in `refreshSyncReport` and `runFlightEnrich` in `internal/refresh/refresh.go`, keeping shutdown cancellations silent and un-paused.
- Added `TestSingleflightFailureLogsOnce` in `internal/refresh/refresh_test.go` covering 3 concurrent callers for both `refreshSyncReport` and `runFlightEnrich`, asserting one run, one `"refresh failed"` log entry, and backoff recorded.
- Verified with `go test -short -race -run TestSingleflightFailureLogsOnce -count=10 ./internal/refresh/...`.

## Deviations

None.

## Open issues

- None for this task. (From Task 1: `docs/reference/schema.md` and `docs/concepts/persistence.md` still state `busy_timeout(5000)` and can be updated during the Phase 3 docs task.)

## Next-phase notes

- Phase 2 starts by extracting the Cloud Tasks REST client from `internal/reminders/cloud_tasks.go` into `internal/cloudtasks`.
