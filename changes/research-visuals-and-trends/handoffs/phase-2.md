# Phase 2: Phase 2: Market-mapped correlated trends, expected-vs-actual, and L5/L10/Season windows

## Done

### Task 3: Add `internal/research/correlated.go` mapping each player prop market to its 2–3 core…

- Added `internal/research/correlated.go` with market-mapped correlated metrics for receiving, rushing, rush+rec, passing, and anytime touchdown markets, aligned 1:1 to chart bars by week/opponent with recent-3 vs. season averages and up/down/flat trends.
- Added `ExpectedVsActual` callouts from `ff_opportunity` fields using L5 actual vs. L5 expected means, emitted only when the gap is at least 10%.
- Wired `CorrelatedStats` and `ExpectedVsActual` onto `PlayerReport` and populated them during `LoadPlayer` after chart construction.
- Added unit tests for per-market mappings and formatters, bar alignment and missing weeks, trend thresholds, expected-vs-actual gaps per market, and a full `LoadPlayer` integration test.

### Task 4: Add `Window` (`l5` / `l10` / `season`) support to `research.PlayerRequest`…

- Added `Window` to `research.PlayerRequest` and `research.PlayerReport` with `NormalizeWindow` defaulting empty or unknown values to `l5`.
- `LoadPlayer` now slices chart bars, game contexts, correlated rows, and per-bar own-line counts to L5, L10, or Season while keeping L5 and season summary stats fixed.
- Threaded `Window` through `BetRequest`/`LoadBet` so `/research/bet?window=` reaches the player report.
- Wired `?window=` in the player partial, full research page/panel, and bet page handlers, and mapped `Window` onto `PlayerResearchView` (market links preserve a non-default window).
- Added `internal/research/window_test.go` plus `TestResearchPlayerWindowQuery` and `TestResearchBetWindowQuery`; verified lint and tests through the gate.

## Deviations

### Task 3

- Trend threshold uses a 2% relative delta against the season mean (with a 0.001 floor) rather than a zero threshold, so small rounding noise reads as `flat` while meaningful usage moves still show arrows.
- Correlated rows omit cleanly for unsupported markets such as kicking rather than inventing metrics with no nflverse source.

### Task 4

- The design named `Window` on `PlayerRequest`/`PlayerReport` but also required wiring `/research/bet?window=`; added a matching `Window` field to `BetRequest` and forwarded it in `LoadBet`.

## Open issues

### Task 3

- `internal/web` does not yet map or render `CorrelatedStats` or `ExpectedVsActual`; Phase 3 templates must add those view fields.
- `BackfillHistoricalLinesFromArchive` still has no lazy/page-load caller (inherited from Task 1).
- `Window` support is still pending in Task 4; correlated rows currently align to the chart's L5 bars and season-wide averages.

### Task 4

- Phase 3 templates must render the L5/L10/Season toggle using `PlayerResearchView.Window`; the player chart heading still says "Last 5 Games" and long windows are not yet horizontally scrollable.
- `L5Median`, `L5Min`, `L5Max`, `L5Hits`, and `SeasonHits` remain L5/season-scoped regardless of the chart window; `OwnLineHits`/`OwnLineTotal` follow the rendered window bars.
- Correlated rows return one value per rendered bar for the active window, while their recent-3/season averages and `ExpectedVsActual` stay season- and L5-scoped.
- Explorer chip/search URLs still do not carry `window`; the toggle is expected to target `/research/players/{espnID}` directly.

## Next-phase notes

### Task 3

- `PlayerReport.CorrelatedStats` is `[]CorrelatedStat` with `Key`, `Label`, `Values` (same length/order as `PlayerChart.Bars`, nil `Value` for missing games), `RecentAvg`, `SeasonAvg`, `Delta`, and `Trend` (`up`/`down`/`flat`).
- `PlayerReport.ExpectedVsActual` is nil unless a mapped market has non-zero expected stats and a >=10% L5 gap; it carries `Summary`, `ActualPct`, and `ExpectedPct` for the visual callout.
- `buildCorrelatedStats(report, pWeeks, chartEntries, activeMarket)` runs after `buildPlayerChart`; if the `Window` task changes bar count, keep the `entries` mapping and bar order expectations in sync.

### Task 4

- Exported helpers: `research.WindowL5`, `research.WindowL10`, `research.WindowSeason`, and `research.NormalizeWindow`.
- Chart context resolution now takes pre-sliced window games and entries; `PlayerChart.Bars` length is the window size (max 5, max 10, or full season).
- Fallback bar labels for games beyond L5 use `G1`..`G#`, then `L5`..`L2`, `Last` for the most recent bars.
- Market selector links append `&window=` when the active window is not `l5`; default-window HTML links are unchanged.

## Files touched

- `internal/research/bet.go`
- `internal/research/charts.go`
- `internal/research/correlated.go`
- `internal/research/correlated_test.go`
- `internal/research/player.go`
- `internal/research/window_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 500ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
