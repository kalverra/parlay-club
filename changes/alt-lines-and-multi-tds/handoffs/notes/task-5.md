## Done

- Updated `gradePlayerProp` in `internal/grader/grader.go` to grade `ANYTIME_TD` against `db.TDTarget(leg.Line)` (`>= 1`, `>= 2`, `>= 3` non-passing touchdowns).
- Generalized `evaluateAnytimeTD` and `uniformSegments` in `internal/progress/props.go` to support `2+ TDs` and `3+ TDs` (`"<cur> / <target> TD"` labels, `2`/`3`-segment bars across scheduled, live, and settled states, and Poisson tail live probabilities via `solvePoissonLambda(target, p0Yes)` and `poissonTail(target-curTDs, lambdaRem)`).
- Added unit tests in `internal/grader/grader_test.go`, `internal/progress/props_test.go`, and `internal/progress/segments_test.go`, and updated `docs/reference/odds-math.md`.

## Deviations

The task named `internal/progress/segments.go`, but segment helpers (`uniformSegments`, `buildPropSegments`) live in `internal/progress/props.go` (only `segments_test.go` exists), so those changes went into `internal/progress/props.go` and `internal/progress/segments_test.go`.

## Open issues

None.

## Next-phase notes

Task 6 can now rely on `ANYTIME_TD` grading and live progress handling `Line = 1.5` and `Line = 2.5` when updating analyzer fair-reference and sharp-benchmark logic.
