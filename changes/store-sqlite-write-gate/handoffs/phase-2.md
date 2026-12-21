# Phase 2: Phase 2: Remove the manual write gate from `internal/refresh` and update docs

## Done

### Task 2: Delete `Service.writeSem` and `Service.withWriteLock` from…

- Deleted `Service.writeSem`, its initialization in `New`, and `Service.withWriteLock` from `internal/refresh/refresh.go`.
- Unwrapped all 10 manual `s.withWriteLock` closures in `internal/refresh/sources.go` (4), `internal/refresh/research.go` (4), and `internal/refresh/nflverse.go` (2).
- Removed `internal/refresh/write_gate_test.go` after moving `barrierESPNResearch` and `TestConcurrentRefreshFetchesParallelSerializesWrites` into `internal/refresh/refresh_test.go`.
- Updated `docs/concepts/data-refresh.md` and `docs/reference/schema.md` to document that `db.Store` owns the single-writer gate (`writeSem`) and that chunked 250-row `UpsertOdds` batches release the gate between chunks.
- Verified zero remaining `withWriteLock|writeSem` references in `internal/refresh/`, `good-vibes docs lint` returned 0 errors, and `go test -race ./internal/db/... ./internal/refresh/... ./internal/web/... ./internal/eval/...` passed.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

None. This is the final task in the design.

## Files touched

- `docs/concepts/data-refresh.md`
- `docs/reference/schema.md`
- `internal/refresh/nflverse.go`
- `internal/refresh/refresh.go`
- `internal/refresh/refresh_test.go`
- `internal/refresh/research.go`
- `internal/refresh/sources.go`
- `internal/refresh/write_gate_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix changed: docs/reference/schema.md, generate 500ms, mod 0s, lint 5.6s, test 2.6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
