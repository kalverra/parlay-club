# Task 3

## Done

- Updated `docs/reference/schema.md` to document `0026_slip_placed.sql` adding nullable `placed_at TEXT` to `slip_members` and leaving `locked_at` as an unused legacy column.
- Bumped the documented fresh-database `PRAGMA user_version` to `26` and next-migration placeholder to `0027_name.sql`.
- Updated the `slip_members` table summary, DDL block, and `Conventions` section to describe `placed_at` placement tracking and clearing on reopened leg mutations.

## Deviations

None.

## Open issues

- `db.SlipMember.LockedAt`, `db.Store.SetSlipMemberLock`, `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, and `EventMemberLocked` remain temporarily until Phase 2 and Phase 3 migrate remaining callers in `internal/push`, `internal/reminders`, and `internal/web`.

## Next-phase notes

- Phase 2 can proceed to update `internal/push/notify.go` (`EventSlipLocked` copy and `EventSlipChangedAfterPlaced`, removing `EventMemberLocked`) and narrow `internal/reminders/reminders.go` to `StepPick`.

## Commit

Document slip_members.placed_at in schema reference

Keep the database schema reference aligned with migration 0026_slip_placed.sql so contributors and agents have accurate DDL, version, and lifecycle conventions for placed tracking.
