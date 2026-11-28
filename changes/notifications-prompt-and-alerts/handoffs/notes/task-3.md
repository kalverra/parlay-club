# Task 3: Staged 15m, 5m, 2m, and 1m kickoff reminders in `internal/reminders` and `cmd/server`

## Done

- Replaced the single 20-minute `LeadTime` in `internal/reminders/reminders.go` with ordered `Checkpoints` (`15m`, `5m`, `2m`, `1m`), contiguous fire windows (`20m-10m`, `7m-3m`, `3m-90s`, `90s-0s`), per-checkpoint `push_log` dedupe (`"%dm"`), exact minute copy, and `push.UrgencyHigh` for `5m`/`2m`/`1m` (`push.UrgencyNormal` for `15m`), with `SendNow` firing the `15m` checkpoint.
- Updated `Scheduler.Enqueue` and `FireFunc` in `internal/reminders/scheduler.go` to pass `leadMinutes`, keyed `LocalTimers` by `{slipID}-{startUnix}-{leadMinutes}m`, and updated `CloudTasks` in `internal/reminders/cloud_tasks.go` to name tasks `{hash}-slip-{slipID}-{startUnix}-{leadMinutes}m` targeting `&lead={minutes}`.
- Updated `cmd/server/main.go` (`reminderRunner` and `newReminderHandler`) to require a valid `lead` checkpoint query parameter and return `200 {"skipped":"stale"}` when `lead` is omitted for legacy pre-deploy 20m tasks.
- Updated and expanded tests in `internal/reminders/reminders_test.go`, `internal/reminders/sync_test.go`, `internal/reminders/cloud_tasks_test.go`, `internal/reminders/local_timers_test.go`, and `cmd/server/reminders_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Schedule and fire staged 15m, 5m, 2m, and 1m kickoff reminders

Replace the single 20-minute kickoff reminder with four staged checkpoints so members who still need to pick or lock in receive escalating high-urgency nudges closer to kickoff. Keep legacy pre-deploy tasks safe by skipping omitted lead parameters as stale.
