# Phase 1: Phase 1: Deterministic synthetic Parlay-grade evaluation

## Done

### Task 1: Add `ParlayGradeSummary` and `ParlayGradeRow` to `internal/eval/types.go`, implement…

- Added `ParlayGradeRow`, `ParlayGradeSummary`, and `Report.ParlayGrades` to `internal/eval/types.go`.
- Implemented deterministic per-week seeded 2–6 leg cross-game (up to 200/week/size) and same-game (up to 50/week/size) parlay sampling, opposing-side filtering, `analyzer.ReviewSlip` grading, and `A`–`F` hold/payout/ROI aggregation in `internal/eval/parlays.go`.
- Wired `buildParlayGradeSummary` into `EvaluateSlateWithOptions` in `internal/eval/eval.go` and added `PARLAY GRADES` text output to `cmd/eval/main.go`.
- Added unit tests in `internal/eval/eval_test.go` and `cmd/eval/main_test.go` covering determinism, opposing-side exclusion, and `A`–`F` payout/hold/ROI math.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `eval.Report` now includes `ParlayGrades` (`parlay_grades` in JSON), so Phase 2's `eval_snapshots` cache and `SnapshotVersion` (`"v1"`) will persist and serve it directly.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `internal/eval/eval.go`
- `internal/eval/eval_test.go`
- `internal/eval/parlays.go`
- `internal/eval/types.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 700ms, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
