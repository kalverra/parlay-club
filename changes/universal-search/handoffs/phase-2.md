# Phase 2: Phase 2: Global header search trigger, top-anchored overlay, and keyboard UX

## Done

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

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- Wire `#universal-search-trigger` clicks and `Cmd/Ctrl+K` / `/` shortcuts to `openModalSheet(dialog, trigger)`; bind `data-close-search-dialog` to `closeModalSheet(dialog)`.
- On open, trigger the empty-query fetch by dispatching `search-open` on `document.body` (the results region listens with `hx-trigger="search-open from:body"`), or use its `data-search-results-url`.
- `#universal-search-q` already carries `hx-get`, `name="q"`, `hx-trigger="input changed delay:150ms, search"`, `hx-target="#universal-search-results"`, `hx-sync="this:replace"`, and `hx-indicator="#universal-search-results"`.
- Result options still expose `data-search-option`; the `#bet-add-dialog` fallback button exposes `data-close-search-on-add`; `search-leg-added` triggers direct-add auto-close.
- Inline `#pick-q` / `#pick-detail-q` and `fieldQ` remain untouched for Phase 3.

### Task 4

- Phase 3 can remove `#pick-q`, `#pick-detail-q`, `fieldQ`, and the retired pick-suggest combobox code while keeping the shared `[data-search-combobox]` controller for `#research-q`.
- The universal search result hooks (`[data-search-option]`, `[data-close-search-on-add]`, `[data-close-search-dialog]`) are now live in `web/static/app.js`; keep those names when updating the results partial or templates.
- Search closes itself before opening `#bet-add-dialog` and `#pick-swap-body`, and `modalTriggerOutsideSearch` translates return focus to `#universal-search-trigger` when the request originated inside the dialog.

### Phase review fix

- Phase 3 should remove the retired `#pick-q` inline search, `fieldQ` filtering, and `/slips/{id}/pick/suggest` route as planned; the current fix leaves them untouched.

## Files touched

- `internal/web/build_board.go`
- `internal/web/engagement.go`
- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/pick.go`
- `internal/web/player.go`
- `internal/web/search.go`
- `internal/web/search_test.go`
- `internal/web/share_test.go`
- `internal/web/slips.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/layout.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-3, phase-2-review-1, phase-2-review-2, phase-2-review-3
- Verify: verify passed: gv-fix reused, generate 500ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 1
