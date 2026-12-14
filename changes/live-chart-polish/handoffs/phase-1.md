# Phase 1: Phase 1: Capture movement-event notes on live probability snapshots

## Done

### Task 1: Add a nullable `event_note TEXT` migration on `live_prob_snapshots`, extend…

- Added nullable `event_note TEXT` column to `live_prob_snapshots` in `internal/db/migrations/0036_live_prob_event_note.sql` and updated `docs/reference/schema.md` (and schema version checks in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`).
- Extended `db.LiveProbSnapshot` and `db.LiveProbSeriesSample` in `internal/db/live_prob_snapshots.go` to persist and scan `EventNote` (storing blank values as SQL `NULL` and keeping existing 100 bps deduplication intact), with persistence tests in `internal/db/live_prob_snapshots_test.go`.
- Populated concise play and settlement `EventNote` strings (capped at 48 chars, with stale-repeat suppression) in `internal/refresh/live_snapshots.go`, with capture tests in `internal/refresh/live_snapshots_test.go`.
- Seeded realistic `EventNote` values on scripted stage curves in `internal/sandbox/snapshots.go` and verified them in `internal/sandbox/snapshots_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `db.LiveProbSnapshot.EventNote` is ready for `internal/progress/chart.go` (`ProbPoint.EventNote`, `ChartMarker`, and `ChartScrubPoint`) in Phase 2.
- Legacy snapshots created before migration 36 have empty `EventNote` (`""`), so Phase 2 and Phase 3 should continue treating empty `EventNote` as optional.

## Files touched

- `docs/reference/schema.md`
- `internal/db/live_prob_snapshots.go`
- `internal/db/live_prob_snapshots_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0036_live_prob_event_note.sql`
- `internal/refresh/live_snapshots.go`
- `internal/refresh/live_snapshots_test.go`
- `internal/sandbox/snapshots.go`
- `internal/sandbox/snapshots_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 800ms, format changed: internal/refresh/live_snapshots.go, internal/refresh/live_snapshots_test.go, internal/sandbox/snapshots.go, lint 12.7s, test 3.9s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
