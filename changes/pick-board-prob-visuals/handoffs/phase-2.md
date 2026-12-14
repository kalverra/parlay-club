# Phase 2: Phase 2: Pick tray waterfall, chance-vs-payout bars, and swap preview

## Done

### Task 2: Render the inline-SVG **Hit chance** waterfall, driver summary bridge, per-leg **Hit…

- Wired `Waterfall` (`ChanceWaterfallView`), `ShowLegBars`, `TrayLegView.FairProb`, `TrayLegView.LintBadges`, and `TrayLegView.SwapPreview` in `internal/web/pick.go` (shared by `pick-tray`, `pick-dock`, `pick-swap`, and `internal/web/slips.go` via `pickDockData`/`dockFrom`).
- Rendered the `320x96` inline-SVG **Hit chance** waterfall, fair-vs-implied and steepest-drop driver bridge, Red/Green same-game conflict/stack row badges, and per-leg **Hit** vs. **Payout** mini-bars inside `pick-tray` in `web/templates/partials.html`.
- Rendered the dashed before→after hit-chance preview bar inside `pick-swap` in `web/templates/partials.html` and rebuilt `web/static/app.css` via `go generate ./...`.
- Added handler tests in `internal/web/pick_test.go` covering empty vs. multi-leg `pick-tray` waterfalls, drivers, bars, lint badges, and `pick-swap` dashed previews, and scoped `TestPickBoardTrayAndDockRenderImpliedChances` to `ui-ticket-rows`.

## Deviations

### Task 2

- `internal/web/slips.go` already delegates tray rendering to `h.pickDockData`, so no code changes in `slips.go` were needed.
- Scoped the `"implied"` negative assertion in `TestPickBoardTrayAndDockRenderImpliedChances` to `ui-ticket-rows` because the new waterfall driver bridge intentionally displays `Fair ... · Book implied ...` above the leg list.

## Open issues

None.

## Next-phase notes

### Task 2

- `PickDockView.Waterfall` is already populated with `Band`, `CombinedPercent`, `HasVigDrag`, `RedCount`, `GreenCount`, and `FairCombinedProb`, so Phase 3 can wire the `pick-dock` gauge bar and factor dots directly from `.Waterfall` and add the 2px bottom-edge meter on priced board cells using `.Review.Hit`.

## Files touched

- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: generate 600ms, format 4.9s, lint 5.7s, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
