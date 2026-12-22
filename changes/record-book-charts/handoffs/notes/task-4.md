## Done

- Added `VersusTrendChart` and `PickEmTrendChart` to `RecordPage`, `TrendChart` to `RecordMemberPage`, and `ZeroLabel` to `RecordCurveChartView` in `internal/web/record.go`, wiring `record.BuildVersusTrend`, `record.BuildPickEmTrend`, and `record.BuildMemberTrend` (Co-Op, Versus, and Pick-Em).
- Rendered responsive inline SVG trend charts in `web/templates/record.html` (`versus-trend`, `pickem-trend`) and `web/templates/record_member.html` (`member-coop-trend`, `member-versus-trend`, `member-pickem-trend`) using semantic theme tokens, `data-chart-point` metadata, and `[data-chart-popover]` slots.
- Expanded `internal/web/record_test.go` to verify populated rendering, mode isolation, `/slips/{id}` drill-down links, and `50%` reference labels for Versus, Pick-Em, and all three Member Detail modes, and added `TestRecordBookModeAndMemberTrendChartsLowSample` for 1-point suppression.
- Scoped two existing newest-first ordering assertions in `internal/web/record_test.go` to their list containers so the chronological chart SVG rendered above the lists does not shadow them.

## Deviations

Added `ZeroLabel` to `RecordCurveChartView` (web layer only) so the dashed reference line label renders `0u` for Co-Op/Versus unit curves, `0` for Club-vs-House score, and `50%` for Pick-Em accuracy without modifying `internal/record/charts.go`.

## Open issues

None.

## Next-phase notes

Phase 3 can add delegated `[data-record-chart]` tap/focus/hover popover handling in `web/static/app.js` and SVG focus/halo styling in `web/static/app.css`. All chart containers (`units-curve`, `skill-chalk`, `process-matrix`, `versus-trend`, `pickem-trend`, `member-coop-trend`, `member-versus-trend`, `member-pickem-trend`) share the same `[data-record-chart]`, `[data-chart-point]`, and `[data-chart-popover]` contract.

## Commit

feat(record): wire Versus, Pick-Em, and member trend charts

Connect the remaining pure-Go SVG trend builders to the Record Book and member detail pages so every mode shows its own isolated trend curve when enough graded entries exist.
