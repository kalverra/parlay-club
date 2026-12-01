# Task 5

## Done

- Narrowed `due` in `internal/reminders/reminders.go` to `slips.StepPick` only, dropping `slips.StepLockIn` so members with all legs in no longer receive kickoff reminders.
- Simplified `reminderMessage` in `internal/reminders/reminders.go` to format only the `StepPick` body (`"Kickoff in {n} {unit}. You still need {need} {legs}."`) and updated `Due`'s doc comment.
- Updated `internal/reminders/reminders_test.go` to remove `LockedAt`, `SetSlipMemberLock`, and `StepLockIn` expectations, verifying that members with all legs in (`StepWaiting` or `StepFinalize`) and locked slips are skipped.
- Updated `TestSandboxSendRemindersNow` in `cmd/server/sandbox_test.go` to remove one of Ada's seeded legs so the morning sandbox slip has a `StepPick` member due for a reminder.

## Deviations

- Also updated `TestSandboxSendRemindersNow` in `cmd/server/sandbox_test.go` because the sandbox morning seed gives every member all their legs, which previously triggered `StepLockIn` reminders.

## Open issues

- `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `db.SlipMember.LockedAt`, and `db.Store.SetSlipMemberLock` remain temporarily until Phase 3 migrates `internal/web` and removes them.

## Next-phase notes

- `internal/reminders` no longer references `StepLockIn`, `LockedAt`, or `SetSlipMemberLock`.

## Commit

Narrow kickoff reminders to StepPick only

Per-member lock-in is being replaced by slip-level finalize, so members who already have all their picks in no longer have a lock-in action to be reminded about. Narrowing `Due` and `reminderMessage` to `StepPick` stops kickoff reminders as soon as a member's legs are complete.
