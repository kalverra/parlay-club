---
id: adr-eval-snapshot-backoff
title: Stop eval snapshot retry loops from saturating Cloud Run
type: decision
summary: Back off failed eval snapshot rebuilds, give persistence its own timeout, raise the replay deadline, and alert on HTTP 429s and snapshot failures.
area: evals
touched:
    - deploy/monitoring
    - internal/eval
    - internal/refresh
related:
    - data-refresh
    - deploy
closed: "2026-12-20"
---

# Stop eval snapshot retry loops from saturating Cloud Run

## Context

On the evening of December 19, 2026 (`01:00:35Z`–`01:02:39Z`), Cloud Run aborted 11 requests with HTTP 429
(`"The request was aborted after waiting too long for an available instance"`). Requests waited about 43 seconds in
Cloud Run's queue before timing out, so the app looked dead to users on phones and then recovered on its own.

There was no crash, OOM, or restart. Memory peaked at 40.6% of 1 GiB, and baseline CPU with live streams open sat around
8%. Every burst of 429s lined up with the background eval snapshot refresh pegging the single Cloud Run vCPU to 72–85%
CPU:

- Each time the settled-data watermark changes, the background refresh replays the full archive of final games from
  scratch. By mid-December that takes 36–43 seconds when it succeeds (35.8s at `17:20Z`, 43.3s at `01:09Z`).
- The replay shares one 45-second timeout with the final SQLite write. Five runs in a row hit
  `context deadline exceeded` during the upsert (46.2s–56.1s) and threw away their finished work.
- When a run fails, the watermark stays stale and there is no failure cooldown. Every new full-page visit immediately
  starts another 45–56 second rebuild.
- Monitoring alerts on memory > 70%, 5xx ≥ 3 in 5 minutes, paid-API credit thresholds, and standard refresh/prefill
  failures, so neither Cloud Run HTTP 429 aborts nor repeated eval snapshot failures fired an alert.

## Goals and non-goals

**Why now:** Full-season replay already takes ~43 seconds against a 45-second limit, and more NFL games finalize every
week. Every Sunday slate will make timeouts and 429 storms more frequent.

**Goals:**

- A failed background eval snapshot refresh enters a 5-minute cooldown from the time of failure (matching the existing
  failure-backoff pattern used by game-day pre-fill and other sources) so user traffic stops triggering back-to-back
  CPU-heavy rebuilds. Shutdown cancellations do not trigger cooldown, and a successful refresh or sandbox reset clears
  it.
- Persisting a freshly computed snapshot uses its own short timeout derived from the server shutdown context—detached
  from the replay deadline, yet still canceled promptly on shutdown—so a run that finishes computing does not discard
  its work at the write step or write through a closing database.
- The replay timeout has headroom above late-season and playoff run times so healthy runs finish instead of timing out
  near 45 seconds.
- Monitoring alerts on Cloud Run HTTP 429 responses (filtered specifically to `429`, not all `4xx`, since the app never
  emits `429` itself) and on repeated eval snapshot failures (two or more within 15 minutes, catching persistent
  failures across the 5-minute cooldown without paging on a single transient blip).

**Non-goals:**

- Replacing full-archive replay with incremental per-game caching (a separate follow-up once the retry loop is closed
  and measured).
- Scaling Cloud Run beyond one instance or raising the vCPU allocation (single-instance SQLite stays as-is).
- Changing eval grading semantics, snapshot version, or Record Book UI.

## Decision

Back off failed eval snapshot rebuilds on a cooldown, give the final snapshot save its own bounded timeout, raise the
replay deadline above late-season run times, and add alerting for 429s and snapshot failures.

### Before

```mermaid
flowchart LR
  VISIT["Full-page visit"] --> KICK["Refresh trigger<br/>(no failure cooldown)"]
  KICK --> REPLAY["Full-archive replay<br/>(shared 45s timeout)"]
  REPLAY --> SAVE["Save snapshot<br/>(same 45s deadline)"]
  SAVE -->|"times out at 45s"| DROP["Discard work<br/>watermark stays stale"]
  DROP -.->|"next visit retries immediately"| KICK
```

### After

```mermaid
flowchart LR
  VISIT["Full-page visit"] --> KICK["Refresh trigger<br/>(5m cooldown on failure)"]
  KICK --> REPLAY["Full-archive replay<br/>(longer replay timeout)"]
  REPLAY -->|"on success"| SAVE["Save snapshot<br/>(dedicated short timeout)"]
  REPLAY -->|"on failure"| PAUSE["Record cooldown"]
  SAVE -->|"on failure"| PAUSE
  PAUSE -.->|"skip retries until cooldown expires"| KICK
```

