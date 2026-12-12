# Phase 1: Phase 1: Transient HTTP retry transport for free ingest clients

## Done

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

## Deviations

### Task 2

- Removed the unused `ingestClient *http.Client` parameter from `newBulkClient` since `bulkClient` now uses `bulkIngestTimeout` directly instead of inheriting `ingestClient.Timeout`.

## Open issues

None.

## Next-phase notes

### Task 1

- Task 2 can wire `retry.NewTransport` around `archive.Transport` for `freeIngestClient` (10s `AttemptTimeout`) and around `timingRoundTripper` for `bulkClient` (45s `AttemptTimeout`), setting `http.Client.Timeout = 0` on those retrying clients while keeping `ingestClient` untouched for metered odds calls.
- Setting `Config.MaxRetries < 0` explicitly disables retries if ever needed; `0` defaults to 2 retries (3 total attempts).

### Task 2

- Phase 2 can implement the three-lane scheduler (`laneFast`, `laneWeather`, `laneBulk`) in `internal/refresh` and disable `WeatherPace` in `cmd/server/sandbox.go`.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `internal/ingest/retry/transport.go`
- `internal/ingest/retry/transport_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint reused, test reused; skipped: gv-fix (no matching files), generate (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
