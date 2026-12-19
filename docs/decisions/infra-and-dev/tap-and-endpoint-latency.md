---
id: adr-tap-and-endpoint-latency
title: Cut tap latency, SQLite write stalls, and blocking prop fetches
type: decision
summary: Remove blocking prop fetches, cut SQLite write stalls and global cache evictions, finish server phase timing, and add instant tap feedback on pick-board partials.
area: infra-and-dev
touched:
    - internal/db
    - internal/progress
    - internal/refresh
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - data-refresh
    - routes
    - slips
closed: "2026-12-19"
---

# Cut tap latency, SQLite write stalls, and blocking prop fetches

## Context

The first three days of end-to-end tap and server telemetry (`2026-12-16` to `2026-12-19`, 1,428 requests, 65
real-device taps) show where phone taps stall and where server work hides:

- **Blocking prop fetches stall taps for ~4 seconds.** Opening a game's props runs an upstream prop sync inline on the
  request path (p50 3.9s, max 4.8s server; 3.7s tap-to-paint). When triggered from a slip's pick board, it returns an
  empty response that triggers a second round trip to reload search results.
- **Background SQLite writes stall foreground reads and fail refreshes.** The 3-day window logged 207 slow SQLite
  transactions (p50 1.6s, p95 9.0s, max 16.1s), 2 slow odds upserts (p50 5.4s, max 6.9s), and 4 failed ESPN refreshes
  (`SQLITE_BUSY` and deadline exceeded during a write burst). Slow transaction logs omit the caller name, so diagnosing
  which write held the lock requires manual correlation. Foreground slip loads hit a 1.3s p95 (`db_ms` p95 1.27s) during
  contention.
- **Pick-board taps wait 305–504ms on mobile.** Browser swap-and-paint is already fast and steady (53–60ms across all
  HTMX taps), so the wait is server time plus mobile round-trip time: pick results run 215ms server p50 (504ms
  tap-to-paint), pick detail runs 176ms server p50 (305ms tap-to-paint), and pick slate runs 127ms server p50. Any odds
  write invalidates the entire in-memory odds cache across all weeks, forcing the next tap to rescan ~10,500 rows
  (147–398ms, 6 slow-query warnings).
- **Several hot partials hide their work in uninstrumented time.** Slip highlights (84ms p50, 80ms `other`), the pick
  dock (63ms p50, 63ms `other`), and game props (3.9s p50, 3.9s `other`) do not record their DB or upstream phase
  timings.
- **Cold starts still cause occasional 503s.** 41 cold starts (max mean 12.1s) coincided with 3 `503` timeouts (~53–56s)
  and 4 `429`s during burst wake-ups on the single Cloud Run instance.

## Goals and non-goals

**Why now:** Mobile tap telemetry just went live, and the first real-world window exposed concrete multi-second stalls
and lock contention that hurt every member picking legs on game days.

**Goals:**

- Opening game props returns immediately with cached data and updates asynchronously when fresh props arrive,
  eliminating the ~4s blocking request on tap.
- Heavy background SQLite writes no longer stall foreground reads for seconds or trigger `SQLITE_BUSY` / deadline
  failures during refresh bursts; every slow transaction warning names its operation.
- Odds writes only invalidate the affected week in the in-memory odds cache, cutting avoidable ~10k-row rescans on
  pick-board taps.
- Highlights, pick dock, and game props report full server phase timings (`db_ms`, `board_ms`, `render_ms`, upstream
  time) so `other` stays near zero.
- Pick-board HTMX taps (search results, detail, and on-demand props) show immediate visual feedback on press with
  stable-height loading states so mobile RTT + server time feels responsive.

**Non-goals:**

- Keeping a warm Cloud Run instance (`min-instances > 0`) or adding external caches (Redis/Memorystore); stay inside the
  single-instance free tier.
- Rewriting the pick board into a client-side SPA or duplicating odds/analyzer logic in browser JavaScript.
- Changing analyzer grading rules, odds API credit floors, or pre-fill schedules.

## Decision

Move on-demand prop refreshes off the request path, serialize and chunk background SQLite writes with caller labels,
scope odds cache invalidation by week, finish server phase timing on the remaining partials, and add immediate HTMX tap
feedback.

