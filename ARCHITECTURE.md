---
id: architecture
title: Architecture
type: architecture
summary: The system's parts, their boundaries, and the rules that hold across them.
tags: [architecture]
---

# Architecture

## Overview

```mermaid
flowchart LR
  PHONE["phone browser"] -->|"pages, HTMX"| WEB["web handlers"]
  WEB -->|"picks, slips, wagers"| RULES["slip and bankroll rules"]
  WEB -->|"board, research, Record Book"| READS["page data and analyzer"]
  RULES --> DB[("SQLite")]
  READS --> DB
  WEB -.->|"page load starts"| REFRESH["background refresh"]
  REFRESH -->|"cached scores, odds, weather, stats"| DB
  REFRESH --> OUT["ESPN, odds APIs, Open-Meteo, nflverse"]
  RULES -->|"something changed"| HUB["live hub"]
  REFRESH --> HUB
  HUB -->|"SSE signal, page refetches"| PHONE
  RULES --> PUSH["Web Push"] --> PHONE
```

One Go server renders every page from SQLite. Live updates carry only a signal, so each person's page fetches its own
view.

## Code map

What a page request uses:

```mermaid
flowchart TD
  SERVER["cmd/server"] --> WEB["web, auth, groups"]
  WEB --> READS["board, research, record, export"]
  WEB --> RULES["slips, pickem, bankroll, push"]
  READS --> RULES
  READS --> CHECKS["analyzer, progress, grader, replay"]
  RULES --> CHECKS
  CHECKS --> BASE["parlay, market"]
  READS --> DB["db"]
  RULES --> DB
```

What runs behind it:

```mermaid
flowchart TD
  SERVER["cmd/server"] --> REFRESH["refresh"]
  SERVER --> REMIND["reminders"]
  SERVER --> LIVE["live"]
  REFRESH --> ODDS["oddsync"] --> INGEST["ingest"]
  REFRESH --> INGEST
  REFRESH --> SLIPS["slips, grader"]
  REFRESH --> DB["db"]
  REMIND --> PUSH["push"]
  REMIND --> TASKS["cloudtasks"]
  SLIPS -.->|"publishes through an interface"| LIVE
  REFRESH -.->|"publishes through an interface"| LIVE
```

Boxes group packages under `internal/`; small helpers are left out.

## Invariants

```mermaid
flowchart LR
  PICK["a pick"] -->|"warned, never blocked by"| ANALYZER["analyzer"]
  PICK -->|"hidden Versus pick: never before reveal"| OTHERS["opponents"]
  REQUEST["requests and grading"] -->|"always plain rules, never an LLM"| ANSWER["result"]
  PAID["paid odds call"] -->|"always through"| CACHE["cache and credit floor"]
  WRITE["shared state"] -->|"always one instance"| STORE[("SQLite or live hub")]
  APP["the app"] -->|"never places a bet or holds money"| BOOK["sportsbook"]
```

A writer lease keeps two servers from writing at once during a deploy. Kickoff locks and Versus rules can refuse a pick;
the analyzer cannot.

## Cross-cutting concerns

```mermaid
flowchart LR
  ENV["environment variables"] --> LOAD["config.Load"]
  LOAD -->|"any bad or missing value"| STOP["server refuses to start"]
  LOAD -->|"dev or prod"| REAL["real providers"]
  LOAD -->|"SUNDAY_SANDBOX"| SANDBOX["saved Sunday, no outside calls"]
```

See [Configuration](docs/reference/config.md).

### Grading and review

