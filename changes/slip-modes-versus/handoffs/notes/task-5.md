## Done

- Updated `internal/push/notify.go` to suppress `EventLegsAdded` and cross-member `EventSlipChangedAfterPlaced` notifications on Versus slips and emit `"Results are in for " + slip.Name` for graded Versus slips.
- Added `AutoLockVersusIfDue(ctx context.Context, slipID int64) error` to `refresh.SlipGrader` in `internal/refresh/refresh.go` and called it per affected slip before `AutoGradeLegs` in `internal/refresh/grade.go` (logging a warning on error so other slips in the batch still grade).
- Updated `syncSlipLegLines` in `internal/refresh/leg_lines.go` to check `placed_at` per member on Versus slips, freezing only legs belonging to members who already marked placed while syncing unplaced members' legs and preserving `pick_hit_pct` via `SyncLegLine`.
- Updated `internal/refresh/live_snapshots.go` to skip unrevealed Versus slips in both `recordLiveSnapshots` and `recordLiveSnapshotsForSlips` and omit the shared `LegID == nil` slip series on Versus slips post-reveal so only per-leg snapshots are recorded.
- Added unit tests in `internal/push/notify_test.go`, `internal/push/notify_internal_test.go`, `internal/refresh/grade_test.go`, `internal/refresh/leg_lines_test.go`, and `internal/refresh/live_snapshots_test.go`.

## Deviations

None.

## Open issues

- `internal/push/notify_internal_test.go` asserts `slipGradedMessage` directly because push request payloads are encrypted in `send_test.go`.

## Next-phase notes

- Phase 3 can wire Versus creation/schedules, mode badges, and viewer-scoped pick board rules on top of the push/refresh guards.
- Phase 4 should call `slips.Service.AutoLockVersusIfDue` on slip load alongside `internal/refresh/grade.go`.
