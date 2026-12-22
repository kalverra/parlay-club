## Done

- Added `StepReady` (`"ready"`, label `"Ready · Waiting for kickoff"`) and `nextVersusStep` in `internal/slips/next.go` so Versus members never block each other before kickoff (`StepJoin` / `StepPick` / `StepReady`) and transition cleanly at `FirstKickoff` (`StepLive` when at least one valid entry exists or the slip is locked, `StepClosed` when zero valid entries exist, `StepDone` once graded).
- Updated `gradeSlip` in `internal/slips/rules.go` with `gradeVersusSlip` to wait until every leg of every entered (complete and rule-valid) player has a decided result (`WON`/`LOST`/`PUSH`/`VOID`), ignoring incomplete DNS members and grading `WON` if any player cashed, `PUSH` if every entered player pushed, and `LOST` otherwise (The House won).
- Re-grading an entered Versus leg back to `PENDING` or `NEEDS_GRADING` un-grades a `GRADED` slip back to `LOCKED` / `PENDING`; slips with zero entered players stay `OPEN` / `PENDING`.
- Added `TestNextStepVersus` in `internal/slips/next_test.go` and `TestVersusGradeSlipWaitsForAllEnteredLegs` / `TestVersusGradeSlipWithNoEnteredPlayersStaysOpen` in `internal/slips/grade_test.go`, verified with `go test -short -race ./internal/slips/...`.

## Deviations

None.

## Open issues

- `internal/web/home.go`, `internal/web/slips.go`, and `internal/web/pick.go` do not yet handle `slips.StepReady` explicitly; those surfaces are scheduled for Phases 3 and 4.

## Next-phase notes

- `NextStep` delegates Versus state evaluation to `IsVersusRevealed` and `IsVersusEntryValid`, so Phase 2's `AutoLockVersusIfDue` and mutation guards will align with `StepReady`/`StepLive`/`StepClosed` automatically.
- `gradeVersusSlip` uses the same `IsVersusEntryValid` and `slipResult` semantics as `RankVersus`, keeping slip grading and House podium rankings consistent.
