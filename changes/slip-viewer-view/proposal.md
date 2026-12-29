---
slug: slip-viewer-view
status: implementing
created: "2026-12-24"
area: slips
amends:
    - architecture
complexity: high
risk: high
accepted_by: [adam]
accepted_at: "2026-12-29T01:38:08Z"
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
