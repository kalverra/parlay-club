## Done

- Added `PushLogLegGraded` (`"leg_graded"`) in `internal/db` with dedupe tests for per-leg outcome keys.
- Added `EventMemberLocked`, `EventLegGraded`, and `LegGradeEvent` in `internal/slips`, emitting `EventMemberLocked` on non-final `LockIn` and `EventLegGraded` on `SetLegResult`/`AutoGradeLegs` for `WON`/`LOST` transitions before `EventSlipGraded`.
- Implemented `EventMemberLocked` and `EventLegGraded` delivery in `internal/push` with `push_log` per-leg outcome dedupe, multi-leg batch collapsing, and distinct notification tags (`slip-{id}-lock`, `slip-{id}-leg-{legID}`, `slip-{id}-legs`, and `slip-{id}-graded`).
- Added and updated unit and integration tests across `internal/db`, `internal/slips`, and `internal/push`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`internal/push` message tags are now suffixed by kind (`-lock`, `-leg-{id}`, `-legs`, `-graded`), and `internal/reminders` already uses `slip-{id}-reminder`. Phase 2 can add `Urgency` to `push.Message` without conflicting with these tags.

## Commit

Add member lock-in and leg grade push events

Emit non-final member lock-in and WON/LOST leg grade events from slips so group members get timely progress updates without waiting for the full slip to lock or settle. Deduplicating leg outcomes in push_log and using distinct notification tags prevents duplicate alerts and keeps individual leg results visible alongside final slip grades.
