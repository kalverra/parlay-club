## Done

- Added `bulkIngestTimeout` (45s) and `newFreeIngestClient` in `cmd/server/main.go`, wrapping `ingestClient.Transport` (`archive.Transport`) with `retry.NewTransport` and a 10s per-attempt timeout (`http.Client.Timeout = 0`).
- Updated `newBulkClient` to wrap `timingRoundTripper` with `retry.NewTransport` using `bulkIngestTimeout` (45s) and `http.Client.Timeout = 0`.
- Wired `espn` and `weather` to `freeIngestClient`, `nflverse` to `bulkClient`, and kept metered `odds` clients (`Lines`, `FallbackLines`) on the non-retrying `ingestClient` in `newProdServices`.
- Updated `TestRefreshArchivesEveryIngestCall` and added `TestIngestClientRetryIsolationAndTimeouts` in `cmd/server/main_test.go` to verify retries, 2xx-only archiving, timeouts, and zero retries on metered odds clients.

## Deviations

- Removed the unused `ingestClient *http.Client` parameter from `newBulkClient` since `bulkClient` now uses `bulkIngestTimeout` directly instead of inheriting `ingestClient.Timeout`.

## Open issues

None.

## Next-phase notes

- Phase 2 can implement the three-lane scheduler (`laneFast`, `laneWeather`, `laneBulk`) in `internal/refresh` and disable `WeatherPace` in `cmd/server/sandbox.go`.

## Commit

feat(server): wire retry transports for free ingest clients

Transient 429, 5xx, and attempt timeouts on free ESPN, Open-Meteo, and nflverse endpoints previously failed immediately into 5-minute backoff, and nflverse inherited a 10s timeout. Wrapping free and bulk transports with bounded retries and a 45s nflverse attempt timeout improves cold-start reliability while keeping metered odds clients retry-free.
