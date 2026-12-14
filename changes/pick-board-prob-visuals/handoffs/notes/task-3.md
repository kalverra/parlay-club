## Done

- Added `FairPct` to `ChanceWaterfallView` in `internal/web/review.go` so `pick-dock` can render a rounded combined hit-chance bar width.
- Added the 3px hit-chance gauge bar and vig/conflict/stack factor dots (`data-dock-chance-gauge`, `data-dock-factor-dots`) to `pick-dock` in `web/templates/partials.html` when `.Waterfall.Show` is active.
- Added `position: relative; overflow: hidden;` to `.ui-ticket-cell` and `.ui-market-btn` in `web/tailwind/input.css`, added the `pick-cell-meter` 2px bottom-edge hit-chance bar (`data-cell-chance-meter`) to priced `pick-ticket-cell` buttons in `web/templates/partials.html`, and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Added `TestPickDockRendersChanceGaugeAndFactorDots` and `TestPickBoardCellsRenderSubtleBottomChanceMeter` in `internal/web/pick_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
