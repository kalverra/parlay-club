---
slug: universal-search
run: 20261230-163853-universal-search
outcome: done
generated: 2026-12-30T17:33:28Z
---

# Run summary: universal-search

## Outcome

- Status: done
- Branch: universal-search
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 1
- Duration: 3m30s
- Cost: $0.07
- Fresh input tokens: 170000
- Cache read tokens: 5445666
- Cache write tokens: 0
- Output tokens: 43475

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 5659141 | $0.07 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 3m2s | 87% |
| Worker commands | 23s | 11% |
| Worker other | 4s | 2% |
| Gate checks | 1s | 0% |
| Other | 0s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify test` | other | 5 | 25s |
| `go test -short ./...` | test | 2 | 16s |
| `node --check web/static/app.js && good-vibes verify lint && good-vibes verify test` | other | 1 | 14s |
| `good-vibes verify lint` | other | 2 | 13s |
| `go test ./internal/board/... ./internal/web/...` | test | 2 | 11s |

Duplicate work:

- `go test -short ./...`: 2 runs, 16s; the gate ran `test` 12 times, 1m38s.
## Phases

### Phase 1: Unified cached search engine and `GET /search/results` endpoint

Tasks:

- [x] Extend `internal/board/search.go` to return empty-query upcoming games plus ranked `Games`, `Players` (offensive-first with aliases), and primary `Lines` matching multi-token queries, paired with `analyzer` Hit chances, with unit tests in `internal/board/search_test.go`.
- [x] Add `internal/web/search.go` serving `GET /search/results` (cached SQLite + `board.Loader` only, context-aware slip vs. browse links, direct `POST /slips/{id}/legs` with `from=search` emitting `search-leg-added` / `tray-updated` / `slip-updated` / `board-updated`, or `#bet-add-dialog` fallback) and the `universal-search-results` partial in `web/templates/partials.html` (registered in `internal/web/render.go` and `nonScreenRoutes`), with handler and Versus privacy tests in `internal/web/search_test.go`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Global header search trigger, top-anchored overlay, and keyboard UX

Tasks:

