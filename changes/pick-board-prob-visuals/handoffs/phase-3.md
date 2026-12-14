# Phase 3: Phase 3: Sticky pick dock gauge and subtle board cell meters

## Done

### Task 3: Add the thin hit-chance gauge bar and vig/conflict/stack factor dots to `pick-dock` and…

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

## Files touched

- `internal/web/pick_test.go`
- `internal/web/review.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: generate 700ms, format reused, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
