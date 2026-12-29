---
id: adr-pick-board-state
title: Keep pick board filters in one place
type: decision
summary: Give pick board state one owner that reads it from a request, writes it into links, and renders it into forms.
area: board-and-research
touched:
    - internal/web
    - web/templates
related:
    - routes
    - slips
closed: "2026-12-29"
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

## Overview

### Before

```mermaid
flowchart LR
  REQ["request"] --> Q["board.Query"]
  REQ --> E["eligible bool"]
  Q --> B["4 URL builders"]
  E -.->|"patched onto URLs"| B
  Q --> T["16 hidden inputs, 11 include lists"]
```

### After

```mermaid
flowchart LR
  REQ["request"] --> S["pickState (pickFields table)"]
  S --> U["Results, Detail, Page, Swap URLs"]
  S --> F["#pick-state block (excludes q)"]
  F --> I["hx-include: #pick-state, #pick-q"]
  S --> N["With, OpenGame, Back, ForSlate"]
  N --> SL["board.BuildSlate (ForSlate only)"]
```

## Consequences

- Easier: Adding a pick board filter now means adding one row to `pickFields` instead of updating separate URL builders, hidden input sets, and `hx-include` lists.
- Easier: Named changes (`With`, `OpenGame`, `Back`, `ForSlate`) separate intentional clears from accidental drops, and "eligible only" now persists across Back navigation, opening another game, and leg mutations.
- Easier: Round-trip, slate-refresh, and template include tests catch missing fields or drifted forms on the server side.
- Harder: `q` has to stay outside `#pick-state` so `#pick-q` and `#pick-detail-q` never collide, and the swap sheet carries its own hidden `q` input alongside `pick-state-fields`.
- Revisit: If a slate refresh and a detail swap race under real traffic, existing `hx-sync` rules may not stop an older response from overwriting newer filter values in `#pick-state`.

## Alternatives considered

- Patching the missing fields into the existing hidden inputs and include lists was rejected because it fixes today's four resets while leaving four URL builders and eleven lists to drift again.
- Keeping filter state in the browser was rejected because shared links and page reloads must work on their own.

## Implementation notes

- Calling `ForSlate()` before building the slate view during a `board-updated` refresh stripped `tf` and `eligible` from `#pick-state` and slate links. `ForSlate()` is now scoped strictly to `board.BuildSlate`, while rendering and `Hx-Push-Url` (emitted via `PageURL` from the resolved state on `PickBodyView`) keep the full `pickState`.
- `HiddenFields()` skips `q`, so the swap sheet form renders a separate hidden `q` input alongside `pick-state-fields` to keep `q` when submitted standalone.
- Detail links and `pickResults` keep the requested `group` rather than writing the resolved default back into URLs, keeping `Hx-Push-Url` and links free of implicit parameters.
- All four original resets were reproduced with failing tests and fixed, and old URLs with any mix of parameters continue to work.

## Follow-ups

- Run the manual sandbox check at 375px phone width: filter a Versus game to eligible picks on one team, add, swap, and remove a leg, reload, and verify the mobile view where the slate is hidden.
- Add a browser test covering that same flow once the browser test suite lands.
