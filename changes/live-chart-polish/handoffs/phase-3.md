# Phase 3: Phase 3: Polished hero SVG rendering, live pulse, and touch scrubbing with event readouts

## Done

### Task 3: Wire `SlipChart` geometry, slip-scoped `<linearGradient>` fills, inline reference…

- Extended `SlipChartView`, `ChartMarkerView`, and `LegOverlayView` in `internal/web/slips.go` to pass `EventNote`, midpoint gridline geometry, `PreGameLabel` (with edge-aware Y placement), `IsLive`, markers, and serialized `ScrubPointsJSON` into templates.
- Updated `web/templates/partials.html` to render smooth `<path>` curves on the hero chart and leg sparklines, slip-scoped `<linearGradient id="slip-chart-grad-{{.SlipID}}">` fills, midpoint and `Pre XX%` reference labels, labeled window breaks, settlement/swing marker dots, reduced-motion-safe pulsing live end halo, overlay legend, and a reserved `[data-chart-readout]` line.
- Added `@keyframes slip-chart-pulse` and `.slip-chart-pulse` (with `prefers-reduced-motion: reduce`) to `web/tailwind/input.css` and regenerated `web/static/app.css`.
- Implemented pointer/touch and mouse-hover chart scrubbing plus overlay legend updates in `web/static/app.js`, and added coverage in `internal/web/slips_test.go` and `internal/web/static_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: generate 600ms, format reused, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
