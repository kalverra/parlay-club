## Done

- Moved the results attempt runner into `reminders.Service.RunResults`, with `ResultsSyncer`, `ResultsEnabled`, and `ResultsReport` keeping the same JSON field names.
- Folded `ResultsScheduler` into `Scheduler`, added `ErrBadResultsTask` shared by both schedulers and `RunResults`, and updated `LocalTimers` to take both fire methods together without `SetResultsFire`.
- Pointed `POST /internal/results` at `reminders.Service`, mapped `ErrBadResultsTask` to 400 and disabled checks to 503, deleted the runner from `cmd/server`, and wired `Results` plus the scheduler in `main.go`.
- Moved the attempt tests into `internal/reminders/results_test.go` without HTTP and added whole-chain tests for scheduling through retries to grading and scheduling through attempt 8 to giving up.
- Updated the results check flow in `ARCHITECTURE.md` and `docs/concepts/notifications.md` (and the route reference).

## Deviations

`main.go` still installs the chosen scheduler with `SetScheduler` after building the service, because `NewLocalTimers` needs the service's two fire methods; the syncer is passed in `Deps.Results`. `configureReminderScheduler` was already reduced to choosing and returning a scheduler, so the production wiring test cases remain for the next phase.

## Open issues

None.

## Next-phase notes

- `configureReminderScheduler(cfg, reminderService, logger)` now returns `reminders.Scheduler` (nil in sandbox, missing token/queue, or bad prod config; durable `*reminders.CloudTasks` for a valid prod queue; `*reminders.LocalTimers` in dev). `main` calls `SetScheduler` with the result.
- Add the production wiring cases to `TestConfigureReminderSchedulerGatesResultsByPushAndSandbox` in `cmd/server/results_test.go`: a valid queue path yields a durable scheduler with `ResultsEnabled()` true when push and results are on, and a bad queue path yields nil scheduler/off results without failing boot.
- The moved attempt and whole-chain tests live in `internal/reminders/results_test.go`; endpoint tests stay in `cmd/server/results_test.go`.

## Commit

refactor(reminders): own results check attempts

The results check loop lived in the server's startup package and needed two scheduler interfaces, which forced type assertions and made local timers get their callback later. Moving `RunResults` into `reminders.Service` gives one scheduler and one syncer seam for the whole attempt chain.
