# Phase 4: Phase 4: Unify `GET /build` onto the game-first Pick Board shell and retire the 3-tab Slip Builder

## Done

### Task 7: Route `GET /build` through the unified `pick.html` / `#pick-body` shell with…

- Routed `GET /build` through the unified `pick.html` / `#pick-body` shell with `TabResearch` active, no back arrow, the week label, and a compact target-slip switcher (`#build-slip-select` plus `+ New draft`) in the header.
- Resolved the Build target slip with the privacy-safe workbench logic: requested `?slip_id=`, first editable open club slip, or lazily created Draft slip (also with `?draft=1`), exposing `data-slip-id` and selected `SlipOptions` on `PickPage`.
- Added a `build` flag to `pickState` so HTMX partials, hidden fields, shelf swaps, boost controls, and `#pick-state` carry build mode while `PageURL` pushes clean `/build?slip_id=...` URLs and strips the flag; `pickBoard` keeps `/slips/{id}/pick` in non-build mode.
- Kept full-page `GET /build` reads fully cached with zero `KickPickLines` / `KickPickGame` / force-refresh calls, while Boost goal presets, `boost_open=1`, signal filters, game detail, and reloads all round-trip through `/build`.
- Added end-to-end tests in `internal/web/build_unified_test.go` covering target resolution/switching, draft fallback, `/build` pushes and reloads, zero-credit Boost goals, Versus privacy, and Quick Picks batch adds; updated legacy `/build` tests to use the old explorer query alias or `/build/view` partial.

### Task 8: Retire the 3-tab Slip Builder (`For your slip` | `By game` | `Search all`)…

- Retired the 3-tab Slip Builder: removed `GET /build/view`, `GET /build/workbench`, and `/build/suggest`, deleted `web/templates/research.html`, removed `research-explore`, `research-best-fits`, `research-game-scripts`, and `build-workbench` template blocks, and deleted the dead explorer/workbench handlers plus `build_scripts.go`.
- Kept every Tier 2 research route mounted and working (`/build/bet`, `/build/bet/preview`, `/build/legs/{id}/preview`, `/build/games/{id}`, `POST /build/games/{id}/props`, `/build/players/{espnID}`, `POST /build/matches`, `/bets/add-sheet`), with stale `/build?game_id=` / `/build?player_id=` research links migrated to the Tier 2 routes.
- Pruned obsolete engagement tap names (`build-close-tray`, `build-open-tray`, `build-remove-leg`), route-walk/screen-table entries, and dead workbench dock JS.
- Added coverage proving the retired routes answer 404 and the retired pages/partials stay unmounted, while old explorer query params fall through to the unified game-first shell.
- Updated `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and `docs/reference/routes.md` to describe the unified Build entry, featured shelf, and retired Slip Builder views.

### Phase review fix

- Gave the `research-game` and `research-player` partials their own root IDs, pointed the manual match form and player market/window chips at them with `hx-swap="outerHTML"`, and removed the stale `#research-panel` targets.
- Made plain (non-HTMX) visits to `GET /build/games/{id}` and `GET /build/players/{espnID}` render full pages with a back link, while HTMX requests still get the bare fragment, and documented the behavior.
- Guarded the pick page dock, tray sheet, boost bar, dialogs, and `data-slip-id` on a resolved slip so a no-week `/build` visit renders a clean empty state with no `/slips/0` links.
- Deleted the dead Best Fit proof view models, branches, and `formatOdds` allowlist entries, trimmed `BestFitCardView` and `featuredFitCardViews`, and removed `ClassifyGameScripts` plus its tests.
- Added regression tests for full-page/fragment research sheets, research swap targets, and the no-week Build empty state; `good-vibes docs lint`, lint, and `go test -short ./...` pass.

## Deviations

### Task 7

- `GET /build` keeps a temporary compatibility dispatch (`isLegacyBuildQuery`) for old explorer-only params (`view`, `game_id`, `player_id`, `player`, `cat`, `grade`, `fit`, `legs`, `limit`) until Phase 4 Task 8 retires the 3-tab builder; bare `/build`, `?slip_id=`, `?draft=1`, and pick-state params always use the unified shell.
- Build mode is carried in `pickState` as a hidden `build=1` field and partial query param rather than a separate `BasePath` field on `PickPage`; `PageURL` removes it and sets `slip_id` on `/build` pushes.

