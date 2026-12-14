## Done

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

## Commit

feat(web): polish live chart SVG and add touch scrubbing

Render smooth monotone cubic paths, slip-scoped gradient fills, inline reference annotations, movement markers, and a pulsing live end dot on the slip hit-chance chart. Add pointer and touch scrubbing so users can inspect exact clock, hit chance, delta, and movement-event notes at phone width.
