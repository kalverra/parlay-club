# Close-out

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
