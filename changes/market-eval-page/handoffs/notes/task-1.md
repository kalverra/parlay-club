## Done

- Added `ParlayGradeRow`, `ParlayGradeSummary`, and `Report.ParlayGrades` to `internal/eval/types.go`.
- Implemented deterministic per-week seeded 2–6 leg cross-game (up to 200/week/size) and same-game (up to 50/week/size) parlay sampling, opposing-side filtering, `analyzer.ReviewSlip` grading, and `A`–`F` hold/payout/ROI aggregation in `internal/eval/parlays.go`.
- Wired `buildParlayGradeSummary` into `EvaluateSlateWithOptions` in `internal/eval/eval.go` and added `PARLAY GRADES` text output to `cmd/eval/main.go`.
- Added unit tests in `internal/eval/eval_test.go` and `cmd/eval/main_test.go` covering determinism, opposing-side exclusion, and `A`–`F` payout/hold/ROI math.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `eval.Report` now includes `ParlayGrades` (`parlay_grades` in JSON), so Phase 2's `eval_snapshots` cache and `SnapshotVersion` (`"v1"`) will persist and serve it directly.

## Commit

feat(eval): add deterministic synthetic parlay grade evaluation

Exhaustive enumeration of 2-6 leg parlays over an NFL slate explodes combinatorially, while policy backtests only cover narrow archetypes. Seeded weekly sampling with opposing-side exclusion lets the market-wide eval report measure A-F Parlay grade hit rates, hold, and ROI deterministically.
