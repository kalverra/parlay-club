# Phase 3: Phase 3: Results on time

## Done

### Task 5: Add the refresh method that syncs scores and grades one kickoff, and…

- Added `refresh.Service.SyncResults(ctx, kickoff)`, which forces a scoreboard sync under a 60-second budget and grades only pending legs and Pick-Em picks on final games at that kickoff, regardless of slip status; box-score fetches use their own `box:{summaryKey}` single-flight key so they never join a live summary flight that returns nil.
- Added `POST /internal/results?kickoff={unix}&attempt={n}` with reminder-token auth, 404/401/400/503 behavior, a pending-leg precheck that makes no network call, a 75-second attempt request budget around the 60-second refresh, and 500 responses only for database, refresh-scheduler, or enqueue failures.
- Wired the retry chain through `resultsAttemptRunner`: refresh failures log and still fall through to the pending recheck, pending legs enqueue the next attempt 15 minutes later, duplicate task names succeed through `ErrAlreadyExists`, attempt 8 logs one warning and gives up, and task keys include kickoff and attempt.
- Added the results scheduling seam now: `reminders.ResultsScheduler`, `EnqueueResults` on `CloudTasks` and `LocalTimers`, `ResultsFirstDelay`, `ResultsRetryDelay`, and `ResultsMaxAttempts`, with main wiring active only when push is on and dev-timer callbacks active outside sandbox.
- Added fixed-clock refresh tests (forced fresh scoreboard, one kickoff only, live game, missing box-score stats, busted Co-Op slip, Pick-Em scoping, scoped grade flight keys, parent deadline, prop grading beside a held-open summary flight) and handler/runner/scheduler tests covering auth, bad values, no-pending no-ESPN proof, retry, refresh failure and timeout fallthrough, stop-on-grade, repeated task, enqueue failure, duplicate task, the 8-attempt limit, and push/sandbox gating.

### Task 6: Schedule checks from `reminders.Sync` with the new table, for Cloud Tasks and dev…

- Added migration `0043_result_checks.sql` and `db.Store` methods for `result_checks` plus `OpenAndLockedSlips`; `OpenSlips` now shares the status-query helper.
- Extended `reminders.Sync` to schedule one first results check per distinct kickoff across the eligible games of OPEN and LOCKED slips whose first check is still ahead and within seven days, deduping shared kickoffs, trusting `result_checks` only for durable schedulers, treating `ErrAlreadyExists` as accepted, and leaving no row on enqueue failure.
- Added fixed-clock scheduler tests for shared kickoffs, open/locked eligibility, horizon and past-check skips, moved kickoffs, failed and already-exists enqueues, and non-durable timer re-arming, plus a store test for `result_checks`.
- Updated scheduled-job limits in `AGENTS.md`, the outbound push section in `ARCHITECTURE.md`, `docs/concepts/notifications.md`, and `GLOSSARY.md`, and also refreshed `docs/reference/schema.md`, `routes.md`, and `config.md` for the new table and results endpoint; clarified the mixed reminder/results `Sync` reads, results error responses, shared-queue trade-off, and scheduler package comments.

### Task 7: Fix `docs/runbooks/push-setup.md`: add the missing step that lets the runtime account…

- Added step 5 to `docs/runbooks/push-setup.md`, granting `roles/secretmanager.secretAccessor` on `vapid-public-key`, `vapid-private-key`, and `reminder-token` to the runtime account, with a troubleshooting row for a revision that cannot load a new secret.
- Renumbered the production enable step to 6 (now naming push, reminders, and results checks, and noting the shared queue and `REMINDER_TOKEN`) and Check delivery to 7, updating the rotation cross-reference and precondition wording.
- Expanded the first-week section into "First-week checks" with a new Results checks subsection covering task names and timing, `results: scheduled`/`results: enqueue` logs, attempt JSON and retry/give-up behavior, and phone delivery without duplicates.
- Updated the Verify bullet and queue troubleshooting rows to include results tasks and enqueue errors, refreshed the runbook summary and line budget, and regenerated `docs/llms.txt`; also tweaked the related link text in `docs/concepts/notifications.md`.

## Deviations

None.

## Open issues

### Task 5

- `docs/reference/routes.md` does not yet list `POST /internal/results`; the next docs task should add its auth, query parameters, responses, and `REMINDER_TOKEN` reuse. `docs/reference/config.md` can also note that `REMINDER_TOKEN` now protects both reminder and results endpoints.
- No migration or `result_checks` table was added here; Task 6 owns that table and scheduling from `reminders.Sync`.
- Real-phone checks remain manual per the design verification section.

### Task 6

