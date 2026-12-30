# Close-out

## Overview

Build and Pick now share one game-first board. `GET /build` resolves a target slip (requested, active open, or lazy Draft) and renders the same `pick.html` / `#pick-body` shell as `GET /slips/{id}/pick`, with a compact slip switcher in the header instead of a separate three-tab workspace. Both entries carry the same search, kickoff-window, and signal filters, the same featured shelf at the week and game level, and the same sticky dock and tray. The retired Slip Builder routes and templates are gone, while the Tier 2 research sheets remain reachable from the board.

### Before

```mermaid
flowchart LR
  HUB["Slip Hub"] -->|"Pick my legs"| PICK["Pick Board<br/>(Game list -> Game detail + Dock)"]
  NAV["Build Tab"] --> BUILD["Slip Builder<br/>(3 sub-views + #build-workbench)"]
  BUILD --> FITS["For your slip<br/>(Finish box + vertical card wall)"]
  BUILD --> SCRIPTS["By game<br/>(Script cards)"]
  BUILD --> EXPLORE["Search all<br/>(Flat filterable list)"]
  PICK --> BASES["Legacy Starter Bases grid"]
  PICK --> EMPTY["Desktop empty-detail placeholder"]
  HUB -->|"lazy highlights"| LEGACY["Hub highlights strip<br/>(/slips/{id}/highlights)"]
```

### After

```mermaid
flowchart LR
  HUB["Slip Hub"] -->|"Pick my legs"| UNI["Unified Game-First Board<br/>(search + window + signal filters)"]
  NAV["Build Tab"] -->|"resolve target slip"| UNI
  UNI --> WEEK["Week Featured Shelf<br/>(Quick Picks or Finish + Best Fits)"]
  UNI --> SLATE["Games List<br/>(signal counts, picked rows excluded)"]
  SLATE -->|"open game"| GAME["Focused Game<br/>(filtered lines & props)"]
  GAME --> G_SHELF["Game Featured Shelf<br/>(Best fits + optional SGP stack w/ tax note)"]
  WEEK -->|"+ Add / Why?"| UNI
  G_SHELF -->|"+ Add / Why?"| UNI
  GAME -->|"+ Add / Research"| TIER2["Tier 2 sheets<br/>(/build/bet, /build/games, /build/players)"]
  HUB --> LEGACY["Legacy hub highlights strip<br/>(still mounted on the hub)"]
```

## Consequences

- **Easier:** One picking screen and one `pickState` for both Build and Pick, so filters, shelf controls, slip switching, and HTMX swaps improve both entries at once. Slips start from one featured shelf component instead of three overlapping starter/highlight layouts.
- **Easier:** The `sig` and `risk` controls live in `pickState`, so active filters and the chosen Finish style survive searches, game opens, shelf swaps, and adds without ad hoc query handling.
- **Easier:** Stats-edge rules have one deterministic definition in `internal/signals`, shared by the board and research with no extra database reads or paid syncs on `/build`.
- **Harder:** The same `#pick-body` now has two URL identities (`/build?slip_id=` and `/slips/{id}/pick`). Any new partial or push URL must carry the build-mode flag correctly or reloads lose the slip switcher and bottom nav.
- **Harder:** The Week shelf is mounted twice (phone slate and desktop right pane), so refresh behavior depends on whether the swap replaces the whole board or only one copy.
- **Harder:** The slip hub still renders its own highlights strip and starter-bases shelf, so two shelf code paths remain until the hub migrates.
- **Revisit:** The desktop Week shelf copy does not listen to `board-updated` directly; it refreshes on page or add swaps while the slate copy updates live. Consider a single mount or shared listener if that drift shows up.
- **Revisit:** Category tab swaps skip rebuilding the game shelf to preserve the detail cache test. If the game shelf should reflect category changes, that optimization needs a narrower cache key.

## Alternatives considered

