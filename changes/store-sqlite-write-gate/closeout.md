# Close-out

## Overview

`db.Store` now owns the single-writer SQLite semaphore across transactions, non-transactional `ExecContext` writes, and `UpsertPickEmPick`. All ten manual write-lock wrappers in `internal/refresh` are gone.

### Before

```mermaid
flowchart LR
  REFRESH["Background refresh<br/>(10 manual write-lock wrappers)"]
  RSEM["Refresh write gate"]
  REFRESH -->|"holds lock across<br/>all odds chunks"| RSEM
  RSEM --> STORE["db.Store"]
  WEB["Interactive web writes"] -->|"bypasses gate"| STORE
  EVAL["Eval cache writes"] -->|"bypasses gate"| STORE
  STORE --> DB[("SQLite single writer")]
```

### After

```mermaid
flowchart LR
  REFRESH["Background refresh<br/>(no manual lock wrappers)"] --> STORE["db.Store"]
  WEB["Interactive web writes"] --> STORE
  EVAL["Eval cache writes"] --> STORE
  STORE -->|"per-tx & per-chunk<br/>FIFO, ctx-cancellable gate"| SSEM["Store write gate"]
  SSEM --> DB[("SQLite single writer")]
```

## Consequences

- **Easier:** New writers in refresh, web, and eval inherit fair, context-cancellable FIFO serialization automatically without manual lock wrappers.
- **Easier:** Interactive web writes and short background writes can interleave between 250-row `UpsertOdds` commits instead of waiting for an entire slate or prop batch.
- **Harder:** Any new non-transactional write executed through `QueryRowContext` or `QueryContext` (such as `INSERT ... RETURNING`) bypasses `gatedDB.ExecContext` and must acquire the store write lock explicitly.
- **Harder:** New shallow-copy helpers on `db.Store` must forward the shared `writeSem` channel, or that copy silently bypasses serialization.
- **Revisit:** If background bulk writes ever cause unacceptable tail latency for interactive requests under FIFO queueing, consider separate priority lanes rather than a single queue.

## Alternatives considered

- **Share a lock object across `refresh`, `web`, and `eval`:** Rejected because callers could still forget to acquire it, re-entrancy would not live in one place, and callers would still hold the lock across chunked bulk odds writes.
- **Rely only on `database/sql` `SetMaxOpenConns(1)` and `busy_timeout`:** Rejected because canceled or timed-out contexts would not fail fast before touching the driver, and semaphore wait time could not be measured explicitly in slow-transaction telemetry.

## Implementation notes

- `gatedDB` only wraps `ExecContext` (reads cannot hold the write gate across open `*sql.Rows` or `*sql.Row`). `UpsertPickEmPick` (`INSERT ... RETURNING`) is wrapped explicitly with `withWriteLock`, and any future SQLite write using `QueryRowContext` or `QueryContext` needs the same treatment.
- Defer order in `TxNamed` is load-bearing: `defer release()` is registered before `defer tx.Rollback()` so LIFO rollback finishes before the next waiter takes the gate.
- Multi-step refresh writes (`set_game_odds_events`, chunked `UpsertOdds`, and `RecordSync`) can now interleave with other writers between transactions. That is safe because each step is its own transaction, `RecordSync` runs only after all chunks succeed, and per-source singleflight prevents concurrent writes for the same source.
- Final review added a direct gate-timeout test for non-transactional `UpsertPickEmPick`, updated stale comments referencing the removed refresh lock, and trimmed unexported implementation details from `docs/reference/schema.md`.

## Follow-ups

None.
