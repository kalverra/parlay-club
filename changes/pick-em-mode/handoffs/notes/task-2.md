## Done

- Added `internal/pickem/pickem.go` with `ErrPickLocked`, `CanEdit(game db.Game, now time.Time) bool`, and `GradePick(pickedTeam string, game db.Game) parlay.Result` using pure, deterministic logic.
- Added table-driven unit tests in `internal/pickem/pickem_test.go` covering scheduled/live/final lock boundaries and win/loss/push/pending grading cases.
- Extended `internal/refresh/grade.go` (`gradeSource.due` and `syncGrade`) to split leg grading (`syncGradeLegs`) and Pick-Em grading (`syncGradePickEm`), auto-grading pending `pickem_picks` on `FINAL` games with zero external HTTP calls and even when `s.slips` is `nil`.
- Added `TestGradeSourcePickEmAutoGradeZeroAPI` in `internal/refresh/grade_test.go` verifying `WON`/`LOST`/`PUSH` grading on `FINAL` games, `PENDING` preservation on `LIVE`/`SCHEDULED` games, zero box-score calls, and idempotent re-runs.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phase 2 handlers can call `pickem.CanEdit(game, deps.now())` and return HTTP 409 Conflict with `pickem.ErrPickLocked` when false.
- `syncGrade` now runs both leg grading and Pick-Em grading independently and records `GradeSource` once if either changed, returning joined errors via `errors.Join`.
