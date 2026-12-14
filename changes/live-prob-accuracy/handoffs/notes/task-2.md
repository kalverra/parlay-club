# Task 2

## Done

- Added `EvalOptions` and `EvaluateLegWithOptions` in `internal/progress/progress.go`, anchoring `PreGameProb` (and `anchorProb`) to `opts.FairProb` when in `(0, 1)` while keeping `EvaluateLeg` delegating with zero options.
- Added shared helpers `FairProbsFromReview` and `FairProbsForLegs` in `internal/analyzer/fair_ref.go` so both the web handler and snapshot recorder resolve `HitChance.Prob` through `hitChanceFor` / `ResolveFairRef`.
- Wired de-vigged `HitChance.Prob` into `evaluateSlipProgress` in `internal/web/slips.go` (from the already-computed `analyzer.ReviewSlip`) and into `recordLiveSnapshots` / `recordLiveSnapshotsForSlips` in `internal/refresh/live_snapshots.go` (via one `OddsForWeek` SQLite query per week).
- Added unit and integration tests in `internal/progress/progress_test.go`, `internal/analyzer/fair_ref_test.go`, `internal/refresh/live_snapshots_test.go`, and `internal/web/slips_unit_test.go` verifying pre-game review, live cards, and recorded snapshots share the same baseline.

## Deviations

- `internal/web/home.go` also calls `evaluateSlipProgress` for the group overview spotlight card without loading odds; updated its call site to pass `nil` so the home overview avoids extra SQLite queries and keeps its existing implied-probability fallback.

## Open issues

None.

## Next-phase notes

- `EvaluateLegWithOptions` and `FairProbsForLegs` are in place; Phase 3 can focus on Q4 blowout starter-pull dampening in `internal/progress/situation.go`, post-Q1 observed-pace blending in `internal/progress/progress.go`, and `docs/reference/odds-math.md`.
