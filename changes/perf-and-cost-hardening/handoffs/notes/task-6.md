# Task 6

## Done

- Added `withGzip` middleware (`gzip.BestSpeed`, `sync.Pool` writer reuse, 1 KB minimum threshold) in `cmd/server/main.go` wrapping `newMux`, bypassing SSE streams (`/events` and `Accept: text/event-stream`), `/static/`, `HEAD`, already-encoded responses, and bodyless status codes while preserving `http.Flusher` and `Unwrap`.
- Registered an unauthenticated `GET /robots.txt` handler in `newMux` returning `User-agent: *\nDisallow: /\n` with `text/plain; charset=utf-8` and `Cache-Control: public, max-age=86400`.
- Added `TestMuxServesRobotsWithoutAuth` and `TestGzipMiddleware` in `cmd/server/main_test.go`.
- Updated `docs/reference/routes.md` to document `GET /robots.txt` and `withGzip`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(server): add gzip middleware and robots.txt

Compressing HTML responses at or above 1 KB cuts Cloud Run egress bandwidth without buffering SSE streams or static assets. Disallowing crawlers on `/robots.txt` avoids unauthenticated bot traffic against the single-instance server.
