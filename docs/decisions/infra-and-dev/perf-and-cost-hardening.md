---
id: adr-perf-and-cost-hardening
title: Performance and GCP cost hardening
type: decision
summary: Cut slip and pick-board latency by an order of magnitude, cap background SSE and bot wake-ups, shrink and tune Litestream replication, and migrate production from us-east4 to us-east1 for the GCS Always Free tier.
area: infra-and-dev
touched:
    - .gitignore
    - cmd/server
    - deploy
    - deploy/monitoring
    - internal/analyzer
    - internal/board
    - internal/db
    - internal/ingest/odds
    - internal/live
    - internal/web
    - mise.toml
    - scripts
related:
    - database-recovery
    - deploy
    - gcp-setup
    - live-updates
    - persistence
    - routes
closed: "2026-12-09"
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

## Overview

```mermaid
flowchart LR
  subgraph Before["Before (us-east4)"]
    SSE1["SSE event<br/>(no hard cap)"] --> P1["panel + activity + share-card<br/>(3x full slip build)"]
    P1 --> DB1["3x 17.9k-row SQLite scan<br/>1.4s p50"]
    PICK1["Pick board & dock<br/>(uncompressed HTML)"] --> DB1
    BOT1["Crawler /robots.txt"] --> WAKE1["35s cold start<br/>244 MiB full integrity restore"]
    LS1["Litestream 10s sync / 5m L1"] --> GCS1["us-east4 bucket (12.4 GiB)<br/>no GCS free tier"]
  end

  subgraph After["After (us-east1)"]
    SSE2["SSE event<br/>(15m non-live hard cap)"] --> P2["panel (scoped signals)<br/>activity (feed only)<br/>share-card (trimmed + scoped)"]
    P2 --> CACHE["In-memory odds & board cache<br/>(commit-invalidated)"]
    PICK2["Pick board & dock<br/>(gzipped HTML)"] --> CACHE
    BOT2["Static /robots.txt<br/>Disallow: / (no auth)"]
    ODDS["Odds API client<br/>(apiKey redacted on errors)"]
    LS2["Litestream 30s sync / 15m L1<br/>quick restore check"] --> GCS2["us-east1 bucket (119 MiB DB)<br/>GCS Always Free + alerts & stats"]
  end
```

## Consequences

- **Easier:** Slip refreshes and pick-board filtering avoid repeated full-week SQLite scans: `/activity` reads only the
  activity feed, `LoadSlipSignals` scopes odds to the slip's games, `Store.OddsForWeek` and `pickBoardRows` serve
  in-memory cached slices, and HTML responses >= 1 KB are gzipped.
- **Easier:** Staying within GCP's free tiers: `us-east1` unlocks the GCS Always Free tier, 30s Litestream sync and 15m
  L1 compaction cut GCS Class A operations roughly 3x, the 15-minute non-live SSE cap prevents idle tabs from holding
  the container warm, and unauthenticated `/robots.txt` stops crawler cold starts.
- **Easier:** Faster cold starts and wider memory headroom after pruning and vacuuming `parlay.db` from 244 MiB to 119
  MiB (103.2 MiB LTX snapshot) and switching restore to `-integrity-check quick`.
- **Easier:** Spotting latency, memory, failure, or spend regressions early via the 6-panel Cloud Monitoring dashboard,
  four email alerts (memory >70%, 5xx spikes, refresh/prefill failures, billing budget), and `mise run stats`.
- **Easier:** Reading transport error logs safely because `*url.Error` failures from the Odds API client redact `apiKey`
  query parameters before logging.
- **Harder:** Maintaining cache coherence in `internal/db`: any future write path that mutates `odds` (beyond
  `UpsertOdds` and `SaveManualPlayerMatch`) must mark `txOddsDirty` and invalidate `oddsCache` after commit or risk
  serving stale lines until restart.
- **Harder:** Keeping non-live tabs passively connected for long stretches: streams now close with `bye` at 15 minutes
  even while updates arrive, requiring the next interaction to reconnect.
- **Harder:** Running local Litestream replica commands without Application Default Credentials; operators must either
  configure ADC or mirror objects through `gcloud storage cp` with a local `file://` replica.
- **Revisit:** Automate or schedule periodic `api_responses` / `api_bodies` pruning and `VACUUM` if ESPN polling
  snapshots grow `parlay.db` back toward 200 MiB during the season.
