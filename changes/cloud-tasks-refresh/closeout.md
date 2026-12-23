# Close-out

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
