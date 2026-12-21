---
slug: store-sqlite-write-gate
run: 20261221-203500-store-sqlite-write-gate
outcome: done
generated: 2026-12-21T20:43:37Z
---

# Run summary: store-sqlite-write-gate

## Outcome

- Status: done
- Branch: store-sqlite-write-gate
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 2
- Checkpoints: 3
- Duration: 7m13s
- Cost: $—
- Fresh input tokens: 433773
- Cache read tokens: 3106490
- Cache write tokens: 0
- Output tokens: 47627

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-neon-medium | 1840798 | $— |
| gemini-helium-medium | 1747092 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 3m39s | 51% |
| Gate checks | 31s | 7% |
| Review | 1m52s | 26% |
| Other | 1m11s | 16% |

## Phases

### Phase 1: Add the write gate to `db.Store`

Tasks:

- [x] Add `writeSem chan struct{}` (cap 1) to `db.Store` in `internal/db/store.go` (initialized in `NewStore` and shared in `WithLogger` and `TxNamed`), gate `TxNamed` before `BeginTx` (recording semaphore wait in `wait_ms` and releasing after rollback/commit), route non-tx `s.conn()` writes through a `gatedDB` `queryer` wrapper (`ExecContext`), gate `UpsertPickEmPick` in `internal/db/pickem.go` with `withWriteLock`, and add `internal/db/write_gate_test.go` covering context timeout/cancellation, re-entrancy (`s.tx != nil`), `WithLogger` sharing, non-tx write serialization, and chunked `UpsertOdds` interleaving.

Phase totals: 1 checkpoints, 1m28s, $—, 553975 input / 9970 output / 487471 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `writeSem chan struct{}` (cap 1) to `db.Store` in `internal/db/store.go`…

- Added `writeSem chan struct{}` (cap 1) to `db.Store` in `internal/db/store.go`, initialized in `NewStore` and shared across `WithLogger` and `TxNamed` shallow copies.
- Added `acquireWrite` (re-entrant when `s.tx != nil`, nil-safe, fast-fail on `ctx.Err()`) and `withWriteLock` helpers on `db.Store`.
- Gated `Store.TxNamed` before `BeginTx`, recording semaphore wait inside `wait_ms` and registering `defer release()` before `defer tx.Rollback()` so rollback completes before releasing the gate.
- Routed non-transactional `s.conn()` writes through a `gatedDB` `queryer` wrapper (`ExecContext` gated; `PrepareContext`, `QueryContext`, and `QueryRowContext` delegate directly) and wrapped `UpsertPickEmPick` (`INSERT ... RETURNING`) in `internal/db/pickem.go` with `s.withWriteLock`.
- Added `internal/db/write_gate_test.go` covering context timeout/cancellation, re-entrancy inside `TxNamed`, `WithLogger` gate sharing, non-tx write serialization, and chunked `UpsertOdds` interleaving.

### Phase 2: Remove the manual write gate from `internal/refresh` and update docs

Tasks:

- [x] Delete `Service.writeSem` and `Service.withWriteLock` from `internal/refresh/refresh.go`, unwrap the 10 manual `withWriteLock` closures in `internal/refresh/sources.go`, `internal/refresh/research.go`, and `internal/refresh/nflverse.go`, remove `internal/refresh/write_gate_test.go` while retaining `TestConcurrentRefreshFetchesParallelSerializesWrites` in `internal/refresh/refresh_test.go`, and update `docs/concepts/data-refresh.md` and `docs/reference/schema.md` to document that `db.Store` owns the single-writer gate.

Phase totals: 2 checkpoints, 5m14s, $—, 2829598 input / 34175 output / 2499497 cache read / 0 cache write tokens

Checkpoints: task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Delete `Service.writeSem` and `Service.withWriteLock` from…

- Deleted `Service.writeSem`, its initialization in `New`, and `Service.withWriteLock` from `internal/refresh/refresh.go`.
- Unwrapped all 10 manual `s.withWriteLock` closures in `internal/refresh/sources.go` (4), `internal/refresh/research.go` (4), and `internal/refresh/nflverse.go` (2).
- Removed `internal/refresh/write_gate_test.go` after moving `barrierESPNResearch` and `TestConcurrentRefreshFetchesParallelSerializesWrites` into `internal/refresh/refresh_test.go`.
- Updated `docs/concepts/data-refresh.md` and `docs/reference/schema.md` to document that `db.Store` owns the single-writer gate (`writeSem`) and that chunked 250-row `UpsertOdds` batches release the gate between chunks.
- Verified zero remaining `withWriteLock|writeSem` references in `internal/refresh/`, `good-vibes docs lint` returned 0 errors, and `go test -race ./internal/db/... ./internal/refresh/... ./internal/web/... ./internal/eval/...` passed.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