- **Revisit:** Check whether `Store.OddsForGames` should also consult `oddsCache` if per-slip signal queries ever become
  a bottleneck under higher concurrency.

## Alternatives considered

- **External cache or database (Redis or Postgres):** Rejected because the app runs on a single Cloud Run instance with
  one SQLite writer; an in-process cache invalidated on commit stays strictly consistent with zero added services or
  monthly cost.
- **Migrating to `us-central1` instead of `us-east1`:** Both regions provide the GCS Always Free tier, but `us-east1`
  keeps East Coast US latency low (~10–25 ms) for the user base.
- **Splitting `api_bodies` into a separate SQLite file:** Rejected because pruning `api_responses` older than 7 days
  (keeping the latest row per `(source, key)`) and running `VACUUM` shrank `parlay.db` from 244 MiB to 119 MiB without
  complicating Litestream replication.
- **Dropping `LoadSlipSignals` and split-line badges from `/share-card`:** Rejected after template audit showed
  `slip-share-view` renders `slip-review`, leg review pills, and split-line badges; keeping them on top of
  `Store.OddsForGames` preserved exact HTML equivalence without full-week scans.
- **Running `VACUUM` alone without pruning `api_responses`:** Tested on a restored production copy and rejected because
  `freelist_count` was only 3 pages (12 KiB), shrinking the 244 MiB file to 242 MiB; pruning old archive rows was
  required to get under 150 MiB.

## Implementation notes

- **`shareCard` kept `LoadSlipSignals`:** The initial design planned to skip `LoadSlipSignals` and split-line lookups in
  `/share-card`, but `slip-share-view` renders review pills and split-line badges. `shareCardData` trims the unused
  extras (`activity`, `votes`, `siblingSlips`, share-token writes, kickoff/highlights) while relying on
  `Store.OddsForGames` scoping.
- **Additional cache paths caught in review:** `SaveManualPlayerMatch` also backfills `odds` and was wired into
  `oddsCache` invalidation alongside `UpsertOdds`. `pickDockData` was also moved onto the shared `pickBoardRows` cache
  with lazy roster loading on cache misses.
- **Production bloat came from live archive rows, not freelist space:** Restoring `parlay-recovered-20261130` showed 244
  MiB with 206.4 MiB compressed in `api_bodies` (195.9 MiB from ESPN scoreboard and summary polling). Pruning
  `api_responses` older than 7 days (keeping the latest row per `(source, key)`) and deleting orphaned `api_bodies`
  before `VACUUM` brought the database to 119 MiB with all user, group, slip, leg, and week data intact.
- **Manual cutover build and local `file://` seed:** Because the worktree changes were not yet merged to `main` and
  local `litestream` lacked Application Default Credentials, the `us-east1` cutover built and pushed the `linux/amd64`
  image directly from the worktree and seeded `gs://parlay-club-parlay-litestream-east1/parlay.db/` by replicating to a
  local `file://` directory and uploading via `gcloud storage cp -r`.
- **TLS certificate pending at cutover:** `parlay.hamricklabs.io` was mapped to `us-east1` (`DomainRoutable: True`,
  `CertificatePending`), so legacy `us-east4` resources were kept until Google-managed TLS issuance finishes.
- **Cache-invalidation contract:** `Store.oddsCache` shares pointer-backed state across `WithLogger` and `Tx` copies,
  bypasses the cache inside open transactions, and invalidates only after `tx.Commit()` succeeds.

## Follow-ups

- Confirm `https://parlay.hamricklabs.io/readyz` returns `200 ok` once Google-managed TLS provisioning finishes in
  `us-east1`, then delete the drained `us-east4` Cloud Run service, `us-east4` Artifact Registry repo, and legacy
  `gs://parlay-club-parlay-litestream` bucket (retaining the pre-vacuum backup in
  `gs://parlay-club-parlay-litestream-east1/backups/` until 24 hours of clean traffic).
- Run `deploy/monitoring/apply.sh` and `mise run stats` against the live `us-east1` deployment after merge to confirm
  the dashboard, all four email alerts, <100 ms p50 partial latencies, <5s cold starts, and monthly spend projections.
- Propose automatic retention pruning for `api_responses` / `api_bodies` (especially ESPN polling snapshots) if
  `mise run stats` shows `parlay.db` growing back toward 200 MiB.
