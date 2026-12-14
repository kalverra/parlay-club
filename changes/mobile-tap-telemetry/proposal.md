---
slug: mobile-tap-telemetry
status: implementing
created: "2026-12-14"
summary: Measure real-device tap and navigation latency alongside complete server phase timings and prod-scale benchmarks, using structured Cloud Run logs without adding an analytics service or database writes.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-14T21:09:49Z"
area: infra-and-dev
complexity: medium
risk: medium
---

# Measure mobile tap latency end to end

## Context

Taps on group cards, **Pick N more**, game cards, and other navigation still feel slow on phones. Over the last seven
days, production request logs show `/slips/{id}/pick` at **1.02 s p50 / 3.99 s p95**, game results at
**1.46 s / 2.71 s**, and game detail at **1.16 s / 2.48 s**. Group overviews are much warmer at **7–11 ms p50**, but
their p95 reaches **77–271 ms**. Those requests still exclude the time before Cloud Run receives them and after the
browser receives its response.

Existing prod-scale benchmarks reproduce substantial pick-board work: on an M3 Max, the full board takes about
**236 ms and 301 MB allocated per request**, the slate takes **132 ms**, and game detail takes **37 ms**. The weekly
digest also shows cold starts reaching about **31 seconds**. Neither local benchmarks nor server logs measure mobile
network time, font loading, JavaScript startup, full-page teardown, or the time before the browser paints a response.

The group list and group overview also leave `db_ms` and `render_ms` empty, so the existing dashboard cannot fully
explain a **Just Me** tap. There are no benchmarks for opening a game's results, opening a group, or loading board
signals. We are choosing optimizations without a complete before measurement or a way to verify what a phone actually
experiences.

```mermaid
flowchart LR
  Tap["Phone tap"] --> Wait["Unmeasured browser + network wait"]
  Wait --> Server["Partially measured server work"]
  Server --> Paint["Unmeasured visible response"]
```

## Goals and non-goals

Measure the slow taps before changing their behavior, then keep enough telemetry to catch regressions and compare each
optimization with a trustworthy baseline.

**Goals:**

- Measure tap-to-visible-response time for HTMX interactions and full-page navigations on real devices, including
  interaction latency and navigation phases that explain where the wait went.
- Aggregate client timings by interaction kind and normalized route in Cloud Monitoring, without recording names, email
  addresses, raw slip or group identifiers, or free-form page URLs.
- Record database and template-render time for the group list and group overview so their server logs account for the
  same phases as slip and pick routes.
- Add repeatable prod-scale benchmarks for game-results taps, the group list, the group overview, and board-signal
  loading; include all of them in the existing benchmark task.
- Validate telemetry with bounded, malformed, and unauthenticated request tests, and document how to compare benchmark
  runs and find client timings in production.

**Non-goals:**

- Changing navigation, caching, analyzer work, tap feedback, fonts, or other latency behavior in this change.
- Adding an external analytics or real-user-monitoring service, cookies, user profiles, or cross-session tracking.
- Writing telemetry to SQLite, calling paid APIs, or adding a scheduled job.
- Treating local benchmark durations as predictions of Cloud Run latency or setting alert thresholds before production
  has supplied a baseline.

## Decision

Measure real-device tap and navigation latency alongside complete server phase timings and prod-scale benchmarks, using
structured Cloud Run logs without adding an analytics service or database writes.

### Before

```mermaid
flowchart TD
  Client["Phone tap"] -->|"no client measurement"| Request["Request"]
  Request --> Logs["Server duration + incomplete phases"]
  Bench["Existing benchmarks"] -->|"missing exact group, results, and signal taps"| Local["Partial local baseline"]
```

### After

```mermaid
flowchart TD
  Client["Phone tap"] --> Browser["Browser timing (NEW)"]
  Browser -->|"small same-origin beacon"| Logs["Structured client + complete server logs"]
  Logs --> Metrics["Cloud Monitoring latency distributions (NEW)"]
  Bench["Expanded prod-scale benchmarks"] --> Local["Repeatable before/after baseline"]
```

Browser timing APIs and a bounded same-origin beacon fit the existing server-rendered app and add no third-party script.
Structured logs and log-based metrics reuse the current zero-cost observability path. Server-only measurement would
still miss the mobile wait that prompted this work, while an external RUM product would add cost, another dependency,
and broader data collection than a small friends-and-family app needs.

`complexity: medium` fits because the change coordinates browser event timing, request validation, structured logging,
monitoring aggregation, and reusable prod-scale fixtures across several seams. `risk: medium` fits because a telemetry
bug could create excess logs or misleading measurements and browser paint behavior is only partially covered by Go
tests; bounded payloads, route allowlists, handler tests, and log-only collection keep the blast radius small.
