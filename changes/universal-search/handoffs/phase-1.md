# Phase 1: Phase 1: Unified cached search engine and `GET /search/results` endpoint

## Done

### Task 1: Extend `internal/board/search.go` to return empty-query upcoming games plus ranked…

- Added `board.Search` plus `SearchInput`, `SearchResult`, and `LineSuggestion` in `internal/board/search.go`. An empty query returns up to 5 upcoming games ordered by kickoff; typed queries reuse the existing offensive-first player/game ranking (with nflverse aliases) at search defaults of 6 players and 4 games, and add up to 8 primary (`!IsAlt`) line matches.
- Multi-token line matching covers player names and aliases, team abbr/name, matchup, market/short-label/heading aliases, side, line text (including signed spread tokens), and selection text. Kicked-off/final games and alternate rows are excluded, and viewer overlay fields (`Picked`, drift) are preserved.
- Line ranking orders exact subject+market/line matches first, then game lines (`SPREAD`, `TOTAL`, `ML`, `MONEYLINE`), offensive skill props, and other props; ties break by kickoff then alphabetical selection.
- Every returned line carries an `analyzer.HitChance` populated from an existing `Row.Report.Hit` or resolved through `analyzer.NewFairProbResolver(input.Odds)`; the chance is set on both `LineSuggestion.HitChance` and `Row.Report.Hit`.
- Added unit tests in `internal/board/search_test.go` for empty-query quick games, player aliases/limits, game matching, multi-token line queries, kicked-off/alt exclusion, ranking order, picked preservation, and analyzer Hit chance population.

### Task 2: Add `internal/web/search.go` serving `GET /search/results` (cached SQLite +…

- Added `internal/web/search.go` with `GET /search/results`, reading only cached SQLite data and `board.Loader`, returning empty-query upcoming games or grouped Games, Players, and analyzer-priced Lines for a typed query.
- Added slip-context resolution that verifies group membership and falls back to browse mode for missing or foreign `slip_id` values, using only the viewer's own legs for `Picked` overlays.
- Added context-aware links and actions: slip/build game and player links, `/build/bet` primary line links, direct `POST /slips/{id}/legs` with `from=search` for open slots, Swap on at-limit slips (pick-board sheet or hub link), disabled/muted ineligible Versus rows, and `#bet-add-dialog` fallback outside an editable slip.
- Extended `addLeg` for `from=search` to answer 200 with the `search-leg-added`, `tray-updated`, `slip-updated`, and `board-updated` trigger JSON, and added the `universal-search-results` partial to `web/templates/partials.html` plus registrations in `render.go`, `nonScreenRoutes`, and the server navigation route table.
- Added `internal/web/search_test.go` covering empty and typed queries, zero paid refresh calls, slip direct-add and picked states, at-limit swap rendering, Versus rule disablement and privacy, foreign/missing slip fallbacks, and signed-out redirects.

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 1

None. Added `board.Search` rather than changing `board.Suggest` (the design allowed either), so the existing pick-suggest route keeps its current behavior until Phase 3 removes it.

## Open issues

None.

## Next-phase notes

### Task 1

- `GET /search/results` should pass the week's `db.Odds` in `SearchInput.Odds` so lines get fair no-vig Hit chances; if `Odds` is nil, search still resolves the analyzer's implied-from-price chance.
- Slip scoping is the caller's job: pass only the slip's upcoming games in `SearchInput.Games`, and load rows with `LoadWeek` `Mine` already overlaid so `Row.Picked` reflects the viewer's legs.
- `LineSuggestion` exposes `Row`, `Matchup`, `AwayLogo`, `HomeLogo`, and `HitChance`; use `Row.GameID`, `Row.Kickoff`, and the selection fields for links/forms and `price-chance` rendering.
- Default search limits are 6 players, 4 games, 8 lines, and 5 quick-browse games; all can be overridden through `SearchInput`.

### Task 2

- The endpoint accepts optional boost query params (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`), echo-parses them through the pick-state field definitions, and carries them into slip/build links and swap URLs; the header wiring should forward the active pick-board boost params to `/search/results` once `Page.Search` exists.
- `from` is validated through `safeReturnPath`; when omitted the endpoint derives `/build?slip_id=...` or `/slips/{id}/pick` for slip context and `/build` otherwise. `build=1` keeps game jumps on `/build?slip_id=...&game=...`.
- Action markup already exposes `data-search-option` on result links/buttons, `data-close-search-on-add` on the `#bet-add-dialog` fallback button, and the `search-add-leg` engagement tap name is allowlisted. Phase 2 can wire open/close, keyboard navigation, and `search-leg-added` closing directly against these hooks.
- `/slips/{id}/pick/suggest`, `internal/web/suggest.go`, the old `search-suggestions` partial, and its route-table entries remain in place for Phase 3 to remove.
- The `#pick-q` inline search and `fieldQ` filtering remain untouched for Phase 3.

## Files touched

- `cmd/server/navigation_test.go`
- `internal/board/search.go`
- `internal/board/search_test.go`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `internal/web/render.go`
- `internal/web/routes.go`
- `internal/web/search.go`
- `internal/web/search_test.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-3
- Verify: verify passed: gv-fix reused, generate 500ms, mod 0s, lint changed: internal/web/search_test.go, test 7.1s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
