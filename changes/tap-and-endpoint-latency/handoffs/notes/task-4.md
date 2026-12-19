## Done

- Added `Service.KickGameProps(ctx, gameID)` and internal `syncGameProps` helper in `internal/refresh/refresh.go` using `kickAsync` and singleflight key `"kick:props:" + gameID` so on-demand prop syncs run in the background, drain cleanly on `Shutdown`, coalesce rapid double-taps, and publish SSE topics for the game's week once on success (whether props changed or were already fresh).
- Added `KickGameProps(ctx context.Context, gameID string)` to `Refresher` in `internal/web/routes.go` and updated the test stubs in `internal/web/research_test.go`, `internal/web/pick_test.go`, `internal/web/games_test.go`, and `internal/web/share_test.go`.
- Added `TestKickGamePropsAsyncSingleFlightAndPublish` in `internal/refresh/pick_test.go` covering empty game ID no-op, cancelled caller context detachment, singleflight deduplication across 4 concurrent callers, SSE publication on changed and fresh props, and shutdown gating.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 5 can update `GET /games/{id}/props` in `internal/web/games.go` to call `h.deps.Refresh.KickGameProps(r.Context(), gameID)` without blocking, return the inline "Loading props…" status fragment when `?slip=` is set, update the "Load them" triggers in `web/templates/partials.html`, and update `docs/reference/routes.md`, `docs/concepts/slips.md`, and `docs/concepts/data-refresh.md`.
- `go test -race -run TestKickGameProps ./internal/refresh/...` and `go test -short ./internal/web/...` both passed.

## Commit

feat(refresh): add async KickGameProps method

Add non-blocking KickGameProps on refresh.Service and the web Refresher interface so on-demand prop fetches run in the background under singleflight, drain on shutdown, and publish SSE updates when finished.
