# Task 6

## Done

- Added `RefreshToken` (`REFRESH_TOKEN`) and `RefreshQueue` (`REFRESH_QUEUE`, falling back to `REMINDER_QUEUE` when unset or blank) to `internal/config.Config` with unit tests in `internal/config/config_test.go`.
- Added `newRefreshHandler` serving `POST /internal/refresh` outside auth/CSRF middleware in `cmd/server/main.go` with fail-closed constant-time bearer auth (`404` when empty, `401` on invalid token, `503` in sandbox mode or nil runner, `200` `{"status":"ok"}` on completion, `500` on fatal error), bounded by `refreshTaskTimeout = 3m` and linked to `stopCtx`.
- Added `refreshDispatcher` in `cmd/server/main.go` with a 60s in-memory cooldown, 2s enqueue timeout, `refresh-<unix/60>` task key, `DispatchDeadline = 3m`, silent `ErrAlreadyExists` handling, and in-process `refresher.Kick` fallback with cooldown rollback on non-409 enqueue failures.
- Wired `refreshDispatcher.Dispatch` into `cmd/server` only when `cfg.IsProd() && !cfg.Sandbox` and both `RefreshQueue` and `RefreshToken` are set; updated `kickOnPage` to run dispatch concurrently with `next.ServeHTTP` and wait for completion before returning.
- Updated `newMux` call sites across `cmd/server/*_test.go` and added unit tests in `cmd/server/refresh_test.go` covering `POST /internal/refresh`, route placement, `refreshDispatcher`, and overlapping `kickOnPage` execution.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 7 can add `refresh-token` / `REFRESH_QUEUE` wiring to `deploy/setup.sh`, `deploy/preflight.sh`, and `deploy/deploy.sh`, and update `ARCHITECTURE.md`, `AGENTS.md`, `docs/concepts/data-refresh.md`, `docs/reference/config.md`, and `docs/reference/routes.md`.

## Commit

feat(server): dispatch refreshes via Cloud Tasks

On Cloud Run request-based billing, detached goroutines from GET / get throttled once the page response closes. Routing page-load kicks through a deduplicated Cloud Task to POST /internal/refresh keeps background refreshes running at full CPU while falling back cleanly to in-process kicks when unconfigured or on enqueue failure.
