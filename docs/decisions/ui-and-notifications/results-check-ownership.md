---
id: adr-results-check-ownership
title: Let reminders own the whole results check
type: decision
summary: Move the results check chain into the reminders module and hand it score syncing as a dependency.
area: ui-and-notifications
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - cmd/server
    - internal/reminders
related:
    - architecture
    - glossary
    - notifications
    - routes
closed: "2026-12-29"
---

# Let reminders own the whole results check

## Context

A results check wakes up 3 hours 15 minutes after a kickoff, syncs scores, grades pending legs, and retries up to seven
times. The reminders module schedules the first check and sets the timing. The server's startup package decides whether
legs are pending, runs the sync, and queues each retry.

So one short chain lives in two places. The attempt limit is checked three times, and startup code has to inspect which
kind of scheduler it got before wiring the callback. The wiring test covers push off, the sandbox, and development, but
not production.

No bug has been traced to this. The cost is that nobody can read or test the chain from first check to giving up in one
place.

## Goals and non-goals

**Why now:** Results checks landed this week, so the split is cheap to fix before more is built on it.

**Goals:**

- One module owns the chain: schedule, check for pending legs, sync, retry, and give up.
- The attempt limit lives in one place.
- One test runs the whole chain without HTTP.
- The production wiring is tested.

**Non-goals:**

- Changing the timing, the number of retries, or the task endpoint.
- Changing how scores sync or legs grade.
- Moving kickoff reminders or background refreshes.

## Decision

Move the results check chain into the reminders module and hand it score syncing as a dependency.

**Before:**

```mermaid
flowchart LR
  R["reminders: first check, timing"] --> Q["task queue"]
  Q --> M["server startup package: pending, sync, retry"]
  M --> Q
```

**After:**

```mermaid
flowchart LR
  R["reminders: the whole chain"] --> Q["task queue"]
  Q --> H["endpoint: checks the token"]
  H --> R
  R --> G["score sync and grading"]
```

Moving the chain into refresh was the main alternative, since refresh does the syncing. Reminders already owns the
queue, task names, and timing, so less knowledge has to move this way. Leaving it alone is reasonable too: this is the
lowest-value change in this batch.

Complexity is medium because retries, deduplication, and two schedulers must keep working together. Risk is medium
because a mistake leaves slips ungraded until the next page load, and Cloud Tasks is only faked in tests.

This amends `architecture` because the reminders module takes on a responsibility the push and reminders section draws
elsewhere.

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