```mermaid
flowchart LR
  ODDS["odds math<br/>implied, de-vig, hold"] --> HIT["Hit chance"]
  ODDS --> VALUE["Price tag"]
  ODDS --> CUT["Book's cut"]
  KEY["key numbers"] --> VALUE
  VALUE --> CALLOUT["Callout"]
  LINT["construction linter"] --> CALLOUT
  ODDS --> CALLOUT
  KICK["kickoffs"] --> PACE["sweat pacing"]
  HIT --> REVIEW["ReviewSlip"]
  VALUE --> REVIEW
  CUT --> REVIEW
  CALLOUT --> REVIEW
  PACE --> REVIEW
  LINT --> REVIEW
  REVIEW --> SURFACES["slip, tray, board, research"]
  REVIEW --> REPLAY["Record Book replay"]
```

`internal/parlay` supplies odds math. `internal/analyzer` turns cached odds and kickoffs into **Hit chance**,
**Price tag**, **Book's cut**, and a **Callout**, plus sweat pacing and the construction linter. Nothing blocks a pick.
The Record Book replays it. Only `internal/analyzer` turns prices into chances; prices show it via `price-chance` or
prose, except export copy and boost thresholds. Guards list raw formatters. See [Analyzer](docs/concepts/analyzer.md).

`/live` answers "how are my games going" across the viewer's active slips: `internal/web` merges the already-built
per-slip game groups by game ID into one board card per game above a compact slip strip.

### Outbound push and timed reminders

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

```mermaid
flowchart LR
  LOAD["signed-in page load"] --> LINES["server log lines"]
  BEACON["browser beacon:<br/>path, active time, taps"] --> LINES
  LINES --> METRICS["log-based metrics"] --> DASH["dashboard"]
  LINES --> DIGEST["weekly digest"]
```

The server names the person from the session and the screen from one table, so the browser sends no identity. Tests
enforce both rules:

- Every new signed-in full-page GET route goes in the screen table or the non-screen list.
- Every button and saving control carries a `data-track` name from the Go allowlist.

See [Activity logs](docs/concepts/access.md#activity-logs) for what is recorded and
[the routes reference](docs/reference/routes.md#signed-in-engagement-beacon) for the beacon.

### Versus privacy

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

### Phone-first layout and density

```mermaid
flowchart LR
  LADDER["Viewport ladder<br/>360 × 800 floor · 412 × 915 reference<br/>448 × 997 check · 640px+ widen"]
  SHELL["layout.html shell<br/>h-12 sm:h-14 header<br/>10px phone gutters"]
  PRIMS["input.css primitives<br/>ui-card-pad · ui-row-list<br/>ui-chip--compact · ui-identity-wrap<br/>44px hit areas"]
  ROWS["Core screens and board<br/>two-line pick cells<br/>rows <= 64px (<= 80px wrapped)<br/>first item <= 120px"]
  GUARDS["TS template and CSS guards"]
  AUDIT["mise run phone-audit<br/>headless Chrome across themes"]
  LADDER --> SHELL --> PRIMS --> ROWS
  GUARDS -.->|"pins shell and primitives"| SHELL
  GUARDS -.-> PRIMS
  AUDIT -.->|"measures overflow, rows, first item, touch floor"| ROWS
```

Every declared text/background pair in `web/tailwind/pairs.css` clears WCAG AA (4.5:1) across all five themes in
`scripts/css-contracts.test.ts` (run via `mise run tooling-test`), and `mise run phone-audit` gates all five themes with
zero contrast allowances. Action controls follow three token-driven tiers (`primary`, `secondary`, `quiet`, with
`danger` excluded as semantic) and at most one visible `.ui-btn--primary` per screen, enforced by `extra-primary` in
`mise run phone-audit` and a template guard in `scripts/template-contracts.test.ts` against unmarked `bg-accent`
actions. Headings use three type-only roles in `web/tailwind/components/primitives.css` (`.ui-page-title`,
`.ui-section-label`, `.ui-card-title`), keeping type in the role and color at the call site. On phones the fixed pick
dock is a two-state bar (full after a pick change, slim once the tray opens, the grabber toggles, or eight quiet seconds
pass) whose `--dock-reserve` follows the measured `.ui-pick-dock` root height. See
[Phone-first UI](docs/concepts/phone-ui.md).
