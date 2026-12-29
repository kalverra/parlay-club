## Done

- Added `internal/research/correlated.go` with market-mapped correlated metrics for receiving, rushing, rush+rec, passing, and anytime touchdown markets, aligned 1:1 to chart bars by week/opponent with recent-3 vs. season averages and up/down/flat trends.
- Added `ExpectedVsActual` callouts from `ff_opportunity` fields using L5 actual vs. L5 expected means, emitted only when the gap is at least 10%.
- Wired `CorrelatedStats` and `ExpectedVsActual` onto `PlayerReport` and populated them during `LoadPlayer` after chart construction.
- Added unit tests for per-market mappings and formatters, bar alignment and missing weeks, trend thresholds, expected-vs-actual gaps per market, and a full `LoadPlayer` integration test.

## Deviations

- Trend threshold uses a 2% relative delta against the season mean (with a 0.001 floor) rather than a zero threshold, so small rounding noise reads as `flat` while meaningful usage moves still show arrows.
- Correlated rows omit cleanly for unsupported markets such as kicking rather than inventing metrics with no nflverse source.

## Open issues

- `internal/web` does not yet map or render `CorrelatedStats` or `ExpectedVsActual`; Phase 3 templates must add those view fields.
- `BackfillHistoricalLinesFromArchive` still has no lazy/page-load caller (inherited from Task 1).
- `Window` support is still pending in Task 4; correlated rows currently align to the chart's L5 bars and season-wide averages.

## Next-phase notes

- `PlayerReport.CorrelatedStats` is `[]CorrelatedStat` with `Key`, `Label`, `Values` (same length/order as `PlayerChart.Bars`, nil `Value` for missing games), `RecentAvg`, `SeasonAvg`, `Delta`, and `Trend` (`up`/`down`/`flat`).
- `PlayerReport.ExpectedVsActual` is nil unless a mapped market has non-zero expected stats and a >=10% L5 gap; it carries `Summary`, `ActualPct`, and `ExpectedPct` for the visual callout.
- `buildCorrelatedStats(report, pWeeks, chartEntries, activeMarket)` runs after `buildPlayerChart`; if the `Window` task changes bar count, keep the `entries` mapping and bar order expectations in sync.

## Commit

feat(research): add correlated player prop stats

Player prop charts lacked the workload metrics that explain why a line sits where it does. Correlated stats now align opportunity metrics under each chart bar, surface recent-versus-season trends, and call out meaningful expected-versus-actual gaps.
