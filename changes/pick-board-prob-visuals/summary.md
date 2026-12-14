---
slug: pick-board-prob-visuals
run: 20261214-173624-pick-board-prob-visuals
outcome: done
generated: 2026-12-14T17:53:59Z
---

# Run summary: pick-board-prob-visuals

## Outcome

- Status: done
- Branch: pick-board-prob-visuals
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 16m44s
- Cost: $—
- Fresh input tokens: 1042825
- Cache read tokens: 9632853
- Cache write tokens: 0
- Output tokens: 98721

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 8369106 | $— |
| gemini-4-neon-medium | 2405293 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 12m48s | 77% |
| Gate checks | 18s | 2% |
| Review | 3m36s | 22% |
| Other | 1s | 0% |

## Phases

### Phase 1: Analyzer chance breakdown and pure-Go waterfall geometry

Tasks:

- [x] Add `BuildChanceBreakdown` and `PreviewChanceStep` in `internal/analyzer` (computing cumulative steps, fair vs. book-implied combined chance, steepest drop note, and vig/lint driver counts) and add the pure-Go inline-SVG waterfall builder plus `ProbPct`/`PayoutSharePct` fields in `internal/web/review.go`, with unit tests covering 0- to 6-leg slips and edge cases.

Phase totals: 1 checkpoints, 4m7s, $—, 2333023 input / 24031 output / 2135625 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `BuildChanceBreakdown` and `PreviewChanceStep` in `internal/analyzer` (computing…

- Added `BuildChanceBreakdown` and `PreviewChanceStep` (with `ChanceBreakdown`, `ChanceStep`, and `ChancePreview`) in `internal/analyzer/breakdown.go` to compute cumulative hit-chance steps, fair vs. book-implied combined probabilities, steepest relative drop notes, and vig/lint driver counts.
- Added `ProbPct` and `PayoutSharePct` to `HitChanceView` in `internal/web/review.go`.
- Added `ChanceWaterfallView`, `ChanceWaterfallNode`, and `newChanceWaterfallView` in `internal/web/review.go` to generate `320x96` inline-SVG waterfall polyline/area coordinates and compact leg labels.
- Added unit tests in `internal/analyzer/breakdown_test.go` and `internal/web/review_test.go` covering 0- to 6-leg slips, unpriced legs, and edge cases; verified `format`, `lint`, and `test` pass.

### Phase 2: Pick tray waterfall, chance-vs-payout bars, and swap preview

Tasks:

- [x] Render the inline-SVG **Hit chance** waterfall, driver summary bridge, per-leg **Hit chance** vs. payout-share mini-bars, and same-game conflict/stack row badges inside `pick-tray`, plus the dashed before→after hit-chance preview inside `pick-swap`; wire view models in `internal/web/pick.go` and `internal/web/slips.go` and add handler tests in `internal/web/pick_test.go`.

Phase totals: 1 checkpoints, 3m50s, $—, 2964536 input / 28287 output / 2732625 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Render the inline-SVG **Hit chance** waterfall, driver summary bridge, per-leg **Hit…

- Wired `Waterfall` (`ChanceWaterfallView`), `ShowLegBars`, `TrayLegView.FairProb`, `TrayLegView.LintBadges`, and `TrayLegView.SwapPreview` in `internal/web/pick.go` (shared by `pick-tray`, `pick-dock`, `pick-swap`, and `internal/web/slips.go` via `pickDockData`/`dockFrom`).
- Rendered the `320x96` inline-SVG **Hit chance** waterfall, fair-vs-implied and steepest-drop driver bridge, Red/Green same-game conflict/stack row badges, and per-leg **Hit** vs. **Payout** mini-bars inside `pick-tray` in `web/templates/partials.html`.
- Rendered the dashed before→after hit-chance preview bar inside `pick-swap` in `web/templates/partials.html` and rebuilt `web/static/app.css` via `go generate ./...`.
- Added handler tests in `internal/web/pick_test.go` covering empty vs. multi-leg `pick-tray` waterfalls, drivers, bars, lint badges, and `pick-swap` dashed previews, and scoped `TestPickBoardTrayAndDockRenderImpliedChances` to `ui-ticket-rows`.

### Phase 3: Sticky pick dock gauge and subtle board cell meters

Tasks:

- [x] Add the thin hit-chance gauge bar and vig/conflict/stack factor dots to `pick-dock` and the subtle 2px bottom-edge hit-chance meter to priced pick-board option cells in `web/templates/partials.html` (updating `web/tailwind/input.css` and rebuilding `web/static/app.css` if needed), with assertions in `internal/web/pick_test.go`.

Phase totals: 2 checkpoints, 8m14s, $—, 5242428 input / 42926 output / 4685186 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the thin hit-chance gauge bar and vig/conflict/stack factor dots to `pick-dock` and…

- Added `FairPct` to `ChanceWaterfallView` in `internal/web/review.go` so `pick-dock` can render a rounded combined hit-chance bar width.
- Added the 3px hit-chance gauge bar and vig/conflict/stack factor dots (`data-dock-chance-gauge`, `data-dock-factor-dots`) to `pick-dock` in `web/templates/partials.html` when `.Waterfall.Show` is active.
- Added `position: relative; overflow: hidden;` to `.ui-ticket-cell` and `.ui-market-btn` in `web/tailwind/input.css`, added the `pick-cell-meter` 2px bottom-edge hit-chance bar (`data-cell-chance-meter`) to priced `pick-ticket-cell` buttons in `web/templates/partials.html`, and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Added `TestPickDockRendersChanceGaugeAndFactorDots` and `TestPickBoardCellsRenderSubtleBottomChanceMeter` in `internal/web/pick_test.go`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
