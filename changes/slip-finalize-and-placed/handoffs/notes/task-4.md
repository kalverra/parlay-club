# Task 4

## Done

- Removed `EventMemberLocked` handling, `notifyMemberLocked`, and `memberLockedMessage` from `internal/push/notify.go` (and their tests from `internal/push/notify_internal_test.go` and `internal/push/notify_test.go`).
- Updated `notifySlipLocked` and `slipLockedMessage` to load the actor and send `"{actor} finalized the slip. Time to place it."`.
- Added `notifySlipChangedAfterPlaced` and `slipChangedAfterPlacedMessage` for `EventSlipChangedAfterPlaced`, sending `"{actor} changed a pick after you placed it. Check the slip."` with tag `slip-{id}-changed` to active `RecipientIDs` excluding `ActorID`.
- Extracted `loadSlipAndActor` in `internal/push/notify.go` and added unit tests in `internal/push/notify_internal_test.go` and `internal/push/notify_test.go`.

## Deviations

None.

## Open issues

- `EventMemberLocked`, `LockedCount`, and `MemberCount` remain on `slips.Event` in `internal/slips/rules.go` until Phase 3 migrates `internal/web` and removes `LockIn`/`Unlock`.

## Next-phase notes

- Task 5 can narrow `internal/reminders/reminders.go` to `StepPick` only.

## Commit

Update push notifications for finalize and placed changes

Push notifications now reflect the 1-tap finalize flow instead of per-member lock-in. When a slip is finalized, members learn who finalized it, and members who already placed a bet are alerted if a reopened pick changes.
