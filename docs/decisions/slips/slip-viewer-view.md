---
id: adr-slip-viewer-view
title: One slip, as this viewer may see it
type: decision
summary: Give the slips module one deep read that returns a slip as one viewer may see it, and make screens use that instead of raw legs.
area: slips
touched:
    - ARCHITECTURE.md
    - internal/research
    - internal/slips
    - internal/web
related:
    - architecture
    - slips
closed: "2026-12-29"
---

# One slip, as this viewer may see it

## Context

Every screen that shows a slip works out for itself what the viewer may see. It loads members, legs, and games, narrows
the games to the slip, checks the Versus reveal, drops opponents' picks, and finds the next step. Six places in the web
layer apply the reveal filter by hand, and about ten assemble some part of this view.

The rules are right and well tested. The calls to them go wrong. Two such bugs were patched on 2026-12-24:

- The player page compared new picks against every member's legs, so a combo warning could name an opponent's hidden
  Versus pick.
- The add sheet checked one game instead of the slip's games, so it offered a Versus slip that had already closed.

A third is still open. The edit form for a leg loads by ID and never checks who is asking, so any group member can open
an opponent's hidden Versus pick before the reveal. A test on 2026-12-24 confirmed it.

Each new screen is another chance to forget a step, and the worst case shows a rival's pick before kickoff.

## Goals and non-goals

**Why now:** One forgotten filter leaked hidden picks. The patch fixed that screen and does nothing for the next one.

**Goals:**

- One read answers what a viewer may see of a slip at a given time: games in scope, visible legs, own legs, reveal
  state, and next step.
- Before the reveal, callers get counts and readiness for opponents, never their legs.
- Every signed-in screen that shows or compares slip legs uses it, and so does every route that loads one leg by ID.
- One table of slip mode, reveal state, viewer, and scope tests the rules without HTTP.
- No page issues more queries than it does today. Loading one leg by ID on an open Versus slip adds one, to find the
  reveal time.

**Non-goals:**

- Changing reveal rules, next-step rules, or anything a person sees.
- Changing how slips are written or graded.
- Changing what the public share page shows. It reads the same view as a signed-out viewer.
- Where live Hit chance gets its fair reference; that is its own change.

## Decision

Give the slips module one deep read that returns a slip as one viewer may see it, and make screens use that instead of
raw legs.

**Before:**

```mermaid
flowchart LR
  S1["slip page"] --> R["reveal, scope, next step rules"]
  S2["pick board"] --> R
  S3["player page"] --> R
  S4["Live, Research, home"] --> R
  S1 --> DB[("raw slip legs")]
  S2 --> DB
  S3 --> DB
  S4 --> DB
```

**After:**

```mermaid
flowchart LR
  S1["slip page"] --> V["NEW: slip for a viewer"]
  S2["pick board"] --> V
  S3["player page"] --> V
  S4["Live, Research, home"] --> V
  V --> R["reveal, scope, next step rules"]
  V --> DB[("raw slip legs")]
```

It lives with the slip rules because that module already owns them. The slip review and live progress ADR rejected a new
package between the web layer and the domain, and this adds none.

Adding a privacy test per route was the obvious alternative. It only covers routes someone remembers to test, which is
how this leak got through. Loading everything up front was also rejected, because the pick board skips work on purpose
to keep taps fast.

Complexity is high because the change must hold privacy, scope, and timing rules in mind across many screens with
different needs. Risk is high because a mistake exposes hidden picks, and existing privacy tests do not cover every
route.

This amends `architecture` to add the invariant that hidden Versus picks never leave the slips module before the reveal.

## Overview

Screens now ask `internal/slips` what one viewer may see of a slip, instead of reading raw legs and applying the rules
themselves. This also closes a live leak: any group member could open an opponent's hidden Versus pick through the leg
edit form.

### Before

```mermaid
flowchart LR
  H["web loaders and research"] -->|"raw members, legs, games"| DB[("SQLite")]
  H -->|"each applies the rules by hand"| R["slip rules"]
  L["leg routes"] -->|"group check only"| DB
```

### After

```mermaid
flowchart LR
  H["web loaders"] --> V["LoadPicks / LoadView / LoadViews"]
  V --> R["reveal, scope, next step"]
  V --> DB[("SQLite")]
  H -->|"viewer-scoped picks"| RS["research"]
  L["leg routes and research leg override"] --> C["group check and LegVisible"]
  C --> R
  C --> DB
```

## Consequences

- Easier: a new screen gets reveal, scope, member state, and next step from one load. Opponents' legs arrive only as
  counts and entry validity until the reveal.
- Easier: the rules are tested as one table in `internal/slips`, without HTTP.
- Harder: a raw leg read in `internal/web` or `internal/research` fails a test unless it is added to an allowlist with a
  reason.
- Harder: a new GET route with a new kind of path placeholder fails the route walk until the test learns to fill it.
- Revisit: the boundary is held by tests, not types. Handlers still hold the full store.

## Alternatives considered

- **A privacy test per route.** It covers only the routes someone remembers, which is how the leak got through.
- **A new package between the web layer and the domain.** An earlier ADR rejected this, and `internal/slips` already
  owns the rules.
- **A narrower store type in `internal/web`.** It is stronger than a call guard, but it changes every handler's
  dependencies for the same result.
- **One load that reads everything.** The pick board skips work to keep taps fast, so callers choose when week games are
  read.
- **A distinct "forbidden" reply for a hidden leg.** It would confirm the leg exists, so it answers 404.

## Implementation notes

Where the plan was wrong:

- The design treated the leg routes as the only reads of a leg by ID. The research player page also takes a `leg_id`
  override. It now shares one group and reveal check with the leg routes.
- The design's call guard allowlist included recent graded slips. No raw read remained there, so the entry was never
  needed.
- The first route walk did not set every query value the handlers read, so some leak checks ran without reaching the
  code they were meant to test. A new query parameter that selects a slip, leg, game, or player must be added to the
  walk.

Limits:

- The route walk requests only GET routes registered with a literal pattern, and looks only for the hidden pick's
  selection, player, player ID, and line. The leg write routes have their own test. Nothing walks other non-GET routes.
- The call guard matches method names in `internal/web` and `internal/research` only. A new store method that returns
  legs under another name gets past it until it is added to the guard.
- The design asked for a before and after `mise run bench` comparison of the pick and home screens. None is recorded.
  Query counts for the viewer loads are pinned by tests; speed is not measured.
- `LoadViews` batches legs and games but still reads members once per slip.
- Refreshing props from the player page reads the week's games twice.

## Follow-ups

- Add a batch slip-member query to the store and use it in `LoadViews` and the Record Book member counts, so live, home,
  group overview, and the add sheet stop issuing one member query per slip.
- Run `mise run bench` on the pick and home benchmarks before and after this change, and fix any slowdown in pick row
  refresh or home.
