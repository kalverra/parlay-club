# Close-out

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