### Before

```mermaid
flowchart LR
  TAP["Phone tap"] --> PROPS["Game props handler"]
  PROPS -->|"blocks ~4s"| API["Upstream prop API"]
  PROPS -->|"empty + re-trigger"| RESULTS["Pick results (2nd round trip)"]

  BG["Concurrent background refreshes"] -->|"long unlabelled tx"| DB[("SQLite single writer")]
  DB -->|"SQLITE_BUSY / stalls"| READS["Slip & pick-board reads"]
  DB -->|"global flush on any write"| CACHE["In-memory odds cache"]
```

### After

```mermaid
flowchart LR
  TAP["Phone tap<br/>(instant press + shimmer)"] --> PROPS["Game props handler"]
  PROPS -->|"serve cached immediately"| UI["Props view / board"]
  PROPS -.->|"async refresh"| SYNC["Background prop sync"]
  SYNC -.->|"SSE / board-updated"| UI

  BG["Background refreshes"] -->|"serialized, chunked,<br/>labelled tx"| DB[("SQLite single writer")]
  DB -->|"week-scoped invalidation"| CACHE["In-memory odds cache"]
  CACHE --> READS["Slip & pick-board reads<br/>(full phase timing)"]
```

**Why this way over alternatives:**

- **Async props + cached response** beats keeping a synchronous fetch because an external API call will always take
  multiple seconds on mobile; serving cached state plus a loading indicator and updating via the existing SSE/trigger
  path keeps taps instant without adding a polling loop.
- **Chunked, serialized background writes** beat switching databases or adding a separate worker process because SQLite
  on a single Cloud Run instance is an explicit free-tier invariant, and short write transactions eliminate writer-lock
  queues without new infrastructure.
- **Week-scoped cache invalidation + HTMX loading states** beat moving pick-board filtering into client-side JS because
  browser paint is already ~55ms and server-rendered HTML keeps deterministic Go rules in one place; trimming server DB
  work and masking network RTT with instant tap feedback gets most of the UX gain at a fraction of the complexity.

**Complexity and risk:**

- **Complexity (`medium`):** Coordinates changes across storage transactions, background refresh scheduling, in-memory
  cache invalidation, web handler instrumentation, and HTMX loading states, requiring the worker to hold concurrency and
  free-tier single-instance invariants across packages.
- **Risk (`medium`):** Touches SQLite write paths, odds cache invalidation, and pick-board HTMX/SSE interactions where
  unit and race tests verify storage and handler contracts well, while real-device tap responsiveness and production
  refresh bursts still rely on post-deploy telemetry to confirm.

## Overview

### Before

```mermaid
flowchart LR
  TAP["Phone tap"] --> PROPS["GET /games/{id}/props"]
  PROPS -->|"blocks ~4s"| API["Upstream prop API"]
  PROPS -->|"empty + Hx-Trigger"| RESULTS["Pick results (2nd round trip)"]

  BG["Concurrent background refreshes"] -->|"long unlabelled tx +<br/>1 giant odds upsert"| DB[("SQLite single writer")]
  DB -->|"SQLITE_BUSY / stalls"| READS["Slip & pick-board reads"]
  DB -->|"global flush on any write"| CACHE["In-memory odds cache"]
```

### After

```mermaid
flowchart LR
  TAP["Phone tap<br/>(press feedback + shimmer)"] --> PROPS["GET /games/{id}/props"]
  PROPS -->|"cached props or<br/>inline Loading props..."| UI["Props view / pick board"]
  PROPS -.->|"KickGameProps (singleflight)"| SYNC["Background prop sync"]
  SYNC -.->|"publishWeek -> SSE board-updated"| UI

  BG["Concurrent background refreshes<br/>(parallel HTTP fetch)"] -->|"writeSem (cap 1)<br/>250-row TxNamed batches"| DB[("SQLite single writer<br/>op, wait_ms, exec_ms")]
  DB -->|"week-scoped invalidation<br/>(globalEpoch, weekVer)"| CACHE["In-memory odds cache"]
  CACHE --> READS["Slip & pick-board reads<br/>(full PhaseTimings)"]
```

## Consequences

