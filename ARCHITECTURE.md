---
id: architecture
title: Architecture
type: architecture
summary: The system's parts, their boundaries, and the rules that hold across them.
tags: [architecture]
---

# Architecture

<!--
  The whole system on one page, as diagrams. Keep each diagram to one idea and label nodes with modules, not files or
  functions, so a rename inside a package does not break the doc. Each section opens with a diagram. Prose only adds
  what a diagram cannot carry: the reason behind a boundary, or a link down to a concept doc.
-->

## Overview

<!-- Caption: the main flow end to end, as a person and an agent move through it. -->

```mermaid
flowchart LR
  PERSON[person] --> ENTRY[entry point]
  ENTRY --> WORK[work]
  WORK --> RECORD[record]
```

## Code map

<!--
  Caption: packages by layer. Split the map when one diagram would carry more than one idea. Arrows show who calls
  whom; a dashed arrow or note says what a layer must never do.
-->

```mermaid
flowchart TD
  CLI[command line and TUI] --> FLOW[flow and checks]
  FLOW --> ORCH[orchestration and adapters]
  ORCH --> STORE[storage and git]
```

## Invariants

<!-- Caption: the lifecycles and ownership rules. Each "never" or "always" is an edge label or a note. -->

```mermaid
stateDiagram-v2
  [*] --> Draft
  Draft --> Active: a person approves
  Active --> Done: the work lands
  Done --> [*]
```

## Cross-cutting concerns

<!--
  Caption: one small diagram per concern: config layers, harness adapters, git and worktree safety, and the like. Add
  an H3 with its own diagram for each concern this project has.
-->

```mermaid
flowchart TD
  DEFAULTS[embedded defaults] --> USER[user config]
  USER --> PROJECT[project config]
  PROJECT --> ENV[environment]
  ENV --> FLAGS[command flags]
```

### Grading and review

<!-- Caption: odds math in, hit chance, price tags, and a parlay grade out, plus a linter that only advises. There is no model module. -->

```mermaid
flowchart LR
  ODDS["odds math<br/>implied, de-vig, hold"] --> HIT["Hit chance"]
  ODDS --> VALUE["Price tag"]
  ODDS --> PARLAY["Parlay grade"]
  KEY["key numbers"] --> VALUE
  LINT["construction linter"] --> PARLAY
  KICK["kickoffs"] --> PACE["sweat pacing"]
  HIT --> REVIEW["ReviewSlip"]
  VALUE --> REVIEW
  PARLAY --> REVIEW
  PACE --> REVIEW
  LINT --> REVIEW
  REVIEW --> SURFACES["slip, tray, board, research"]
  REVIEW --> REPLAY["Record Book replay"]
```

`internal/parlay` supplies implied probability, de-vigging, and payouts. `internal/analyzer` turns cached odds and
kickoffs into **Hit chance**, **Price tag**, and **Parlay grade**, plus sweat pacing and the Red, Yellow, and Green
construction linter. Nothing blocks a pick, and there is no model module or LLM. The Record Book replays the same
review. See [Analyzer](docs/concepts/analyzer.md) and [Analyzer rules](docs/reference/analyzer-rules.md).

### Outbound push and timed reminders

<!--
  Caption: every way a phone hears from the server. Slip events leave after the commit, inside the request that caused
  them. Reminders wait in Cloud Tasks and recheck SQLite when they fire.
-->

```mermaid
flowchart LR
  SYNC["reminders.Sync<br/>after a refresh pass or a slip create"] -->|"up to 4 tasks per open slip"| QUEUE["Cloud Tasks queue"]
  QUEUE -->|"at start − 15m, 5m, 2m, 1m"| REM["POST /internal/reminders"]
  REM --> PUSH["push.Service"]
  SLIPS["slips.Service"] -->|"after commit: Notifier"| PUSH
  PUSH --> DB[("push_subscriptions, push_log")]
  PUSH -->|"Web Push, VAPID"| APPLE["Apple push service"]
  PUSH -->|"Web Push, VAPID"| GOOGLE["Google push service"]
```

Two paths reach the same sender. Slip events (`legs_added`, `slip_locked`, `slip_changed_after_placed`, `leg_graded`,
`slip_graded`) go out after the commit, inside the request that caused them, because Cloud Run throttles CPU once the
response is written. Reminders cannot wait on a request: `reminders.Sync` gives every open slip up to four Cloud Tasks tasks at its
fixed first kickoff minus 15, 5, 2, and 1 minutes (skipping checkpoints already in the past), so the instance can scale
to zero between page loads and nothing polls.

When a task fires, the endpoint rechecks the slip, its start, the checkpoint's fire window, and each member's next step
from SQLite. A stale task is harmless, so `Sync` never deletes one. `push_log` reserves each send before it happens
(per slip grade, per leg outcome, and per member checkpoint), which keeps a Cloud Tasks retry or repeated grade from
doubling a nudge. `LocalTimers` stands in for the queue on a dev server, and sandbox mode wires no scheduler at all
because its clock is frozen. See [Notifications](docs/concepts/notifications.md).