- [x] Add `Search *SearchContext` to `web.Page` (populated by `buildPage` and slip/pick/build/player handlers), add the 375px-safe `#universal-search-trigger` (hiding `.WeekLabel` below `sm`, `ml-auto` right cluster, icon on phone / compact bar with shortcut hint on `md+`) and top-anchored `<dialog id="universal-search-dialog">` in `web/templates/layout.html` and `web/tailwind/input.css` (regenerating `web/static/app.css`), register new `data-track` names in `internal/web/engagement.go`, and add layout/share-absence tests.
- [x] Wire `web/static/app.js` to open/close `#universal-search-dialog` via `openModalSheet` / `closeModalSheet`, support `Cmd/Ctrl+K` and `/` shortcuts, arrow-key + Enter result navigation, `search-leg-added` auto-close, and handoff to `#bet-add-dialog` when adding outside a slip, with JS static tests in `internal/web/static_test.go`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `Search *SearchContext` to `web.Page` (populated by `buildPage` and…

- Added `SearchContext` and `Page.Search` plus `Page.SearchResultsURL()`, populating it from `buildPage` and the slip hub, pick board, Build, and player-lines handlers with safe path return context and active boost query params.
- Added the signed-in `#universal-search-trigger`: a 44px phone icon button that expands to a compact search bar with the `⌘K` hint on `md+`, placed before the bankroll pill; hid `.WeekLabel` below `sm` and moved the right cluster to `ml-auto` to protect the 375px header budget.
- Added the top-anchored `<dialog id="universal-search-dialog" class="leg-sheet leg-sheet--top">` with sticky `#universal-search-q` input, debounced HTMX querying, `#universal-search-results` region, close control, and `search-open` trigger hook.
- Added top-sheet CSS to `web/tailwind/input.css`, regenerated `web/static/app.css`, and registered `open-search` / `close-search` in the engagement allowlist.
- Added layout and share-absence tests plus handler tests confirming search context follows slip, pick, build, and player pages.

### Task 4: Wire `web/static/app.js` to open/close `#universal-search-dialog` via `openModalSheet`…

- Wired the signed-in `#universal-search-trigger`, close button, backdrop, and cancel events to `openModalSheet` / `closeModalSheet`; opening clears the query, focuses the input, and fires `search-open` on `document.body` for the empty-query quick browse.
- Added `Cmd/Ctrl+K` and `/` shortcuts with open-dialog guards and editable-field checks, plus `ArrowDown` / `ArrowUp` highlight cycling and `Enter` activation across `[data-search-option]` results while maintaining `aria-activedescendant`.
- Closed the search dialog on `search-leg-added` with a success toast, and handed off cleanly to `#bet-add-dialog` or the pick-swap sheet before opening them, mapping return focus from dialog controls back to the header trigger.
- Added static JS coverage in `internal/web/static_test.go` for the modal lifecycle, shortcuts, keyboard navigation, auto-close, and sheet handoff.

### Phase review fix

- Rewrite the header search request path in an `htmx:configRequest` listener on `#universal-search-q` instead of mutating `hx-get` after htmx has initialised the node, so live `#pick-state` boost changes reach both the open fetch and typed queries.
- Kept `data-search-results-url` and the composed `from` return path in sync with the live boost fields, and pinned the `htmx:configRequest` wiring in `internal/web/static_test.go`.
- Dropped the unused rendered-body return from the search URL test helper and updated its callers, clearing the `unparam` lint failure.
- Keep `slip_id` on the Build return path by building `from` through `searchDefaultReturnPath` whenever `BuildMode` and `SlipID > 0`, and always include `from` with the active boost query folded in so pick-board swap-sheet context and return links stay intact.

### Phase 3: Remove inline pick-board search bars and retire slip-only suggest route

Tasks:

- [x] Remove `#pick-q`, `#pick-suggestions`, and `#pick-detail-q` from `web/templates/partials.html` (keeping `#pick-state` standalone in `#pick-body`), switch all `hx-include="#pick-state, #pick-q"` sites to `hx-include="#pick-state"`, retire `fieldQ` board filtering in `internal/web/pick_state.go` / `pick.go` and delete `internal/web/suggest.go` (`GET /slips/{id}/pick/suggest`, removing it from `nonScreenRoutes` and `render.go`), clean up dead combobox JS and engagement allowlist entries, update `docs/reference/routes.md` and `docs/concepts/slips.md`, and update affected pick/board tests.

Phase totals: 1 checkpoints, 3m12s, $0.06, 5404035 input / 40522 output / 5264212 cache read / 0 cache write tokens

Checkpoints: sync Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Remove `#pick-q`, `#pick-suggestions`, and `#pick-detail-q` from…

- Removed the inline `#pick-q` slate search, `#pick-suggestions` listbox, and mobile `#pick-detail-q` filter from `web/templates/partials.html`, keeping `#pick-state` as a standalone hidden block inside `#pick-body`.
- Switched every `hx-include="#pick-state, #pick-q"` site to `hx-include="#pick-state"`, including shelf and starter-base forms.
- Retired `fieldQ` and `?q=` board filtering in `pick_state.go` / `pick.go`; legacy `?q=` parameters are ignored and dropped from pushed URLs while `ForSlate` clears `Q` defensively.
- Deleted `internal/web/suggest.go` (`GET /slips/{id}/pick/suggest`), its `search-suggestions` template/render registration, route-table entries, tests, and the dead pick-board combobox controller in `web/static/app.js`.
- Updated affected pick/board tests and documented the retired inline search plus the signed-in header search overlay/endpoint in `docs/reference/routes.md` and `docs/concepts/slips.md`.

### Phase review fix

- Replaced the retired search copy in the slate empty state with an active window message that points back to Any time, and added an HTTP test for a window filter that leaves no cards.
- Added a narrowed-category branch to the open-game empty state (naming the active category and pointing to All), updated its test, and noted the window empty state in `docs/concepts/slips.md`.
- Removed the dead `q` hidden input from the pick swap sheet and the no-op `s.Q = ""` clear in `ForSlate` while keeping the retired inputs, suggest route, and `fieldQ` wiring gone.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main 5df2197 → 6b695b7; resolved changes/universal-search/design.md, changes/universal-search/proposal.md, web/static/app.css; folded 13 checkpoint(s)
- Recipe: ask
