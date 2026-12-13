# Task 2: Live and grade snapshot capture

## Done

- Added `internal/refresh/live_snapshots.go` to evaluate active/live slips and counting/pushed/voided legs with `progress.EvaluateLeg` and `progress.EvaluateSlip` and persist deduplicated snapshots via `RecordLiveProbSnapshots`, logging warnings without failing refresh passes.
- Hooked `recordLiveSnapshots` into `internal/refresh/live.go` (`syncLive`) for both single-slip and week-wide live ticks, and `recordLiveSnapshotsForSlips` into `internal/refresh/grade.go` (`syncGrade`) after `AutoGradeLegs`.
- Added `internal/refresh/live_snapshots_test.go` covering pre-game anchor seeding, sub-1% deadband deduplication, `>= 1%` swing capture, week-wide scoping, settlement capture (`CASHED`/`BUSTED`), and zero paid API calls.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `LiveProbSnapshotsForSlip(ctx, slipID)` returns snapshots ordered by `(recorded_at, id)` with `LegID == nil` for the combined slip series and `LegID != nil` for individual legs (including legs that transitioned to `PUSH` or `VOID`).
- Pre-game `SCHEDULED` anchors are seeded automatically on the first live/settled tick at each leg's kickoff (or `earliestLiveKickoff` for the slip), clamped before `now`.

## Commit

feat(refresh): capture live hit-chance snapshots on sync and grade

Recording deduplicated probability snapshots during viewer-driven live ticks and final auto-grading builds the historical series needed for the live slip chart and leg sparklines without adding background polling or paid API calls.
