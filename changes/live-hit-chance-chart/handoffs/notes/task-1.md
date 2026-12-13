# Task 1: Snapshot schema and deduplicated store

## Done

- Added `internal/db/migrations/0034_live_prob_snapshots.sql` with `live_prob_snapshots` (cascading FKs to `slips` and `legs`, `prob_bps` 0..10000) and index `idx_live_prob_snapshots_slip_time`.
- Implemented `RecordLiveProbSnapshots` and `LiveProbSnapshotsForSlip` in `internal/db/live_prob_snapshots.go` with `SCHEDULED` pre-game anchor seeding, 100 bps (1%) deadband / state-change deduplication, and terminal-state once-only writes.
- Added unit tests in `internal/db/live_prob_snapshots_test.go` and updated `latestSchemaVersion` and expected table lists in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Documented migration `0034_live_prob_snapshots.sql`, table DDL, and deduplication rules in `docs/reference/schema.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `RecordLiveProbSnapshots` takes `[]db.LiveProbSeriesSample` where `LegID == nil` is the combined slip series and `LegID != nil` is a counting leg; pass `PreGameProb` and `AnchorAt` (e.g. earliest live kickoff) on every call so the store can seed the initial `SCHEDULED` anchor whenever a series has no rows yet.
- `LiveProbSnapshot.Prob()` converts `ProbBps` back to `[0, 1]` for `internal/progress` chart building.

## Commit

feat(db): add live probability snapshot storage

Persist deduplicated live hit-chance history per slip and leg so the UI can render live probability curves and per-leg sparklines without bloating SQLite on 25-second live ticks. Pre-game anchor seeding ensures charts always start from the pre-game baseline even when the first viewer opens a slip mid-game.
