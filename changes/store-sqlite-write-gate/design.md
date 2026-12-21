# Design: Absorb the SQLite write gate into db.Store

## Key decisions

- **Approach:** Move the capacity-1 buffered-channel semaphore (`writeSem chan struct{}`) from `refresh.Service` into
  `db.Store` (`internal/db/store.go`). Acquire it in `Store.TxNamed` before `BeginTx`, and automatically on
  non-transactional writes through a `gatedDB` `queryer` wrapper returned by `Store.conn()` (plus explicit gating on
  `UpsertPickEmPick`'s `INSERT ... RETURNING`). Keep nested calls inside an active transaction (`s.tx != nil`)
  re-entrant, let chunked `UpsertOdds` acquire and release per 250-row batch, and delete `Service.writeSem`,
  `Service.withWriteLock`, and all 10 manual closures in `internal/refresh/`. Ruled out: passing a shared lock across
  packages (callers can still bypass it) and relying only on `database/sql` `SetMaxOpenConns(1)` + `busy_timeout` (loses
  deterministic fast-fail on already-canceled contexts and explicit semaphore wait control).
- **Touches:** `internal/db/store.go`, `internal/db/pickem.go`, `internal/db/write_gate_test.go` (moved from
  `internal/refresh/`), `internal/refresh/refresh.go`, `internal/refresh/sources.go`, `internal/refresh/research.go`,
  `internal/refresh/nflverse.go`, `internal/refresh/refresh_test.go`, `docs/concepts/data-refresh.md`, and
  `docs/reference/schema.md`. Must not change: SQLite WAL mode and the 4-connection `query_only=ON` read pool, `TxNamed`
  slow-transaction log fields (`op`, `duration_ms`, `wait_ms`, `exec_ms`), `UpsertOdds` 250-row chunk size and
  week-scoped cache invalidation, or parallel upstream HTTP fetches in `refresh`.
- **Done when:** All SQLite writers across `refresh`, `web`, and `eval` serialize through `db.Store.writeSem` with
  context cancellation; nested calls inside `TxNamed` never deadlock; an interactive write can interleave between
  250-row `UpsertOdds` chunks; `TxNamed` still logs lock wait in `wait_ms` and work+commit in `exec_ms`; and
  `internal/refresh/` contains no `writeSem` or `withWriteLock` references.

## Context

`internal/db/db.go` opens the SQLite writer handle with `journal_mode(WAL)`, `busy_timeout(5000)`, `foreign_keys(1)`,
`synchronous(NORMAL)`, and `SetMaxOpenConns(1)`. For file-backed databases, `db.NewStore` (`internal/db/store.go`) opens
a separate 4-connection `query_only=ON` read pool (`s.readDB`) used by `s.readConn()`, while writes and transactions use
`s.db` via `s.conn()` and `s.TxNamed`.

Today, `internal/refresh/refresh.go` owns `Service.writeSem` (`make(chan struct{}, 1)`) and `Service.withWriteLock`,
called from 10 closures across `internal/refresh/sources.go` (4), `internal/refresh/research.go` (4), and
`internal/refresh/nflverse.go` (2). Three of those closures (`commitWeekLinesEnrich`, `writeOdds`, and `writeOddsProps`)
wrap `s.store.UpsertOdds(ctx, ...)` alongside follow-up `RecordSync` transactions, holding `Service.writeSem` across all
250-row chunks. Meanwhile, `internal/web` and `internal/eval` write directly to `db.Store` via `TxNamed` and ~50
non-transactional `s.conn().ExecContext` methods (plus `UpsertPickEmPick`, which writes via `s.conn().QueryRowContext`
with `INSERT ... RETURNING`).

### Before

```mermaid
flowchart TD
  subgraph Refresh["internal/refresh"]
    R1["sources.go (4x)<br/>research.go (4x)<br/>nflverse.go (2x)"]
    RLOCK["Service.withWriteLock<br/>(writeSem cap 1)"]
    R1 --> RLOCK
  end
  WEB["internal/web writers"] --> STORE
  EVAL["internal/eval writers"] --> STORE
  RLOCK -->|"held across all UpsertOdds chunks"| STORE["db.Store<br/>TxNamed / s.conn().ExecContext"]
  STORE --> WDB[("s.db<br/>MaxOpenConns=1")]
  READS["All readers"] --> RDB[("s.readDB<br/>4-conn query_only=ON")]
```

## Approach

### 1. `Store.writeSem` ownership and sharing

Add `writeSem chan struct{}` to `db.Store` in `internal/db/store.go`:

- Initialize `writeSem: make(chan struct{}, 1)` in `NewStore`.
- Preserve `writeSem: s.writeSem` in `WithLogger` and in the `txStore` created by `TxNamed` so every shallow copy shares
  the exact same gate (matching how `oddsCache` is shared today).
- Add two unexported helpers on `Store`:
  - `acquireWrite(ctx context.Context) (func(), error)` — acquires one slot on `s.writeSem` and returns an idempotent or
    single-use release function (`func() { <-s.writeSem }`).
  - `withWriteLock(ctx context.Context, fn func() error) error` — convenience wrapper calling `acquireWrite`, deferring
    release, and running `fn()`.

### 2. Re-entrancy and context cancellation

```go
func (s *Store) acquireWrite(ctx context.Context) (func(), error) {
	if s.tx != nil || s.writeSem == nil {
		return func() {}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case s.writeSem <- struct{}{}:
		return func() { <-s.writeSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
```

- **Re-entrancy (`s.tx != nil`):** When code is already inside `TxNamed`, the outer call holds `s.writeSem` until the
  transaction commits or rolls back. Returning a no-op release when `s.tx != nil` ensures nested `TxNamed`, nested
  `UpsertOdds`, and `tx.conn().ExecContext` calls never attempt to re-acquire `s.writeSem` and deadlock.
- **Fast-fail on canceled context:** Checking `ctx.Err()` before `select` avoids Go's pseudo-random `select` choice when
  both `s.writeSem` and `ctx.Done()` are ready.
- **Zero-value safety (`s.writeSem == nil`):** Guards any struct literal in tests without panicking.

### 3. `TxNamed` integration and `wait_ms` vs `exec_ms` telemetry

In `Store.TxNamed(ctx, op, fn)`:

1. Short-circuit immediately when `s.tx != nil` (`return fn(s)`).

2. Start `waitStart := time.Now()` **before** calling `s.acquireWrite(ctx)`.

3. Acquire the gate:

   ```go
   release, err := s.acquireWrite(ctx)
   if err != nil {
       return fmt.Errorf("begin transaction: %w", err)
   }
   defer release()
   ```

4. Call `tx, err := s.db.BeginTx(ctx, nil)` and record `waitElapsed := time.Since(waitStart)`. Including both semaphore
   wait and `BeginTx` in `waitElapsed` preserves existing slow-transaction telemetry (`TestTxNamedLogsSlowWaitAndExec`
   expects a blocked waiter to report its wait in `wait_ms` and `duration_ms == wait_ms + exec_ms`).

5. Register `defer func() { _ = tx.Rollback() }()` **after** `defer release()`. Because Go runs defers LIFO, any error
   or panic rolls back `tx` on SQLite *before* releasing `s.writeSem` to the next waiter.

6. Measure `execStart := time.Now()`, run `fn(txStore)` and `tx.Commit()`, compute
   `execElapsed := time.Since(execStart)`, apply `txStore.txOddsInv` to `s.oddsCache`, and emit the `slow sqlite tx`
   warning when `waitElapsed+execElapsed >= slowQueryThreshold`.

### 4. Non-transactional writes via `gatedDB` + `UpsertPickEmPick`

Every non-transactional write in `internal/db/` calls `s.conn().ExecContext(...)` across ~20 files, except
`UpsertPickEmPick` in `internal/db/pickem.go`, which uses `INSERT ... ON CONFLICT ... DO UPDATE ... RETURNING` through
`s.conn().QueryRowContext(...)`.

- Keep `Store.conn()` returning `s.tx` directly when `s.tx != nil`.
- When `s.tx == nil`, return a lightweight `gatedDB{store: s}` implementing `queryer`:
  - `ExecContext(ctx, query, args...)` acquires `s.writeSem` via `s.acquireWrite(ctx)`, defers release, and delegates to
    `s.db.ExecContext(ctx, query, args...)`.
  - `QueryContext`, `QueryRowContext`, and `PrepareContext` delegate directly to `s.db` (reads cannot hold `writeSem`
    across open `*sql.Rows`/`*sql.Row`, and all `PrepareContext` calls already live inside `TxNamed`).
- In `internal/db/pickem.go`, wrap `UpsertPickEmPick`'s `scanPickEmPick(s.conn().QueryRowContext(...))` in
  `s.withWriteLock(ctx, func() error { ... })` so the `INSERT ... RETURNING` write also serializes on `s.writeSem` and
  releases it as soon as `Scan` finishes.

This gates every current and future `s.conn().ExecContext` write in `internal/db/` without touching ~50 call sites.

### 5. Per-chunk lock release in `UpsertOdds`

`Store.UpsertOdds` already branches on `s.tx != nil`:

- Inside an existing transaction (`s.tx != nil`), it runs one atomic `upsertOddsBatch` without re-acquiring `writeSem`.
- Outside a transaction (`s.tx == nil`), it loops in slices of `upsertOddsBatchSize` (250 rows), calling
  `s.upsertOddsBatch` -> `s.TxNamed(ctx, "upsert_odds", ...)`.

Once `internal/refresh/` drops its outer `withWriteLock` wrappers around `commitWeekLinesEnrich`, `writeOdds`, and
`writeOddsProps`, each 250-row chunk acquires `Store.writeSem`, commits, invalidates affected week cache entries, and
releases `Store.writeSem` before the next chunk begins. Any waiting interactive web write (`AddLeg`, `CreateSlip`,
`UpsertPickEmPick`) or short background write acquires `Store.writeSem` in FIFO order between chunks.

### After

```mermaid
flowchart TD
  REFRESH["internal/refresh<br/>(no writeSem / withWriteLock)"] --> STORE
  WEB["internal/web writers"] --> STORE
  EVAL["internal/eval writers"] --> STORE

  subgraph Store["db.Store (internal/db/store.go)"]
    STORE["Write entry points"] --> TX["TxNamed / Tx<br/>(and UpsertOdds 250-row chunks)"]
    STORE --> EXEC["s.conn() -> gatedDB.ExecContext<br/>(+ UpsertPickEmPick withWriteLock)"]
    TX -->|"s.tx == nil"| SEM["Store.writeSem (cap 1)<br/>FIFO, ctx-cancellable"]
    EXEC -->|"s.tx == nil"| SEM
    TX -.->|"s.tx != nil (re-entrant)"| SQLTX["s.tx"]
    EXEC -.->|"s.tx != nil (re-entrant)"| SQLTX
  end

  SEM --> WDB[("s.db<br/>MaxOpenConns=1")]
  READS["All readers (s.readConn)"] --> RDB[("s.readDB<br/>4-conn query_only=ON")]
```

### Chunked `UpsertOdds` interleaving with an interactive web write

```mermaid
sequenceDiagram
  participant BG as Background refresh (UpsertOdds 600 rows)
  participant SEM as Store.writeSem (cap 1)
  participant WEB as Interactive web write (AddLeg)
  participant DB as SQLite writer (s.db)

  BG->>SEM: acquireWrite (chunk 1: rows 0..249)
  SEM-->>BG: granted
  BG->>DB: BeginTx + upsert 250 rows + Commit
  WEB->>SEM: acquireWrite (queued FIFO)
  BG->>SEM: release (chunk 1 done)
  SEM-->>WEB: granted
  BG->>SEM: acquireWrite (chunk 2: rows 250..499, queued)
  WEB->>DB: ExecContext (INSERT leg)
  WEB->>SEM: release
  SEM-->>BG: granted
  BG->>DB: BeginTx + upsert 250 rows + Commit
  BG->>SEM: release
```

### 6. Removing the `refresh` write gate and moving tests

- Delete `writeSem` and `withWriteLock` from `internal/refresh/refresh.go`.
- Remove the 10 `s.withWriteLock(ctx, func() error { ... })` closures in:
  - `internal/refresh/sources.go` (`syncScoreboard`, `syncWeather`, `commitWeekLinesEnrich`, `writeOdds`)
  - `internal/refresh/research.go` (`syncRoster`, `syncSummary`, `syncGameLog`, `writeOddsProps`)
  - `internal/refresh/nflverse.go` (`syncNFLverse` main tx and `BackfillCanonicalPlayers`)
- Move `internal/refresh/write_gate_test.go` to `internal/db/write_gate_test.go`, adapting the unit tests to `db.Store`
  and adding coverage for re-entrancy, `WithLogger` sharing, non-tx writes, and `UpsertOdds` chunk interleaving.
- Preserve `TestConcurrentRefreshFetchesParallelSerializesWrites` (and its `barrierESPNResearch` helper) in
  `internal/refresh/refresh_test.go` so parallel HTTP fetch overlap + concurrent refresh write serialization remains
  verified end-to-end.
- Update `docs/concepts/data-refresh.md` and `docs/reference/schema.md` so they describe the `db.Store`-owned write gate
  instead of a refresh-only background write lock.

## Verification

- **Gate context semantics (`internal/db/write_gate_test.go`):**
  - Holding `Store.writeSem` via an in-flight `TxNamed` causes a second writer (`TxNamed` and non-tx `ExecContext`) with
    a short timeout to return `context.DeadlineExceeded` without executing its callback; once released, the gate accepts
    new writers.
  - An already-canceled context fails fast with `context.Canceled` without acquiring `writeSem` or running the callback.
- **Re-entrancy and shared copies (`internal/db/write_gate_test.go`):**
  - Nested `tx.TxNamed`, `tx.UpsertOdds`, `tx.RecordSync` (`ExecContext`), and `tx.UpsertPickEmPick` inside an outer
    `store.TxNamed` all succeed without deadlocking.
  - A `store.WithLogger(logger)` copy shares the same `writeSem` as the parent `store` (a write held on one blocks a
    write on the other).
- **Per-chunk interleaving (`internal/db/write_gate_test.go`):**
  - An interactive writer (`RecordSync` / `TxNamed`) submitted while a multi-chunk `UpsertOdds` (>500 rows) is running
    completes cleanly with zero `SQLITE_BUSY` errors and without waiting for an outer lock across all chunks.
- **Telemetry preservation (`internal/db/db_test.go`):**
  - `TestTxNamedLogsSlowWaitAndExec` continues to pass: `wait_ms` reflects semaphore + `BeginTx` wait, `exec_ms`
    reflects tx body + `Commit`, and `duration_ms ≈ wait_ms + exec_ms`.
- **Refresh concurrency (`internal/refresh/refresh_test.go`):**
  - `TestConcurrentRefreshFetchesParallelSerializesWrites` proves roster and summary HTTP fetches still overlap before
    either writes, while concurrent roster, summary, gamelog, and prop writers + concurrent readers finish with zero
    errors.
  - `rg -n "withWriteLock|writeSem" internal/refresh/` returns no matches.
- **Standard checks:**
  `go test -race ./internal/db/... ./internal/refresh/... ./internal/web/... ./internal/eval/... && golangci-lint run`.

## Risks

- **Deadlock on nested writes:** If `s.tx != nil` is bypassed or a helper calls `s.acquireWrite` on the outer `Store`
  while inside `TxNamed`, the goroutine will deadlock. Caught immediately by `-race` tests exercising nested `TxNamed`,
  `UpsertOdds`, `ExecContext`, and `UpsertPickEmPick`.
- **Lock released before rollback:** If `defer release()` ran before `defer tx.Rollback()`, the next writer could hit
  the 1-connection pool while rollback is still in flight. Prevented by registering `defer release()` before
  `defer tx.Rollback()` (LIFO order).
- **Forgetting `writeSem` in `WithLogger`:** A shallow copy missing `writeSem: s.writeSem` would silently disable the
  gate on the logger-wrapped store (which is the store used in production). Prevented by an explicit unit test asserting
  mutual exclusion across `store` and `store.WithLogger(...)`.
- **Interleaving between multi-step refresh writes:** `writeOdds`, `writeOddsProps`, and `commitWeekLinesEnrich` run
  `set_game_odds_events`, chunked `UpsertOdds`, and `RecordSync` as separate transactions. Previously `Service.writeSem`
  prevented other refresh writers from interleaving between those steps. Allowing interleaving is safe because each step
  is already its own transaction, `RecordSync` only runs after all `UpsertOdds` chunks succeed, and per-source
  singleflight prevents two workers from writing the same source concurrently.

## TODO

### Phase 1: Add the write gate to `db.Store`

Complexity: medium (requires re-entrant semaphore handling for nested transactions, preserving `TxNamed`
`wait_ms`/`exec_ms` telemetry and LIFO rollback-before-release ordering, and gating non-tx writes including
`INSERT ... RETURNING`)

Risk: medium (touches every SQLite write path in `internal/db`, though race-enabled concurrency and telemetry tests
catch deadlocks, leaks, and timing regressions directly)

- [x] Add `writeSem chan struct{}` (cap 1) to `db.Store` in `internal/db/store.go` (initialized in `NewStore` and shared
      in `WithLogger` and `TxNamed`), gate `TxNamed` before `BeginTx` (recording semaphore wait in `wait_ms` and
      releasing after rollback/commit), route non-tx `s.conn()` writes through a `gatedDB` `queryer` wrapper
      (`ExecContext`), gate `UpsertPickEmPick` in `internal/db/pickem.go` with `withWriteLock`, and add
      `internal/db/write_gate_test.go` covering context timeout/cancellation, re-entrancy (`s.tx != nil`), `WithLogger`
      sharing, non-tx write serialization, and chunked `UpsertOdds` interleaving.

### Phase 2: Remove the manual write gate from `internal/refresh` and update docs

Complexity: low (mechanical removal of `Service.writeSem`, `Service.withWriteLock`, and 10 uniform wrapper closures
across three files, plus moving one test and updating two doc paragraphs)

Risk: low (small blast radius once `db.Store` owns the gate; compiler, race tests, and the retained parallel-fetch
concurrency test verify behavior)

- [x] Delete `Service.writeSem` and `Service.withWriteLock` from `internal/refresh/refresh.go`, unwrap the 10 manual
  `withWriteLock` closures in `internal/refresh/sources.go`, `internal/refresh/research.go`, and
  `internal/refresh/nflverse.go`, remove `internal/refresh/write_gate_test.go` while retaining
  `TestConcurrentRefreshFetchesParallelSerializesWrites` in `internal/refresh/refresh_test.go`, and update
  `docs/concepts/data-refresh.md` and `docs/reference/schema.md` to document that `db.Store` owns the single-writer
  gate.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
