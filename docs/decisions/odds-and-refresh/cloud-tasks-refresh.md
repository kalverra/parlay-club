---
id: adr-cloud-tasks-refresh
title: Run background refreshes via on-demand Cloud Tasks
type: decision
summary: Run background refreshes via on-demand Cloud Tasks
area: odds-and-refresh
touched:
    - .github/workflows
    - AGENTS.md
    - ARCHITECTURE.md
    - cmd/server
    - deploy
    - internal/cloudtasks
    - internal/config
    - internal/db
    - internal/refresh
    - internal/reminders
related:
    - architecture
    - config
    - data-refresh
    - deploy
    - gcp-setup
    - persistence
    - routes
    - schema
closed: "2026-12-23"
---

# Run background refreshes via on-demand Cloud Tasks

## Context

Cloud Run runs the app with request-based CPU allocation, so the container gets CPU only while an HTTP request is active
and is throttled to near-zero between requests. Today, authenticated full-page loads return in 7–14 ms and detach
background refreshes (`Kick` and the one-shot game-day pre-fill) into goroutines.

Over the past 7 days (Dec 16–23, 2026), the service had 95 cold starts (~13–14/day), and 41% of instances (28 of 69)
handled only 1–2 full-page visits before going idle for Cloud Run's ~15-minute scale-down window. Once that quick page
load finishes and startup CPU boost ends, throttled CPU turns normal ESPN, weather, and nflverse syncs into 100 ms CFS
quota stalls. At the same time, every cold start restores SQLite without a local WAL, so Litestream takes a full ~60 MB
L0 snapshot in a separate process and collides with throttled Go writes past SQLite's 5-second busy timeout.

That combination caused **5 `Parlay Club — Refresh failures` alerts in 2 days** (Dec 21–23, including a game-day
pre-fill partial failure) and **58 refresh failure logs in 7 days**—100% of them either `context deadline exceeded` (46)
or `SQLITE_BUSY` (12), with zero upstream API errors. When multiple callers wait on the same failing `singleflight`
source, each caller also logs `refresh failed`, tripling noisy error entries for one failure.

## Goals and non-goals

**Why now:** Nearly every quiet cold-start visit risks partial data loads, stalled Litestream snapshots, and false-alarm
refresh failure alerts on both weekdays and game days.

**Goals:**

- Run background `Kick` and game-day pre-fill work inside an active HTTP request via an on-demand, deduplicated Cloud
  Task in production so Cloud Run allocates full CPU for the 2–10 seconds a sync takes, then scales to zero with
  request-based billing intact.
- Keep local dev and offline sandbox behavior fast and self-contained without requiring a Cloud Tasks queue.
- Raise SQLite's busy timeout so Litestream's cold-start L0 snapshot does not trigger `SQLITE_BUSY` failures against Go
  writes.
- Log each failed `singleflight` refresh once instead of once per waiting caller.
- Preserve existing single-flight deduplication, staleness windows, credit floors, and 5-minute failure backoff so
  repeated visits never double-spend metered API credits.

**Non-goals:**

- Switching Cloud Run to instance-based billing (`--no-cpu-throttling`).
- Adding recurring or cron-scheduled jobs; tasks are enqueued strictly on demand by authenticated page loads.
- Changing paid Odds API or Parlay API credit floors, pick-time syncs, live SSE streams, or slip-lock export enrichment.
- Relaxing or silencing the `Parlay Club — Refresh failures` alert policy.

## Decision

Enqueue an on-demand, deduplicated Cloud Task to an internal refresh endpoint whenever an authenticated full-page load
needs background refresh or game-day pre-fill work, raise SQLite's busy timeout to absorb Litestream's cold-start
snapshot, and log `singleflight` refresh failures once inside the shared execution.

### Before

```mermaid
flowchart LR
  VISIT["Auth full-page GET<br/>(~10 ms)"] -->|"detached goroutines"| BG["Background Kick / Pre-fill"]
  BG -->|"CPU throttled after response"| UP["ESPN / Weather / nflverse / Odds"]
  BG -->|"5s busy timeout"| DB[("SQLite")]
  LS["Litestream cold-start L0 snapshot"] -->|"cross-process lock"| DB
  BG -->|"logs per waiter"| ERR["Duplicate refresh failed alerts"]
```

### After

```mermaid
flowchart LR
  VISIT["Auth full-page GET<br/>(~10 ms)"] -->|"enqueue task"| QT["Cloud Tasks<br/>(in-process in dev)"]
  QT -->|"HTTP keeps CPU active"| EP["Internal refresh endpoint"]
  EP -->|"Kick / Pre-fill"| UP["ESPN / Weather / nflverse / Odds"]
  EP -->|"longer busy timeout"| DB[("SQLite")]
  LS["Litestream cold-start L0 snapshot"] -->|"coexists without SQLITE_BUSY"| DB
  EP -->|"logs once per flight"| ERR["Single failure log on real errors"]
```

On-demand Cloud Tasks beat switching to `--no-cpu-throttling` because ~400 monthly cold starts × 15-minute idle windows
would cost roughly $7/month in instance-based billing, whereas Cloud Tasks stays inside the 1M-operations/month free
tier and keeps Cloud Run on near-zero request-based billing. It beats a browser-triggered `fetch` because a user closing
the tab after a quick score check cancels the request before `nflverse` or game-day pre-fill can finish, and it beats
raising refresh timeouts alone because throttled CPU still stalls Litestream and stretches writes into tens of seconds.
Raising SQLite's busy timeout handles cross-process lock contention with Litestream that the in-process Go write
semaphore cannot see, and logging inside the `singleflight` callback eliminates duplicate error spam.

