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
  them. Reminders and results checks wait in Cloud Tasks and recheck SQLite when they fire.
-->

```mermaid
flowchart LR
  SYNC["reminders.Sync<br/>after a refresh pass or a slip create"]
  SYNC -->|"up to 4 tasks per open slip"| QUEUE["Cloud Tasks queue"]
  SYNC -->|"1 first check per kickoff"| QUEUE
  QUEUE -->|"at start − 15m, 5m, 2m, 1m"| REM["POST /internal/reminders"]
  QUEUE -->|"3h15m after kickoff, then 15m retries"| RES["POST /internal/results<br/>token and parsing"]
  REM --> PUSH["push.Service"]
  RES --> RUN["reminders.Service.RunResults"]
  RUN --> GRADE["refresh.Service.SyncResults<br/>scores and grading"] --> SLIPS["slips.Service"]
  RUN -->|"next attempt"| QUEUE
  SLIPS -->|"after commit: Notifier"| PUSH
  PUSH --> DB[("push_subscriptions, push_log")]
  PUSH -->|"Web Push, VAPID"| APPLE["Apple push service"]
  PUSH -->|"Web Push, VAPID"| GOOGLE["Google push service"]
```

Two paths reach the same sender. Slip events (`slips_opened`, `legs_added`, `picks_complete`, `slip_locked`,
`slip_changed_after_placed`, `leg_graded`, `slip_graded`) go out after commit inside the request, because Cloud Run
throttles CPU once the response is written. `reminders.Sync` gives each open slip up to four Cloud Tasks reminder tasks
and each distinct kickoff of an open or locked slip's eligible games one results check 3 hours 15 minutes later.

`reminders.Service` owns each results attempt: the endpoint checks its token and query, then calls `RunResults`. With no
pending legs for that kickoff, `RunResults` stops before any ESPN call; otherwise it calls `refresh.Service.SyncResults`
(its `ResultsSyncer`), which forces a scoreboard sync and grades them, then queues up to seven 15-minute retries.
`result_checks` keeps a normal pass to reads, and a moved kickoff adds a row while the old task stops.

When a reminder fires, it rechecks the slip, start, window, and each member's next step from SQLite. Stale tasks are
harmless, so `Sync` never deletes one. `push_log` reserves each send first, so retries and repeated grades cannot double
a nudge. `LocalTimers` covers a dev server, sandbox wires no scheduler, and results checks need push, a scheduler, and a
results syncer. See [Notifications](docs/concepts/notifications.md).

### Background refresh via Cloud Tasks

<!--
  Caption: in production, full-page loads enqueue one deduplicated Cloud Task while rendering, so background syncs run
  inside an active HTTP request with unthrottled CPU instead of after the response closes.
-->

```mermaid
flowchart LR
  GET["Full-page GET"] --> KOP["kickOnPage"]
  KOP -->|"overlaps render (60s cooldown, 2s cap)"| DISP["refreshDispatcher"]
  DISP -->|"refresh-{minute}"| CT["internal/cloudtasks"]
  CT -->|"POST /internal/refresh"| EP["Refresh endpoint"]
  DISP -.->|"error / dev / sandbox"| LOCAL["In-process Kick()"]
  EP --> RK["refresh.Service.RunKick"]
  RK --> DB[("SQLite (30s busy_timeout)")]
```

On Cloud Run with request-based CPU billing, a detached goroutine started inside `GET /` loses full CPU as soon as the
response finishes. `internal/cloudtasks` holds the shared zero-dependency Cloud Tasks REST client used by both
`internal/reminders` and the refresh dispatcher. In production (outside sandbox mode) when `REFRESH_TOKEN` and
`REFRESH_QUEUE` (falling back to `REMINDER_QUEUE`) are set, `kickOnPage` overlaps dispatch with page rendering, gates
enqueues with a 60-second in-memory cooldown and a 60-second `refresh-{minute}` task key, and waits up to 2 seconds
before returning. Cloud Tasks then posts to `POST /internal/refresh` (bearer-authenticated, outside CSRF middleware),
which runs `refresh.Service.RunKick` synchronously under a 3-minute timeout linked to server shutdown. Any non-409
enqueue error or missing configuration falls back to in-process `Kick()`. SQLite's `busy_timeout` is 30 seconds so
cold-start writes coexist with Litestream's L0 snapshot. See [Data refresh](docs/concepts/data-refresh.md).

### Engagement logging

<!-- Caption: how a signed-in page load and the browser's beacon become counts. -->

```mermaid
flowchart LR
  LOAD["signed-in page load"] --> LINES["server log lines"]
  BEACON["browser beacon:<br/>path, active time, taps"] --> LINES
  LINES --> METRICS["log-based metrics"] --> DASH["dashboard"]
  LINES --> DIGEST["weekly digest"]
```

The server names the person from the session and the screen from one table, so the browser sends no identity. Two rules
keep the counts complete, and tests enforce both:

- Every new signed-in full-page GET route goes in the screen table or the non-screen list.
- Every button and saving control carries a `data-track` name from the Go allowlist.

See [Activity logs](docs/concepts/access.md#activity-logs) for what is recorded and
[the routes reference](docs/reference/routes.md#signed-in-engagement-beacon) for the beacon.

### Versus privacy

<!-- Caption: viewer-facing reads narrow raw legs in internal/slips before a handler or template sees them. -->

```mermaid
flowchart LR
  CALLER["web handler, share page, research"] -->|"slip, viewer ID, one now"| VIEW["slips.LoadPicks / LoadView / LoadViews"]
  VIEW --> DB[("SQLite")]
  VIEW --> RULES["reveal and slate-scope rules"]
  RULES -->|"Visible, Mine, LegCount, MemberState"| CALLER
  LEG["GET /legs/{id}"] --> VIS["slips.LegVisible"]
  VIS --> DB
  VIS -->|"hidden or missing leg: 404"| LEG
```

Raw opponent legs stay inside `internal/slips`; `internal/web` and `internal/research` only receive a viewer's legs plus
counts and member state, and a call guard test fails on any other raw leg read in either package. A research player
sheet resolves its `leg_id` override through the same group check and `slips.LegVisible` guard in `internal/web`, then
passes only the leg's market and line into `internal/research`. Every viewer-facing read uses one `now`, and an open
Versus slip with no week games loaded reads as hidden. `/legs/{id}` routes answer 404 for a hidden leg so the reply does
not confirm the ID, and the public share page uses viewer 0, which sees no open Versus picks. A route-walk test requests
every registered GET route with `leg_id`, `slip_id`, `slip`, `game_id`, `game`, and `player_id` query values and seeded
path IDs as an opponent before reveal. See [Slips](docs/concepts/slips.md#slip-modes-and-versus-slips).

### Private bankroll

<!-- Caption: one player's bankroll stays private; shared and group surfaces never query another person's ledger. -->

```mermaid
flowchart LR
  USER["signed-in viewer"] -->|"own user ID, one now"| SVC["bankroll.Service (internal/bankroll)"]
  SVC --> DB[("SQLite: bankroll_settings, bankroll_entries, wagers")]
  SVC -->|"own balance, sizing, soft limits"| PAGES["/bankroll, header pill, Log wager, pick tray"]
  SHARE["public share / signed-out pages"] -.->|"never reads bankroll"| DB
  OTHER["other people, group pages, Record Book, recap"] -.->|"own bankroll only, never another's"| SVC
```

`internal/bankroll` reads only the signed-in user's rows across all groups. Public share links and signed-out pages
never query or render bankroll state, and no page ever shows another person's bankroll. See
[Bankroll](docs/concepts/bankroll.md).