- Task 7 still owns the `docs/runbooks/push-setup.md` fix (runtime service-account secret access step and first-week results-check verification).
- Real-phone checks remain manual per the design verification section.

### Task 7

- Real-phone checks remain manual per the design verification section.

## Next-phase notes

### Task 5

- `reminders.Sync` can schedule first attempts with `ResultsFirstDelay` (3h15m), `ResultsMaxAttempts` (8), and `ResultsScheduler.EnqueueResults`. Both `*reminders.CloudTasks` and `*reminders.LocalTimers` already satisfy `ResultsScheduler`; `Scheduler` itself does not include `EnqueueResults`, so Task 6 can type assert or extend the interface.
- `LocalTimers` has `SetResultsFire` and main already wires it to `resultsAttemptRunner.Run` in dev when push is on; `configureReminderScheduler` returns `resultsRunner` with a literal `nil` when checks are off or sandboxed.
- The results handler and attempt runner live in `cmd/server/results.go`; the retry chain uses `reminders.ResultsMaxAttempts` and `reminders.ResultsRetryDelay`, ignores `reminders.ErrAlreadyExists` as success, and logs refresh errors while continuing the chain.
- `refresh.gradeSource` and `refresh.syncGrade` now take an optional `kickoff *time.Time`; scoped passes use a separate single-flight key (`grade:{unix}`) while keeping `GradeSource` as the `sync_state` and backoff key. Box-score fetches use `box:{summaryKey}` as their flight key while `SummarySource(gameID)` remains the sync_state and backoff key.
- Store helpers added: `HasPendingLegsForKickoff`, `PendingLegsOnFinalGamesForKickoff`, and `PendingPickEmOnFinalGamesForKickoff`; only `PENDING` legs count, so `NEEDS_GRADING` stops the chain.

### Task 6

- `OpenAndLockedSlips` is in `internal/db/reminders.go`; `result_checks` storage is in `internal/db/result_checks.go`.
- `reminders.Sync` type-asserts `ResultsScheduler`, so both `CloudTasks` and `LocalTimers` schedule results when wired, while a scheduler without `EnqueueResults` still handles reminders.
- Candidate kickoffs exclude those more than seven days ahead and those whose first check (`kickoff + 3h15m`) has already passed; old rows stay after a moved kickoff so the stale task stops with no pending legs.
- `Sync` now reads both OPEN and LOCKED slips, so results checks are scheduled even when every slip is locked; reminder work still iterates only OPEN slips.
- Docs updated in this task: `AGENTS.md`, `ARCHITECTURE.md`, `GLOSSARY.md`, `docs/concepts/notifications.md`, `docs/reference/schema.md`, `docs/reference/routes.md`, and `docs/reference/config.md`.

### Task 7

- `docs/runbooks/push-setup.md` now has step 5 (runtime secret access), step 6 (enable push, reminders, and results checks), and step 7 (check delivery); its line budget is 275 to fit the new content.
- The first-week section is now `## First-week checks` with `### Reminders` and `### Results checks` subsections.
- `docs/llms.txt` was regenerated with `good-vibes docs index`, which also picked up earlier notification and schema summary updates.

## Files touched

- `AGENTS.md`
- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `cmd/server/engagement_test.go`
- `cmd/server/groups_switch_test.go`
- `cmd/server/holiday_test.go`
- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/push_test.go`
- `cmd/server/refresh_test.go`
- `cmd/server/reminders_test.go`
- `cmd/server/results.go`
- `cmd/server/results_test.go`
- `cmd/server/sandbox_test.go`
- `docs/concepts/notifications.md`
- `docs/llms.txt`
- `docs/reference/config.md`
- `docs/reference/routes.md`
- `docs/reference/schema.md`
- `docs/runbooks/push-setup.md`
- `internal/db/legs.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0043_result_checks.sql`
- `internal/db/pickem.go`
- `internal/db/reminders.go`
- `internal/db/result_checks.go`
- `internal/db/result_checks_test.go`
- `internal/refresh/grade.go`
- `internal/refresh/grade_test.go`
- `internal/refresh/leg_lines_test.go`
- `internal/refresh/live.go`
- `internal/refresh/live_snapshots_test.go`
- `internal/refresh/refresh.go`
- `internal/refresh/results.go`
- `internal/refresh/results_test.go`
- `internal/reminders/cloud_tasks.go`
- `internal/reminders/cloud_tasks_test.go`
- `internal/reminders/local_timers_test.go`
- `internal/reminders/reminders.go`
- `internal/reminders/scheduler.go`
- `internal/reminders/sync_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, task-7
- Verify: verify passed: gv-fix changed: docs/runbooks/push-setup.md, betterleaks 0s; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
