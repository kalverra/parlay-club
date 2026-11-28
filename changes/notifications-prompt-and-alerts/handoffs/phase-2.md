# Phase 2: Phase 2: Staged 15m, 5m, 2m, and 1m kickoff reminders

## Done

### Task 2: Add `internal/db/migrations/0023_reminder_checkpoints.sql`, update `internal/db` reminder task storage to key by `(slip_id, lead_minutes)`, and add optional `Urgency` to `push.Message` in `internal/push`, with migration, store, and sender tests.

- Added `internal/db/migrations/0023_reminder_checkpoints.sql` to recreate `reminder_tasks` with `PRIMARY KEY (slip_id, lead_minutes)` and drop pre-migration 20-minute rows, with `TestMigration0023ReminderCheckpoints` in `internal/db/migrate_test.go` and updated schema version assertions.
- Updated `internal/db/reminders.go` (`ReminderTaskKey`, `ReminderTask.LeadMinutes`, `ReminderTasks`, `UpsertReminderTask`) to key reminder tasks by `(slip_id, lead_minutes)`, with store tests in `internal/db/reminders_test.go`.
- Updated the existing `ReminderTasks` map lookups in `internal/reminders/reminders.go` and `internal/reminders/sync_test.go` to use `db.ReminderTaskKey{SlipID: slip.ID}` so `internal/reminders` continues to compile and pass tests ahead of the next task.
- Added `UrgencyNormal`, `UrgencyHigh`, and `Message.Urgency` (`json:"-"`) in `internal/push/send.go` so callers can request high-urgency Web Push delivery while defaulting to normal, with `TestSendToUsersUsesMessageUrgency` in `internal/push/send_test.go`.

### Task 3: Update `internal/reminders` to schedule and fire the four checkpoints (`15m`, `5m`, `2m`, `1m`) with contiguous windows, per-checkpoint `push_log` dedupe, high urgency for `5m`/`2m`/`1m`, and checkpoint-scoped `CloudTasks` and `LocalTimers` names; update `cmd/server` `POST /internal/reminders` (`lead` query param plus graceful `stale` skip when omitted), with full scheduler, reminder, and handler tests.

- Replaced the single 20-minute `LeadTime` in `internal/reminders/reminders.go` with ordered `Checkpoints` (`15m`, `5m`, `2m`, `1m`), contiguous fire windows (`20m-10m`, `7m-3m`, `3m-90s`, `90s-0s`), per-checkpoint `push_log` dedupe (`"%dm"`), exact minute copy, and `push.UrgencyHigh` for `5m`/`2m`/`1m` (`push.UrgencyNormal` for `15m`), with `SendNow` firing the `15m` checkpoint.
- Updated `Scheduler.Enqueue` and `FireFunc` in `internal/reminders/scheduler.go` to pass `leadMinutes`, keyed `LocalTimers` by `{slipID}-{startUnix}-{leadMinutes}m`, and updated `CloudTasks` in `internal/reminders/cloud_tasks.go` to name tasks `{hash}-slip-{slipID}-{startUnix}-{leadMinutes}m` targeting `&lead={minutes}`.
- Updated `cmd/server/main.go` (`reminderRunner` and `newReminderHandler`) to require a valid `lead` checkpoint query parameter and return `200 {"skipped":"stale"}` when `lead` is omitted for legacy pre-deploy 20m tasks.
- Updated and expanded tests in `internal/reminders/reminders_test.go`, `internal/reminders/sync_test.go`, `internal/reminders/cloud_tasks_test.go`, `internal/reminders/local_timers_test.go`, and `cmd/server/reminders_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

`internal/reminders` currently keys its `ReminderTasks` lookup with `db.ReminderTaskKey{SlipID: slip.ID}` (zero `LeadMinutes`) as a temporary compile bridge; the next task should replace this with `Checkpoint.LeadMinutes` across `Scheduler`, `Sync`, `Due`, and `cmd/server`.

## Files touched

- `cmd/server/main.go`
- `cmd/server/reminders_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0023_reminder_checkpoints.sql`
- `internal/db/reminders.go`
- `internal/db/reminders_test.go`
- `internal/push/send.go`
- `internal/push/send_test.go`
- `internal/reminders/cloud_tasks.go`
- `internal/reminders/cloud_tasks_test.go`
- `internal/reminders/local_timers_test.go`
- `internal/reminders/reminders.go`
- `internal/reminders/reminders_test.go`
- `internal/reminders/scheduler.go`
- `internal/reminders/sync_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: generate 600ms, lint 2.3s, test 3.5s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
