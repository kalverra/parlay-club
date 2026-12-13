# Phase 2: Phase 2: Pure SVG chart and sparkline layout

## Done

### Task 3: Implement `BuildSlipChart` and `BuildLegSparkline` in `internal/progress/chart.go`…

- Implemented `BuildSlipChart` and `BuildLegSparkline` (plus `ProbPoint`, `LegChartInput`, `ChartBreak`, `LegOverlay`, `SlipChart`, and `LegSparkline`) in `internal/progress/chart.go`.
- Added compressed multi-window X-axis layout (`> 20m` gaps compressed with `ChartBreak` midpoints), auto-scaled slip-only paths (`25`/`50`/`75`/`100` ceilings with `1.15x` headroom), `0–100%` aligned leg-overlay paths, and `56×18` per-leg sparklines.
- Added unit tests in `internal/progress/chart_test.go` covering minimum point thresholds, auto-scale buckets, compressed multi-window gaps, all-gap timelines, leg overlay filtering/alignment, and sparklines.
- Documented `BuildSlipChart` and `BuildLegSparkline` behavior and API entries in `docs/reference/odds-math.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- Call `progress.BuildSlipChart(preGameProb, slipPoints, legInputs)` with `slipPoints` converted from `db.LiveProbSnapshotsForSlip` (`LegID == nil`) and `legInputs` built for each leg (`LegID != nil`). Convert `RecordedAt` to Eastern (`tz.Eastern()`) before passing if `StartLabel` (e.g. `"1:00p"`) should display in ET.
- `SlipChart.Show` is `false` when fewer than 2 slip snapshots exist; `LegOverlay` excludes `PUSH`/`VOID` legs and legs with fewer than 2 points.
- `BuildLegSparkline(preGameProb, tone, points)` returns `Show: false` when a leg has fewer than 2 points and renders a `56×18` polyline with a `BaseY` pre-game line on a fixed `0–100%` axis.

## Files touched

- `docs/reference/odds-math.md`
- `internal/progress/chart.go`
- `internal/progress/chart_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix changed: docs/reference/odds-math.md, generate 500ms, format reused, changed: internal/progress/chart_test.go, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
