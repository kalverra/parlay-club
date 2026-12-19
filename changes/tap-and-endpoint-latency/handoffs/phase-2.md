# Phase 2: Phase 2: Non-blocking on-demand game props

## Done

### Task 4: Add `KickGameProps(ctx, gameID)` on `refresh.Service` (and the web `Refresher`…

- Added `Service.KickGameProps(ctx, gameID)` and internal `syncGameProps` helper in `internal/refresh/refresh.go` using `kickAsync` and singleflight key `"kick:props:" + gameID` so on-demand prop syncs run in the background, drain cleanly on `Shutdown`, coalesce rapid double-taps, and publish SSE topics for the game's week once on success (whether props changed or were already fresh).
- Added `KickGameProps(ctx context.Context, gameID string)` to `Refresher` in `internal/web/routes.go` and updated the test stubs in `internal/web/research_test.go`, `internal/web/pick_test.go`, `internal/web/games_test.go`, and `internal/web/share_test.go`.
- Added `TestKickGamePropsAsyncSingleFlightAndPublish` in `internal/refresh/pick_test.go` covering empty game ID no-op, cancelled caller context detachment, singleflight deduplication across 4 concurrent callers, SSE publication on changed and fresh props, and shutdown gating.

### Task 5: Update `GET /games/{id}/props` in `internal/web/games.go` and the "Load them" triggers…

- Updated `gameHandlers.props` in `internal/web/games.go` to call `h.deps.Refresh.KickGameProps(r.Context(), gameID)` asynchronously instead of blocking on `SyncGameProps`, returning an immediate inline "Loading props…" status fragment (no synchronous `Hx-Trigger: board-updated`) when `?slip=` is set and rendering cached props immediately when standalone (with `Loading: kicked` on `GamePropsView`).
- Updated `web/templates/partials.html` to switch both "Load them" triggers to `hx-swap="outerHTML"` and `hx-disabled-elt="this"`, and added an inline "Loading props…" status notice inside `game-props` when no props are cached and a background refresh was kicked.
- Updated `docs/reference/routes.md`, `docs/concepts/slips.md`, and `docs/concepts/data-refresh.md` to document the async `KickGameProps` kickoff, inline loading fragment, and SSE `board-updated` refresh.
- Updated `internal/web/games_test.go` and `internal/web/pick_test.go` to assert `KickGameProps` is invoked without blocking, no synchronous `Hx-Trigger: board-updated` is sent, and both "Load them" buttons carry `hx-swap="outerHTML"` and `hx-disabled-elt="this"`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

- Task 5 can update `GET /games/{id}/props` in `internal/web/games.go` to call `h.deps.Refresh.KickGameProps(r.Context(), gameID)` without blocking, return the inline "Loading props…" status fragment when `?slip=` is set, update the "Load them" triggers in `web/templates/partials.html`, and update `docs/reference/routes.md`, `docs/concepts/slips.md`, and `docs/concepts/data-refresh.md`.
- `go test -race -run TestKickGameProps ./internal/refresh/...` and `go test -short ./internal/web/...` both passed.

### Task 5

- Phase 3 can instrument `highlights` (`internal/web/slips.go`), `pickDock` / `pickDockData` (`internal/web/pick.go`), and `games.props` (`internal/web/games.go`) with `AddDBTiming`, `AddBoardTiming`, and context-aware `AddRenderTiming`.
- Targeted tests (`TestGameProps*`, `TestPickBoardNeverSyncsPropsOnItsOwn`, `TestPickLoadPropsPromptSitsOnTheCardAndTheDetail`) and `good-vibes docs lint` (0 errors, 20 existing warnings) passed.

## Files touched

- `docs/concepts/data-refresh.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/refresh/pick_test.go`
- `internal/refresh/refresh.go`
- `internal/web/games.go`
- `internal/web/games_test.go`
- `internal/web/pick_test.go`
- `internal/web/research_test.go`
- `internal/web/routes.go`
- `internal/web/share_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix changed: docs/reference/routes.md, generate 400ms, mod 0s, lint changed: internal/web/games.go, test 3.9s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
