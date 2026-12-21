## Done

- Added `SlipEvaluation`, `EvaluateSlipFromGames`, and unexported `indexGamesAndBoxes` in `internal/progress/slip.go` to index games, decode `BoxScoreJSON` once per live or final game (failing soft on invalid JSON), evaluate legs with `FairProb` overrides, and aggregate slip progress.
- Replaced `evaluateSlipProgress` in `internal/web/slips.go` and its caller in `internal/web/home.go` (renaming the local `progress` variable in `buildGroupOverviewPage` to `progressSummary` to avoid shadowing the `progress` package import).
- Added unit tests in `internal/progress/slip_test.go` covering empty legs, live and final box-score decoding, malformed `BoxScoreJSON` fail-soft, unlinked and unknown game legs, and `FairProb` overrides with pushed/voided legs.
- Verified `go test -short ./internal/progress/...`, `go test -short ./internal/web/...`, and `golangci-lint run ./internal/progress/... ./internal/web/...` pass with zero issues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 4 can add `SlipCharts` and `BuildSlipChartsFromSnapshots` in `internal/progress/chart.go` and replace `buildSlipLiveChartData` in `internal/web/slips.go`. Phase 3 (`GroupLiveGames`) can reuse the unexported `indexGamesAndBoxes` helper added in `internal/progress/slip.go`.
