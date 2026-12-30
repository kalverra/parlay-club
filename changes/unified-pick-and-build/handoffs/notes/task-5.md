## Done

- Added `FeaturedShelfView`, card view types, and cached-data builders in `internal/web/featured_shelf.go` for week Quick Picks, week Finish/Best Fits, and game Best Fits with at most one Green-stack same-game card.
- Added the compact horizontal `featured-shelf` partial in `web/templates/partials.html` with `overflow-x-auto snap-x`, collapsible Show/Hide details, `price-chance` on every leg and combined price, `Why?` preview links, and `+ Add` forms for batch and single-leg adds.
- Added `GET /slips/{id}/pick/shelf` to render the partial and power the inline Safe/Balanced/Longshot style swap, with cached reads only and no paid sync calls.
- Extended single-leg shelf adds with a `shelf=1` flag on `from=board` so the response refreshes `#pick-body` and both `tray-updated` and `slip-updated` fire instead of replacing a line-group.
- Added internal builder tests and handler tests for Quick Picks, Finish/Best Fits, risk swaps, game stacks, single-leg adds, and zero extra sync calls.

## Deviations

- Added a dedicated `GET /slips/{id}/pick/shelf` partial route for the Finish style swap and builder rendering; the design named the swap behavior but not the route.
- Single-leg shelf forms keep `from=board` as specced but add `shelf=1`, because existing `from=board` add-leg responses replace a line group rather than `#pick-body`.
- Extended `BuildAutoFinishView` with the analyzer `ParlayGrade` so the Finish card can render the full parlay grade without recomputing it.

## Open issues

- The shelf is built and tested but not yet mounted into `#pick-slate`, `#pick-detail`, or the desktop empty-detail pane; that remains Task 6.
- The shelf builders do not yet consume the active signal filter (`state.Signal`); Task 6 should decide whether Quick Picks/Best Fits narrow or ignore `sig`.
- The legacy Quick Picks/Highlights mounts still exist until Task 6 replaces them; do not leave both rounds of controls visible together.

## Next-phase notes

- `featuredShelfData(ctx, slip, state, risk)` loads cached week rows and chooses `buildFeaturedGameShelf` when `state.GameID` is set, otherwise `buildFeaturedWeekShelf`.
- `buildFeaturedWeekShelf` returns `quick_picks` for editable empty slips with 2+ open slots, otherwise `week_best_fits` with an optional `Finish` card (risk-gated) and up to 6 cross-game `BestFits`.
- `buildFeaturedGameShelf` scopes rows to `GameID`, returns up to 4 `BestFits`, and adds at most one `Stack` from `board.StyleGameScriptStack` with `featuredShelfSGPTaxNote`.
- Shelf root exposes `data-featured-shelf="{{.Kind}}"`; Finish risk chips swap `closest [data-featured-shelf]` via `/slips/{id}/pick/shelf?risk=...` so multiple mounted shelves can coexist.
- `addLeg` handles `from=board` plus `shelf=1` by returning `#pick-body` with `tray-updated, slip-updated`; plain `from=board` keeps the existing line-group response.
- Handler tests live in `internal/web/featured_shelf_handler_test.go`; builder tests in `internal/web/featured_shelf_test.go`; the shelf route is classified as an HTMX partial in engagement and navigation tests.

## Commit

feat(pick): add featured shelf carousel

Give the pick board one compact, horizontally scrollable shelf for Quick Picks, Finish my slip, and in-game Best Fits before mounting it across the unified Pick and Build screen.
