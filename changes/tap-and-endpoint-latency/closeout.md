# Close-out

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
