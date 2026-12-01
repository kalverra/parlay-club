## Done

- Amended `ARCHITECTURE.md` ("Outbound push and timed reminders") to replace `member_locked` with `slip_changed_after_placed` in the slip events list.
- Updated `docs/concepts/notifications.md` ("Slip events" and "Tests") to remove `member_locked`, update `slip_locked` copy to `"{name} finalized the slip. Time to place it."`, and document `slip_changed_after_placed` (`slip-{id}-changed` tag, affected placed recipients, and no-op rules).
- Updated `docs/concepts/notifications.md` ("Reminders") to narrow kickoff reminders to `StepPick` only, removing `lock_in` from the state diagram, firing rules, body table, and edge cases.
- Verified with `good-vibes docs lint` (0 errors, 0 warnings on the edited files).

## Deviations

None.

## Open issues

- `docs/concepts/slips.md` (and `[Slips](slips.md#editing-and-locking)` in `docs/concepts/notifications.md`) still reflects the per-member lock-in model until Phase 3 migrates `internal/web` and updates `slips.md`.
- `StepLockIn`, `LockIn`, `Unlock`, `ErrLockedIn`, `EventMemberLocked`, `db.SlipMember.LockedAt`, and `db.Store.SetSlipMemberLock` remain temporarily until Phase 3 migrates `internal/web` and removes them.

## Next-phase notes

- Phase 3 can now migrate `internal/web`, `web/templates`, and `web/static` to `Finalize`, `Reopen`, `SetPlaced`, `StepFinalize`, and zero-typing wager prefill, then remove the deprecated Phase 1/2 compatibility symbols and update `docs/concepts/slips.md`.

## Commit

Update push and reminder docs for finalize flow

Replace per-member lock-in documentation with 1-tap slip finalization and post-placed change warnings across the architecture and notifications docs. This keeps the living documentation aligned with the updated push event and kickoff reminder behavior.
