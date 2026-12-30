# Phase 3: Phase 3: Build the FanDuel-style horizontal Featured Shelf for Week and Game views

## Done

### Task 5: Implement `FeaturedShelfView` and the compact horizontal `featured-shelf` partial…

- Added `FeaturedShelfView`, card view types, and cached-data builders in `internal/web/featured_shelf.go` for week Quick Picks, week Finish/Best Fits, and game Best Fits with at most one Green-stack same-game card.
- Added the compact horizontal `featured-shelf` partial in `web/templates/partials.html` with `overflow-x-auto snap-x`, collapsible Show/Hide details, `price-chance` on every leg and combined price, `Why?` preview links, and `+ Add` forms for batch and single-leg adds.
- Added `GET /slips/{id}/pick/shelf` to render the partial and power the inline Safe/Balanced/Longshot style swap, with cached reads only and no paid sync calls.
- Extended single-leg shelf adds with a `shelf=1` flag on `from=board` so the response refreshes `#pick-body` and both `tray-updated` and `slip-updated` fire instead of replacing a line-group.
- Added internal builder tests and handler tests for Quick Picks, Finish/Best Fits, risk swaps, game stacks, single-leg adds, and zero extra sync calls.

### Task 6: Mount the Week shelf at the top of `#pick-slate` on phones and inside `#pick-body`'s…

- Mounted the Week shelf at the top of `#pick-slate` for phones (`lg:hidden`) and in `#pick-body`'s desktop right pane when no game is selected, replacing the old starter-bases mount and dashed-only placeholder.
- Mounted the Game shelf at the top of `#pick-detail` above the sticky header/category chips, removing the old pick-board `highlights-strip` mount and legacy starter strips.
- Kept the shelf source rows narrowed by the active `sig` filter, and let shelf risk chips preserve the active pick state (including `sig`) across HTMX swaps and reloads.
- Added mount, HTMX trigger/dock/tray, and <150 KB payload tests in `internal/web/featured_shelf_mount_test.go`; updated pick-board tests to the unified shelf markup.

### Phase review fix

- Added `risk` to `pickState` (omitted from URLs at Balanced), read it as a typed `board.RiskMode` in `pickPageData`, `pickSlateData`, `pickDetailFeaturedShelf`, and the shelf handler, and removed the hard-coded `RiskBalanced` mounts and `ParseRiskMode` string round-trips.
- Made shelf swaps return an out-of-band `#pick-state` so a chosen Finish style survives `+ Add` and keeps the shelf controls in sync.
- Collapsed the duplicate `from=board` + `shelf=1` branch in `addLeg`; shelf forms now post `from=pick`.
- Extracted `featured-leg-inputs` for the Quick Pick, Finish, and Stack batch forms, and restored the Finish style chips to tracked `<button>` controls using `data-track="highlight-risk"`, `data-risk-mode`, and `aria-pressed`.
- Removed unread shelf view fields and the duplicate `data-shelf-kind` attribute, updated the affected tests, and added a regression check for risk persistence.

## Deviations

### Task 5

- Added a dedicated `GET /slips/{id}/pick/shelf` partial route for the Finish style swap and builder rendering; the design named the swap behavior but not the route.
- Single-leg shelf forms keep `from=board` as specced but add `shelf=1`, because existing `from=board` add-leg responses replace a line group rather than `#pick-body`.
- Extended `BuildAutoFinishView` with the analyzer `ParlayGrade` so the Finish card can render the full parlay grade without recomputing it.

### Task 6

- Dock and tray refresh through the existing `tray-updated` / `slip-updated` HTMX triggers (as designed for pick-body swaps), not inline OOB dock/tray HTML; tests cover both batch Quick Pick adds and single Best Fit adds.
- The `/slips/{id}/highlights` endpoint and slip-hub/build highlight templates remain in place for now because they are still used outside the pick board; Phase 4 can retire the remaining legacy Build/highlight code.

## Open issues

### Task 5

