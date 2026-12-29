# Phase 1: Phase 1: Safe `slips` migration and `DRAFT` storage isolation

## Done

### Task 1: Extend `internal/db/migrate.go` to support foreign-key-off single-connection migrations…

- Extended `internal/db/migrate.go` with `migrateWithOptions` and a `disableFK` flag (enabled for migration 45) that pins a single `*sql.Conn`, toggles `PRAGMA foreign_keys = OFF` before `BeginTx`, runs `PRAGMA foreign_key_check` inside the transaction before `Commit`, and restores `PRAGMA foreign_keys = ON` in a `defer` using `context.WithoutCancel(ctx)`.
- Added `internal/db/migrations/0045_draft_slips.sql` rebuilding `slips` to widen `legs_per_member` from `1..5` to `1..20` while preserving all 15 columns and recreating `idx_slips_schedule_id` and `idx_slips_share_token` without running `DELETE FROM slips`.
- Updated expected schema version to `45` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Added `TestMigrateDisableFKRollsBackOnViolationAndRestoresPragma` and `TestMigration0045WidensLegsPerMemberAndPreservesChildren` covering every child table referencing `slips` plus `leg_votes`, preserved column values, index recreation, and the `1..20` CHECK constraint.

### Task 2: Add `SlipDraft`, `DraftSlipForWeek`, `FindOrCreateDraftSlip`, and `CommitDraftSlip` in…

- Added `SlipDraft`, `SlipStatus.IsEditable`, `MaxCoOpLegsPerMember` (5), `MaxSlipLegsPerMember` (20), and `DraftSlipName` in `internal/db/slips.go`.
- Added `Store.DraftSlipForWeek`, `Store.FindOrCreateDraftSlip`, and `Store.CommitDraftSlip` in `internal/db/slips.go` for idempotent draft creation and atomic promotion to `OPEN`/`LOCKED` with `legs_per_member` up to 20 and custom `slip_games`.
- Excluded `DRAFT` slips from `SlipsForWeek`, `SlipsWithLegsForWeek` (when `status == ""`), `SlipIDsForWeek`, `NewestSlipForWeek`, `RecentSlipsForGroup`, `PreviousSlip`, `EnsureSlipShareToken` (returns `ErrSlipStatusInvalid`), `SlipByShareToken`, `record.go`'s `seasons`, and `LiveGameIDsWithSlipLegs`.
- Updated `Store.PruneSettledWeeks` (`internal/db/games.go`) to delete `DRAFT` slips from prior all-`FINAL` weeks, and updated `docs/reference/schema.md` for migration `0045`, `legs_per_member` range `1..20`, and `DRAFT` semantics.
- Added `internal/db/draft_slips_test.go` covering draft lifecycle helpers, `CommitDraftSlip` validation/commits, query exclusions across listing/reminders/live/Record Book/share tokens, and `PruneSettledWeeks`.

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 2

- Also excluded `DRAFT` slips from `Store.seasons` (`internal/db/record.go` when `gradedOnly` is false), `Store.SlipByShareToken` (`internal/db/slips.go`), and `Store.LiveGameIDsWithSlipLegs` (`internal/db/games.go`) so draft legs cannot pollute Record Book season pickers, share lookups, or live-game polling.
- `Store.CommitDraftSlip` wraps `ErrLegsPerMemberRange` when `legsPerMember` is outside `1..MaxSlipLegsPerMember` instead of introducing a new sentinel error.

## Open issues

None.

## Next-phase notes

### Task 1

- `slips.legs_per_member` now allows `1..20` in SQLite; `docs/reference/schema.md` should be updated in Task 2 when `SlipDraft` and the draft storage helpers land.

### Task 2

- `internal/slips` can now build on `db.SlipDraft`, `db.SlipStatus.IsEditable()`, `db.MaxSlipLegsPerMember`, and `Store.CommitDraftSlip`.
- `db.Store.CreateSlipWithOptions` and `db.Store.UpdateSlip` remain capped at `db.MaxCoOpLegsPerMember` (5); `CommitDraftSlip` enforces `1..db.MaxSlipLegsPerMember` (20).

## Files touched

- `docs/reference/schema.md`
- `internal/db/draft_slips_test.go`
- `internal/db/games.go`
- `internal/db/legs.go`
- `internal/db/migrate.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0045_draft_slips.sql`
- `internal/db/record.go`
- `internal/db/slips.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 20.7s, test 7.9s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
