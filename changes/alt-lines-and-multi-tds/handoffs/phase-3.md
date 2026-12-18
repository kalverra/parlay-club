# Phase 3: Phase 3: Grader, live progress, and analyzer parity for alts and multi-TDs

## Done

### Task 5: Update `internal/grader/grader.go` (`gradePlayerProp`) and `internal/progress`…

- Updated `gradePlayerProp` in `internal/grader/grader.go` to grade `ANYTIME_TD` against `db.TDTarget(leg.Line)` (`>= 1`, `>= 2`, `>= 3` non-passing touchdowns).
- Generalized `evaluateAnytimeTD` and `uniformSegments` in `internal/progress/props.go` to support `2+ TDs` and `3+ TDs` (`"<cur> / <target> TD"` labels, `2`/`3`-segment bars across scheduled, live, and settled states, and Poisson tail live probabilities via `solvePoissonLambda(target, p0Yes)` and `poissonTail(target-curTDs, lambdaRem)`).
- Added unit tests in `internal/grader/grader_test.go`, `internal/progress/props_test.go`, and `internal/progress/segments_test.go`, and updated `docs/reference/odds-math.md`.

### Task 6: Update `internal/analyzer/fair_ref.go` (`resolveAnytimeTDEstRef` scoped to…

- Scoped `resolveAnytimeTDEstRef` in `internal/analyzer/fair_ref.go` to `leg.Line == nil` so primary `ANYTIME_TD` keeps its 12% one-way hold estimate while `2+ TDs` (`Line = 1.5`) and `3+ TDs` (`Line = 2.5`) fall back to `FairSourceNone` (implied probability).
- Updated `pairBookRows` in `internal/analyzer/sharp.go` to prefer `!row.IsAlt` rows for `Game.Sharp` while keeping all lines in `Game.SharpByLine` and `Game.Quotes`.
- Added regression tests in `internal/analyzer/sharp_test.go`, `internal/analyzer/fair_ref_test.go`, `internal/analyzer/value_test.go`, and `internal/analyzer/lint_test.go` covering primary-over-balanced-alt sharp selection, exact-line alt quotes, implied fallback for one-sided alts and 2+/3+ TDs, chalk tax on juiced safe alts, and `td_cluster`, `fav_rb_td`, `total_contradiction`, `book_refuses`, and `book_may_refuse`.
- Updated `docs/reference/analyzer-rules.md` to document primary-preferred `Game.Sharp` pairing and `line == nil` scoping for `one_way_est`.

## Deviations

### Task 5

The task named `internal/progress/segments.go`, but segment helpers (`uniformSegments`, `buildPropSegments`) live in `internal/progress/props.go` (only `segments_test.go` exists), so those changes went into `internal/progress/props.go` and `internal/progress/segments_test.go`.

## Open issues

None.

## Next-phase notes

### Task 5

Task 6 can now rely on `ANYTIME_TD` grading and live progress handling `Line = 1.5` and `Line = 2.5` when updating analyzer fair-reference and sharp-benchmark logic.

### Task 6

Phase 4 can now build `BuildDualBookWithAlts` and alt `LineGroup` pairing knowing `internal/analyzer` resolves exact-line fair references, keeps `Game.Sharp` primary-preferred, and lints alt rungs and 2+/3+ TDs without extra changes.

## Files touched

- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/fair_ref.go`
- `internal/analyzer/fair_ref_test.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/sharp.go`
- `internal/analyzer/sharp_test.go`
- `internal/analyzer/value_test.go`
- `internal/grader/grader.go`
- `internal/grader/grader_test.go`
- `internal/progress/props.go`
- `internal/progress/props_test.go`
- `internal/progress/segments_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/reference/analyzer-rules.md, generate 400ms, mod 0s, lint reused, changed: internal/analyzer/sharp.go, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
