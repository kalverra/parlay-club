# Task 2

## Done

- Added `StepFinalize` (`"finalize"`, label `"Ready to finalize"`) in `internal/slips/next.go` and updated `NextStep` to check `slip.Status == db.SlipLocked` before `member.LockedAt` so finalized slips transition directly to `StepExport` or `StepLive`.
- Added `Finalize`, `Reopen`, `SetPlaced`, and `EventSlipChangedAfterPlaced` in `internal/slips/rules.go`, and updated `AddLeg`, `AddLegs`, `UpdateLeg` (on canonical pick changes), and `DeleteLeg` to reject `SlipLocked` slips, clear `placed_at`, and emit `EventSlipChangedAfterPlaced` to other placed members.
- Updated `Service.SetWager` in `internal/slips/wagers.go` to auto-mark `placed_at` when a slip member logs a wager on a non-`OPEN` slip while leaving `DeleteWager` untouched.
- Updated `cmd/server/sandbox.go` to finalize shared slips via `Service.Finalize` before running the refresher and updated `cmd/server/sandbox_test.go` to check slip status.
- Added unit tests in `internal/slips/next_test.go`, `internal/slips/rules_test.go`, `internal/slips/events_test.go`, and `internal/slips/wagers_test.go`.

## Deviations

- Retained `StepLockIn` (and its fallback in `NextStep`), `LockIn`, `Unlock`, `ErrLockedIn`, and `EventMemberLocked` temporarily instead of removing them in Task 2, because `internal/push`, `internal/reminders`, `internal/web`, and their existing tests still depend on them until Phase 2 and Phase 3 migrate those packages.
- Checked `slip.Status == db.SlipLocked` (rather than `!= db.SlipOpen`) in `AddLeg`, `UpdateLeg`, and `DeleteLeg` so `internal/seed` can continue adding and grading historical legs one at a time on slips that become `GRADED` mid-import.

## Open issues

- `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, and `EventMemberLocked` remain in `internal/slips` until Phase 2 removes `EventMemberLocked` and `StepLockIn` from `internal/push` and `internal/reminders` and Phase 3 migrates `internal/web` to `Finalize`/`Reopen`/`StepFinalize`.

## Next-phase notes

- Phase 2 can now update `internal/push/notify.go` for `EventSlipChangedAfterPlaced` and `EventSlipLocked` (removing `EventMemberLocked`) and narrow `internal/reminders/reminders.go` to `StepPick`.
- Once Phase 2 and Phase 3 migrate all remaining callers, `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `db.SlipMember.LockedAt`, and `db.Store.SetSlipMemberLock` can be removed.

## Commit

Add slip finalize, reopen, and placed tracking rules

Move slip lifecycle rules from per-member lock-in to slip-level finalize and reopen with independent per-member placed tracking and automatic placed marking on wager entry. Keep legacy lock-in symbols temporarily so push, reminders, and web handlers continue to pass until their migration phases.
