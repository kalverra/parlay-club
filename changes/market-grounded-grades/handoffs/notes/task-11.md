## Done

- Added `ArtifactBundle.CalWeeks`, `DistModelArtifact.Provenance`, `MarketCalWeeks`, `AllCalWeeks`, `FormatGateWeek`, and `ValidateEvalWeeksAfterCalWeeks` in `internal/modelv2/artifact.go` and `internal/modelv2/gates.go`.
- Added `eval.EvaluateGates` in `internal/eval/gates.go` and `cmd/eval --write-gates <path>` in `cmd/eval/main.go`, running the gated-blend `EngineV2` variant over weeks strictly after the artifact's `CalWeeks`, refusing empty or overlapping week ranges, and writing `gates.json` with per-market `MarketGate` entries, provenance, and `ArtifactSHA256`.
- Added `DataSource` and `Books` tracking to `eval.ReplayDataset` (`internal/eval/types.go`, `internal/eval/replay.go`) and `Provenance` to `SuiteReport`, `Report`, `CalibrationMetrics`, `MarketExplanationMetrics`, `MarketBeatingMetrics`, and `DiffReport` (`internal/eval/metrics.go`).
- Rendered provenance in `cmd/eval` text/markdown outputs (`cmd/eval/main.go`) and across Grading Results sections (`internal/web/eval_results.go`, `web/templates/analyzer_results.html`).
- Added tests for overlap/empty-range refusal, under-250 `Passed=false` gate output, `SuiteReport` provenance, and Grading Results provenance rendering (`internal/eval/gates_test.go`, `cmd/eval/main_test.go`, `internal/web/eval_results_test.go`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `ArtifactBundle` and `DistModelArtifact` now support optional `cal_weeks` and `provenance` fields so the Python export and post-retrain `--write-gates` runs can enforce strictly-after `CalWeeks` windows.

## Commit

Add cmd/eval --write-gates and SuiteReport provenance

Runs the gated-blend engine variant over post-calibration weeks to emit MarketGate entries bound to the artifact hash while refusing empty or overlapping week ranges, and surfaces dataset provenance across SuiteReport and Grading Results.
