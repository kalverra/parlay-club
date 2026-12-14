---
slug: rollout-lease-handoff
status: implementing
created: "2026-12-14"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-14T17:00:13Z"
area: infra-and-dev
complexity: medium
risk: high
---

# Harden writer lease handoff and identity during Cloud Run rollouts

## Context

During Sunday's deployment rollout (`18:16Z–18:23Z`, right around 1:16 PM ET kickoffs), Cloud Run started the new
revision while the old revision still held open SSE streams on `/slips/29/events` and the GCS SQLite writer lease.
Across the day this caused:

- **10 `Container called exit(1)` warnings** and **9 startup TCP probe failures** (`17:09–17:10Z` and `18:16–18:20Z`),
  pushing startup latency p95 to **15.3s–18.2s**.
- **5 HTTP 500s** on `/slips/29/*`, **1 HTTP 503** on `/readyz`, and **7 aborted requests**
  (`waiting too long for an available instance`) during the rollout window.
- Separately, at `07:27:21Z`, a running instance exited with `writer lease lost; exiting to prevent split-brain`
  (`holder: "localhost-10-1b29c7be98a3"`). Because Cloud Run Gen2 reports `localhost` as the container hostname, the log
  obscured which revision held the lease and looked like a local process colliding with production.

A follow-up deploy fix added a GCS drain signal so `drain.sh` asks the old revision to close SSE streams and exit before
deploying. Four gaps remain:

- Startup lease acquisition only waits **12 seconds** before failing with `exit(1)`, which is shorter than both the
  15-second drain-poll interval and the 45-second lease TTL. Any rollout, rollback, or instance replacement where the
  predecessor takes more than 12 seconds to drain or expire still crash-loops.
- The lease watcher only checks the drain signal on its **15-second** renewal tick, adding up to 15 seconds of avoidable
  downtime to every deploy.
- Lease holder IDs use the container hostname (`localhost` on Cloud Run) instead of the Cloud Run revision name, and
  failed acquires do not log who currently holds the lease.
- Non-production runs have no guard preventing them from acquiring a production GCS writer lease if pointed at a `gs://`
  replica URL by mistake.

## Goals and non-goals

- **Why now:** Even with the GCS drain signal in place, a 12-second acquire timeout and 15-second drain polling still
  leave rollouts and uncoordinated restarts vulnerable to crash loops and slow handoffs.
- **Goals:**
  - Extend the startup lease-acquire wait beyond the 45-second lease TTL so a booting revision waits cleanly through a
    predecessor's drain or lease expiry instead of exiting `1`.
  - Poll the drain signal every few seconds inside the lease watcher so the old revision closes SSE streams and releases
    the lease promptly during deploys.
  - Stamp the Cloud Run revision name into lease holder IDs when available, and log the active holder when acquire waits
    or times out.
  - Refuse GCS writer lease acquisition outside production unless explicitly opted in.
- **Non-goals:** Allowing multi-writer Cloud Run scaling (`maxScale: 1` remains), replacing Litestream/GCS replication,
  or changing live SSE stream lifetimes.

## Decision

Extend the startup lease-acquire wait past the lease TTL, poll the drain signal on a fast 3-second cadence inside the
lease watcher, include the Cloud Run revision name in holder IDs with holder logging on contention, and guard GCS lease
acquisition in non-production environments.

**Before:**

```mermaid
flowchart LR
  OLD["Old Revision"] -->|"polls drain every 15s"| REL["Slow release"]
  NEW["New Revision Startup"] -->|"waits 12s (< 15s poll, < 45s TTL)"| EXIT["exit(1) crash loop"]
  HOLDER["Holder ID: localhost-10-..."] -->|"obscures revision"| LOG["Ambiguous logs"]
```

**After:**

```mermaid
flowchart LR
  OLD["Old Revision"] -->|"polls drain every 3s"| REL["Closes SSE + releases lease"]
  NEW["New Revision Startup"] -->|"waits up to 50s (> 45s TTL) + logs holder"| ACQ["Acquires lease + serves"]
  REL --> ACQ
  GUARD["Prod-only GCS lease guard"] -->|"blocks accidental local acquire"| ACQ
```

We chose extending the acquire wait plus faster drain polling and explicit revision identity over dropping the writer
lease or relying solely on Cloud Run startup-probe retries. Dropping the lease risks SQLite split-brain corruption, and
relying on container crash-restarts adds 15s+ cold-start penalties and 5xx spikes when a clean in-process wait succeeds
in seconds.

Complexity is `medium` because it coordinates startup acquire timeouts, watcher drain polling, holder identity, and
environment guards across the lease package and server entrypoint. Risk is `high` because mistakes in writer lease
acquisition, renewal, or drain handling affect SQLite split-brain safety and production availability during live
rollouts, which unit tests cannot fully exercise without a real Cloud Run deploy.
