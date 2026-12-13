# Phase 1: Phase 1: Snapshot storage and live capture

## Done

### Task 1: Add migration `internal/db/migrations/0034_live_prob_snapshots.sql` and store methods…

- Added `internal/db/migrations/0034_live_prob_snapshots.sql` with `live_prob_snapshots` (cascading FKs to `slips` and `legs`, `prob_bps` 0..10000) and index `idx_live_prob_snapshots_slip_time`.
- Implemented `RecordLiveProbSnapshots` and `LiveProbSnapshotsForSlip` in `internal/db/live_prob_snapshots.go` with `SCHEDULED` pre-game anchor seeding, 100 bps (1%) deadband / state-change deduplication, and terminal-state once-only writes.
- Added unit tests in `internal/db/live_prob_snapshots_test.go` and updated `latestSchemaVersion` and expected table lists in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Documented migration `0034_live_prob_snapshots.sql`, table DDL, and deduplication rules in `docs/reference/schema.md`.

### Task 2: Hook deduplicated snapshot capture into `internal/refresh/live.go` (`syncLive`) and…

- Added `internal/refresh/live_snapshots.go` to evaluate active/live slips and counting/pushed/voided legs with `progress.EvaluateLeg` and `progress.EvaluateSlip` and persist deduplicated snapshots via `RecordLiveProbSnapshots`, logging warnings without failing refresh passes.
- Hooked `recordLiveSnapshots` into `internal/refresh/live.go` (`syncLive`) for both single-slip and week-wide live ticks, and `recordLiveSnapshotsForSlips` into `internal/refresh/grade.go` (`syncGrade`) after `AutoGradeLegs`.
- Added `internal/refresh/live_snapshots_test.go` covering pre-game anchor seeding, sub-1% deadband deduplication, `>= 1%` swing capture, week-wide scoping, settlement capture (`CASHED`/`BUSTED`), and zero paid API calls.

### Phase review fix

- Gated `recordLiveSnapshots` (both slip-scoped and week-scoped `SyncLive` paths) on slips with `sp.LiveCount > 0` by adding a `requireLive` flag to `recordLiveSnapshotsForSlips` and `recordSlipSnapshots` in `internal/refresh/live_snapshots.go`.
- Kept `syncGrade`'s call to `recordLiveSnapshotsForSlips` passing `requireLive = false` in `internal/refresh/grade.go`, so newly settled slips still record terminal snapshots even when no leg is currently live.
- Added `TestSyncLiveSkipsSettledSlipWithoutSnapshots` in `internal/refresh/live_snapshots_test.go` verifying that both slip-scoped and week-scoped `SyncLive` leave legacy settled slips without snapshots untouched.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `RecordLiveProbSnapshots` takes `[]db.LiveProbSeriesSample` where `LegID == nil` is the combined slip series and `LegID != nil` is a counting leg; pass `PreGameProb` and `AnchorAt` (e.g. earliest live kickoff) on every call so the store can seed the initial `SCHEDULED` anchor whenever a series has no rows yet.
- `LiveProbSnapshot.Prob()` converts `ProbBps` back to `[0, 1]` for `internal/progress` chart building.

### Task 2

- `LiveProbSnapshotsForSlip(ctx, slipID)` returns snapshots ordered by `(recorded_at, id)` with `LegID == nil` for the combined slip series and `LegID != nil` for individual legs (including legs that transitioned to `PUSH` or `VOID`).
- Pre-game `SCHEDULED` anchors are seeded automatically on the first live/settled tick at each leg's kickoff (or `earliestLiveKickoff` for the slip), clamped before `now`.

### Phase review fix

- `live_prob_snapshots` now contains only genuine live-session and grading-transition snapshots; legacy settled slips with no live legs stay empty and render without an empty chart frame.

## Files touched

- `docs/reference/schema.md`
- `internal/db/live_prob_snapshots.go`
- `internal/db/live_prob_snapshots_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0034_live_prob_snapshots.sql`
- `internal/refresh/grade.go`
- `internal/refresh/live.go`
- `internal/refresh/live_snapshots.go`
- `internal/refresh/live_snapshots_test.go`
- `internal/refresh/live_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, format reused, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
