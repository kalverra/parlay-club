---
id: adr-rollout-lease-handoff
title: Harden writer lease handoff and identity during Cloud Run rollouts
type: decision
summary: Harden writer lease handoff and identity during Cloud Run rollouts
area: infra-and-dev
touched:
    - cmd/server
    - internal/lease
related:
    - config
    - deploy
    - persistence
closed: "2026-12-14"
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

## Overview

```mermaid
flowchart LR
  DRAIN["deploy/drain.sh"] -->|"writes drain.req"| OLD["Old Revision"]
  OLD -->|"polls drain.req every 3s"| REL["Closes SSE + releases writer.lock"]
  NEW["New Revision (K_REVISION holder ID)"] -->|"waits up to 50s (> 45s TTL) + logs holder"| ACQ["Acquires writer.lock + serves"]
  REL --> ACQ
  GUARD["APP_ENV=prod guard (ALLOW_GCS_LEASE=1 override)"] -->|"blocks accidental non-prod gs:// acquire"| NEW
```

## Consequences

- **Easier:** Cloud Run rollouts, rollbacks, and uncoordinated instance replacements wait cleanly through a predecessor's drain or 45-second lease expiry instead of crash-looping after 12 seconds.
- **Easier:** Active revisions detect `drain.req` within ~3 seconds instead of waiting up to 15 seconds for the next renewal tick, cutting deploy handoff downtime.
- **Easier:** Contention and split-brain logs identify the Cloud Run revision (`K_REVISION`) holding the lease rather than `localhost`, and wait logging fires once per holder change without spamming stderr.
- **Easier:** Non-production runs pointed at a `gs://` replica URL fail fast instead of competing for the production writer lease.
- **Harder:** Polling `drain.req` every 3 seconds raises GCS Class B reads to ~1,200 requests per active hour (zero when scaled to zero; ~$0.0005/hr above the 50,000/month free tier).
- **Harder:** Manual recovery or test runs targeting a `gs://` replica outside `APP_ENV=prod` now require setting `ALLOW_GCS_LEASE=1`.
- **Revisit:** Revisit the 3-second drain poll cadence if active instance hours grow enough for GCS Class B read costs to matter, or if Cloud Run adds a native pre-stop mechanism that closes open SSE streams reliably before container exit.

## Alternatives considered

- **Drop the writer lease:** Rejected because overlapping Cloud Run revisions writing to the same Litestream-replicated SQLite database risk split-brain corruption.
- **Rely on Cloud Run startup-probe retries instead of extending the acquire wait:** Rejected because container crash-restarts add 15s+ cold-start penalties and 5xx spikes, whereas waiting in-process up to 50s acquires the lease as soon as the predecessor releases it.
- **Have `-lease-acquire` write `drain.req` itself:** Rejected because an unexpected canary or misconfigured container could evict a healthy serving revision; keeping `drain.req` strictly in `deploy/drain.sh` preserves explicit deploy control.
- **Shorten the 15-minute `liveDeadline` for SSE streams:** Rejected because 3-second `drain.req` polling already closes SSE streams promptly during deploys without forcing extra client reconnects on game day.

## Implementation notes

- The design omitted `docs/reference/config.md`; final review caught the gap and added `ALLOW_GCS_LEASE` and `K_REVISION` to the configuration reference.
- Unit tests verify acquire wait timeouts, `OnWait` deduplication, fast drain polling, holder IDs, and the non-prod guard against an in-memory store, but cannot exercise live Cloud Run rollouts, startup probes, or real GCS object preconditions.
- `DefaultAcquireWait` (`50s`, with a `60s` CLI context timeout) assumes Cloud Run's startup probe budget stays well above 60s (default is 240s); tightening the startup probe timeout below 60s would kill booting containers before lease acquisition finishes.

## Follow-ups

- Verify the first post-merge Cloud Run deploy while an SSE stream is open on a slip page: confirm `deploy/drain.sh` finishes in under ~10 seconds, startup logs show the `K_REVISION`-prefixed holder ID, and Cloud Logging records zero `Container called exit(1)` retries during handoff.
