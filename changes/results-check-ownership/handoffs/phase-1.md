# Phase 1: Phase 1: Move the chain

## Done

### Task 1: Merge the scheduler interfaces and add `RunResults` with the attempt tests and the two…

- Moved the results attempt runner into `reminders.Service.RunResults`, with `ResultsSyncer`, `ResultsEnabled`, and `ResultsReport` keeping the same JSON field names.
- Folded `ResultsScheduler` into `Scheduler`, added `ErrBadResultsTask` shared by both schedulers and `RunResults`, and updated `LocalTimers` to take both fire methods together without `SetResultsFire`.
- Pointed `POST /internal/results` at `reminders.Service`, mapped `ErrBadResultsTask` to 400 and disabled checks to 503, deleted the runner from `cmd/server`, and wired `Results` plus the scheduler in `main.go`.
- Moved the attempt tests into `internal/reminders/results_test.go` without HTTP and added whole-chain tests for scheduling through retries to grading and scheduling through attempt 8 to giving up.
- Updated the results check flow in `ARCHITECTURE.md` and `docs/concepts/notifications.md` (and the route reference).

### Task 2: Reduce `configureReminderScheduler` to choosing a scheduler, and add the production…

- Added production wiring cases to `TestConfigureReminderSchedulerGatesResultsByPushAndSandbox`: a valid queue gives a durable `*reminders.CloudTasks` with `ResultsEnabled()` true when push is on, and a bad queue path, missing queue, or missing token gives no scheduler and results off without failing boot.
- Tightened the development and sandbox cases to assert the concrete scheduler kind and durability alongside `ResultsEnabled()`.
- Confirmed `configureReminderScheduler` only chooses a scheduler; no production code changed in this task.

## Deviations

### Task 1

`main.go` still installs the chosen scheduler with `SetScheduler` after building the service, because `NewLocalTimers` needs the service's two fire methods; the syncer is passed in `Deps.Results`. `configureReminderScheduler` was already reduced to choosing and returning a scheduler, so the production wiring test cases remain for the next phase.

### Task 2

`configureReminderScheduler` had already been reduced to choosing and returning a scheduler in Task 1, so this task only added the production wiring cases.

## Open issues

None.

## Next-phase notes

### Task 1

- `configureReminderScheduler(cfg, reminderService, logger)` now returns `reminders.Scheduler` (nil in sandbox, missing token/queue, or bad prod config; durable `*reminders.CloudTasks` for a valid prod queue; `*reminders.LocalTimers` in dev). `main` calls `SetScheduler` with the result.
- Add the production wiring cases to `TestConfigureReminderSchedulerGatesResultsByPushAndSandbox` in `cmd/server/results_test.go`: a valid queue path yields a durable scheduler with `ResultsEnabled()` true when push and results are on, and a bad queue path yields nil scheduler/off results without failing boot.
- The moved attempt and whole-chain tests live in `internal/reminders/results_test.go`; endpoint tests stay in `cmd/server/results_test.go`.

## Files touched

- `ARCHITECTURE.md`
- `cmd/server/main.go`
- `cmd/server/results.go`
- `cmd/server/results_test.go`
- `docs/concepts/notifications.md`
- `docs/reference/routes.md`
- `internal/reminders/cloud_tasks_test.go`
- `internal/reminders/local_timers_test.go`
- `internal/reminders/reminders.go`
- `internal/reminders/results_test.go`
- `internal/reminders/scheduler.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: mod 0s, lint 3.4s, test 6.6s, betterleaks 0s; skipped: gv-fix (no matching files), generate (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
