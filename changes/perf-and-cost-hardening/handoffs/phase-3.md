# Phase 3: Phase 3: Cap non-live SSE streams, gzip HTML, add `/robots.txt`, and redact API keys

## Done

### Task 5: Add a 15-minute `maxIdleLifetime` hard cap on non-live streams in…

- Added `maxIdleLifetime` (15 minutes) to `internal/live/stream.go` and armed a non-resetting `maxDeadline` timer for non-live streams in `ServeSlipWithOptions` that emits `event: bye` and closes the stream when it fires.
- Added `TestStreamSaysByeAtMaxIdleLifetime` in `internal/live/stream_test.go` using `fakeClock`, verifying that repeated `slip-updated` and `board-updated` events do not prevent the 15-minute hard cap from closing a non-live stream with `bye`.
- Updated `docs/concepts/live-updates.md` to document the 15-minute `maxIdleLifetime` hard cap on non-live streams.

### Task 6: Add response gzip middleware (bypassing SSE) and an unauthenticated `GET /robots.txt`…

- Added `withGzip` middleware (`gzip.BestSpeed`, `sync.Pool` writer reuse, 1 KB minimum threshold) in `cmd/server/main.go` wrapping `newMux`, bypassing SSE streams (`/events` and `Accept: text/event-stream`), `/static/`, `HEAD`, already-encoded responses, and bodyless status codes while preserving `http.Flusher` and `Unwrap`.
- Registered an unauthenticated `GET /robots.txt` handler in `newMux` returning `User-agent: *\nDisallow: /\n` with `text/plain; charset=utf-8` and `Cache-Control: public, max-age=86400`.
- Added `TestMuxServesRobotsWithoutAuth` and `TestGzipMiddleware` in `cmd/server/main_test.go`.
- Updated `docs/reference/routes.md` to document `GET /robots.txt` and `withGzip`.

### Task 7: Redact `apiKey` query values from `*url.Error` transport errors in…

- Added `redactURLError` and `redactAPIKey` in `internal/ingest/odds/client.go` and applied `redactURLError` to request-build and `httpClient.Do` errors in `Client.get` so `*url.Error.URL` replaces any `apiKey` query value with `REDACTED` while preserving wrapped sentinel errors.
- Added `TestClientRedactsAPIKeyFromTransportErrors` in `internal/ingest/odds/client_test.go` verifying that a canceled request preserves `context.Canceled` and does not expose `testAPIKey` in `err.Error()` or `url.Error.URL`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `docs/concepts/live-updates.md`
- `docs/reference/routes.md`
- `internal/ingest/odds/client.go`
- `internal/ingest/odds/client_test.go`
- `internal/live/stream.go`
- `internal/live/stream_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, task-7
- Verify: verify passed: generate 400ms, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
