---
slug: results-check-ownership
status: implementing
created: "2026-12-24"
area: ui-and-notifications
amends:
    - architecture
    - glossary
complexity: medium
risk: medium
accepted_by: [adam]
accepted_at: "2026-12-29T14:35:49Z"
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
