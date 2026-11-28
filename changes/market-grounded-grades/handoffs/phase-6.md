# Phase 6: Phase 6: Post-game honesty and line movement

## Done

### Task 16: Soften the `ClassifyProcessOutcome` summaries per the design table across slips, `/record`, and member history. - Add the per-leg line-move metric to slips-mode evals by grade band, shown in Grading Results with provenance. - Tests: record render strings and line-move math (same book vs. consensus fallback, mismatched line skipped).

- Softened `ClassifyProcessOutcome` summaries in `internal/analyzer/diagnostics.go` per the design table across settled slips, `/record`, and `/record/members/{id}` (`internal/analyzer/diagnostics_test.go`, `internal/web/record_test.go`).
- Added per-leg line-move computation (`LineMove` on `eval.ReplayedLeg`) in slips-mode replay (`internal/eval/replay.go`, `internal/eval/types.go`), matching the leg's book from the archived snapshot at `legs.created_at` when unique or falling back to pre-kickoff consensus at the exact same line, and skipping mismatched lines.
- Aggregated `LineMoveCount` and `AvgLineMove` per grade band on `eval.BandStats` (`internal/eval/metrics.go`) and surfaced the `Line Move` column in Grading Results (`internal/web/eval_results.go`, `web/templates/analyzer_results.html`) with section provenance and in `cmd/eval` band tables (`cmd/eval/main.go`).
- Added unit and integration tests for line-move math (`internal/eval/linemove_test.go`, `internal/eval/replay_test.go`) and Grading Results slips/market rendering (`internal/web/eval_results_test.go`).

### Task 17: Docs: amend the glossary's **Process vs. Outcome** definition to describe price-based process (no claims of flagged traps). Update `docs/concepts/record-book.md` and the Grading Results section of `docs/concepts/analyzer.md`.

- Amended the **Process vs. Outcome** definition in `GLOSSARY.md` to describe price-based pre-kickoff process (fair-priced `A`–`B` vs. steep-priced `C`–`F`) without claims of flagged traps.
- Updated `docs/concepts/record-book.md` to list the softened price-based Process vs. Outcome summaries under Graded slips.
- Updated the Post-game Process vs. Outcome and Offline evals / Grading Results sections of `docs/concepts/analyzer.md` to document the softened Process vs. Outcome copy and the slips-mode per-leg Line Move metric in Grading Results (`/docs/evals`) and `cmd/eval` band tables.
- Verified with `good-vibes docs lint` (0 errors).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `GLOSSARY.md`
- `cmd/eval/main.go`
- `docs/concepts/analyzer.md`
- `docs/concepts/record-book.md`
- `internal/analyzer/diagnostics.go`
- `internal/analyzer/diagnostics_test.go`
- `internal/eval/linemove_test.go`
- `internal/eval/metrics.go`
- `internal/eval/replay.go`
- `internal/eval/replay_test.go`
- `internal/eval/types.go`
- `internal/web/eval_results.go`
- `internal/web/eval_results_test.go`
- `internal/web/record_test.go`
- `web/templates/analyzer_results.html`

## Run log

- Mode: 
- Checkpoints: task-16, task-17
- Verify: verify passed: test 11.8s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
