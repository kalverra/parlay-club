# Task 3 handoff

## Done

- Added `SearchContext` and `Page.Search` plus `Page.SearchResultsURL()`, populating it from `buildPage` and the slip hub, pick board, Build, and player-lines handlers with safe path return context and active boost query params.
- Added the signed-in `#universal-search-trigger`: a 44px phone icon button that expands to a compact search bar with the `⌘K` hint on `md+`, placed before the bankroll pill; hid `.WeekLabel` below `sm` and moved the right cluster to `ml-auto` to protect the 375px header budget.
- Added the top-anchored `<dialog id="universal-search-dialog" class="leg-sheet leg-sheet--top">` with sticky `#universal-search-q` input, debounced HTMX querying, `#universal-search-results` region, close control, and `search-open` trigger hook.
- Added top-sheet CSS to `web/tailwind/input.css`, regenerated `web/static/app.css`, and registered `open-search` / `close-search` in the engagement allowlist.
- Added layout and share-absence tests plus handler tests confirming search context follows slip, pick, build, and player pages.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Wire `#universal-search-trigger` clicks and `Cmd/Ctrl+K` / `/` shortcuts to `openModalSheet(dialog, trigger)`; bind `data-close-search-dialog` to `closeModalSheet(dialog)`.
- On open, trigger the empty-query fetch by dispatching `search-open` on `document.body` (the results region listens with `hx-trigger="search-open from:body"`), or use its `data-search-results-url`.
- `#universal-search-q` already carries `hx-get`, `name="q"`, `hx-trigger="input changed delay:150ms, search"`, `hx-target="#universal-search-results"`, `hx-sync="this:replace"`, and `hx-indicator="#universal-search-results"`.
- Result options still expose `data-search-option`; the `#bet-add-dialog` fallback button exposes `data-close-search-on-add`; `search-leg-added` triggers direct-add auto-close.
- Inline `#pick-q` / `#pick-detail-q` and `fieldQ` remain untouched for Phase 3.

## Commit

feat(search): add header search trigger and dialog

Signed-in screens need one persistent way into the cached search endpoint without stealing phone header space. This adds the responsive header trigger, top-anchored search dialog, and page search context so the next phase can wire keyboard and add-and-close behavior.
