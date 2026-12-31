# Close-out

## Overview

Every leg a person can see now has a way in: one reader in `internal/slips` answers where a leg can go, both the bet
research page and the add chooser render that ordered answer, and the viewer's own private draft is the fallback in any
group, solo or shared.

### Before

```mermaid
flowchart LR
  ROW["Slip-scoped row"] -->|"can take it"| ADD["Add to slip"]
  ROW -->|"outside rules"| OFF["Disabled button or nothing"]
  BET["Bet research page"] --> LOOK["Open club slips in StepPick"]
  LOOK -->|"found"| ADD
  LOOK -->|"draft, full, out of slate"| NONE["No control, no reason"]
  SHEET["Add chooser"] -->|"solo group"| DRAFT["Start a draft"]
  SHEET -->|"shared group, nothing open"| NEW["Reason and New slip link"]
  DRAFT --> SOLO["Draft routes gated to solo groups"]
```

### After

```mermaid
flowchart LR
  LEG["Any visible leg,<br/>game not kicked off"] --> RULE["slips.LoadAddTargets<br/>ordered targets or a reason"]
  RULE -->|"requested slip, other open slips"| ADD["Add to slip"]
  RULE -->|"no slip can take it"| DRAFT["Viewer's own draft, any group<br/>created lazily on add"]
  RULE -->|"kicked off, or draft full"| WHY["One plain reason line"]
  DRAFT --> PRIVATE["Private until saved:<br/>hidden from group reads"]
  DEAD["Outside-rules cell,<br/>blocked Signals or search row"] --> SHEET["Add chooser with the leg's fields"]
  SHEET --> RULE
  BET["Bet research page"] --> RULE
```

## Consequences

- **Easier:** keeping a pick no longer depends on which screen it is on or whether a club slip is open. The research
  page, chooser, week hub, and dead-end row states all end in the same ordered targets.
- **Easier:** one reader owns eligibility, ordering, and reason codes, so a new slip kind or rule only has to be taught
  once instead of drifting between the research page and the chooser.
- **Easier:** shared groups can reach a draft from research or the week hub, and draft privacy is pinned across group
  lists, reminders, Live, the Record Book, and share links.
- **Harder:** the reader's per-leg Versus check depends on the caller passing the candidate leg's Hit chance. A new
  surface that calls `LoadAddTargets` with only the game can still offer a per-leg Versus slip that rejects the leg.
- **Harder:** `docs/reference/routes.md` sits at 959 of its 960-line budget, so the next route edit there must trim
  prose or raise the cap.
- **Revisit:** whether `AddTargetsRequest.Leg` should become required instead of optional once every caller passes it.

## Alternatives considered

- **Fix only the bet research page.** Rejected: chooser rows, Signals, and search would keep their dead ends, and the
  rule would still depend on which screen a person was on.
- **Keep drafts solo-only and offer `+ New slip` in shared groups.** Rejected: it asks someone to name and scope a slip
  when they only wanted to keep the leg in front of them.
- **Always start a fresh draft, never the current slip.** Rejected: the draft is the fallback. A requested slip and
  other eligible open slips still come first.
- **Hide legs that cannot be added.** Rejected: it hides research and prices to avoid writing one plain sentence.
- **New add routes or tables.** Rejected: `POST /slips/{id}/legs` and `POST /slips/draft/legs` already re-check every
  rule; the change needed no new storage or route.
- **A second control inside a pick cell.** Rejected: it breaks the one-control-per-cell phone budget. The chooser trigger
  replaces the inert cell instead, and full-slip `Swap` stays untouched.
- **Copying eligibility into each handler.** Rejected: that is the drift this change removes.
- **Creating the draft while rendering research.** Rejected: a page view would leave a slip behind. The reader only
  reads and drafts are created lazily on the add post.
- **Letting a draft take a leg for a started game.** Rejected: kickoff and lock rules still refuse, and the reason line
  explains why.
- **Pass only the game to the reader, as sketched.** Rejected during implementation: without the candidate leg's Hit
  chance the chooser could offer a per-leg Versus slip that its own bounds reject, so the request gained an optional
  `Leg` field.

## Implementation notes

- **Shared week header:** the design only opened the week hub's draft entry and card to shared groups, not its create-slip
  path. Shared groups keep `+ New slip` / `+ Start a slip` beside `+ Build a slip`; the actions container shrinks
  (`min-w-0`) and the profit boost shortcut stays solo-only so the header fits one phone row without sideways scroll at
  360px.
- **Optional candidate leg:** `AddTargetsRequest.Leg` (`HitPct`, `HasHitPct`) lets the reader skip per-leg Versus slips
  that reject the leg. Bet research rows use `addTargetsLegForRow`; fresh chooser requests resolve cached odds through
  `addTargetsLegForQuery`. Callers that omit `Leg` keep the older behavior, which is why the field is a follow-up risk.
- **Error path:** a failed `LoadAddTargets` read answers 500 with no add block on both bet research and the chooser,
  rather than rendering a misleading reason sentence.
- **Inert cells:** an outside-rules pick cell with no chooser URL renders as a plain non-interactive element that keeps
  its badge and `data-outside-rules` marker; it no longer issues an HTMX GET against the current page.
- **Unchanged limits:** the 20-leg draft cap, kickoff and lock refusals, Versus rules, full-slip `Swap`, and the one
  plain reason line for a full draft all stay.

## Follow-ups

- Trim `docs/reference/routes.md` or raise its 960-line budget before the next edit to that reference.
- Decide whether `AddTargetsRequest.Leg` should be required or whether every call site should be tested to pass it, so a
  future surface cannot offer a per-leg Versus slip that rejects the candidate leg.
- Revisit the shared-group week header if another action is added; the 360px row is full with the title, `+ Build a
  slip`, and `+ New slip`.
