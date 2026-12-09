---
slug: perf-and-cost-hardening
status: implementing
created: "2026-12-08"
summary: Cut slip and pick-board latency by an order of magnitude, cap background SSE and bot wake-ups, shrink and tune Litestream replication, and migrate production from us-east4 to us-east1 for the GCS Always Free tier.
area: infra-and-dev
complexity: medium
risk: high
---

# Performance and GCP cost hardening

## Context

Production logs and Cloud Monitoring metrics from the week of December 2–9, 2026 show two root bottlenecks driving
latency, memory pressure, and GCP spend:

- **Bloated SQLite file and chatty replication:** The live database reached 236 MB (above the 200 MB action threshold)
  because the historical bulk-archive deletion never ran a post-deploy vacuum. On every cold start, Cloud Run downloads
  the full replica into its 1 GiB in-memory filesystem and runs a full integrity check. Cold starts took 10.5–35.8
  seconds, container memory hit 78.7% of 1 GiB, and Litestream read 97.1 GiB and wrote 31.7 GiB across 22.5k GCS Class A
  operations in seven days. Half of the 12.41 GiB bucket is unused legacy prefixes, and `us-east4` has no GCS free tier.
- **Redundant full-week odds scans on every refresh:** The week-wide odds query logged 1,791 slow-query warnings (458
  seconds of SQLite scan time, 17,932 rows per call). On every live update, the slip page fires five parallel partial
  reloads; three of them (the slip panel, activity feed, and share card) rebuild the full slip page and scan all 17,932
  odds rows simultaneously, pushing p50 latency to 1.4 seconds. Pick-board partials re-read all 17,932 rows and rebuild
  the full board on every filter click (1.0–1.6 seconds p50, 305–489 KB uncompressed HTML per response).
- **Avoidable instance wake-ups and log leakage:** Non-live SSE streams reset their three-minute idle deadline on every
  event with no hard cap, keeping four connections open for 50–52 minutes and pushing billable instance time to ~192k
  vCPU-seconds/month (over the 180k free tier). Googlebot hits to the robots endpoint caused 20–24 second cold starts.
  Timed-out odds API requests logged the provider API key in plaintext inside error URLs.

## Goals and non-goals

**Why now:** Container memory is at 78.7% of the 1 GiB limit, cold starts already exceed 30 seconds, and Cloud Run
billable time just crossed the monthly free tier. Fixing these before the end of the NFL season prevents out-of-memory
crashes and keeps the app well inside its $5/month budget while making every tap feel instant.

**Goals:**

- Cut slip partial and pick-board p50 latency from 1.0–1.6 seconds to under 100 ms without changing any visible UI
  behavior or analyzer rules.
- Eliminate uncompressed 300–490 KB HTML transfers on mobile connections.
- Cap non-live SSE connections so background tabs cannot hold the instance warm indefinitely, and stop crawlers from
  waking the container on robots requests.
- Redact provider API keys from all HTTP transport error messages before they reach Cloud Logging.
- Shrink the production SQLite file via vacuum, cut Litestream GCS Class A operations by roughly 3x, remove dead bucket
  prefixes, and migrate production to `us-east1` (South Carolina) to gain the GCS Always Free tier while keeping East
  Coast US latency low.
- Add zero-cost observability: a version-controlled Cloud Monitoring dashboard, four email alerts (memory pressure, 5xx
  spikes, refresh failures, and billing budget notifications), and an on-demand weekly terminal digest script so
  regressions surface before they hit users or the budget.

**Non-goals:**

- Changing analyzer rules, hit chance, price tags, Parlay grade, or construction linter behavior.
- Adding a second instance, Redis, or an external database; the app stays single-instance SQLite with Litestream.
- Moving the raw response archive into a separate database (only vacuum and optional pruning of old archive rows if
  needed after inspection).
- Changing paid Odds API or Parlay API refresh cadences (current pace is ~250 calls/month, well under free quotas).

## Decision

We will eliminate redundant odds scans and shrink response payloads in the Go server, cap idle streams and crawler
wake-ups, tune Litestream replication, and move the vacuumed database and Cloud Run service to `us-east1`.

```mermaid
flowchart LR
  subgraph Before["Before (us-east4)"]
    SSE1["SSE event"] --> P1["panel + activity + share-card<br/>(3x full slip build)"]
    P1 --> DB1["3x 17.9k-row SQLite scan<br/>1.4s p50"]
    PICK1["Pick board filter"] --> DB1
    BOT1["Crawler /robots.txt"] --> WAKE1["35s cold start<br/>236 MB full integrity restore"]
    LS1["Litestream 10s sync"] --> GCS1["us-east4 bucket (12.4 GiB)<br/>no GCS free tier"]
  end
```

```mermaid
flowchart LR
  subgraph After["After (us-east1)"]
    SSE2["SSE event<br/>(15m hard cap)"] --> P2["panel (cached odds)<br/>activity (feed only)<br/>share-card (light view)"]
    P2 --> CACHE["In-memory odds & board cache<br/>invalidated on write"]
    PICK2["Pick board filter<br/>(gzipped HTML)"] --> CACHE
    BOT2["Static /robots.txt<br/>Disallow: /"]
    LS2["Litestream 30s sync<br/>quick restore check"] --> GCS2["us-east1 bucket (vacuumed DB)<br/>GCS Always Free tier"]
  end
```

**Why this beats alternatives:** Keeping an in-memory cache inside the single-instance Go process avoids external
infrastructure (Redis or Postgres) and stays exact because every write passes through the same store. Moving to
`us-east1` instead of `us-central1` keeps East Coast US latency low (~10–25 ms) while unlocking the same GCS Always Free
tier (5 GB storage, 5k Class A ops, 50k Class B ops/month) that `us-east4` lacks. Tuning Litestream intervals and
running `VACUUM` solves cold starts, memory pressure, and GCS op costs without giving up continuous replication.

**Complexity (`medium`):** The work spans multiple packages (store caching, analyzer signal scoping, slip and pick
handlers, HTTP middleware, SSE deadlines, odds client error handling, and deployment config) and requires holding cache
invalidation and single-writer invariants across them.

**Risk (`high`):** While the Go performance, caching, compression, and security changes have strong unit and race-test
coverage, the final phase performs a live production SQLite vacuum, GCS cleanup, and region cutover where a mistake
could cause downtime or replica loss if run out of order.
