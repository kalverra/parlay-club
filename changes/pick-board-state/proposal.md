---
slug: pick-board-state
status: implementing
created: "2026-12-24"
area: board-and-research
complexity: medium
risk: medium
---

# Keep pick board filters in one place

## Context

The pick board remembers search, group, bet type, team, kickoff window, sort, open game, and "eligible only". That state
travels through page links, form fields, and eleven separate lists that tell HTMX what to send. The lists come in four
versions.

Adding a filter means updating all of them. "Eligible only" shows the cost: it is not part of the board's query, so it
gets patched onto finished links. It already needed one fix for getting lost across tabs, groups, teams, and sorts.

Reading the code shows four resets that remain:

- Adding, swapping, or removing a leg in the grade view drops "eligible only".
- Adding a highlight drops the team filter and the grouping.
- The swap sheet drops the team filter.
- A search drops the team filter from the page address, so a reload loses it.

None has been confirmed in a browser yet.

## Goals and non-goals

**Why now:** The pick board is where people spend their taps, and a filter that resets mid-pick makes them start over.

**Goals:**

- Confirm the four resets with failing tests first.
- Every filter survives adding, swapping, and removing a leg, unless a reset is intended.
- Intended resets, such as Back clearing the open game, are named and tested.
- Adding a filter means changing one place.
- A round-trip test covers every filter.

**Non-goals:**

- New filters or a new board layout.
- Changing existing links; saved and shared URLs keep working.
- Remembering filters between visits.
- Research filters, which are a separate explorer.

## Decision

Give pick board state one owner that reads it from a request, writes it into links, and renders it into forms.

**Before:**

```mermaid
flowchart LR
  F["filters"] --> L["link builders"]
  F --> H["hidden fields"]
  F --> I["11 include lists"]
  E["eligible only"] -.->|"patched on"| L
```

**After:**

```mermaid
flowchart LR
  F["filters, with eligible only"] --> S["NEW: pick board state"]
  S --> L["links"]
  S --> H["one set of form fields"]
  S --> R["named resets"]
```

Patching the missing fields was the obvious alternative. It fixes today's gaps and leaves every list to maintain.
Keeping state in the browser was rejected because links would stop working on their own.

Complexity is medium because some differences between the lists are deliberate and must be kept. Risk is medium because
server tests can check links and forms, but not every HTMX swap.
