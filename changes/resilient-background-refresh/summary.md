---
slug: resilient-background-refresh
run: 20261212-195528-resilient-background-refresh
outcome: done
generated: 2026-12-12T20:09:44Z
---

# Run summary: resilient-background-refresh

## Outcome

- Status: done
- Branch: resilient-background-refresh
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 13m19s
- Cost: $—
- Fresh input tokens: 738678
- Cache read tokens: 6217944
- Cache write tokens: 0
- Output tokens: 90527

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 5397431 | $— |
| gemini-4-neon-medium | 1649718 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 10m37s | 80% |
| Gate checks | 15s | 2% |
| Review | 1m20s | 10% |
| Other | 1m7s | 8% |

## Phases

### Phase 1: Transient HTTP retry transport for free ingest clients

Tasks:

- [x] Add `internal/ingest/retry` with `Transport` and `Config` (idempotent `GET`-only retries on `429`/`5xx`/transient network and per-attempt timeouts, `Retry-After` delta-seconds and HTTP-date support capped at `MaxBackoff` and remaining parent deadline, `cancelOnCloseReadCloser` for streaming bodies, and immediate abort on parent context cancellation) with unit tests covering all retry, backoff, streaming, and cancellation paths.
- [x] Wire `freeIngestClient` (`retry.Transport` over `archive.Transport`, 10s per-attempt timeout) for `espn` and `weather`, update `newBulkClient` (`retry.Transport` over `timingRoundTripper`, 45s `bulkIngestTimeout`) for `nflverse`, and keep metered `odds` clients on the non-retrying `ingestClient` in `cmd/server/main.go`, updating `cmd/server/main_test.go` to verify retry isolation and timeouts.

Phase totals: 2 checkpoints, 4m46s, $—, 1894692 input / 32842 output / 1697331 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/ingest/retry` with `Transport` and `Config` (idempotent `GET`-only…

- Added `internal/ingest/retry` with `Config`, `NewTransport`, and `Transport.RoundTrip` supporting per-attempt timeouts and bounded retries for idempotent `GET` requests with empty bodies.
- Implemented retries on `429`, `500`, `502`, `503`, `504`, transport errors, and per-attempt timeouts, with exponential backoff and `Retry-After` (delta-seconds and HTTP-date) capped at `MaxBackoff` and remaining parent deadline.
- Wrapped returned response bodies in `cancelOnCloseReadCloser` so streaming bodies stay alive until `Close()`, and aborted immediately with zero sleep on parent context cancellation.
- Added unit tests in `internal/ingest/retry/transport_test.go` covering retriable statuses, per-attempt timeouts, `Retry-After` parsing/capping, non-retriable requests, retry exhaustion, parent cancellation, deadline bounds, and streaming body close behavior.

### Task 2: Wire `freeIngestClient` (`retry.Transport` over `archive.Transport`, 10s per-attempt…

- Added `bulkIngestTimeout` (45s) and `newFreeIngestClient` in `cmd/server/main.go`, wrapping `ingestClient.Transport` (`archive.Transport`) with `retry.NewTransport` and a 10s per-attempt timeout (`http.Client.Timeout = 0`).
- Updated `newBulkClient` to wrap `timingRoundTripper` with `retry.NewTransport` using `bulkIngestTimeout` (45s) and `http.Client.Timeout = 0`.
- Wired `espn` and `weather` to `freeIngestClient`, `nflverse` to `bulkClient`, and kept metered `odds` clients (`Lines`, `FallbackLines`) on the non-retrying `ingestClient` in `newProdServices`.
- Updated `TestRefreshArchivesEveryIngestCall` and added `TestIngestClientRetryIsolationAndTimeouts` in `cmd/server/main_test.go` to verify retries, 2xx-only archiving, timeouts, and zero retries on metered odds clients.

### Phase 2: Three-lane bounded refresh scheduler and docs

Tasks:

- [x] Add `sourceLane` (`laneFast`, `laneWeather`, `laneBulk`) and per-source `timeout` to `source` in `internal/refresh`, assign `weatherSource` to `laneWeather` and `nflverseSource` to `laneBulk` with `bulkSyncTimeout` (90s), replace unbounded loops in `Kick`/`RunOnce` and mixed pooling in `RunPrefill` with `runScheduledSources` (4-worker fast pool, serialized weather worker with skip-aware `weatherPace`, isolated bulk lane), disable weather pace in `cmd/server/sandbox.go`, and add unit tests for concurrency caps, skip-aware weather pacing, bulk timeout isolation, and shutdown cancellation.
- [x] Update `docs/concepts/data-refresh.md` to document the three-lane scheduler (`Kick`, `RunPrefill`, `RunOnce`), Open-Meteo pacing, `nflverse`'s 90s bulk source timeout / 45s per-attempt HTTP timeout, and free-source transient retry rules (explicitly excluding metered odds calls).

Phase totals: 3 checkpoints, 8m7s, $—, 4925995 input / 54105 output / 4419725 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `sourceLane` (`laneFast`, `laneWeather`, `laneBulk`) and per-source `timeout` to…

- Added `sourceLane` (`laneFast`, `laneWeather`, `laneBulk`), per-source `timeout`, `fastSourceConcurrency` (4), `bulkSyncTimeout` (90s), `defaultWeatherPace` (250ms), `DisableWeatherPace`, and `Deps.WeatherPace` to `internal/refresh/refresh.go`.
- Assigned `weatherSource` to `laneWeather` in `internal/refresh/sources.go` and `nflverseSource` to `laneBulk` with `bulkSyncTimeout` in `internal/refresh/nflverse.go`.
- Replaced unbounded goroutine fan-out in `Kick`/`RunOnce` and mixed pooling in `RunPrefill` with `runScheduledSources`, featuring a 4-worker fast pool, serialized weather worker with skip-aware `sleepPace`, and isolated bulk lane, while disabling weather pacing in `cmd/server/sandbox.go`.
- Added `internal/refresh/scheduler_test.go` covering lane concurrency caps, bulk non-blocking isolation, skip-aware weather pacing, bulk timeout isolation, and immediate shutdown cancellation during pace sleep.

### Task 4: Update `docs/concepts/data-refresh.md` to document the three-lane scheduler (`Kick`…

- Updated `docs/concepts/data-refresh.md` to document `runScheduledSources` and its three concurrent lanes (`laneFast` 4-worker pool at 30s, serialized `laneWeather` at 30s, isolated `laneBulk` at 90s) across `Kick`, `RunPrefill`, and `RunOnce`.
- Documented skip-aware Open-Meteo pacing (250ms inter-request gap after executed fetches, 0ms for skipped/fresh games, disabled in sandbox).
- Documented `nflverse`'s 90s `bulkSyncTimeout` and 45s `bulkIngestTimeout` per-attempt HTTP timeout.
- Documented `retry.Transport` rules for free ingest clients (`espn`, `weather`, `nflverse`)—including `GET`-only eligibility, `429`/`5xx`/timeout retries, `Retry-After` respect, archive ordering, and immediate cancellation—while explicitly stating that metered odds clients use the non-retrying `ingestClient`.

## Final gate

- Rounds used: 0; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
