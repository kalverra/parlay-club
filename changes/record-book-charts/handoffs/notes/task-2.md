## Done

- Added `RecordChartPointView`, `RecordCurveChartView`, `RecordMatrixChartView`, and `RecordScatterChartView` in `internal/web/record.go` and wired `UnitsCurveChart`, `ProcessMatrixChart`, and `SkillChalkChart` into `RecordPage` via `record.BuildUnitsCurve`, `record.BuildProcessMatrix`, and `record.BuildSkillChalkScatter`.
- Mapped point tone strings to semantic Tailwind SVG classes (`fill-positive`, `fill-danger`, `fill-warning`, `fill-accent`, `fill-ink-muted` with `stroke-surface`) and precomputed `LabelX`/`LabelY` coordinates for template rendering.
- Rendered the three responsive inline `<svg>` cards in `web/templates/record.html` with `data-record-chart`, `data-chart-point`, `data-title`, `data-subtitle`, `data-href`, invisible `r="12"` touch hit circles, keyboard-focusable `<g role="button" tabindex="0">` targets, and `<div data-chart-popover hidden>` slots.
- Added `TestRecordBookCoOpChartsPopulatedAndLowSample` in `internal/web/record_test.go` covering a populated 2025 season (all three charts rendered with drill-down `data-href` values) and a low-sample 2024 season (all three charts hidden cleanly).
- Regenerated `web/static/app.css` via `good-vibes verify generate`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 can reuse `RecordChartPointView`, `RecordCurveChartView`, `buildCurveChartView`, and `chartDotClass` in `internal/web/record.go` for the Versus, Pick-Em, and Member Detail trend curves. Phase 3's delegated JS in `web/static/app.js` can bind directly to `[data-record-chart]`, `[data-chart-point]`, and `[data-chart-popover]` already present in `web/templates/record.html`.

## Commit

feat(record): render Co-Op SVG charts on Record Book

Maps the pure-Go Units P/L curve, Process vs. Outcome matrix, and Skill vs. Chalk scatter into the Record Book page model and renders them as theme-aware inline SVGs with phone-friendly touch targets and popover hooks.
