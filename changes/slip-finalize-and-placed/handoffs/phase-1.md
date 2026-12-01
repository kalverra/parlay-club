# Phase 1: Phase 1: Core finalize, reopen, and placed state

## Done

### Task 1: Add migration `0026_slip_placed.sql` adding `slip_members.placed_at`, replace `LockedAt` with `PlacedAt` on `db.SlipMember`, replace `SetSlipMemberLock` with `SetSlipMemberPlaced` and `ClearSlipPlaced`, and add `LatestWagerForUser` in `internal/db` with migration and store tests.

- Added `internal/db/migrations/0026_slip_placed.sql` adding `slip_members.placed_at TEXT` and bumped schema version checks in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` to `26`.
- Added `PlacedAt *time.Time` to `db.SlipMember` and updated `Store.SlipMembers` to scan `m.placed_at`.
- Added `Store.SetSlipMemberPlaced` and `Store.ClearSlipPlaced` in `internal/db/slips.go`, sharing a `setSlipMemberTimestamp` helper with `SetSlipMemberLock`.
- Added `Store.LatestWagerForUser` in `internal/db/wagers.go`.
- Added `TestMigration0026SlipPlaced`, `TestSlipMembersReadsPlacedTimes`, `TestClearSlipPlaced`, and `TestLatestWagerForUser`.

### Task 2: Replace `StepLockIn` with `StepFinalize` in `internal/slips/next.go`, replace `LockIn`/`Unlock` with `Finalize`/`Reopen`, add `SetPlaced`, auto-mark `placed_at` on `SetWager` for non-open slips, clear `placed_at` and raise `EventSlipChangedAfterPlaced` on leg changes after placed, remove `EventMemberLocked`, and update `cmd/server/sandbox.go` and `internal/slips` tests.

- Added `StepFinalize` (`"finalize"`, label `"Ready to finalize"`) in `internal/slips/next.go` and updated `NextStep` to check `slip.Status == db.SlipLocked` before `member.LockedAt` so finalized slips transition directly to `StepExport` or `StepLive`.
- Added `Finalize`, `Reopen`, `SetPlaced`, and `EventSlipChangedAfterPlaced` in `internal/slips/rules.go`, and updated `AddLeg`, `AddLegs`, `UpdateLeg` (on canonical pick changes), and `DeleteLeg` to reject `SlipLocked` slips, clear `placed_at`, and emit `EventSlipChangedAfterPlaced` to other placed members.
- Updated `Service.SetWager` in `internal/slips/wagers.go` to auto-mark `placed_at` when a slip member logs a wager on a non-`OPEN` slip while leaving `DeleteWager` untouched.
- Updated `cmd/server/sandbox.go` to finalize shared slips via `Service.Finalize` before running the refresher and updated `cmd/server/sandbox_test.go` to check slip status.
- Added unit tests in `internal/slips/next_test.go`, `internal/slips/rules_test.go`, `internal/slips/events_test.go`, and `internal/slips/wagers_test.go`.

### Task 3: Docs: update `docs/reference/schema.md` for `slip_members.placed_at`.

- Updated `docs/reference/schema.md` to document `0026_slip_placed.sql` adding nullable `placed_at TEXT` to `slip_members` and leaving `locked_at` as an unused legacy column.
- Bumped the documented fresh-database `PRAGMA user_version` to `26` and next-migration placeholder to `0027_name.sql`.
- Updated the `slip_members` table summary, DDL block, and `Conventions` section to describe `placed_at` placement tracking and clearing on reopened leg mutations.

## Deviations

### Task 1

- Retained `db.SlipMember.LockedAt` and `Store.SetSlipMemberLock` temporarily instead of removing them in Task 1, and documented the staged removal in `## Approach` of `changes/slip-finalize-and-placed/design.md` (keeping `## TODO` task text intact for `good-vibes --run` resume) so `internal/slips`, `internal/reminders`, `internal/web`, and `cmd/server` continue to compile and pass `go test -short ./...` and `golangci-lint` until Phase 3 migrates and removes the old symbols.

### Task 2

- Retained `StepLockIn` (and its fallback in `NextStep`), `LockIn`, `Unlock`, `ErrLockedIn`, and `EventMemberLocked` temporarily instead of removing them in Task 2, because `internal/push`, `internal/reminders`, `internal/web`, and their existing tests still depend on them until Phase 2 and Phase 3 migrate those packages.
- Checked `slip.Status == db.SlipLocked` (rather than `!= db.SlipOpen`) in `AddLeg`, `UpdateLeg`, and `DeleteLeg` so `internal/seed` can continue adding and grading historical legs one at a time on slips that become `GRADED` mid-import.

## Open issues

### Task 1

- `db.SlipMember.LockedAt` and `Store.SetSlipMemberLock` remain in `internal/db/slips.go` until Phase 3 removes the last callers in `internal/web`.

### Task 2

- `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, and `EventMemberLocked` remain in `internal/slips` until Phase 2 removes `EventMemberLocked` and `StepLockIn` from `internal/push` and `internal/reminders` and Phase 3 migrates `internal/web` to `Finalize`/`Reopen`/`StepFinalize`.

### Task 3

- `db.SlipMember.LockedAt`, `db.Store.SetSlipMemberLock`, `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, and `EventMemberLocked` remain temporarily until Phase 2 and Phase 3 migrate remaining callers in `internal/push`, `internal/reminders`, and `internal/web`.

## Next-phase notes

### Task 1

- Task 2 can now build `Finalize`, `Reopen`, `SetPlaced`, `ClearSlipPlaced` on leg changes, and `SetWager` auto-place directly on `PlacedAt`, `SetSlipMemberPlaced`, and `ClearSlipPlaced` while keeping `StepLockIn`/`LockIn`/`Unlock`/`EventMemberLocked` until Phase 2 and Phase 3 migrate remaining callers.

### Task 2

- Phase 2 can now update `internal/push/notify.go` for `EventSlipChangedAfterPlaced` and `EventSlipLocked` (removing `EventMemberLocked`) and narrow `internal/reminders/reminders.go` to `StepPick`.
- Once Phase 2 and Phase 3 migrate all remaining callers, `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `db.SlipMember.LockedAt`, and `db.Store.SetSlipMemberLock` can be removed.

### Task 3

- Phase 2 can proceed to update `internal/push/notify.go` (`EventSlipLocked` copy and `EventSlipChangedAfterPlaced`, removing `EventMemberLocked`) and narrow `internal/reminders/reminders.go` to `StepPick`.

## Files touched

- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/reference/schema.md`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0026_slip_placed.sql`
- `internal/db/slips.go`
- `internal/db/slips_test.go`
- `internal/db/wagers.go`
- `internal/db/wagers_test.go`
- `internal/slips/events_test.go`
- `internal/slips/next.go`
- `internal/slips/next_test.go`
- `internal/slips/rules.go`
- `internal/slips/rules_test.go`
- `internal/slips/wagers.go`
- `internal/slips/wagers_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: test 600ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