- The shelf is built and tested but not yet mounted into `#pick-slate`, `#pick-detail`, or the desktop empty-detail pane; that remains Task 6.
- The shelf builders do not yet consume the active signal filter (`state.Signal`); Task 6 should decide whether Quick Picks/Best Fits narrow or ignore `sig`.
- The legacy Quick Picks/Highlights mounts still exist until Task 6 replaces them; do not leave both rounds of controls visible together.

### Task 6

- Category tab swaps still skip building the Game shelf, matching the previous highlight optimization and preserving the game cache test (`TestPickDetailCategorySwitchSkipsHighlightsAndReusesCache`).
- The desktop right-pane Week shelf does not listen to `board-updated` itself; the slate copy refreshes on `board-updated`, while the desktop copy refreshes on page/add swaps.

### Phase review fix

- Risk chip swaps update the clicked shelf and `#pick-state` out of band; the hidden duplicate Week shelf copy refreshes on the next full `#pick-body` swap.

## Next-phase notes

### Task 5

- `featuredShelfData(ctx, slip, state, risk)` loads cached week rows and chooses `buildFeaturedGameShelf` when `state.GameID` is set, otherwise `buildFeaturedWeekShelf`.
- `buildFeaturedWeekShelf` returns `quick_picks` for editable empty slips with 2+ open slots, otherwise `week_best_fits` with an optional `Finish` card (risk-gated) and up to 6 cross-game `BestFits`.
- `buildFeaturedGameShelf` scopes rows to `GameID`, returns up to 4 `BestFits`, and adds at most one `Stack` from `board.StyleGameScriptStack` with `featuredShelfSGPTaxNote`.
- Shelf root exposes `data-featured-shelf="{{.Kind}}"`; Finish risk chips swap `closest [data-featured-shelf]` via `/slips/{id}/pick/shelf?risk=...` so multiple mounted shelves can coexist.
- `addLeg` handles `from=board` plus `shelf=1` by returning `#pick-body` with `tray-updated, slip-updated`; plain `from=board` keeps the existing line-group response.
- Handler tests live in `internal/web/featured_shelf_handler_test.go`; builder tests in `internal/web/featured_shelf_test.go`; the shelf route is classified as an HTMX partial in engagement and navigation tests.

### Task 6

- `PickSlateView.WeekShelf` drives both phone and desktop mounts; `PickDetailView.Shelf` drives the Game shelf. `buildPickDetail` now calls `pickDetailFeaturedShelf`, and `featuredShelfData` still serves the `/slips/{id}/pick/shelf` partial.
- `pickSlateData` now mirrors `pickPageData` shelf building so live `board-updated` slate swaps keep the Week shelf in sync.
- Shelf risk chips now use `featuredRiskChips(..., state)` and preserve query state in their hrefs; keep this when Phase 4 threads build-mode URLs through `pickState`.
- Old pick-board `data-starter-bases` / `data-highlight-leg` assertions were migrated to `data-featured-shelf` / `data-featured-card` markers; slip-hub and build tests still exercise the legacy templates until Phase 4 removes them.

### Phase review fix

- `pickState.RiskMode` now carries the Finish style in URLs, hidden fields, and HTMX requests; `state.riskMode()` defaults zero values to Balanced.
- Shelf add forms use `from=pick`; `shelf=1` is retired.
- The `/slips/{id}/pick/shelf` partial now includes an out-of-band `#pick-state` element when rendered by the shelf handler; do not wrap its response in another out-of-band swap.

## Files touched

- `cmd/server/navigation_test.go`
- `internal/web/build_fits.go`
- `internal/web/engagement_test.go`
- `internal/web/featured_shelf.go`
- `internal/web/featured_shelf_handler_test.go`
- `internal/web/featured_shelf_mount_test.go`
- `internal/web/featured_shelf_test.go`
- `internal/web/pick.go`
- `internal/web/pick_state.go`
- `internal/web/pick_state_internal_test.go`
- `internal/web/pick_state_test.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `internal/web/slips.go`
- `internal/web/starter_bases_pick_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 400ms, mod 0s, lint reused, test 6.6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
