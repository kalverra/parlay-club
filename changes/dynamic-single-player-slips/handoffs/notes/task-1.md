## Done

- Extended `internal/db/migrate.go` with `migrateWithOptions` and a `disableFK` flag (enabled for migration 45) that pins a single `*sql.Conn`, toggles `PRAGMA foreign_keys = OFF` before `BeginTx`, runs `PRAGMA foreign_key_check` inside the transaction before `Commit`, and restores `PRAGMA foreign_keys = ON` in a `defer` using `context.WithoutCancel(ctx)`.
- Added `internal/db/migrations/0045_draft_slips.sql` rebuilding `slips` to widen `legs_per_member` from `1..5` to `1..20` while preserving all 15 columns and recreating `idx_slips_schedule_id` and `idx_slips_share_token` without running `DELETE FROM slips`.
- Updated expected schema version to `45` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Added `TestMigrateDisableFKRollsBackOnViolationAndRestoresPragma` and `TestMigration0045WidensLegsPerMemberAndPreservesChildren` covering every child table referencing `slips` plus `leg_votes`, preserved column values, index recreation, and the `1..20` CHECK constraint.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `slips.legs_per_member` now allows `1..20` in SQLite; `docs/reference/schema.md` should be updated in Task 2 when `SlipDraft` and the draft storage helpers land.