- **Easier:** Diagnosing SQLite lock contention. Slow transaction logs now name `op` and split `wait_ms` (`BeginTx`) from `exec_ms` (`fn` + `Commit`).
- **Easier:** Reading server timings on `highlights`, `pickDock`, and `games.props`. All three now report `db_ms`, `board_ms`, and `render_ms` instead of unattributed `other` time.
- **Easier:** Picking legs on mobile. On-demand prop taps return immediately without forcing a second round trip, and HTMX controls show immediate press and stable-height loading states.
- **Easier:** Keeping unaffected weeks warm in `oddsCache` during odds writes while `(globalEpoch, weekVer)` tokens block stale read repopulation.
- **Harder:** Reasoning about partial visibility during chunked 250-row odds writes. Background odds writers commit batches outside an outer transaction so chunks stay short, advancing `sync_state` only after every batch succeeds.
- **Harder:** Ensuring new odds-mutating queries invalidate `oddsCache` cleanly. Global mutations must remember to call `markOddsAllDirty()`.
- **Harder:** Recovering when a user's SSE stream drops mid-load. An async prop fetch cannot push `board-updated` to a disconnected client until reconnect or a manual reload.
- **Revisit:** Cold-start `503` timeouts and `429`s on wake-up bursts if post-deploy telemetry shows them continuing to hurt game-day traffic.
- **Revisit:** Narrower per-game caching or query tuning if single-week `OddsForWeek` rescans still slow pick-board taps after week-scoped invalidation.

## Alternatives considered

- **Keep synchronous prop fetches:** Rejected because external API calls always take multiple seconds on mobile. Serving cached state with an inline loading indicator and updating over SSE keeps taps fast without polling.
- **Poll for prop completion:** Rejected because the app already has `publishWeek` and SSE `board-updated`. Polling adds redundant requests and keeps the single Cloud Run instance active.
- **Raise Cloud Run `min-instances` or add Redis/Memorystore:** Rejected to stay inside the single-instance free-tier guardrail.
- **Move pick-board filtering into client-side JS:** Rejected because browser paint is already ~55ms and server-rendered HTML keeps deterministic Go rules in one place.
- **Switch databases or add a separate worker process:** Rejected because single-instance SQLite is an explicit invariant. Chunked, serialized background writes fix writer-lock queues without new infrastructure.

## Implementation notes

- Background odds writers (`commitWeekLinesEnrich`, `writeOdds`, and `writeOddsProps`) had to call `UpsertOdds` outside outer transactions under `withWriteLock` so 250-row chunking actually executes in production; inside an outer transaction, `UpsertOdds` stays atomic as one batch. Each writer updates `sync_state` in a follow-up transaction only after every batch succeeds.
- `KickGameProps` hit a deduplication race under rapid concurrent calls and needed an `inFlightProps` (`sync.Map`) guard plus a `bool` return from `kickAsync` so duplicate taps coalesce into one goroutine and one `publishWeek`.
- `syncNFLverse` also runs `BackfillCanonicalPlayers` (`canonical_backfill`), so that write transaction was gated behind `withWriteLock` along with the other background refresh writes.
- `pickPageData` previously wrapped `pickDockData` with an outer `dockStart` timer; that wrapper was removed when `pickDockData` was instrumented directly to prevent double-counting `db_ms`.
- `UpsertOdds` falls back to `markOddsAllDirty()` when a batch matches no game rows; `SaveManualPlayerMatch` and `PruneSettledWeeks` also invalidate all weeks.
- Unit and `-race` tests verify the contracts, but real-device tap latency and production refresh bursts still rely on post-deploy telemetry to confirm the full impact.

## Follow-ups

- Compare post-deploy game-day telemetry against the `2026-12-16` to `2026-12-19` baseline to verify elimination of ~4s blocking prop taps, `SQLITE_BUSY` refresh errors, and unattributed `other` time on `highlights`, `pickDock`, and `games.props`.
- Investigate single-instance cold-start burst `503`s (~53–56s) and `429`s (41 cold starts in the initial 3-day window) as a separate change focused on startup cost or wake-up handling.
- Clean up the 20 pre-existing `good-vibes docs lint` warnings in a dedicated docs pass if desired.
