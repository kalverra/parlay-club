---
slug: cloud-tasks-refresh
status: implementing
created: "2026-12-23"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-23T15:03:18Z"
area: odds-and-refresh
amends:
    - architecture
complexity: medium
risk: medium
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
