## Done

- Added `internal/ingest/retry` with `Config`, `NewTransport`, and `Transport.RoundTrip` supporting per-attempt timeouts and bounded retries for idempotent `GET` requests with empty bodies.
- Implemented retries on `429`, `500`, `502`, `503`, `504`, transport errors, and per-attempt timeouts, with exponential backoff and `Retry-After` (delta-seconds and HTTP-date) capped at `MaxBackoff` and remaining parent deadline.
- Wrapped returned response bodies in `cancelOnCloseReadCloser` so streaming bodies stay alive until `Close()`, and aborted immediately with zero sleep on parent context cancellation.
- Added unit tests in `internal/ingest/retry/transport_test.go` covering retriable statuses, per-attempt timeouts, `Retry-After` parsing/capping, non-retriable requests, retry exhaustion, parent cancellation, deadline bounds, and streaming body close behavior.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 2 can wire `retry.NewTransport` around `archive.Transport` for `freeIngestClient` (10s `AttemptTimeout`) and around `timingRoundTripper` for `bulkClient` (45s `AttemptTimeout`), setting `http.Client.Timeout = 0` on those retrying clients while keeping `ingestClient` untouched for metered odds calls.
- Setting `Config.MaxRetries < 0` explicitly disables retries if ever needed; `0` defaults to 2 retries (3 total attempts).

## Commit

feat(retry): add transient HTTP retry transport

Free ingest clients previously had no retry handling on transient 429, 5xx, or per-attempt timeout errors, causing single upstream blips to put sources into 5-minute backoff. Adding a shared RoundTripper with per-attempt deadlines and bounded retries prepares free clients for resilient background refreshes without affecting metered odds calls.
