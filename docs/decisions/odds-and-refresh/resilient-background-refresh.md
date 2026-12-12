---
id: adr-resilient-background-refresh
title: Resilient background refresh and bounded concurrency
type: decision
summary: Resilient background refresh and bounded concurrency
area: odds-and-refresh
touched:
    - cmd/server
    - internal/ingest/retry
    - internal/refresh
related:
    - data-refresh
closed: "2026-12-12"
---

# Resilient background refresh and bounded concurrency

## Context

Opening the site after a Cloud Run scale-to-zero triggers a background refresh pass (`Kick`) that launches every stale
free data source at once with no concurrency limit. Cold starts happen multiple times a day between visits during the
NFL week. Over four days (Dec 9–12, 2026), that behavior produced 5 `Parlay Club — Refresh failures` alerts and 51
failure logs across three failure modes:

- **SQLite and timeout pileups:** On Dec 11, a cold-start visit launched ~65+ concurrent ESPN roster, game summary,
  player gamelog, and grading tasks (`Kick` and `RunOnce` fan out unbounded). They contended on SQLite's single writer
  connection (up to 4.5s–8s transactions) and saturated the cold container, causing 34 failures in one minute
  (`Client.Timeout` and 30s `context deadline exceeded`). Users hit slower page loads behind the write locks and see
  missing weather, injury, or usage data while failed sources sit in 5-minute backoff.
- **Open-Meteo burst `429`s:** On Dec 12, firing outdoor game weather requests simultaneously on cold start—including
  inside `RunPrefill`, which already bounds free sources to 4 workers—triggered `429 Too Many Requests` errors from
  Open-Meteo's `/v1/forecast` endpoint.
- **Bulk CSV timeouts:** On Dec 7, 9, and 10, `nflverse` season syncs (including inside game-day `RunPrefill`) timed out
  under both the shared 10-second per-request HTTP timeout and the shared 30-second per-source deadline while
  downloading and upserting five season CSVs.

Because the refresh failure alert fires on a single failure in 15 minutes, every cold-start burst or transient upstream
hiccup pages the owner even when a later visit would succeed.

## Goals and non-goals

**Why now:** Every cold-start visit during the NFL week risks partial data loads, SQLite lock contention, and noisy
alert emails.

**Goals:**

- Bound free-source concurrency across `Kick`, `RunPrefill`, and `RunOnce` with a shared small fast-source worker pool
  so cold-start passes do not overwhelm SQLite, container CPU, or upstream rate limits.
- Serialize and pace Open-Meteo weather fetches with a short inter-request gap so opening the site never triggers `429`
  bursts while still finishing an entire slate of outdoor games in a few seconds.
- Isolate `nflverse` in its own single bulk lane with longer per-request and per-source timeouts (fitting inside
  `RunPrefill`'s 2-minute sweep and Cloud Scheduler's 3-minute ceiling) so bulk CSV downloads finish reliably without
  blocking fast ESPN, weather, or grading updates.
- Add bounded transient retries with capped backoff (plus `Retry-After` respect on `429`) to free/unmetered upstream
  fetchers (ESPN, Open-Meteo, and `nflverse`), cancelling immediately on shutdown or deadline and still failing soft
  into 5-minute source backoff when an upstream stays down.

**Non-goals:**

- Changing paid Odds API or Parlay API credit floors, pre-fill schedules, pick-time sync rules, or adding automatic
  retries to metered odds calls (retrying a timed-out paid request risks double-spending scarce credits).
- Changing live-stream (`SyncLive`), pick-time (`KickPickLines` / `KickPickGame`), or slip-lock enrichment
  (`KickSlipExportEnrich`) concurrency or timeouts, which are already narrow and bounded.
- Replacing `nflverse` or Open-Meteo with different providers, or rewriting Open-Meteo into multi-location batched URLs
  (which would break per-game kickoff windows, per-game staleness and archive keys, and sandbox replay fixtures).
- Splitting `nflverse`'s atomic SQLite transaction or changing Cloud Run CPU-throttling/billing settings.
- Silencing or relaxing the `Parlay Club — Refresh failures` alert policy (fixing the root causes should keep real
  failures rare).

## Decision

Route every free-source refresh pass (`Kick`, `RunPrefill`, and `RunOnce`) through three coordinated lanes—a small
bounded worker pool for fast ESPN/grade sources, a serialized paced queue for Open-Meteo weather, and an isolated bulk
lane with longer HTTP and source timeouts for `nflverse`—and add bounded transient retries to free/unmetered upstream
HTTP calls.

### Before

```mermaid
flowchart LR
  PASS["Kick / RunOnce<br/>(unbounded)"] -->|"65+ concurrent"| WORK["All free sources<br/>(10s HTTP, 30s source, no retries)"]
  PRE["RunPrefill<br/>(4 workers)"] -->|"4 concurrent"| WORK
  WORK -->|"lock contention"| DB[("SQLite")]
  WORK -->|"429 burst"| METEO["Open-Meteo"]
  WORK -->|"10s / 30s timeout"| NFL["nflverse CSVs"]
```

### After

```mermaid
flowchart LR
  PASS["Kick / RunPrefill / RunOnce"] -->|"bounded pool"| FAST["ESPN + Grade<br/>(30s source, transient retry)"]
  PASS -->|"serialized + paced"| METEO["Open-Meteo<br/>(30s source, 429 + transient retry)"]
  PASS -->|"isolated bulk lane"| NFL["nflverse CSVs<br/>(longer HTTP + source timeout, transient retry)"]
  FAST --> DB[("SQLite")]
  METEO --> DB
  NFL --> DB
```

