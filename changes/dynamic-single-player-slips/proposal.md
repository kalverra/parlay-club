---
slug: dynamic-single-player-slips
status: implementing
created: "2026-12-28"
depends_on:
    - pick-board-memory-and-speed
    - parlay-odds-and-payout-preview
area: slips
complexity: high
risk: high
---

# Dynamic draft-first slip building for Single-Player

## Context

Building a Single-Player parlay today forces a rigid setup form before you can look at a single line: you have to choose
a week, select exact games, commit to a fixed leg count (`1–5`), and name the slip first, only then reaching the pick
board. If you decide mid-build to add a fourth leg, switch to a game you did not check up front, or walk away after
browsing, you either bounce back into Manage slip to widen the settings or leave behind an empty open slip.

The same friction shows up in Research: tapping `+ Add` on a line when you have no open slip sends you to the create
form and drops the pick you were trying to add.

## Goals and non-goals

**Why now:** Solo play is where people experiment most—testing combinations, watching implied odds and payouts move, and
deciding how many legs they actually want once they see the board. Removing upfront slip configuration makes solo
picking feel as fast as a sportsbook bet slip while keeping Parlay Club's analyzer, grading, and Record Book intact.

**Goals:**

- Let a Single-Player member jump straight from their solo group or Research into picking lines with no upfront slip
  form, no pre-selected game filter, and no fixed leg count while experimenting.
- Persist the in-progress draft per person, group, and week on the server so work survives phone reloads and switching
  screens, while keeping drafts completely invisible to reminders, Live, Record Book, sharing, and auto-grading.
- Let the member turn a draft into a real slip (saved open or saved and locked) in one step from the pick tray,
  automatically setting the leg count and eligible games from the picks they chose, and allowing up to 20 legs on a
  Single-Player slip.
- Allow discarding or clearing a draft cleanly, and prune abandoned drafts from settled past weeks automatically.

**Non-goals:**

- Changing the upfront setup flow for multiplayer **Co-Op** or **Versus** slips, where friends still need shared rules,
  member rosters, and fixed per-member leg quotas before picking.
- Supporting multiple simultaneous drafts per person in the same week.
- Adding browser-only guest mode or unauthenticated slip building.

## Decision

Store an implicit `DRAFT` slip per solo user, group, and week in SQLite so the existing pick board, analyzer, Hit chance
staircase, live payout preview, and highlights work unchanged while experimenting, then commit the draft into a real
`OPEN` or `LOCKED` slip from the tray.

**Before:**

```mermaid
flowchart LR
  Week["Solo week page / Research + Add"] --> Form["Create slip form<br/>pick games, fixed 1-5 legs, name"]
  Form --> Hub["Empty slip hub"]
  Hub --> Board["Pick board (capped at N legs)"]
```

**After:**

```mermaid
flowchart LR
  Week["Solo week page / Research + Add"] --> Draft["Implicit DRAFT slip<br/>all upcoming games, no leg cap"]
  Draft --> Board["Pick board + live odds/payout + analyzer"]
  Board -->|"Make slip / Save & lock"| Real["Committed Single-Player slip<br/>legs + games inferred"]
  Board -->|"Clear draft"| Gone["Draft deleted"]
```

A browser-only scratchpad in local storage was the obvious alternative, but it would require duplicating pick-board
endpoints, analyzer review, highlights, and player-lines state outside the slip model, and drafts would vanish across
devices. Auto-creating a normal `OPEN` slip on the first tap was also rejected because abandoned browsing sessions would
pollute spotlight cards, sibling switchers, reminders, and activity logs. A dedicated `DRAFT` status reuses the entire
picking stack while keeping drafts strictly isolated until committed.

Complexity is high because adding a new slip status touches storage filters across every slip listing, requires a safe
foreign-key-preserving table migration to relax the leg-count limit, and coordinates commit/discard transitions with
reminders, export enrichment, and Research entry points. Risk is high because migrating the core slips table involves
cascading foreign keys and any missed `DRAFT` filter could leak uncommitted picks into reminders, Live, or the Record
Book.
