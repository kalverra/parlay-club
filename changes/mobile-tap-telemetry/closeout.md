# Close-out

## Overview

```mermaid
flowchart TD
  Tap["Phone tap (HTMX or link)"] --> JS["app.js timing module"]
  JS -->|"HTMX: tap → 2 rAF after swap"| Beacon
  JS -->|"Link: sessionStorage start → FCP/DCL on next page"| Beacon
  Beacon["sendBeacon POST /client-timing<br/>(CSRF-exempt, signed-in, 4 KiB, strict JSON, route allowlist)"] --> Log["one 'client timing' Info log<br/>kind, route, basis, durations only"]
  Log --> Metric["parlay_client_interaction_ms<br/>(kind, route, basis)"]
  Metric --> Dash["Dashboard: client p50 / p95"]
  Log --> Digest["weekly-stats: Client taps table"]
  Srv["/ and /groups/{id}/week"] -->|"AddDBTiming + renderPageCtx"| ReqLog["http request log: db_ms, render_ms"]
  Bench["Benchmarks: Home, GroupWeek, PickResultsGameTap, LoadBoardSignals"] --> Base["six-run benchstat baseline"]
```

## Consequences

- Easier: A phone tap now has a number. Cloud Monitoring and the weekly digest show p50/p95 per kind, canonical route, and basis, with no new service, cookie, or SQLite write.
- Easier: The group list and group overview log `db_ms` and `render_ms` like slip and pick routes, so a slow "Just Me" tap can be split into database, render, and the rest.
- Easier: Before/after comparison of any latency fix: `mise run bench` covers results taps, the group list, group overview, and board-signal loading, and `docs/guides/local-dev.md` gives the six-run `benchstat` workflow.
- Harder: The canonical route list lives in three places: `web/static/app.js`, `clientTimingRoutes` in `internal/web/client_timing.go`, and `CLIENT_TIMING_ROUTES` in `scripts/weekly-stats.py`. The bases live in Go and Python. Drift tests fail when they disagree, but adding a route still means three edits.
- Harder: One beacon per user tap adds a request per interaction. No retry, no polling, and Debug-level HTTP logs keep it small, but the volume is unmeasured until production runs.
- Revisit: Whether the beacon's volume justifies sampling, once the weekly digest shows real counts.
- Revisit: Alert thresholds. None were added, on purpose, until production supplies a baseline.
- Revisit: The local baseline (M3 Max, median of six; Home 0.26 ms, GroupWeek 67 ms, PickBoard 240 ms, PickSlate 134 ms, PickDetail 37 ms, PickResultsGameTap 267 ms / 319 MiB, LoadBoardSignals 118 ms). `LoadBoardSignals` is about half of PickBoard's time, and the full-board path loads signals twice. This is where the first optimization should look. These numbers compare runs on one machine only; they do not predict Cloud Run latency.

## Alternatives considered

- Server-only measurement: rejected. It cannot see network time, font loading, JS startup, teardown, or time to paint, which is the wait that prompted the change.
- External RUM or analytics service: rejected. It adds cost, a third-party script, and wider data collection than a small app needs.
- Storing samples in SQLite: rejected. Logs and a log-based metric already exist and cost nothing; a table would add writes on a single-instance app.
- `fetch` fallback or retries for the beacon: rejected. They can duplicate samples and cause extra Cloud Run work.
- Keying pending HTMX samples by swap target: rejected. htmx fires `afterSwap` once per swapped element and out-of-band swaps share one request, so target keys would duplicate or lose samples. The shipped code keys a `WeakMap` by the request's xhr.
- Normalizing routes in the digest with `normalize_route`: rejected. The handler only writes canonical labels, so an unknown label means drift or a spoofed log, and normalizing would hide it. The digest counts such samples as rejected.
- Mixing `fcp` and `dcl` in one number: rejected. They are different milestones, so `basis` is a metric label and a digest column.
- Aggregating the beacon's own HTTP request: rejected. Its duration is the beacon call, not the tap, so the metric is built only from `client timing` logs and the request log is Debug.

## Implementation notes

- The plan was wrong about liveness. With `hx-swap="outerHTML"` (pick results and pick detail), `detail.target` on `htmx:afterSwap` is the detached old node. Checking it would drop the very taps this change measures. The module checks the element htmx dispatched on.
- The plan said to report navigation as soon as FCP is known. The sample is sent at `load` with a five-second cap, so the load phase is reportable. FCP still comes from the buffered paint entry.
- The handler is stricter than the design said: it requires `v == 1` and pairs each kind with its basis (`htmx` → `swap-paint`; `navigation` → `fcp` or `dcl`). The tests assert the exact set of log keys, so a new field cannot leak a raw value.
- `sendBeacon` cannot set `HX-Request`, so exactly `POST /client-timing` is CSRF-exempt. Trailing-slash and prefix paths still fail. The route stays behind `RequireUser` with a direct user check that fails closed.
- Weekly stats fetches `client timing` logs with their own query. A shared pool with other Info lines would crowd samples out of the page budget.
- Limits a user will hit: samples come from user-initiated GETs only. Background HTMX (live signals, reveals, history restores), non-GET requests, modified clicks, same-path and cross-origin links, stale starts, and swaps whose element is gone send nothing. Sessions without `sessionStorage` or `sendBeacon` send nothing.
- `benchstat` is pinned via the `go:` backend in `mise.toml`; the bare name is not in the mise registry and failed on a fresh `mise install`.
- The six-run raw baseline lived in the change folder, which `done` deletes. The summary numbers above are what remains.
- Reference doc budgets were raised: `docs/reference/routes.md` 690 → 730 lines and `docs/runbooks/deploy.md` 250 → 300 lines.

## Follow-ups

- Production smoke check after deploy: run `deploy/monitoring/apply.sh`, then make one HTMX game tap and one full-page group tap on a real phone. Confirm both `client timing` logs, the `parlay_client_interaction_ms` series, the two dashboard panels, and the digest's Client taps table. Nothing here was run against live Cloud Monitoring or a real browser.
- After a week of data, check beacon volume in the digest and decide whether to add sampling.
- After a week of data, propose alert thresholds from the observed p95 per route and basis.
- Propose a latency fix for the pick board, using the baseline: `LoadBoardSignals` is called twice on the full-board path and is about half of its runtime.
- Cut the three-way route allowlist to one source, for example by generating the Go and Python lists from a single file, if routes keep changing.
