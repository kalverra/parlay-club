# Task 2 handoff

## Done

- Added `internal/web/search.go` with `GET /search/results`, reading only cached SQLite data and `board.Loader`, returning empty-query upcoming games or grouped Games, Players, and analyzer-priced Lines for a typed query.
- Added slip-context resolution that verifies group membership and falls back to browse mode for missing or foreign `slip_id` values, using only the viewer's own legs for `Picked` overlays.
- Added context-aware links and actions: slip/build game and player links, `/build/bet` primary line links, direct `POST /slips/{id}/legs` with `from=search` for open slots, Swap on at-limit slips (pick-board sheet or hub link), disabled/muted ineligible Versus rows, and `#bet-add-dialog` fallback outside an editable slip.
- Extended `addLeg` for `from=search` to answer 200 with the `search-leg-added`, `tray-updated`, `slip-updated`, and `board-updated` trigger JSON, and added the `universal-search-results` partial to `web/templates/partials.html` plus registrations in `render.go`, `nonScreenRoutes`, and the server navigation route table.
- Added `internal/web/search_test.go` covering empty and typed queries, zero paid refresh calls, slip direct-add and picked states, at-limit swap rendering, Versus rule disablement and privacy, foreign/missing slip fallbacks, and signed-out redirects.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The endpoint accepts optional boost query params (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`), echo-parses them through the pick-state field definitions, and carries them into slip/build links and swap URLs; the header wiring should forward the active pick-board boost params to `/search/results` once `Page.Search` exists.
- `from` is validated through `safeReturnPath`; when omitted the endpoint derives `/build?slip_id=...` or `/slips/{id}/pick` for slip context and `/build` otherwise. `build=1` keeps game jumps on `/build?slip_id=...&game=...`.
- Action markup already exposes `data-search-option` on result links/buttons, `data-close-search-on-add` on the `#bet-add-dialog` fallback button, and the `search-add-leg` engagement tap name is allowlisted. Phase 2 can wire open/close, keyboard navigation, and `search-leg-added` closing directly against these hooks.
- `/slips/{id}/pick/suggest`, `internal/web/suggest.go`, the old `search-suggestions` partial, and its route-table entries remain in place for Phase 3 to remove.
- The `#pick-q` inline search and `fieldQ` filtering remain untouched for Phase 3.

## Commit

feat(search): add universal search results endpoint

The header search needs one cached endpoint that can render grouped games, players, and priced lines with slip-aware actions. This adds the results handler, partial, and `from=search` add-leg response so Phase 2 can wire the dialog to a working backend without paid odds calls or Versus leg leaks.