Using three dedicated lanes with short, capped retries beats raising the global `30s` timeout, because a higher global
timeout would still let 65+ goroutines hold SQLite locks and trip Open-Meteo `429`s. Pacing per-game Open-Meteo calls
beats multi-location batching because games have distinct kickoff windows and staleness schedules, and per-game URLs
preserve `weather:{gameID}` archiving and sandbox replay fixtures while completing a full outdoor slate in ~3–4 seconds.
Keeping retry budgets tight and backoff short keeps background passes fast enough to finish before Cloud Run throttles
idle CPU after a response, and shutdown cancellation ends any retry or pacing sleep without logging an outage. Metered
odds clients stay retry-free so a timeout cannot double-charge credits. It also beats hiding errors behind a higher
alert threshold, because real data freshness problems would go unnoticed.

`complexity` is `medium` because the change coordinates concurrency limits, per-provider pacing, bulk timeouts, retry
backoff, and shutdown cancellation across the refresh runner and free ingest HTTP clients without breaking single-flight
deduplication or sandbox replay. `risk` is `medium` because mistakes in worker pooling, retry loops, or timeouts could
stall background syncs, hold Cloud Run instances open longer, or contend with SQLite writes, though existing unit,
shutdown, and replay tests cover the refresh lifecycle.

## Overview

```mermaid
flowchart LR
  PASS["Kick / RunPrefill / RunOnce"] --> SCHED["runScheduledSources"]
  SCHED -->|"laneFast (4 workers, 30s)"| FREE["freeIngestClient (10s attempt, 2 retries)"]
  SCHED -->|"laneWeather (1 worker, 250ms pace, 30s)"| FREE
  SCHED -->|"laneBulk (1 worker, 90s)"| BULK["bulkClient (45s attempt, 2 retries)"]
  FREE --> ARCH["archive.Transport"]
  ARCH --> ESPN["ESPN + Grade"]
  ARCH --> METEO["Open-Meteo"]
  BULK --> TIME["timingRoundTripper"]
  TIME --> NFL["nflverse CSVs"]
  ODDS_CALL["Prefill / Pick / Enrich"] --> ODDS_C["ingestClient (10s, no retry)"]
  ODDS_C --> ARCH
  ARCH --> ODDS["Parlay + The Odds API"]
  ESPN --> DB[("SQLite")]
  METEO --> DB
  NFL --> DB
  ODDS --> DB
```

## Consequences

- **Easier:** Cold-start `Kick`, `RunPrefill`, and `RunOnce` passes no longer overwhelm SQLite's single writer or trip Open-Meteo `429` bursts, and transient `429`/`5xx`/timeout errors on free sources recover in-pass instead of entering 5-minute backoff.
- **Easier:** `nflverse` bulk CSV syncs run in an isolated `laneBulk` with 90s source and 45s per-attempt HTTP timeouts without blocking fast ESPN or weather updates.
- **Harder:** A cold-start pass with many due outdoor games takes ~3–4s longer to finish weather due to the 250ms inter-request pace, and a downed free upstream spends up to two short retry backoffs (or capped `Retry-After` within the remaining deadline) before failing into backoff.
- **Harder:** Retrying clients (`freeIngestClient`, `bulkClient`) must leave `http.Client.Timeout = 0` so `retry.Transport` owns per-attempt deadlines; setting `Client.Timeout` would cancel the entire `Do` call on the first timeout.
- **Revisit:** Tune `fastSourceConcurrency` (4) or `defaultWeatherPace` (250ms) if SQLite write contention or Open-Meteo rate limits change, or revisit `bulkSyncTimeout` (90s) and `bulkIngestTimeout` (45s) if `nflverse` season CSVs grow significantly.

## Alternatives considered

- **Raising the global 30s source timeout:** Rejected because 65+ concurrent goroutines would still contend on SQLite's single writer and trip Open-Meteo `429` bursts.
- **Multi-location batched Open-Meteo URLs:** Rejected because games have distinct kickoff windows and staleness schedules, and per-game URLs are needed to preserve `weather:{gameID}` archive keys and sandbox replay fixtures.
- **Retrying metered odds clients or using `http.Client.Timeout`:** Rejected because retrying timed-out paid requests risks double-spending scarce API credits, and `http.Client.Timeout` cancels the request context across all attempts.
- **Relaxing the `Parlay Club — Refresh failures` alert policy:** Rejected because it would mask real data freshness outages rather than fixing the cold-start failure modes.

## Implementation notes

- **Plan deviation:** `newBulkClient` in `cmd/server/main.go` dropped its unused `ingestClient *http.Client` parameter because `bulkClient` now sets `bulkIngestTimeout` (45s) on `retry.Transport` with `http.Client.Timeout = 0` rather than copying `ingestClient.Timeout`.
- **Limits:** `retry.Transport` only retries `GET` requests with empty bodies (`nil` or `http.NoBody`), defaults `MaxRetries: 0` to 2 retries (negative values disable retries), and wraps returned bodies in `cancelOnCloseReadCloser` so streaming CSV reads stay live until `Close()`. Sandbox mode disables `WeatherPace` to keep replay instant.

## Follow-ups

None.
