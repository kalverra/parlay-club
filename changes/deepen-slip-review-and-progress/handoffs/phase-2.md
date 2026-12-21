# Phase 2: Phase 2: Deepen slip evaluation and chart assembly in `internal/progress`

## Done

### Task 3: Add `SlipEvaluation` and `EvaluateSlipFromGames` in `internal/progress` with unit tests…

- Added `SlipEvaluation`, `EvaluateSlipFromGames`, and unexported `indexGamesAndBoxes` in `internal/progress/slip.go` to index games, decode `BoxScoreJSON` once per live or final game (failing soft on invalid JSON), evaluate legs with `FairProb` overrides, and aggregate slip progress.
- Replaced `evaluateSlipProgress` in `internal/web/slips.go` and its caller in `internal/web/home.go` (renaming the local `progress` variable in `buildGroupOverviewPage` to `progressSummary` to avoid shadowing the `progress` package import).
- Added unit tests in `internal/progress/slip_test.go` covering empty legs, live and final box-score decoding, malformed `BoxScoreJSON` fail-soft, unlinked and unknown game legs, and `FairProb` overrides with pushed/voided legs.
- Verified `go test -short ./internal/progress/...`, `go test -short ./internal/web/...`, and `golangci-lint run ./internal/progress/... ./internal/web/...` pass with zero issues.

### Task 4: Add `SlipCharts` and `BuildSlipChartsFromSnapshots` in `internal/progress` with unit…

- Added `SlipCharts` and `BuildSlipChartsFromSnapshots` in `internal/progress/chart.go` to partition `db.LiveProbSnapshot` rows into slip and per-leg Eastern-time series, build per-leg sparklines, apply the `"Leg %d"` blank-selection fallback, and assemble the slip hero chart.
- Replaced `buildSlipLiveChartData` in `internal/web/slips.go` with a call to `progress.BuildSlipChartsFromSnapshots`.
- Added unit tests in `internal/progress/chart_test.go` covering empty snapshots, slip/leg partitioning, Eastern timezone conversion, and blank-selection fallback.
- Verified `go test -short ./internal/progress/...`, `go test -short ./internal/web/...`, and `golangci-lint run ./internal/progress/... ./internal/web/...` pass with zero issues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

Task 4 can add `SlipCharts` and `BuildSlipChartsFromSnapshots` in `internal/progress/chart.go` and replace `buildSlipLiveChartData` in `internal/web/slips.go`. Phase 3 (`GroupLiveGames`) can reuse the unexported `indexGamesAndBoxes` helper added in `internal/progress/slip.go`.

### Task 4

Phase 3 can add `QuarterProgress`, `LiveGameGroup`, `NotablePlaysForGame`, and `GroupLiveGames` in `internal/progress/live_games.go`, reusing `indexGamesAndBoxes` from `internal/progress/slip.go`, and then simplify `buildLiveGames` in `internal/web/slips.go`.

## Files touched

- `internal/progress/chart.go`
- `internal/progress/chart_test.go`
- `internal/progress/slip.go`
- `internal/progress/slip_test.go`
- `internal/web/home.go`
- `internal/web/slips.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 400ms, mod 0s, lint 4.2s, test 2.7s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
