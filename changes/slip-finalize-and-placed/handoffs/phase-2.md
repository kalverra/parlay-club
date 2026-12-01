# Phase 2: Phase 2: Push notifications, kickoff reminders, and architecture

## Done

### Task 4: Update `internal/push/notify.go` to remove `EventMemberLocked`, include the actor in `EventSlipLocked`, and send `EventSlipChangedAfterPlaced` to affected placed members, with unit tests in `internal/push/notify_test.go`.

- Removed `EventMemberLocked` handling, `notifyMemberLocked`, and `memberLockedMessage` from `internal/push/notify.go` (and their tests from `internal/push/notify_internal_test.go` and `internal/push/notify_test.go`).
- Updated `notifySlipLocked` and `slipLockedMessage` to load the actor and send `"{actor} finalized the slip. Time to place it."`.
- Added `notifySlipChangedAfterPlaced` and `slipChangedAfterPlacedMessage` for `EventSlipChangedAfterPlaced`, sending `"{actor} changed a pick after you placed it. Check the slip."` with tag `slip-{id}-changed` to active `RecipientIDs` excluding `ActorID`.
- Extracted `loadSlipAndActor` in `internal/push/notify.go` and added unit tests in `internal/push/notify_internal_test.go` and `internal/push/notify_test.go`.

### Task 5: Narrow `internal/reminders/reminders.go` (`Due` and message formatting) to `StepPick` only so members with all legs in stop receiving kickoff reminders, and update `internal/reminders/reminders_test.go`.

- Narrowed `due` in `internal/reminders/reminders.go` to `slips.StepPick` only, dropping `slips.StepLockIn` so members with all legs in no longer receive kickoff reminders.
- Simplified `reminderMessage` in `internal/reminders/reminders.go` to format only the `StepPick` body (`"Kickoff in {n} {unit}. You still need {need} {legs}."`) and updated `Due`'s doc comment.
- Updated `internal/reminders/reminders_test.go` to remove `LockedAt`, `SetSlipMemberLock`, and `StepLockIn` expectations, verifying that members with all legs in (`StepWaiting` or `StepFinalize`) and locked slips are skipped.
- Updated `TestSandboxSendRemindersNow` in `cmd/server/sandbox_test.go` to remove one of Ada's seeded legs so the morning sandbox slip has a `StepPick` member due for a reminder.

### Task 6: Docs: amend `ARCHITECTURE.md` ("Outbound push and timed reminders") to remove `member_locked` and document `slip_changed_after_placed`, and update `docs/concepts/notifications.md`.

- Amended `ARCHITECTURE.md` ("Outbound push and timed reminders") to replace `member_locked` with `slip_changed_after_placed` in the slip events list.
- Updated `docs/concepts/notifications.md` ("Slip events" and "Tests") to remove `member_locked`, update `slip_locked` copy to `"{name} finalized the slip. Time to place it."`, and document `slip_changed_after_placed` (`slip-{id}-changed` tag, affected placed recipients, and no-op rules).
- Updated `docs/concepts/notifications.md` ("Reminders") to narrow kickoff reminders to `StepPick` only, removing `lock_in` from the state diagram, firing rules, body table, and edge cases.
- Verified with `good-vibes docs lint` (0 errors, 0 warnings on the edited files).

## Deviations

### Task 5

- Also updated `TestSandboxSendRemindersNow` in `cmd/server/sandbox_test.go` because the sandbox morning seed gives every member all their legs, which previously triggered `StepLockIn` reminders.

## Open issues

### Task 4

- `EventMemberLocked`, `LockedCount`, and `MemberCount` remain on `slips.Event` in `internal/slips/rules.go` until Phase 3 migrates `internal/web` and removes `LockIn`/`Unlock`.

### Task 5

- `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `db.SlipMember.LockedAt`, and `db.Store.SetSlipMemberLock` remain temporarily until Phase 3 migrates `internal/web` and removes them.

### Task 6

- `docs/concepts/slips.md` (and `[Slips](slips.md#editing-and-locking)` in `docs/concepts/notifications.md`) still reflects the per-member lock-in model until Phase 3 migrates `internal/web` and updates `slips.md`.
- `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `db.SlipMember.LockedAt`, and `db.Store.SetSlipMemberLock` remain temporarily until Phase 3 migrates `internal/web` and removes them.

## Next-phase notes

### Task 4

- Task 5 can narrow `internal/reminders/reminders.go` to `StepPick` only.

### Task 5

- `internal/reminders` no longer references `StepLockIn`, `LockedAt`, or `SetSlipMemberLock`.

### Task 6

- Phase 3 can now migrate `internal/web`, `web/templates`, and `web/static` to `Finalize`, `Reopen`, `SetPlaced`, `StepFinalize`, and zero-typing wager prefill, then remove the deprecated Phase 1/2 compatibility symbols and update `docs/concepts/slips.md`.

## Files touched

- `ARCHITECTURE.md`
- `cmd/server/sandbox_test.go`
- `docs/concepts/notifications.md`
- `internal/push/notify.go`
- `internal/push/notify_internal_test.go`
- `internal/push/notify_test.go`
- `internal/reminders/reminders.go`
- `internal/reminders/reminders_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: test 3.9s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
