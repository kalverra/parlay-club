## Done

- Softened `ClassifyProcessOutcome` summaries in `internal/analyzer/diagnostics.go` per the design table across settled slips, `/record`, and `/record/members/{id}` (`internal/analyzer/diagnostics_test.go`, `internal/web/record_test.go`).
- Added per-leg line-move computation (`LineMove` on `eval.ReplayedLeg`) in slips-mode replay (`internal/eval/replay.go`, `internal/eval/types.go`), matching the leg's book from the archived snapshot at `legs.created_at` when unique or falling back to pre-kickoff consensus at the exact same line, and skipping mismatched lines.
- Aggregated `LineMoveCount` and `AvgLineMove` per grade band on `eval.BandStats` (`internal/eval/metrics.go`) and surfaced the `Line Move` column in Grading Results (`internal/web/eval_results.go`, `web/templates/analyzer_results.html`) with section provenance and in `cmd/eval` band tables (`cmd/eval/main.go`).
- Added unit and integration tests for line-move math (`internal/eval/linemove_test.go`, `internal/eval/replay_test.go`) and Grading Results slips/market rendering (`internal/web/eval_results_test.go`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Soften post-game summaries and add slips line-move metric

Align post-game ProcessOutcome summaries with the friendlier, non-lecturing tone across slips, record, and member history views. Add per-leg pre-kickoff line-move tracking by grade band in slips-mode evals and Grading Results so users and evaluators can see whether picked prices beat closing numbers.
