## Done

- Added `BuildVersusTrend` in `internal/record/charts.go` to plot cumulative Club-vs-House score (`+1` when at least one member cashes, `-1` when The House wins, `0` on push) with a dashed zero baseline, chronological ordering, semantic tones, winner/casher tooltips, and `/slips/{id}` drill-down links.
- Added `BuildPickEmTrend` in `internal/record/charts.go` to plot weekly group Win % across a fixed `0%`–`100%` domain with a dashed `50%` reference line, chronological ordering, top picker tooltips, and `< 2` graded-week suppression.
- Added `MemberTrendInput` and `BuildMemberTrend` in `internal/record/charts.go` supporting Co-Op (`"parlays"`, cumulative flat-unit P/L across decided legs), Versus (`"versus"`, cumulative flat-unit P/L via `parlay.Units(versusRowResult(m.Status), m.CombinedDecimal)`), and Pick-Em (`"pickem"`, weekly Win % with a `50%` reference line), enforcing strict mode isolation.
- Extracted shared `paddedZeroDomain` and `buildCurveChart` helpers in `internal/record/charts.go` and reused them in `BuildUnitsCurve` alongside the new trend builders.
- Added unit tests in `internal/record/charts_test.go` covering `< 2` point suppression, chronological ordering, zero/50% reference lines, totals parity, mode isolation, tones, tooltips, and drill-down links.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 4 can call `record.BuildVersusTrend(report.Book.Slips)`, `record.BuildPickEmTrend(report.Record.WeeklyRows)`, and `record.BuildMemberTrend(record.MemberTrendInput{Mode: mode, ...})` directly in `internal/web/record.go`, reusing `buildCurveChartView` and `RecordCurveChartView` for `record.html` and `record_member.html`.

## Commit

feat(record): add versus, pick-em, and member trend charts

Add pure-Go SVG curve builders for Versus Club-vs-House score, Pick-Em weekly Win %, and member detail trend lines across all three modes so the remaining Record Book views can render consistent charts from existing service outputs.
