## Done

- Routed `GET /build` through the unified `pick.html` / `#pick-body` shell with `TabResearch` active, no back arrow, the week label, and a compact target-slip switcher (`#build-slip-select` plus `+ New draft`) in the header.
- Resolved the Build target slip with the privacy-safe workbench logic: requested `?slip_id=`, first editable open club slip, or lazily created Draft slip (also with `?draft=1`), exposing `data-slip-id` and selected `SlipOptions` on `PickPage`.
- Added a `build` flag to `pickState` so HTMX partials, hidden fields, shelf swaps, boost controls, and `#pick-state` carry build mode while `PageURL` pushes clean `/build?slip_id=...` URLs and strips the flag; `pickBoard` keeps `/slips/{id}/pick` in non-build mode.
- Kept full-page `GET /build` reads fully cached with zero `KickPickLines` / `KickPickGame` / force-refresh calls, while Boost goal presets, `boost_open=1`, signal filters, game detail, and reloads all round-trip through `/build`.
- Added end-to-end tests in `internal/web/build_unified_test.go` covering target resolution/switching, draft fallback, `/build` pushes and reloads, zero-credit Boost goals, Versus privacy, and Quick Picks batch adds; updated legacy `/build` tests to use the old explorer query alias or `/build/view` partial.

## Deviations

- `GET /build` keeps a temporary compatibility dispatch (`isLegacyBuildQuery`) for old explorer-only params (`view`, `game_id`, `player_id`, `player`, `cat`, `grade`, `fit`, `legs`, `limit`) until Phase 4 Task 8 retires the 3-tab builder; bare `/build`, `?slip_id=`, `?draft=1`, and pick-state params always use the unified shell.
- Build mode is carried in `pickState` as a hidden `build=1` field and partial query param rather than a separate `BasePath` field on `PickPage`; `PageURL` removes it and sets `slip_id` on `/build` pushes.

## Open issues

- The legacy 3-tab Slip Builder, `GET /build/view`, `GET /build/workbench`, `research.html`, and old highlight/starter templates still exist behind the compatibility alias for Task 8 to remove.
- `docs/reference/routes.md` still describes the old `Slip Builder` / `Starter Bases` behavior on `GET /build`; Task 8 must update it along with pruning obsolete `data-track` entries.

## Next-phase notes

- `internal/web/build_board.go` owns the unified `/build` handler (`build`, `buildPickBoard`, `resolveBuildPickTarget`); Task 8 should remove `isLegacyBuildQuery` and the old explorer-only route registrations while keeping this handler mounted at `GET /build`.
- `PickPage.FromBuild` / `PickPage.SlipOptions` drive the header switcher in `web/templates/pick.html`; the existing `[data-build-slip-select]` change handler in `web/static/app.js` navigates via the option hrefs.
- Existing tests redirected to `/build?view=...` and `/build/view` exercise the soon-to-be-retired explorer; new unified coverage lives in `internal/web/build_unified_test.go`.

## Commit

feat(build): route GET /build through pick shell

The Build tab now opens the same game-first Pick Board shell, resolving the viewer's target slip privately and keeping full-page URL pushes on /build. Cached reads keep Build zero-credit while signal filters and Boost goals survive swaps and reloads.