`complexity` is `medium` because the change coordinates a new on-demand Cloud Tasks dispatch seam, OIDC-authenticated
internal endpoint wiring, local/sandbox fallback behavior, SQLite connection settings, and `singleflight` error
reporting across several packages while preserving staleness and credit-floor invariants. `risk` is `medium` because a
misconfigured queue, auth check, or task deduplication rule could drop or duplicate background refreshes in production,
and while unit tests cover the handler, fallback, and lock behavior, real Cloud Tasks delivery and Cloud Run CPU
allocation are only exercised in production. This change amends `architecture` to document that background refreshes
follow the same Cloud Tasks boundary as timed reminders because Cloud Run throttles CPU once a response is written.

## Overview

### Before

```mermaid
flowchart LR
  VISIT["Auth full-page GET<br/>(7-14 ms)"] -->|"detached goroutine"| BG["Background Kick / Pre-fill"]
  BG -->|"CPU throttled after response"| UP["ESPN / Weather / nflverse / Odds"]
  BG -->|"5s busy timeout"| DB[("SQLite")]
  LS["Litestream cold-start L0 snapshot"] -->|"cross-process lock"| DB
  BG -->|"logs per waiter"| ERR["Duplicate refresh failed alerts"]
```

### After

```mermaid
flowchart LR
  VISIT["Auth full-page GET<br/>(7-14 ms)"] -->|"overlaps render (60s cooldown, 2s cap)"| DISP["refreshDispatcher"]
  DISP -->|"enqueue refresh-{minute}"| QT["Cloud Tasks"]
  DISP -.->|"dev / sandbox / non-409 error"| LOCAL["In-process Kick()"]
  QT -->|"POST /internal/refresh<br/>(unthrottled CPU)"| EP["RunKick (sync eval)"]
  EP --> UP["ESPN / Weather / nflverse / Odds"]
  EP -->|"30s busy timeout"| DB[("SQLite")]
  LS["Litestream cold-start L0 snapshot"] -->|"coexists without SQLITE_BUSY"| DB
  EP -->|"logs once per flight"| ERR["Single failure log on real errors"]
```

## Consequences

- **Easier:** New Cloud Tasks-backed internal callbacks can reuse `internal/cloudtasks` for metadata token caching, deterministic task naming, and HTTP 409 deduplication instead of duplicating REST plumbing.
- **Easier:** Cold-start page loads run background syncs and game-day pre-fills inside an active HTTP request at full CPU while keeping Cloud Run on request-based billing.
- **Easier:** A failing `singleflight` refresh logs one `"refresh failed"` entry per flight instead of one per waiting caller.
- **Harder:** Production adds another optional bearer-token secret (`refresh-token`) and queue setting (`REFRESH_QUEUE`, falling back to `REMINDER_QUEUE`) to manage across Secret Manager, `deploy/preflight.sh`, and CI.
- **Harder:** On the first full-page load after a 60-second idle gap, a slow Cloud Tasks API call can add up to 2 seconds to the response because `kickOnPage` waits for the overlapping enqueue to finish or time out.
- **Revisit:** Revisit the 60-second cooldown and minute-bucketed task key if traffic or refresh latency changes, or if refreshes need a dedicated queue with separate retry and rate settings.
- **Revisit:** Revisit `500` responses from `POST /internal/refresh` on `currentWeek` store errors or cancellations if Cloud Tasks retries ever create noisy failure alerts.

## Alternatives considered

- **Instance-based billing (`--no-cpu-throttling`):** Rejected because ~400 monthly cold starts across 15-minute idle windows cost roughly $7/month, while on-demand Cloud Tasks stay inside the 1M-operations/month free tier.
- **Browser-triggered `fetch('/internal/refresh')`:** Rejected because closing the tab after a quick score check aborts the request before `nflverse` or game-day pre-fill can finish.
- **Raising refresh timeouts alone:** Rejected because throttled CPU still stalls Litestream snapshots and stretches SQLite writes into tens of seconds.
- **Dedicated Cloud Tasks queue only:** Rejected in favor of supporting `REFRESH_QUEUE` with fallback to `REMINDER_QUEUE`, avoiding extra GCP setup unless queue settings need to diverge.

## Implementation notes

- Initial `RunKick` code did not check `ctx.Err()` around synchronous eval or after the scoreboard sync, so a timed-out or shutdown-cancelled request could still trigger eval work, log a spurious `"read current games"` error, or return `200 OK`; explicit cancellation checks fixed that before close-out.
- The initial doc and deploy pass missed `busy_timeout(5000)` in `docs/reference/schema.md` and `docs/concepts/persistence.md` and omitted `REFRESH_QUEUE` validation/forwarding in `.github/workflows/deploy.yml`; all three were synced in the final fix pass.
- `internal/cloudtasks.Client` keeps token caching and task-name helpers private, so reminder tests exercise expiry and naming through `Enqueue` instead of internal hooks.
- Production stays on the in-process `Kick()` fallback until `refresh-token` has an enabled version in Secret Manager.

## Follow-ups

- Create an enabled version of the `refresh-token` secret in Secret Manager and verify on a production cold-start `GET /` that `POST /internal/refresh` completes at unthrottled CPU with zero `context deadline exceeded`, `SQLITE_BUSY`, or duplicate `"refresh failed"` logs.
