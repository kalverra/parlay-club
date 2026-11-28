## Done

- Added `internal/db/migrations/0023_reminder_checkpoints.sql` to recreate `reminder_tasks` with `PRIMARY KEY (slip_id, lead_minutes)` and drop pre-migration 20-minute rows, with `TestMigration0023ReminderCheckpoints` in `internal/db/migrate_test.go` and updated schema version assertions.
- Updated `internal/db/reminders.go` (`ReminderTaskKey`, `ReminderTask.LeadMinutes`, `ReminderTasks`, `UpsertReminderTask`) to key reminder tasks by `(slip_id, lead_minutes)`, with store tests in `internal/db/reminders_test.go`.
- Updated the existing `ReminderTasks` map lookups in `internal/reminders/reminders.go` and `internal/reminders/sync_test.go` to use `db.ReminderTaskKey{SlipID: slip.ID}` so `internal/reminders` continues to compile and pass tests ahead of the next task.
- Added `UrgencyNormal`, `UrgencyHigh`, and `Message.Urgency` (`json:"-"`) in `internal/push/send.go` so callers can request high-urgency Web Push delivery while defaulting to normal, with `TestSendToUsersUsesMessageUrgency` in `internal/push/send_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`internal/reminders` currently keys its `ReminderTasks` lookup with `db.ReminderTaskKey{SlipID: slip.ID}` (zero `LeadMinutes`) as a temporary compile bridge; the next task should replace this with `Checkpoint.LeadMinutes` across `Scheduler`, `Sync`, `Due`, and `cmd/server`.

## Commit

Key reminder tasks by checkpoint and add push urgency

Staged 15m, 5m, 2m, and 1m kickoff reminders need independent rows per slip and lead time in SQLite, as well as a way to mark closer reminders as high urgency. Recreating `reminder_tasks` with a composite key and adding an optional `Urgency` field to `push.Message` prepares the storage and delivery layers for the staged reminder scheduler.
