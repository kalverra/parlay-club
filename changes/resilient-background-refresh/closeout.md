# Close-out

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
