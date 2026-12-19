## Done

- Updated `gameHandlers.props` in `internal/web/games.go` to call `h.deps.Refresh.KickGameProps(r.Context(), gameID)` asynchronously instead of blocking on `SyncGameProps`, returning an immediate inline "Loading props…" status fragment (no synchronous `Hx-Trigger: board-updated`) when `?slip=` is set and rendering cached props immediately when standalone (with `Loading: kicked` on `GamePropsView`).
- Updated `web/templates/partials.html` to switch both "Load them" triggers to `hx-swap="outerHTML"` and `hx-disabled-elt="this"`, and added an inline "Loading props…" status notice inside `game-props` when no props are cached and a background refresh was kicked.
- Updated `docs/reference/routes.md`, `docs/concepts/slips.md`, and `docs/concepts/data-refresh.md` to document the async `KickGameProps` kickoff, inline loading fragment, and SSE `board-updated` refresh.
- Updated `internal/web/games_test.go` and `internal/web/pick_test.go` to assert `KickGameProps` is invoked without blocking, no synchronous `Hx-Trigger: board-updated` is sent, and both "Load them" buttons carry `hx-swap="outerHTML"` and `hx-disabled-elt="this"`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 can instrument `highlights` (`internal/web/slips.go`), `pickDock` / `pickDockData` (`internal/web/pick.go`), and `games.props` (`internal/web/games.go`) with `AddDBTiming`, `AddBoardTiming`, and context-aware `AddRenderTiming`.
- Targeted tests (`TestGameProps*`, `TestPickBoardNeverSyncsPropsOnItsOwn`, `TestPickLoadPropsPromptSitsOnTheCardAndTheDetail`) and `good-vibes docs lint` (0 errors, 20 existing warnings) passed.
