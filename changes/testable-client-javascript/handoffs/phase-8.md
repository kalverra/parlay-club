# Phase 8: Phase 8: Move the charts

## Done

### Task 18: Move slip chart overlays and scrub, the Record Book point inspector, and research…

- Moved slip chart leg overlays, SVG scrubbing, overlay persistence, and scrub readout into `web/client/features/charts/slip.ts`, with exported state and pure helpers and unit tests for overlay state, nearest-point selection, readout formatting, and scrub rendering.
- Moved the Record Book point inspector into `web/client/features/charts/record.ts`, extracting the popover placement math and covering state open/close, safe-link rendering, placement clamping, and fine-pointer detection with unit tests.
- Moved research chart interactions and initialization into `web/client/features/charts/research.ts`, with unit tests for bar chips, overlay state, team-form and EPA switches, player-chart scroll initialization, and swapped-root chart initialization.
- Removed the moved chart code from `web/client/legacy.ts`, wired the three modules through the lifecycle bus and `main.ts`, and rebuilt `web/static/app.js`.
- Verified client format, typecheck, lint, 130 unit tests, and build; `go test -short ./internal/web/ ./web/` and the 27-test `mise run client-behavior` suite pass.

### Task 19: Add behavior tests for overlay restore after a swap, scrub readout, and research chart…

- Added behavior tests for slip chart scrub readout tracking and release cleanup, slip leg overlay restore after a real `#slip-panel` swap, the Record Book point inspector with content, safe link, placement, Escape focus restore, and focus-change close, and research player chart initialization across a real window swap.
- Added a unit test for the Record Book init focus/Escape handlers and retired `TestAppJSControlsSlipChartScrubbing` and the client half of `TestAppJSAndCSSSupportRecordChartInspection`; its CSS assertions remain in `TestStaticCSSSupportsRecordChartInspection`.
- Updated `source-test-map.md` to record the Phase 8 retirements and named replacements.
- Stabilized the pre-existing search-add behavior test by waiting for `htmx-settling` to clear before clicking its direct add action, fixing a race that could submit the form natively instead of through HTMX.
- Verified client typecheck, lint, format, 131 unit tests, the full 31-test behavior suite, `go test -short ./...`, and `mise run phone-audit`.

### Phase review fix

- Replaced the module-level research bar globals in `web/client/features/charts/research.ts` with `ResearchChartState`, `createResearchChartState()`, and init-local state, exporting only the open and close helpers that unit tests drive.
- Added a unit test that drives `openResearchBar` and `closeResearchBar` through explicit state and the detail strip.
- Passed the injected document through `applySlipChartOverlay` to its toggle-button query and threaded it from `restoreSlipChartOverlays` and `toggleSlipChartOverlay`, so the `doc` seam is honored end to end.
- Extracted `selectorMatches`, `FakeElement`, and `FakeDocument` into `web/client/core/fake-dom.ts` and rebuilt the three chart test files on the shared fixtures.
- Rebuilt `web/static/app.js` and verified client typecheck, lint, formatting, and 132 unit tests.

## Deviations

### Task 18

- Slip and Record chart state now lives in explicit `SlipChartState` and `RecordChartState` objects created by `initSlipCharts` and `initRecordCharts`, so unit tests exercise state without touching module singletons; the old source-function names the Phase 8 Go tests assert remain in the chart modules.
- `recordChartPopoverPlacement` is a new pure helper behind `positionRecordChartPopover`, making the positioning math directly unit-testable while preserving the DOM behavior.
- Research chart initialization now exports `initResearch(ctx)` for lifecycle wiring and keeps `initResearchCharts(root)` as the root-sync helper called on load and after swaps.

### Task 19

- None.

## Open issues

### Task 18

- The Phase 8 Go source-string tests (`TestAppJSControlsSlipChartScrubbing` and `TestAppJSAndCSSSupportRecordChartInspection`) remain in place and green; Task 19 owns their behavior-test replacements and deletion, including keeping the Record chart CSS assertions in a static CSS test.
- One full behavior-suite run flaked on the pre-existing search-add success-toast wait; the suite passed cleanly on rerun.

### Task 19

- None.

## Next-phase notes

### Task 18

- Chart modules are initialized after `initTrail` in `main.ts`, with slip charts before research so after-swap overlay restore still precedes research chart initialization.
- Task 19 should add behavior tests for slip overlay restore after a swap, scrub readout, Record Book point inspection, and research chart initialization, then retire the Phase 8 Go source assertions per `source-test-map.md`.
- The chart markup hooks remain unchanged: `[data-slip-chart]`, `[data-chart-toggle-leg]`, `[data-record-chart]`, `[data-chart-popover]`, `[data-player-chart-card]`, `[data-team-form-chart]`, and `[data-epa-card]`.

### Task 19

- All Phase 8 Go source assertions are retired; no client source-string tests remain for charts.
- The behavior suite now has 31 tests; each new chart test opens its own scenario and asserts DOM state through a real swap or interaction.
- The Record Book behavior test dispatches synthetic `focusin`/`focusout` events for the unpinned focus path because headless Chrome under mobile emulation does not emit `focusin` for programmatic focus of SVG `<g>` elements; the unit test covers the same handlers directly.
- Chart markup hooks remain unchanged: `[data-slip-chart]`, `[data-chart-toggle-leg]`, `[data-record-chart]`, `[data-chart-point]`, `[data-chart-popover]`, `[data-player-chart-card]`, `[data-player-chart-scroll]`, `[data-team-form-chart]`, and `[data-epa-card]`.

### Phase review fix

- Chart modules keep their mutable state in a `create*State()` object created inside `init*`; new chart code should follow the same pattern rather than module singletons.
- New client unit tests should import the shared fake DOM from `web/client/core/fake-dom.ts` instead of defining local element fixtures.

## Files touched

- `internal/web/static_test.go`
- `scripts/client-behavior.test.mjs`
- `web/client/core/fake-dom.ts`
- `web/client/features/charts/record.test.ts`
- `web/client/features/charts/record.ts`
- `web/client/features/charts/research.test.ts`
- `web/client/features/charts/research.ts`
- `web/client/features/charts/slip.test.ts`
- `web/client/features/charts/slip.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-18, task-19, phase-8-review-2, phase-8-review-3
- Verify: verify passed: gv-fix reused, generate reused, mod reused, lint reused, test 5.1s, betterleaks 0s; skipped: tooling-deps (no matching files), tooling-typecheck (no matching files), tooling-test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
