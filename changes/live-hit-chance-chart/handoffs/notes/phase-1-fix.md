## Done

- Gated `recordLiveSnapshots` (both slip-scoped and week-scoped `SyncLive` paths) on slips with `sp.LiveCount > 0` by adding a `requireLive` flag to `recordLiveSnapshotsForSlips` and `recordSlipSnapshots` in `internal/refresh/live_snapshots.go`.
- Kept `syncGrade`'s call to `recordLiveSnapshotsForSlips` passing `requireLive = false` in `internal/refresh/grade.go`, so newly settled slips still record terminal snapshots even when no leg is currently live.
- Added `TestSyncLiveSkipsSettledSlipWithoutSnapshots` in `internal/refresh/live_snapshots_test.go` verifying that both slip-scoped and week-scoped `SyncLive` leave legacy settled slips without snapshots untouched.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `live_prob_snapshots` now contains only genuine live-session and grading-transition snapshots; legacy settled slips with no live legs stay empty and render without an empty chart frame.

## Commit

fix(refresh): skip settled slips in SyncLive snapshots

Prevent SyncLive from fabricating pre-game anchors and terminal snapshots for already-settled slips that have no live legs. This preserves empty history for legacy settled slips and avoids extra SQLite writes on every live tick.
