# Phase 1: Phase 1: Member lock-in and leg pass/fail push events

## Done

### Task 1: Add `PushLogLegGraded` in `internal/db`, emit `EventMemberLocked` on non-final `LockIn` and `EventLegGraded` on `SetLegResult`/`AutoGradeLegs` for `WON`/`LOST` legs in `internal/slips`, and deliver them in `internal/push` with per-leg outcome dedupe, batch collapsing, and distinct notification tags, with tests across `internal/db`, `internal/slips`, and `internal/push`.

- Added `PushLogLegGraded` (`"leg_graded"`) in `internal/db` with dedupe tests for per-leg outcome keys.
- Added `EventMemberLocked`, `EventLegGraded`, and `LegGradeEvent` in `internal/slips`, emitting `EventMemberLocked` on non-final `LockIn` and `EventLegGraded` on `SetLegResult`/`AutoGradeLegs` for `WON`/`LOST` transitions before `EventSlipGraded`.
- Implemented `EventMemberLocked` and `EventLegGraded` delivery in `internal/push` with `push_log` per-leg outcome dedupe, multi-leg batch collapsing, and distinct notification tags (`slip-{id}-lock`, `slip-{id}-leg-{legID}`, `slip-{id}-legs`, and `slip-{id}-graded`).
- Added and updated unit and integration tests across `internal/db`, `internal/slips`, and `internal/push`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

`internal/push` message tags are now suffixed by kind (`-lock`, `-leg-{id}`, `-legs`, `-graded`), and `internal/reminders` already uses `slip-{id}-reminder`. Phase 2 can add `Urgency` to `push.Message` without conflicting with these tags.

## Files touched

- `internal/db/push.go`
- `internal/db/push_test.go`
- `internal/push/notify.go`
- `internal/push/notify_internal_test.go`
- `internal/push/notify_test.go`
- `internal/slips/events_test.go`
- `internal/slips/rules.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: generate 700ms, lint 9s, test 11.5s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
