## Done

- Added `SlipCharts` and `BuildSlipChartsFromSnapshots` in `internal/progress/chart.go` to partition `db.LiveProbSnapshot` rows into slip and per-leg Eastern-time series, build per-leg sparklines, apply the `"Leg %d"` blank-selection fallback, and assemble the slip hero chart.
- Replaced `buildSlipLiveChartData` in `internal/web/slips.go` with a call to `progress.BuildSlipChartsFromSnapshots`.
- Added unit tests in `internal/progress/chart_test.go` covering empty snapshots, slip/leg partitioning, Eastern timezone conversion, and blank-selection fallback.
- Verified `go test -short ./internal/progress/...`, `go test -short ./internal/web/...`, and `golangci-lint run ./internal/progress/... ./internal/web/...` pass with zero issues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can add `QuarterProgress`, `LiveGameGroup`, `NotablePlaysForGame`, and `GroupLiveGames` in `internal/progress/live_games.go`, reusing `indexGamesAndBoxes` from `internal/progress/slip.go`, and then simplify `buildLiveGames` in `internal/web/slips.go`.
