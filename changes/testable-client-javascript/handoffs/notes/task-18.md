# Task 18: Move chart interactions into feature modules

## Done

- Moved slip chart leg overlays, SVG scrubbing, overlay persistence, and scrub readout into `web/client/features/charts/slip.ts`, with exported state and pure helpers and unit tests for overlay state, nearest-point selection, readout formatting, and scrub rendering.
- Moved the Record Book point inspector into `web/client/features/charts/record.ts`, extracting the popover placement math and covering state open/close, safe-link rendering, placement clamping, and fine-pointer detection with unit tests.
- Moved research chart interactions and initialization into `web/client/features/charts/research.ts`, with unit tests for bar chips, overlay state, team-form and EPA switches, player-chart scroll initialization, and swapped-root chart initialization.
- Removed the moved chart code from `web/client/legacy.ts`, wired the three modules through the lifecycle bus and `main.ts`, and rebuilt `web/static/app.js`.
- Verified client format, typecheck, lint, 130 unit tests, and build; `go test -short ./internal/web/ ./web/` and the 27-test `mise run client-behavior` suite pass.

## Deviations

- Slip and Record chart state now lives in explicit `SlipChartState` and `RecordChartState` objects created by `initSlipCharts` and `initRecordCharts`, so unit tests exercise state without touching module singletons; the old source-function names the Phase 8 Go tests assert remain in the chart modules.
- `recordChartPopoverPlacement` is a new pure helper behind `positionRecordChartPopover`, making the positioning math directly unit-testable while preserving the DOM behavior.
- Research chart initialization now exports `initResearch(ctx)` for lifecycle wiring and keeps `initResearchCharts(root)` as the root-sync helper called on load and after swaps.

## Open issues

- The Phase 8 Go source-string tests (`TestAppJSControlsSlipChartScrubbing` and `TestAppJSAndCSSSupportRecordChartInspection`) remain in place and green; Task 19 owns their behavior-test replacements and deletion, including keeping the Record chart CSS assertions in a static CSS test.
- One full behavior-suite run flaked on the pre-existing search-add success-toast wait; the suite passed cleanly on rerun.

## Next-phase notes

- Chart modules are initialized after `initTrail` in `main.ts`, with slip charts before research so after-swap overlay restore still precedes research chart initialization.
- Task 19 should add behavior tests for slip overlay restore after a swap, scrub readout, Record Book point inspection, and research chart initialization, then retire the Phase 8 Go source assertions per `source-test-map.md`.
- The chart markup hooks remain unchanged: `[data-slip-chart]`, `[data-chart-toggle-leg]`, `[data-record-chart]`, `[data-chart-popover]`, `[data-player-chart-card]`, `[data-team-form-chart]`, and `[data-epa-card]`.

## Commit

feat(client): move chart interactions

Slip chart overlays and scrubbing, Record Book point inspection, and research chart interactions now live in typed feature modules with unit coverage for overlay state and popover positioning. The move shrinks the legacy script and sets up Phase 8's behavior tests and Go source-test retirement.
