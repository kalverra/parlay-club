# Phase 1: Phase 1: Add the write gate to `db.Store`

## Done

### Task 1: Add `writeSem chan struct{}` (cap 1) to `db.Store` in `internal/db/store.go`…

- Added `writeSem chan struct{}` (cap 1) to `db.Store` in `internal/db/store.go`, initialized in `NewStore` and shared across `WithLogger` and `TxNamed` shallow copies.
- Added `acquireWrite` (re-entrant when `s.tx != nil`, nil-safe, fast-fail on `ctx.Err()`) and `withWriteLock` helpers on `db.Store`.
- Gated `Store.TxNamed` before `BeginTx`, recording semaphore wait inside `wait_ms` and registering `defer release()` before `defer tx.Rollback()` so rollback completes before releasing the gate.
- Routed non-transactional `s.conn()` writes through a `gatedDB` `queryer` wrapper (`ExecContext` gated; `PrepareContext`, `QueryContext`, and `QueryRowContext` delegate directly) and wrapped `UpsertPickEmPick` (`INSERT ... RETURNING`) in `internal/db/pickem.go` with `s.withWriteLock`.
- Added `internal/db/write_gate_test.go` covering context timeout/cancellation, re-entrancy inside `TxNamed`, `WithLogger` gate sharing, non-tx write serialization, and chunked `UpsertOdds` interleaving.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `db.Store` now owns the single-writer gate for all `TxNamed`, non-tx `ExecContext`, and `UpsertPickEmPick` writes, so Phase 2 can remove `Service.writeSem`, `Service.withWriteLock`, and the 10 manual closures in `internal/refresh/`.
- `TestTxNamedLogsSlowWaitAndExec` and all `internal/db` tests passed under `go test -race ./internal/db/...`.

## Files touched

- `internal/db/pickem.go`
- `internal/db/store.go`
- `internal/db/write_gate_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 100ms, generate 900ms, mod 0s, lint changed: internal/db/write_gate_test.go, test 4.7s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