- **Keep two picking interfaces (Build and Pick Board).** Rejected because users would learn two layouts for the same job and every filter, shelf, or dock change would need two implementations.
- **Keep `For your slip` as a full-page vertical card feed.** Rejected because it buries the slate under repetitive cards and makes the game the secondary choice instead of the center of the screen.
- **Copy sportsbook celebrity or hype cards.** Rejected because it conflicts with the product's plain-math voice; the shelf keeps the compact card-strip form but explains fit with price, hit chance, vig, and SGP tax.
- **Reuse research's unexported stats-edge helpers from `board`.** Rejected because `research` already imports `board`; a leaf `internal/signals` package avoids the import cycle and keeps one rule set.
- **Give `PickPage` a separate `BasePath` field for Build URLs.** Rejected in favor of a `build` flag on `pickState`: partials and hidden state already round-trip `pickState`, while page pushes strip the flag and target `/build?slip_id=`.
- **Patch single-leg shelf adds by overloading `from=board` with a shelf flag.** Rejected after review; shelf forms post `from=pick` and share one add path, with the shelf response also returning `#pick-state` out of band so the chosen Finish style survives adds.
- **Retire every highlight surface in this change.** Rejected because the slip hub still consumes `/slips/{id}/highlights` and `starter-bases-shelf` outside the board; retiring them here would have expanded scope into the hub.
- **Keep the legacy Build query alias permanently.** Rejected; old explorer-only params now fall through to the unified shell and the retired explorer routes return 404.

## Implementation notes

- The design assumed `board` could reuse research's stats-edge helpers. That was impossible without a cycle, so the shared predicates and proof inputs moved to `internal/signals`; `Row.HasEV` is the single `+EV` authority and `Row.MatchesSignal` reads it.
- The design named the Finish style swap but not a route. It ships as `GET /slips/{id}/pick/shelf`, which returns the shelf partial plus an out-of-band `#pick-state`; callers must not wrap that response in another out-of-band swap.
- Risk state was originally hard-coded to Balanced at mount sites. It now travels in `pickState` (omitted from URLs at Balanced) so shelf swaps and adds keep the selected style.
- Signal chip counts originally included picked rows, which could promise matches the filtered board could not show. Counts now skip picked rows, and chips/detail signal state render only for editable scored boards; stale `sig` params are dropped on locked and graded slips.
- `GET /build/games/{id}` and `GET /build/players/{espnID}` stay fragment-first for HTMX but render full pages with a back link on plain visits. They remain outside `screenNames` to honor the route guard.
- A `/build` visit with no week games resolved no target slip; the dock, tray, boost bar, dialogs, and `data-slip-id` are guarded so it renders a clean empty state with no `/slips/0` links.
- Limits a maintainer will hit: internal `StarterBase` / `BuildStarterBases` names and `starter-base*` attributes/track names still exist for compatibility, and the slip hub still uses `HighlightsView` and the legacy highlight templates. The board caps shelf cards and keeps proof sheets lazy-loaded to stay under the 150 KB phone payload budget.
- The glossary term is **Quick Pick**; the remaining internal symbols were intentionally left to avoid churn across tests and handlers.

## Follow-ups

- **Move the slip hub onto the featured shelf.** Replace `/slips/{id}/highlights`, `starter-bases-shelf`, and `HighlightsView` with the shared `featured-shelf` partial and its risk/Quick Picks builders so the hub and board render one component.
- **Rename or retire legacy starter-base internals.** After the hub migration, rename `board.BuildStarterBases` / `StarterBase`, `starter-base*` data attributes, and the `starter-base-add` tracking name to Quick Picks equivalents, and update the engagement allowlist in the same change.
- **Unify the duplicated Week shelf mount.** Give the desktop right-pane Week shelf the same `board-updated` refresh path as the phone copy, or render one mount that moves responsively, so hidden and visible copies cannot drift.
- **Trim Build cleanup leftovers.** Move target-slip resolution helpers from `build_workbench.go` into `build_board.go`, and remove any remaining fields in `build_fits.go` that only the retired templates used.
- **Do the manual phone/desktop visual pass.** Verify carousel scroll/snap, Hide/Show collapse, desktop empty-detail Week shelf to focused Game shelf transition, and sticky dock clearance at 375 px and 1280 px in the local Sunday sandbox.
