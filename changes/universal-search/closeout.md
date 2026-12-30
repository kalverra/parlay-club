# Close-out

## Overview

### Before

```mermaid
flowchart TD
  BOARD["Unified Build / Pick Board"] --> SLATEQ["Inline slate search combobox (#pick-q)"]
  BOARD --> DETAILQ["Mobile in-game filter (#pick-detail-q)"]
  SLATEQ --> SUGGEST["GET /slips/{id}/pick/suggest<br/>(Players + Games only)"]
  OTHER["Week, Live, Slip, Record Book, Bankroll"] -.->|"no search"| NONE["Navigate away first"]
```

### After

```mermaid
flowchart TD
  HDR["Signed-in top header<br/>44px icon (phone) / compact bar with shortcut hint (md+)"]
  HDR -->|"tap, Cmd/Ctrl+K, /"| DLG["dialog#universal-search-dialog<br/>top-anchored above phone keyboard"]
  DLG -->|"open + debounced query"| EP["GET /search/results<br/>cached SQLite + board.Loader, zero paid calls"]
  EP --> EMPTY["Empty q: upcoming games + hints"]
  EP --> GAMES["Games"]
  EP --> PLAYERS["Players (offensive-first, alias matching)"]
  EP --> LINES["Lines (price + Hit chance %)"]
  LINES -->|"tap row"| BET["/build/bet breakdown"]
  LINES -->|"editable slip, eligible"| DIRECT["POST /slips/{id}/legs or Swap"]
  LINES -->|"elsewhere"| SHEET["#bet-add-dialog add-to-slip sheet"]
  BOARD["Build / Pick Board"] -.->|"inline search removed"| MORE["More room for games and picks"]
```

## Consequences

- **Easier:** One search entry point from every signed-in screen, backed by one cached endpoint that never spends odds credits; lines always carry analyzer-backed Hit chances; the Build / Pick Board reclaims vertical space on phones; the retired inline combobox, mobile filter, and slip-only suggest route leave one search path to maintain.
- **Harder:** The header search request must track live pick-board boost state through `htmx:configRequest` rather than mutating `hx-get`; new result actions must keep the `data-search-option`, `data-close-search-on-add`, and modal return-focus hooks in step with `app.js`; the 375px header budget is tighter now that `.WeekLabel` is hidden below `sm`.
- **Revisit:** Real-device phone check of top-anchored dialog clearance above the soft keyboard and 375px header fit across themes (sandbox included); whether dropping `?q=` from the pick board surprises anyone with old filtered-bookmark habits; whether primary-line-only results are enough once people search more.

## Alternatives considered

- **Keep a smaller inline search bar on the pick board:** Rejected because it still eats mobile space above the fold and leaves Week, Live, Record Book, and slip pages unsearchable.
- **Bottom-anchored search sheet:** Rejected because the mobile soft keyboard covers it while typing; the overlay is anchored to the top instead.
- **Client-side search index:** Rejected because it duplicates cached SQLite state and drifts from server-rendered prices, Hit chances, and Versus rules.
- **Extend `board.Suggest` in place:** Deferred in favor of a separate `board.Search` so the existing pick-suggest route kept working until Phase 3 removed it, avoiding a flag day mid-change.

## Implementation notes

- htmx 2 captures `hx-get` when the search input initializes, so rewriting the attribute after boost swaps never changed the request path. The request path is now assembled in an `htmx:configRequest` listener from live `#pick-state` boost fields, and the same sync feeds `data-search-results-url` and the `from` return path (including `slip_id` on Build).
- Removing the inline search left stale pick-board empty-state copy blaming a search box that no longer existed. Empty states now name the active window or category filter instead; if you add filters to the board, give each a matching empty state.
- Search reads cached data only: kicked-off/final games and alternate lines are excluded from line results, defaults cap at 5 quick-browse games, 4 games, 6 players, and 8 lines (overridable through `SearchInput`), and `board.Search` needs the week's `db.Odds` passed in to produce fair no-vig Hit chances rather than implied-from-price fallback.
- Slip context trusts only the viewer's own legs: `GET /search/results` loads `Mine`-overlaid rows scoped to the slip's upcoming games, and a missing or foreign `slip_id` degrades cleanly to browse-mode actions without revealing slip existence. Games outside an active slip's slate also fall back to the global add sheet.
- Legacy `?q=` parameters on the pick board are ignored and dropped from pushed URLs rather than erroring, so old bookmarks do not trap users in a filtered state.

## Follow-ups

- Run a real-phone pass on the 375px header (group switcher, search icon, bankroll pill, avatar, sandbox badge) and the top-anchored dialog with the soft keyboard open across themes; adjust header spacing or overlay max-height if anything crowds or hides results.
- Evaluate expanding line search to alternate lines (`IsAlt`) and tightening or widening the default result caps if primary-only results feel thin in normal use.
