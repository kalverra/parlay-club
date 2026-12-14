## Done

- Added nullable `event_note TEXT` column to `live_prob_snapshots` in `internal/db/migrations/0036_live_prob_event_note.sql` and updated `docs/reference/schema.md` (and schema version checks in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`).
- Extended `db.LiveProbSnapshot` and `db.LiveProbSeriesSample` in `internal/db/live_prob_snapshots.go` to persist and scan `EventNote` (storing blank values as SQL `NULL` and keeping existing 100 bps deduplication intact), with persistence tests in `internal/db/live_prob_snapshots_test.go`.
- Populated concise play and settlement `EventNote` strings (capped at 48 chars, with stale-repeat suppression) in `internal/refresh/live_snapshots.go`, with capture tests in `internal/refresh/live_snapshots_test.go`.
- Seeded realistic `EventNote` values on scripted stage curves in `internal/sandbox/snapshots.go` and verified them in `internal/sandbox/snapshots_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `db.LiveProbSnapshot.EventNote` is ready for `internal/progress/chart.go` (`ProbPoint.EventNote`, `ChartMarker`, and `ChartScrubPoint`) in Phase 2.
- Legacy snapshots created before migration 36 have empty `EventNote` (`""`), so Phase 2 and Phase 3 should continue treating empty `EventNote` as optional.

## Commit

feat(snapshots): capture event_note on live prob snapshots

Persist a concise play or settlement cause on live probability snapshots so the chart can surface why hit chance moved during a game. Suppressing repeated notes on unchanged clock ticks keeps clock-decay updates clean without adding extra rows.
