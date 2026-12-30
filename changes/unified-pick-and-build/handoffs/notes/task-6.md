## Done

- Mounted the Week shelf at the top of `#pick-slate` for phones (`lg:hidden`) and in `#pick-body`'s desktop right pane when no game is selected, replacing the old starter-bases mount and dashed-only placeholder.
- Mounted the Game shelf at the top of `#pick-detail` above the sticky header/category chips, removing the old pick-board `highlights-strip` mount and legacy starter strips.
- Kept the shelf source rows narrowed by the active `sig` filter, and let shelf risk chips preserve the active pick state (including `sig`) across HTMX swaps and reloads.
- Added mount, HTMX trigger/dock/tray, and <150 KB payload tests in `internal/web/featured_shelf_mount_test.go`; updated pick-board tests to the unified shelf markup.

## Deviations

- Dock and tray refresh through the existing `tray-updated` / `slip-updated` HTMX triggers (as designed for pick-body swaps), not inline OOB dock/tray HTML; tests cover both batch Quick Pick adds and single Best Fit adds.
- The `/slips/{id}/highlights` endpoint and slip-hub/build highlight templates remain in place for now because they are still used outside the pick board; Phase 4 can retire the remaining legacy Build/highlight code.

## Open issues

- Category tab swaps still skip building the Game shelf, matching the previous highlight optimization and preserving the game cache test (`TestPickDetailCategorySwitchSkipsHighlightsAndReusesCache`).
- The desktop right-pane Week shelf does not listen to `board-updated` itself; the slate copy refreshes on `board-updated`, while the desktop copy refreshes on page/add swaps.

## Next-phase notes

- `PickSlateView.WeekShelf` drives both phone and desktop mounts; `PickDetailView.Shelf` drives the Game shelf. `buildPickDetail` now calls `pickDetailFeaturedShelf`, and `featuredShelfData` still serves the `/slips/{id}/pick/shelf` partial.
- `pickSlateData` now mirrors `pickPageData` shelf building so live `board-updated` slate swaps keep the Week shelf in sync.
- Shelf risk chips now use `featuredRiskChips(..., state)` and preserve query state in their hrefs; keep this when Phase 4 threads build-mode URLs through `pickState`.
- Old pick-board `data-starter-bases` / `data-highlight-leg` assertions were migrated to `data-featured-shelf` / `data-featured-card` markers; slip-hub and build tests still exercise the legacy templates until Phase 4 removes them.

## Commit

feat(pick): mount featured shelves on pick board

The Pick Board now shows Quick Picks or Finish/Best Fits at the week level and Best Fits in the open game using the shared featured shelf, replacing the old starter and highlight strips.
