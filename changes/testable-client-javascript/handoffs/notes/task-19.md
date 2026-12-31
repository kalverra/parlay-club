# Task 19: Cover chart behavior and retire Phase 8 source tests

## Done

- Added behavior tests for slip chart scrub readout tracking and release cleanup, slip leg overlay restore after a real `#slip-panel` swap, the Record Book point inspector with content, safe link, placement, Escape focus restore, and focus-change close, and research player chart initialization across a real window swap.
- Added a unit test for the Record Book init focus/Escape handlers and retired `TestAppJSControlsSlipChartScrubbing` and the client half of `TestAppJSAndCSSSupportRecordChartInspection`; its CSS assertions remain in `TestStaticCSSSupportsRecordChartInspection`.
- Updated `source-test-map.md` to record the Phase 8 retirements and named replacements.
- Stabilized the pre-existing search-add behavior test by waiting for `htmx-settling` to clear before clicking its direct add action, fixing a race that could submit the form natively instead of through HTMX.
- Verified client typecheck, lint, format, 131 unit tests, the full 31-test behavior suite, `go test -short ./...`, and `mise run phone-audit`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- All Phase 8 Go source assertions are retired; no client source-string tests remain for charts.
- The behavior suite now has 31 tests; each new chart test opens its own scenario and asserts DOM state through a real swap or interaction.
- The Record Book behavior test dispatches synthetic `focusin`/`focusout` events for the unpinned focus path because headless Chrome under mobile emulation does not emit `focusin` for programmatic focus of SVG `<g>` elements; the unit test covers the same handlers directly.
- Chart markup hooks remain unchanged: `[data-slip-chart]`, `[data-chart-toggle-leg]`, `[data-record-chart]`, `[data-chart-point]`, `[data-chart-popover]`, `[data-player-chart-card]`, `[data-player-chart-scroll]`, `[data-team-form-chart]`, and `[data-epa-card]`.

## Commit

test(client): cover chart behavior

Chart interactions now have browser coverage for slip scrubbing, overlay restore across swaps, Record Book point inspection, and research chart initialization. The Phase 8 Go source-string tests are retired, leaving only the Record chart CSS assertions in a static CSS test.