A cooldown plus a separate save timeout beats simply raising the single timeout: raising the timeout alone still lets a
slow or contended run discard its work on upsert and retry on the very next page load. Full incremental per-game caching
is the better long-term speedup, but it changes persistence and invalidation semantics; this small safeguard stops the
user-facing outages immediately and lets us measure before designing caching.

- **Complexity (`low`):** The change reuses the existing cooldown pattern from game-day pre-fill and stays within the
  refresh loop, snapshot cache save boundary, and monitoring policy config.
- **Risk (`low`):** A mistake only affects background snapshot refresh timing or alert noise; unit tests cover timeout,
  cooldown, and singleflight behavior, and rollback is trivial.

## Overview

### Before

```mermaid
flowchart LR
  VISIT["Full-page visit"] --> KICK["Refresh trigger<br/>(no failure cooldown)"]
  KICK --> REPLAY["Full-archive replay<br/>(shared 45s timeout)"]
  REPLAY --> SAVE["Save snapshot<br/>(same 45s deadline)"]
  SAVE -->|"times out at 45s"| DROP["Discard work<br/>watermark stays stale"]
  DROP -.->|"next visit retries immediately"| KICK
```

### After

```mermaid
flowchart LR
  VISIT["Full-page visit"] --> KICK["Refresh trigger<br/>(5m cooldown on failure)"]
  KICK --> REPLAY["Full-archive replay<br/>(90s timeout)"]
  REPLAY -->|"on success"| SAVE["Save snapshot<br/>(10s timeout)"]
  REPLAY -->|"on failure"| PAUSE["Record 5m cooldown<br/>(skip on shutdown)"]
  SAVE -->|"on failure"| PAUSE
  PAUSE -.->|"skip retries until expired"| KICK
  PAUSE -->|"2+ failures in 15m"| ALERT["Cloud Monitoring alerts<br/>(HTTP 429s & eval failures)"]
```

## Consequences

- **Easier:** Late-season and playoff replays have headroom above the ~43-second runtime seen in mid-December, and finished replays persist under their own 10-second save deadline instead of failing on the replay timer.
- **Easier:** Failed background refreshes pause for 5 minutes from failure time, stopping back-to-back CPU saturation from incoming page loads.
- **Easier:** On-call gets alerted on Cloud Run HTTP 429 aborts and repeated eval snapshot failures before users hit sustained stalls.
- **Harder:** A genuinely wedged replay can now hold CPU for up to 90 seconds before timing out (up from 45 seconds), though single-flight coalescing, per-game pacing, and the 5-minute cooldown bound the impact.
- **Revisit:** Full-archive replay still grows with every completed NFL week; once post-change latency is measured, replace full replay with incremental per-game caching.

## Alternatives considered

- **Raise the single shared timeout alone:** Rejected because a slow or contended run would still risk timing out during upsert, discard completed work, and retry immediately on the next full-page visit.
- **Use `context.WithoutCancel` on the snapshot upsert:** Rejected because writes must still cancel promptly when `Shutdown` cancels the server context before SQLite closes. Deriving both `replayCtx` and `saveCtx` from the caller's shutdown-aware `ctx` isolates the timeouts without risking writes through a closing database.
- **Alert on `response_code_class="4xx"` instead of `response_code="429"`:** Rejected to avoid false alerts from normal client errors; the app never emits `429` itself, so filtering specifically to `429` targets Cloud Run queue-timeout aborts.
- **Alert on every single eval snapshot failure:** Rejected because a single transient blip should not page; requiring two or more failures in 15 minutes catches persistent failures across the 5-minute cooldown.
- **Replace full-archive replay with incremental per-game caching now:** Deferred because it changes persistence and invalidation semantics; shipping cooldown and timeout isolation first stops the outages quickly and gives clean measurements.
- **Scale Cloud Run beyond one instance or raise vCPU:** Rejected because the single-instance SQLite architecture stays as-is.

## Implementation notes

- `deploy/monitoring/apply.sh` is not run automatically by deploy; an operator must run it manually against GCP to provision the `parlay_eval_snapshot_failures` metric and the new HTTP 429 and eval snapshot failure alert policies.
- An unexported `saveSnapshot` test hook was added on `eval.SnapshotCache` (matching `loadSlate`) so save-after-replay-deadline and shutdown-cancellation tests run deterministically under `-race`.
- The cooldown is keyed under `eval:snapshot` in `refresh.Service`'s existing in-memory backoff map, so it resets on process restart and on sandbox reset (`ClearBackoff()`). `RunOnce` bypasses the `paused` guard and clears backoff on success.

## Follow-ups

- Run `deploy/monitoring/apply.sh` against the production GCP project after deploying this change to create the `parlay_eval_snapshot_failures` log-based metric and both new alert policies.
- Propose incremental per-game eval snapshot caching (`eval-per-game-cache`) once full-archive replay runtimes are measured across the remainder of the season.
