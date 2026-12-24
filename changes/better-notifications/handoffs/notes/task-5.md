## Done

- Added `refresh.Service.SyncResults(ctx, kickoff)`, which forces a scoreboard sync under a 60-second budget and grades only pending legs and Pick-Em picks on final games at that kickoff, regardless of slip status; box-score fetches use their own `box:{summaryKey}` single-flight key so they never join a live summary flight that returns nil.
- Added `POST /internal/results?kickoff={unix}&attempt={n}` with reminder-token auth, 404/401/400/503 behavior, a pending-leg precheck that makes no network call, a 75-second attempt request budget around the 60-second refresh, and 500 responses only for database, refresh-scheduler, or enqueue failures.
- Wired the retry chain through `resultsAttemptRunner`: refresh failures log and still fall through to the pending recheck, pending legs enqueue the next attempt 15 minutes later, duplicate task names succeed through `ErrAlreadyExists`, attempt 8 logs one warning and gives up, and task keys include kickoff and attempt.
- Added the results scheduling seam now: `reminders.ResultsScheduler`, `EnqueueResults` on `CloudTasks` and `LocalTimers`, `ResultsFirstDelay`, `ResultsRetryDelay`, and `ResultsMaxAttempts`, with main wiring active only when push is on and dev-timer callbacks active outside sandbox.
- Added fixed-clock refresh tests (forced fresh scoreboard, one kickoff only, live game, missing box-score stats, busted Co-Op slip, Pick-Em scoping, scoped grade flight keys, parent deadline, prop grading beside a held-open summary flight) and handler/runner/scheduler tests covering auth, bad values, no-pending no-ESPN proof, retry, refresh failure and timeout fallthrough, stop-on-grade, repeated task, enqueue failure, duplicate task, the 8-attempt limit, and push/sandbox gating.

## Deviations

None.

## Open issues

- `docs/reference/routes.md` does not yet list `POST /internal/results`; the next docs task should add its auth, query parameters, responses, and `REMINDER_TOKEN` reuse. `docs/reference/config.md` can also note that `REMINDER_TOKEN` now protects both reminder and results endpoints.
- No migration or `result_checks` table was added here; Task 6 owns that table and scheduling from `reminders.Sync`.
- Real-phone checks remain manual per the design verification section.

## Next-phase notes

- `reminders.Sync` can schedule first attempts with `ResultsFirstDelay` (3h15m), `ResultsMaxAttempts` (8), and `ResultsScheduler.EnqueueResults`. Both `*reminders.CloudTasks` and `*reminders.LocalTimers` already satisfy `ResultsScheduler`; `Scheduler` itself does not include `EnqueueResults`, so Task 6 can type assert or extend the interface.
- `LocalTimers` has `SetResultsFire` and main already wires it to `resultsAttemptRunner.Run` in dev when push is on; `configureReminderScheduler` returns `resultsRunner` with a literal `nil` when checks are off or sandboxed.
- The results handler and attempt runner live in `cmd/server/results.go`; the retry chain uses `reminders.ResultsMaxAttempts` and `reminders.ResultsRetryDelay`, ignores `reminders.ErrAlreadyExists` as success, and logs refresh errors while continuing the chain.
- `refresh.gradeSource` and `refresh.syncGrade` now take an optional `kickoff *time.Time`; scoped passes use a separate single-flight key (`grade:{unix}`) while keeping `GradeSource` as the `sync_state` and backoff key. Box-score fetches use `box:{summaryKey}` as their flight key while `SummarySource(gameID)` remains the sync_state and backoff key.
- Store helpers added: `HasPendingLegsForKickoff`, `PendingLegsOnFinalGamesForKickoff`, and `PendingPickEmOnFinalGamesForKickoff`; only `PENDING` legs count, so `NEEDS_GRADING` stops the chain.

## Commit

feat(results): add timed results checks

Members hear about settled legs even when nobody opens the app. A results endpoint forces a fresh scoreboard and grades one kickoff on a 15-minute chain capped at eight attempts, while scheduled checks can now enqueue through Cloud Tasks or dev timers.
