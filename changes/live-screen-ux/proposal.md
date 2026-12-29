---
slug: live-screen-ux
status: implementing
created: "2026-12-29"
summary: Make live slips collapsible with busted slips auto-collapsed, display player jersey numbers from cached ESPN rosters, and add a per-leg live research toggle on the Live screen.
accepted_by:
    - adam
accepted_at: "2026-12-29T16:07:03Z"
area: slips
complexity: medium
risk: medium
---

# Collapsible live slips, jersey numbers, and live leg research

## Context

On a busy NFL Sunday, a player often has three to six active slips across solo and group clubs on `/live`. Today, every
slip renders fully expanded from top to bottom. Once one leg busts early in the 1 PM window, that dead slip still takes
up two phone screens of vertical space and forces constant scrolling to reach the slips that are still alive.

Watching games on TV alongside `/live` has two more friction points. First, live player legs show a name and portrait
but no jersey number, so when you look up at the broadcast to spot your receiver or running back in the huddle, you have
to guess or look up their number. Second, when a player starts slow in the first quarter, there is no quick way on
`/live` to pull up their Last-5 game log and matchup context—the existing bet research page rejects games once kickoff
passes.

## Goals and non-goals

**Why now:** `/live` already streams real-time updates over one SSE connection, ESPN's roster endpoint already returns
every player's jersey number (it is simply not parsed yet), and the pick board already uses a lazy-loaded inline
Research disclosure pattern.

**Goals:**

- Make every slip on `/live` collapsible, with a compact header showing mode, group, slip name, live status (`Live X%`,
  `BUSTED`, `CASHED`), and leg progress tally when collapsed.
- Auto-collapse busted (and settled) slips while keeping alive in-progress slips expanded, and preserve a viewer's
  manual expand/collapse choices across live SSE/HTMX refreshes.
- Sort `/live` so alive in-progress slips appear first, upcoming slips next, and busted/settled slips at the bottom,
  alongside a compact top summary/filter strip (`N alive · M busted` with an `Alive only` toggle).
- Parse and store player jersey numbers from ESPN roster syncs (zero extra API calls) and display `#NN` under player
  portraits/names on live slips (and reuse them on slip hubs and player research where portraits appear).
- Add a per-leg `"Research ▾"` inline toggle on `/live` (and the single-slip live view) that lazy-loads a live-safe
  player/matchup research preview against that leg's saved line even after kickoff.
- Dim settled `WON` legs slightly inside an active live slip so pending legs stand out at a glance.

**Non-goals:**

- Fetching play-by-play snap counts or live in-game route/target heatmaps during games.
- Changing how SSE deadlines, live ticks, or auto-grading work.
- Modifying Versus pre-reveal privacy rules (pre-reveal Versus slips remain redacted on `/live`).

## Decision

### Before

```mermaid
flowchart TD
  LIVE["/live page"] --> ALL["All slips expanded in full<br/>(busted slips block alive slips)"]
  ALL --> LEG["Live leg row<br/>(portrait + name, no jersey #, no research)"]
  ROSTER["ESPN roster sync<br/>(ignores jersey field)"] -.-> LEG
```

### After

```mermaid
flowchart TD
  LIVE["/live page<br/>(summary strip + Alive filter + sort)"]
  ALIVE["Alive slips (expanded)<br/>(WON legs dimmed)"]
  LIVE --> ALIVE
  LIVE --> BUST["Busted / settled slips<br/>(auto-collapsed with summary header)"]
  ALIVE --> LEG["Live leg row<br/>(portrait + #NN jersey + Research ▾ toggle)"]
  ROSTER["ESPN roster sync<br/>(stores jersey #)"] --> LEG
  LEG -->|"lazy HTMX"| PREV["Live-safe leg research preview<br/>(L5 chart + matchup vs saved line)"]
```

We will upgrade `/live` in place using native collapsible disclosures backed by client-side state preservation across
HTMX swaps, add a `jersey` column populated by the existing ESPN roster sync, and add a live-safe leg research preview
endpoint that reads cached player logs and matchup signals without failing on kicked-off games.

A separate "Busted slips" archive tab was rejected because players still glance at busted slips to check individual leg
outcomes or Record Book progress; auto-collapsing them at the bottom with a one-tap summary header keeps them accessible
without cluttering the active sweat. Reusing the existing bet research route without a live-safe path was rejected
because pre-kickoff odds rows are intentionally closed at kickoff, whereas live legs already store their locked market
and line.

`complexity` is `medium` because the work coordinates a small schema/ingest addition for jersey numbers, live-page
sorting and state-preserving collapse behavior across SSE swaps, and a live-safe research preview guarded by Versus
visibility rules. `risk` is `medium` because `/live` is updated continuously via HTMX/SSE and any mistake in Versus
visibility checks or DOM state preservation during swaps could disrupt live tracking or leak hidden legs.
