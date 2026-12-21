## Done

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

None. This is the final task in the design.
