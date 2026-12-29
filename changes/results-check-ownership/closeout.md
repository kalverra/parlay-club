# Close-out

## Overview

### Before

```mermaid
flowchart LR
  R["reminders.Service<br/>first enqueue and timing"] --> Q["scheduler"]
  Q --> H["POST /internal/results"]
  H --> M["runner in cmd/server<br/>pending check, sync, retry"]
  M --> RF["refresh.SyncResults"]
  M -->|"next attempt"| Q
```

### After

```mermaid
flowchart LR
  R["reminders.Service<br/>Sync, RunResults, attempt limit"] --> Q["one Scheduler"]
  Q --> H["POST /internal/results<br/>token and parsing"]
  H --> R
  R --> RF["ResultsSyncer: refresh"]
  R -->|"next attempt"| Q
```

The reminders service now owns the whole results chain: `Sync` schedules attempt 1, `RunResults` checks pending legs,
calls the injected `ResultsSyncer`, rechecks, queues the next attempt, and gives up at `ResultsMaxAttempts`. Both
schedulers implement one `Scheduler` interface, and `validateResultsTask` / `ErrBadResultsTask` hold the one bounds
rule. The endpoint only checks auth, parses the query, and maps the shared error to 400.

## Consequences

- **Easier:** One place to read and change the results chain, one attempt-limit rule, and one scheduler seam. Whole-chain
  tests drive `Sync` and `RunResults` through the fake scheduler's own tasks with no HTTP, and recovery/retry behavior
  can be tested end to end.
- **Easier:** Production wiring failures (valid queue gives a durable Cloud Tasks scheduler with results on; bad queue,
  missing queue, or missing token gives no scheduler and results off without failing boot) are now covered by tests.
- **Harder:** `reminders.Service` now carries two kinds of timed work and a second dependency (`ResultsSyncer`), so it is
  larger and its constructor plus `SetScheduler` wiring has to be set up in the right order.
- **Revisit:** Local timers give a results attempt 2 minutes of context, while the HTTP endpoint and Cloud Tasks path
  allow 75 seconds; the two paths differ for a slow refresh.
- **Revisit:** If the endpoint and `validateResultsTask` drift, the attempt-range error text exists in two spots even
  though the bounds are shared.

## Alternatives considered

- **Move the chain into `refresh`:** `refresh` already does the scoreboard sync, so the call was close at hand. But it
  would have learned queues, task names, delays, and retry limits that `reminders` already owns. Giving `reminders` a
  one-method syncer dependency moved less knowledge.
- **Leave the chain split between `reminders` and `cmd/server`:** The split was not traced to a bug, and this was the
  lowest-value change in the batch. It still forced two scheduler interfaces, type assertions in `Sync` and
  `configureReminderScheduler`, late callback installation on `LocalTimers`, and three checks of the attempt limit.
- **Keep `ResultsScheduler` separate from `Scheduler`:** Both implementations already satisfied both interfaces, so a
  second interface bought nothing beyond the type assertions it caused.
- **Change timing, retry count, or the endpoint contract while moving it:** Out of scope. Keeping the URL, query
  parameters, task names, and JSON field names meant tasks queued during deploy would keep working and the reply
  contract held still.
- **Make `RunResults` swallow a missing syncer or scheduler:** It returns an error for those instead, while
  `ResultsEnabled` keeps the endpoint at 503 before a task runs, so misconfiguration cannot quietly look like a
  successful check.

## Implementation notes

- `main.go` still builds the reminder service and then calls `SetScheduler`, rather than passing the scheduler into
  `Deps`, because `NewLocalTimers` needs the service's own `Fire` and `RunResults` methods. The syncer does go into
  `Deps.Results`.
- `configureReminderScheduler` was already reduced to returning a scheduler during the first phase; the second phase
  only added the production and sandbox development assertions. No production code changed there.
- The attempt-range message is parsed loosely by the endpoint (`Atoi` only) and enforced by `RunResults` through
  `validateResultsTask`; the endpoint's own bad-parse message and the `ErrBadResultsTask` mapping both print the same
  `1..ResultsMaxAttempts` text.
- A failed `SyncResults` is logged and still rechecks and retries; only database, pending-check, or enqueue failures
  return a 500 so the queue retries. An `ErrAlreadyExists` enqueue reply counts as success.
- The results scheduler remains nil in sandbox mode, on missing config, or on a bad production queue path. Boot succeeds
  in those cases, and the endpoint answers 503 until the wiring is fixed.

## Follow-ups

- Align the local results timer timeout in `LocalTimers.EnqueueResults` with the server's 75-second attempt limit, or
  share one constant, so a dev server does not run a slow attempt longer than Cloud Tasks would.
- Have `newResultsHandler` rely on `ErrBadResultsTask` from `RunResults` for the attempt-range message, or keep one
  shared error string, so the bounds message cannot drift between the parser and the validator.
- On the first game day after deploy, confirm `results: scheduled` appears and `/internal/results` returns one 200 for
  the first attempt, as the design's silent-stop risk check promises.
- Add a Cloud Tasks emulator-backed test for the scheduler enqueue path, since Cloud Tasks is still only faked in unit
  tests.
