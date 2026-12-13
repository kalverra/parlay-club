## Done

- Added `internal/db/migrations/0035_leg_original_line.sql` adding nullable `original_line REAL` to `legs`.
- Wired `OriginalLine *float64` into `db.Leg`, `legColumns`, `CreateLeg`, `scanLeg`, and `PendingLegsOnFinalGames`, and added `Store.SyncLegLine` in `internal/db/legs.go`.
- Added `TestSyncLegLine` and `OriginalLine` coverage in `internal/db/legs_test.go`, and bumped the expected schema version to `35` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Documented `0035_leg_original_line.sql` and `legs.original_line` in `docs/reference/schema.md`.

## Deviations

- Also updated `PendingLegsOnFinalGames` in `internal/db/legs.go` (which selects leg columns explicitly rather than using `legColumns`) so `PendingFinalLeg.Leg.OriginalLine` is populated consistently.
- Bumped `latestSchemaVersion` and `userVersionOf` expectations from `34` to `35` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` for the new migration.

## Open issues

- None.

## Next-phase notes

- Phase 2 Task 4 can now call `Store.SyncLegLine` from `internal/refresh/leg_lines.go` to persist unplaced consensus or single-book line moves and clear `original_line` back to `NULL` when a line returns to its original value.

## Commit

feat(db): track original_line on legs for line sync

Add a nullable original_line column and Store.SyncLegLine so unplaced
pre-kickoff consensus line moves can update legs in SQLite while
preserving the line at lock for drift display.
