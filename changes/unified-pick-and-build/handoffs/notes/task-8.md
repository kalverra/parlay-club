## Done

- Retired the 3-tab Slip Builder: removed `GET /build/view`, `GET /build/workbench`, and `/build/suggest`, deleted `web/templates/research.html`, removed `research-explore`, `research-best-fits`, `research-game-scripts`, and `build-workbench` template blocks, and deleted the dead explorer/workbench handlers plus `build_scripts.go`.
- Kept every Tier 2 research route mounted and working (`/build/bet`, `/build/bet/preview`, `/build/legs/{id}/preview`, `/build/games/{id}`, `POST /build/games/{id}/props`, `/build/players/{espnID}`, `POST /build/matches`, `/bets/add-sheet`), with stale `/build?game_id=` / `/build?player_id=` research links migrated to the Tier 2 routes.
- Pruned obsolete engagement tap names (`build-close-tray`, `build-open-tray`, `build-remove-leg`), route-walk/screen-table entries, and dead workbench dock JS.
- Added coverage proving the retired routes answer 404 and the retired pages/partials stay unmounted, while old explorer query params fall through to the unified game-first shell.
- Updated `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and `docs/reference/routes.md` to describe the unified Build entry, featured shelf, and retired Slip Builder views.

## Deviations

- Retired the explorer-only `/build/suggest` endpoint along with the explorer templates; the pick board keeps `/slips/{id}/pick/suggest` and its shared suggestion partial.
- `POST /build/games/{id}/props` now answers with the refreshed `research-game` partial instead of the removed explorer partial, and non-HTMX `POST /build/matches` redirects to `/build`.
- The slip hub still keeps `/slips/{id}/highlights`, `starter-bases-shelf`, and `HighlightsView` because it still uses them outside the pick board/Build shell; only Build/explorer-specific code was retired.
- `seedBestFitsSlate` remains in `internal/web/build_fits_test.go` because the featured-shelf tests share it.

## Open issues

- The slip hub still renders its own legacy `highlights-strip` from `/slips/{id}/highlights`; if a later phase wants one shelf everywhere, that endpoint and `starter-bases-shelf` are the remaining legacy path.
- `GET /build/games/{id}` and `GET /build/players/{espnID}` remain HTMX partial routes; plain navigation to them renders the fragment, matching their pre-existing partial contract.

## Next-phase notes

- Build target resolution and slip-switcher option helpers remain in `internal/web/build_workbench.go`; they could be renamed or moved into `build_board.go` in a follow-up cleanup.
- `internal/web/build_fits.go` retains shared `FeaturedShelf` mapping helpers (`mapBestFitCard`, `buildAutoFinishView`, etc.) and some fields only the old templates used; `featured_shelf.go` is the only active consumer.
- `internal/research.ClassifyGameScripts` remains a tested library helper even though no web handler calls it now.

## Commit

refactor(build): retire the 3-tab Slip Builder

Build now renders the unified game-first pick shell with the target-slip switcher and featured shelf, so the parallel explorer, workbench, and legacy templates were dead weight and stale routes. Removing them keeps Tier 2 research routes working and docs aligned with one Build surface.
