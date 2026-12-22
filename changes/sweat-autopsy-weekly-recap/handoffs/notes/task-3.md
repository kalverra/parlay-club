## Done

- Added `Store.LiveProbSnapshotsForSlips` in `internal/db/live_prob_snapshots.go` using a parameterized `IN (...)` query ordered by `(slip_id ASC, recorded_at ASC, id ASC)`, returning an empty non-nil map for empty/nil input.
- Extracted `scanLiveProbSnapshot` so `LiveProbSnapshotsForSlip` and `LiveProbSnapshotsForSlips` share the same row-scanning logic.
- Added `Store.SettledWeeksForGroup` in `internal/db/record.go` returning weeks (newest first) that have at least one `GRADED` slip (Co-Op or Versus) or at least one decided `pickem_picks` row (`WON`, `LOST`, or `PUSH`) for `groupID`.
- Added SQLite tests in `internal/db/live_prob_snapshots_test.go` and `internal/db/record_test.go` covering empty-slice safety, per-slip chronological ordering, cross-mode/Pick-Em coverage, deduplication, and strict group scoping.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 4 can call `store.LiveProbSnapshotsForSlips(ctx, slipIDs)` and `store.SettledWeeksForGroup(ctx, groupID)` directly from `internal/record/service.go` when implementing `Service.LoadWeeklyRecap`.

## Commit

feat(db): add batched snapshot and settled-week reads

Weekly Club Recaps need hit-chance snapshots across a week's slips and a newest-first list of settled weeks across Co-Op, Versus, and Pick-Em without adding schema migrations or N+1 queries.
