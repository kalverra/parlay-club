## Done

- Added production wiring cases to `TestConfigureReminderSchedulerGatesResultsByPushAndSandbox`: a valid queue gives a durable `*reminders.CloudTasks` with `ResultsEnabled()` true when push is on, and a bad queue path, missing queue, or missing token gives no scheduler and results off without failing boot.
- Tightened the development and sandbox cases to assert the concrete scheduler kind and durability alongside `ResultsEnabled()`.
- Confirmed `configureReminderScheduler` only chooses a scheduler; no production code changed in this task.

## Deviations

`configureReminderScheduler` had already been reduced to choosing and returning a scheduler in Task 1, so this task only added the production wiring cases.

## Open issues

None.

## Next-phase notes

None.

## Commit

test(server): cover production results scheduling

The wiring test only exercised development, sandbox, and push-off cases, so a broken production queue configuration could silently disable results checks. Covering the durable Cloud Tasks path and bad queue fallback closes that gap.
