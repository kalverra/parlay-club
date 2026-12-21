---
slug: store-sqlite-write-gate
status: implementing
created: "2026-12-21"
area: odds-and-refresh
complexity: medium
risk: medium
---

# Absorb the SQLite write gate into db.Store

## Context

The app runs on one SQLite database with a single writer connection. Today, the single-writer semaphore lives in the
background refresh service, not in the storage layer. That split creates three problems:

- **Other writers bypass the gate.** Interactive web requests (saving legs, slips, votes, and picks) and background
  evaluation cache writes hit SQLite directly instead of queueing on the same fair, context-cancellable gate as
  background refresh.
- **Bulk odds writes hold the refresh lock across every chunk.** Even though bulk odds writes commit in 250-row chunks,
  the refresh service wraps the whole bulk write in its outer lock, blocking other waiting refresh writers until every
  chunk finishes.
- **Every refresh write path must remember to acquire the lock.** Ten separate call sites in the refresh package wrap
  their writes by hand, so any new background writer can silently skip serialization.

## Goals and non-goals

**Why now:** The write gate already proved its value in background refresh, and moving it down one layer removes ten
manual wrappers while extending fair serialization to every writer in the app.

**Goals:**

- Every database writer across background refresh, interactive web requests, and evaluation caching serializes through
  one context-cancellable gate owned by the storage layer.
- Bulk odds writes release the gate between 250-row chunks so interactive web writes and short background writes can
  interleave without waiting for an entire slate or prop batch.
- Nested writes inside an active transaction never deadlock, and slow-transaction logs still separate lock wait time
  from execution time.
- The background refresh package holds no write semaphore or manual write-lock wrappers of its own.

**Non-goals:**

- Changing the single-instance SQLite WAL topology, read-pool sizing, or connection limits.
- Adding priority scheduling or preempting an in-flight transaction; FIFO fairness between commits is enough.
- Changing refresh cadences, odds credit floors, or bulk chunk sizes.

## Decision

Move the single-writer semaphore into the storage layer so every transaction and single-statement write automatically
serializes in FIFO order with context cancellation, while chunked bulk odds writes yield the gate between commits.

### Before

```mermaid
flowchart LR
  REFRESH["Background refresh<br/>(10 manual write-lock wrappers)"]
  RSEM["Refresh write gate"]
  REFRESH -->|"holds lock across<br/>all odds chunks"| RSEM
  RSEM --> STORE["Storage layer"]
  WEB["Interactive web writes"] -->|"bypasses gate"| STORE
  EVAL["Eval cache writes"] -->|"bypasses gate"| STORE
  STORE --> DB[("SQLite single writer")]
```

### After

```mermaid
flowchart LR
  REFRESH["Background refresh<br/>(no manual lock wrappers)"] --> STORE["Storage layer"]
  WEB["Interactive web writes"] --> STORE
  EVAL["Eval cache writes"] --> STORE
  STORE -->|"per-tx & per-chunk<br/>context-cancellable gate"| SSEM["Store write gate"]
  SSEM --> DB[("SQLite single writer")]
```

**Why this way over alternatives:**

- **Owning the gate in the storage layer** beats sharing a lock object across refresh, web, and eval because callers
  cannot forget to acquire it, nested transactions stay re-entrant in one place, and chunked bulk writes release the
  gate naturally between commits.
- **An explicit storage-layer semaphore** beats relying only on the database driver's single-connection pool and busy
  timeout because canceled or timed-out requests fail fast before touching the driver, and lock wait time stays
  explicitly measurable in slow-transaction telemetry.

**Complexity and risk:**

- **Complexity (`medium`):** Coordinating re-entrancy for nested transactions, gating single-statement writes alongside
  multi-statement transactions, preserving lock-wait telemetry, and unwrapping ten refresh call sites spans the storage
  and refresh packages with concurrency invariants that require careful reasoning.
- **Risk (`medium`):** The gate sits on every database write in the app, so a deadlock or leaked slot would stall all
  writers, though race-detector concurrency tests and existing integration tests exercise the critical paths directly.
