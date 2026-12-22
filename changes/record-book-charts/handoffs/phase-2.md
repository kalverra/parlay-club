# Phase 2: Phase 2: Versus, Pick-Em, and Member Detail SVG trend charts

## Done

### Task 3: Add `BuildVersusTrend`, `BuildPickEmTrend`, and `BuildMemberTrend` (Co-Op, Versus, and…

- Added `BuildVersusTrend` in `internal/record/charts.go` to plot cumulative Club-vs-House score (`+1` when at least one member cashes, `-1` when The House wins, `0` on push) with a dashed zero baseline, chronological ordering, semantic tones, winner/casher tooltips, and `/slips/{id}` drill-down links.
- Added `BuildPickEmTrend` in `internal/record/charts.go` to plot weekly group Win % across a fixed `0%`–`100%` domain with a dashed `50%` reference line, chronological ordering, top picker tooltips, and `< 2` graded-week suppression.
- Added `MemberTrendInput` and `BuildMemberTrend` in `internal/record/charts.go` supporting Co-Op (`"parlays"`, cumulative flat-unit P/L across decided legs), Versus (`"versus"`, cumulative flat-unit P/L via `parlay.Units(versusRowResult(m.Status), m.CombinedDecimal)`), and Pick-Em (`"pickem"`, weekly Win % with a `50%` reference line), enforcing strict mode isolation.
- Extracted shared `paddedZeroDomain` and `buildCurveChart` helpers in `internal/record/charts.go` and reused them in `BuildUnitsCurve` alongside the new trend builders.
- Added unit tests in `internal/record/charts_test.go` covering `< 2` point suppression, chronological ordering, zero/50% reference lines, totals parity, mode isolation, tones, tooltips, and drill-down links.

### Task 4: Wire the Versus, Pick-Em, and Member trend charts into `internal/web/record.go`…

- Added `VersusTrendChart` and `PickEmTrendChart` to `RecordPage`, `TrendChart` to `RecordMemberPage`, and `ZeroLabel` to `RecordCurveChartView` in `internal/web/record.go`, wiring `record.BuildVersusTrend`, `record.BuildPickEmTrend`, and `record.BuildMemberTrend` (Co-Op, Versus, and Pick-Em).
- Rendered responsive inline SVG trend charts in `web/templates/record.html` (`versus-trend`, `pickem-trend`) and `web/templates/record_member.html` (`member-coop-trend`, `member-versus-trend`, `member-pickem-trend`) using semantic theme tokens, `data-chart-point` metadata, and `[data-chart-popover]` slots.
- Expanded `internal/web/record_test.go` to verify populated rendering, mode isolation, `/slips/{id}` drill-down links, and `50%` reference labels for Versus, Pick-Em, and all three Member Detail modes, and added `TestRecordBookModeAndMemberTrendChartsLowSample` for 1-point suppression.
- Scoped two existing newest-first ordering assertions in `internal/web/record_test.go` to their list containers so the chronological chart SVG rendered above the lists does not shadow them.

## Deviations

### Task 4

Added `ZeroLabel` to `RecordCurveChartView` (web layer only) so the dashed reference line label renders `0u` for Co-Op/Versus unit curves, `0` for Club-vs-House score, and `50%` for Pick-Em accuracy without modifying `internal/record/charts.go`.

## Open issues

None.

## Next-phase notes

### Task 3

Task 4 can call `record.BuildVersusTrend(report.Book.Slips)`, `record.BuildPickEmTrend(report.Record.WeeklyRows)`, and `record.BuildMemberTrend(record.MemberTrendInput{Mode: mode, ...})` directly in `internal/web/record.go`, reusing `buildCurveChartView` and `RecordCurveChartView` for `record.html` and `record_member.html`.

### Task 4

Phase 3 can add delegated `[data-record-chart]` tap/focus/hover popover handling in `web/static/app.js` and SVG focus/halo styling in `web/static/app.css`. All chart containers (`units-curve`, `skill-chalk`, `process-matrix`, `versus-trend`, `pickem-trend`, `member-coop-trend`, `member-versus-trend`, `member-pickem-trend`) share the same `[data-record-chart]`, `[data-chart-point]`, and `[data-chart-popover]` contract.

## Files touched

- `internal/record/charts.go`
- `internal/record/charts_test.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `web/templates/record.html`
- `web/templates/record_member.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 500ms, mod 0s, lint changed: internal/web/record_test.go, test 3.5s, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