### Task 8

- Retired the explorer-only `/build/suggest` endpoint along with the explorer templates; the pick board keeps `/slips/{id}/pick/suggest` and its shared suggestion partial.
- `POST /build/games/{id}/props` now answers with the refreshed `research-game` partial instead of the removed explorer partial, and non-HTMX `POST /build/matches` redirects to `/build`.
- The slip hub still keeps `/slips/{id}/highlights`, `starter-bases-shelf`, and `HighlightsView` because it still uses them outside the pick board/Build shell; only Build/explorer-specific code was retired.
- `seedBestFitsSlate` remains in `internal/web/build_fits_test.go` because the featured-shelf tests share it.

## Open issues

### Task 7

- The legacy 3-tab Slip Builder, `GET /build/view`, `GET /build/workbench`, `research.html`, and old highlight/starter templates still exist behind the compatibility alias for Task 8 to remove.
- `docs/reference/routes.md` still describes the old `Slip Builder` / `Starter Bases` behavior on `GET /build`; Task 8 must update it along with pruning obsolete `data-track` entries.

### Task 8

- The slip hub still renders its own legacy `highlights-strip` from `/slips/{id}/highlights`; if a later phase wants one shelf everywhere, that endpoint and `starter-bases-shelf` are the remaining legacy path.
- `GET /build/games/{id}` and `GET /build/players/{espnID}` remain HTMX partial routes; plain navigation to them renders the fragment, matching their pre-existing partial contract.

## Next-phase notes

### Task 7

- `internal/web/build_board.go` owns the unified `/build` handler (`build`, `buildPickBoard`, `resolveBuildPickTarget`); Task 8 should remove `isLegacyBuildQuery` and the old explorer-only route registrations while keeping this handler mounted at `GET /build`.
- `PickPage.FromBuild` / `PickPage.SlipOptions` drive the header switcher in `web/templates/pick.html`; the existing `[data-build-slip-select]` change handler in `web/static/app.js` navigates via the option hrefs.
- Existing tests redirected to `/build?view=...` and `/build/view` exercise the soon-to-be-retired explorer; new unified coverage lives in `internal/web/build_unified_test.go`.

### Task 8

- Build target resolution and slip-switcher option helpers remain in `internal/web/build_workbench.go`; they could be renamed or moved into `build_board.go` in a follow-up cleanup.
- `internal/web/build_fits.go` retains shared `FeaturedShelf` mapping helpers (`mapBestFitCard`, `buildAutoFinishView`, etc.) and some fields only the old templates used; `featured_shelf.go` is the only active consumer.
- `internal/research.ClassifyGameScripts` remains a tested library helper even though no web handler calls it now.

### Phase review fix

- `GET /build/games/{id}` and `GET /build/players/{espnID}` are now fragment-first routes that also answer full pages for plain visits; they stay in `nonScreenRoutes` to honor the no-`screenNames` change guard.
- The hub `#slip-highlights` route and legacy highlight templates remain for Phase 4/closure; `internal/research/scripts.go` is gone.

## Files touched

- `cmd/server/navigation_test.go`
- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/research/scripts.go`
- `internal/research/scripts_test.go`
- `internal/web/build_board.go`
- `internal/web/build_fits.go`
- `internal/web/build_fits_test.go`
- `internal/web/build_scripts.go`
- `internal/web/build_scripts_test.go`
- `internal/web/build_unified_test.go`
- `internal/web/build_workbench.go`
- `internal/web/build_workbench_test.go`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `internal/web/featured_shelf.go`
- `internal/web/games_test.go`
- `internal/web/layout_test.go`
- `internal/web/phase_timings_test.go`
- `internal/web/pick.go`
- `internal/web/pick_state.go`
- `internal/web/player_test.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/research.go`
- `internal/web/research_price_chance_test.go`
- `internal/web/research_test.go`
- `internal/web/routes_test.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`
- `internal/web/starter_bases_build_test.go`
- `internal/web/static_test.go`
- `internal/web/suggest.go`
- `internal/web/suggest_test.go`
- `internal/web/task3_display_test.go`
- `internal/web/template_price_guard_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/research.html`
- `web/templates/research_game.html`
- `web/templates/research_player.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, phase-4-review-2
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, docs/reference/routes.md, generate changed: web/static/app.css, mod 0s, lint reused, test 6.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
