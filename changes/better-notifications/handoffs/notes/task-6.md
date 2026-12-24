## Done

- Added migration `0043_result_checks.sql` and `db.Store` methods for `result_checks` plus `OpenAndLockedSlips`; `OpenSlips` now shares the status-query helper.
- Extended `reminders.Sync` to schedule one first results check per distinct kickoff across the eligible games of OPEN and LOCKED slips whose first check is still ahead and within seven days, deduping shared kickoffs, trusting `result_checks` only for durable schedulers, treating `ErrAlreadyExists` as accepted, and leaving no row on enqueue failure.
- Added fixed-clock scheduler tests for shared kickoffs, open/locked eligibility, horizon and past-check skips, moved kickoffs, failed and already-exists enqueues, and non-durable timer re-arming, plus a store test for `result_checks`.
- Updated scheduled-job limits in `AGENTS.md`, the outbound push section in `ARCHITECTURE.md`, `docs/concepts/notifications.md`, and `GLOSSARY.md`, and also refreshed `docs/reference/schema.md`, `routes.md`, and `config.md` for the new table and results endpoint; clarified the mixed reminder/results `Sync` reads, results error responses, shared-queue trade-off, and scheduler package comments.

## Deviations

None.

## Open issues

- Task 7 still owns the `docs/runbooks/push-setup.md` fix (runtime service-account secret access step and first-week results-check verification).
- Real-phone checks remain manual per the design verification section.

## Next-phase notes

- `OpenAndLockedSlips` is in `internal/db/reminders.go`; `result_checks` storage is in `internal/db/result_checks.go`.
- `reminders.Sync` type-asserts `ResultsScheduler`, so both `CloudTasks` and `LocalTimers` schedule results when wired, while a scheduler without `EnqueueResults` still handles reminders.
- Candidate kickoffs exclude those more than seven days ahead and those whose first check (`kickoff + 3h15m`) has already passed; old rows stay after a moved kickoff so the stale task stops with no pending legs.
- `Sync` now reads both OPEN and LOCKED slips, so results checks are scheduled even when every slip is locked; reminder work still iterates only OPEN slips.
- Docs updated in this task: `AGENTS.md`, `ARCHITECTURE.md`, `GLOSSARY.md`, `docs/concepts/notifications.md`, `docs/reference/schema.md`, `docs/reference/routes.md`, and `docs/reference/config.md`.

## Commit

feat(reminders): schedule results checks

Without a timed check, slip results wait for someone to open the app. reminders.Sync now schedules one check per open or locked kickoff, records accepted tasks in result_checks, and uses the existing retry chain so alerts arrive while phones stay locked.
