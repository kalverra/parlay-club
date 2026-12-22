# Phase 1: Phase 1: Pure-Go Record Book SVG builders and Co-Op charts

## Done

### Task 1: Expose `ParlayScore` and `UnitsPL` on `record.SlipEntry` in…

- Added `ParlayScore int` and `UnitsPL float64` to `record.SlipEntry` in `internal/record/service.go`, populated from `grades.SlipSummaries[slipID].ParlayScore` and the existing `slipUnitsPL` helper.
- Added `ChartPoint`, `CurveChart`, `MatrixChart`, and `ScatterChart` types plus pure builders `BuildUnitsCurve`, `BuildProcessMatrix`, and `BuildSkillChalkScatter` in `internal/record/charts.go`.
- Reused Fritsch-Carlson monotone cubic Bezier smoothing (`formatSmoothPath`/`formatSmoothArea`) matching `internal/progress/chart.go`, with deterministic quadrant overlap offsets for the 2×2 matrix and label collision offsets for the Skill vs. Chalk scatter.
- Added unit tests in `internal/record/charts_test.go` covering `< 2` point suppression, chronological accumulation, zero/break-even baselines, letter-midpoint fallback, overlap offsets, label spacing, and `Service.LoadSeason` exposing `UnitsPL` and `ParlayScore`.

### Task 2: Map the three Co-Op charts into `RecordPage` in `internal/web/record.go` and render…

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

### Task 1

Task 2 can call `record.BuildUnitsCurve(report.Slips)`, `record.BuildProcessMatrix(report.Slips)`, and `record.BuildSkillChalkScatter(report.Book.Leaderboard, report.Season)` directly when mapping `RecordPage` in `internal/web/record.go`.

### Task 2

Phase 2 can reuse `RecordChartPointView`, `RecordCurveChartView`, `buildCurveChartView`, and `chartDotClass` in `internal/web/record.go` for the Versus, Pick-Em, and Member Detail trend curves. Phase 3's delegated JS in `web/static/app.js` can bind directly to `[data-record-chart]`, `[data-chart-point]`, and `[data-chart-popover]` already present in `web/templates/record.html`.

## Files touched

- `internal/record/charts.go`
- `internal/record/charts_test.go`
- `internal/record/service.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `web/static/app.css`
- `web/templates/record.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint reused, changed: internal/web/record.go, test reused, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
