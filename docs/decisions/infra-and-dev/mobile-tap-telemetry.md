---
id: adr-mobile-tap-telemetry
title: Measure mobile tap latency end to end
type: decision
summary: Measure real-device tap and navigation latency alongside complete server phase timings and prod-scale benchmarks, using structured Cloud Run logs without adding an analytics service or database writes.
area: infra-and-dev
touched:
    - cmd/server
    - deploy/monitoring
    - internal/analyzer
    - internal/auth
    - internal/web
    - mise.toml
    - scripts
    - web/static
related:
    - access
    - deploy
    - local-dev
    - routes
closed: "2026-12-14"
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

## Overview

```mermaid
flowchart TD
  Tap["Phone tap (HTMX or link)"] --> JS["app.js timing module"]
  JS -->|"HTMX: tap → 2 rAF after swap"| Beacon
  JS -->|"Link: sessionStorage start → FCP/DCL on next page"| Beacon
  Beacon["sendBeacon POST /client-timing<br/>(CSRF-exempt, signed-in, 4 KiB,<br/>strict JSON, route allowlist)"] -->
  Log["one 'client timing' Info log<br/>kind, route, basis, durations only"]
  Log --> Metric["parlay_client_interaction_ms<br/>(kind, route, basis)"]
  Metric --> Dash["Dashboard: client p50 / p95"]
  Log --> Digest["weekly-stats: Client taps table"]
  Srv["/ and /groups/{id}/week"] -->|"AddDBTiming + renderPageCtx"| ReqLog["http request log: db_ms, render_ms"]
  Bench["Benchmarks: Home, GroupWeek, PickResultsGameTap, LoadBoardSignals"] --> Base["six-run benchstat baseline"]
```

## Consequences

- Easier: A phone tap now has a number. Cloud Monitoring and the weekly digest show p50/p95 per kind, canonical route,
  and basis, with no new service, cookie, or SQLite write.
- Easier: The group list and group overview log `db_ms` and `render_ms` like slip and pick routes, so a slow "Just Me"
  tap can be split into database, render, and the rest.
- Easier: Before/after comparison of any latency fix: `mise run bench` covers results taps, the group list, group
  overview, and board-signal loading, and `docs/guides/local-dev.md` gives the six-run `benchstat` workflow.
- Harder: The canonical route list lives in three places: `web/static/app.js`, `clientTimingRoutes` in
  `internal/web/client_timing.go`, and `CLIENT_TIMING_ROUTES` in `scripts/weekly-stats.py`. The bases live in Go and
  Python. Drift tests fail when they disagree, but adding a route still means three edits.
- Harder: One beacon per user tap adds a request per interaction. No retry, no polling, and Debug-level HTTP logs keep
  it small, but the volume is unmeasured until production runs.
- Revisit: Whether the beacon's volume justifies sampling, once the weekly digest shows real counts.
- Revisit: Alert thresholds. None were added, on purpose, until production supplies a baseline.
- Revisit: The local baseline (M3 Max, median of six; Home 0.26 ms, GroupWeek 67 ms, PickBoard 240 ms, PickSlate 134 ms,
  PickDetail 37 ms, PickResultsGameTap 267 ms / 319 MiB, LoadBoardSignals 118 ms). `LoadBoardSignals` is about half of
  PickBoard's time, and the full-board path loads signals twice. This is where the first optimization should look. These
  numbers compare runs on one machine only; they do not predict Cloud Run latency.

## Alternatives considered

- Server-only measurement: rejected. It cannot see network time, font loading, JS startup, teardown, or time to paint,
  which is the wait that prompted the change.
- External RUM or analytics service: rejected. It adds cost, a third-party script, and wider data collection than a
  small app needs.
- Storing samples in SQLite: rejected. Logs and a log-based metric already exist and cost nothing; a table would add
  writes on a single-instance app.
- `fetch` fallback or retries for the beacon: rejected. They can duplicate samples and cause extra Cloud Run work.
- Keying pending HTMX samples by swap target: rejected. htmx fires `afterSwap` once per swapped element and out-of-band
  swaps share one request, so target keys would duplicate or lose samples. The shipped code keys a `WeakMap` by the
  request's xhr.
- Normalizing routes in the digest with `normalize_route`: rejected. The handler only writes canonical labels, so an
  unknown label means drift or a spoofed log, and normalizing would hide it. The digest counts such samples as rejected.
- Mixing `fcp` and `dcl` in one number: rejected. They are different milestones, so `basis` is a metric label and a
  digest column.
- Aggregating the beacon's own HTTP request: rejected. Its duration is the beacon call, not the tap, so the metric is
  built only from `client timing` logs and the request log is Debug.

## Implementation notes

- The plan was wrong about liveness. With `hx-swap="outerHTML"` (pick results and pick detail), `detail.target` on
  `htmx:afterSwap` is the detached old node. Checking it would drop the very taps this change measures. The module
  checks the element htmx dispatched on.
- The plan said to report navigation as soon as FCP is known. The sample is sent at `load` with a five-second cap, so
  the load phase is reportable. FCP still comes from the buffered paint entry.
- The handler is stricter than the design said: it requires `v == 1` and pairs each kind with its basis (`htmx` →
  `swap-paint`; `navigation` → `fcp` or `dcl`). The tests assert the exact set of log keys, so a new field cannot leak a
  raw value.
- `sendBeacon` cannot set `HX-Request`, so exactly `POST /client-timing` is CSRF-exempt. Trailing-slash and prefix paths
  still fail. The route stays behind `RequireUser` with a direct user check that fails closed.
- Weekly stats fetches `client timing` logs with their own query. A shared pool with other Info lines would crowd
  samples out of the page budget.
- Limits a user will hit: samples come from user-initiated GETs only. Background HTMX (live signals, reveals, history
  restores), non-GET requests, modified clicks, same-path and cross-origin links, stale starts, and swaps whose element
  is gone send nothing. Sessions without `sessionStorage` or `sendBeacon` send nothing.
- `benchstat` is pinned via the `go:` backend in `mise.toml`; the bare name is not in the mise registry and failed on a
  fresh `mise install`.
- The six-run raw baseline lived in the change folder, which `done` deletes. The summary numbers above are what remains.
- Reference doc budgets were raised: `docs/reference/routes.md` 690 → 730 lines and `docs/runbooks/deploy.md` 250 → 300
  lines.

## Follow-ups

- Production smoke check after deploy: run `deploy/monitoring/apply.sh`, then make one HTMX game tap and one full-page
  group tap on a real phone. Confirm both `client timing` logs, the `parlay_client_interaction_ms` series, the two
  dashboard panels, and the digest's Client taps table. Nothing here was run against live Cloud Monitoring or a real
  browser.
- After a week of data, check beacon volume in the digest and decide whether to add sampling.
- After a week of data, propose alert thresholds from the observed p95 per route and basis.
- Propose a latency fix for the pick board, using the baseline: `LoadBoardSignals` is called twice on the full-board
  path and is about half of its runtime.
- Cut the three-way route allowlist to one source, for example by generating the Go and Python lists from a single file,
  if routes keep changing.
