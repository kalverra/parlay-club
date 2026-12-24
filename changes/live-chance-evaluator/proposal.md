---
slug: live-chance-evaluator
status: proposed
created: 2026-12-24
complexity: medium
risk: medium
area: slips
---

# One source for live Hit chance

## Context

Live Hit chance starts from the fair reference: the market's price with the book's cut removed. The code that works out
a live chance takes that reference as an optional input. Leave it out and it quietly uses the leg's own price instead.

That has gone wrong twice. The group overview left it out and was fixed. The Live page then shipped with the same gap,
and in a test one leg read 55% on Live and 50% on its slip page. The Live page was patched on 2026-12-24, but the next
caller can make the same mistake.

The code that records chart snapshots also keeps its own copy of the evaluation loop, so the chart and the number beside
it can drift apart.

## Goals and non-goals

**Why now:** The same omission shipped twice, and nothing fails when it happens.

**Goals:**

- The slip page, group overview, Live page, and chart snapshots all get live Hit chance from one evaluator.
- A caller cannot leave out the fair reference by accident.
- A leg with no fair reference still falls back to its own implied chance, decided in one place.
- One test checks that all four agree on the same leg.

**Non-goals:**

- Changing the probability model, or how the fair reference is chosen.
- Rewriting snapshots already stored.
- Changing when snapshots are taken.

## Decision

Build one live evaluator from a week's games and odds, and have every surface ask it about its legs.

**Before:**

```mermaid
flowchart LR
  SP["slip page"] -->|"brings fair reference"| E["evaluation"]
  GO["group overview"] -->|"brings fair reference"| E
  LV["Live page"] -->|"must remember to"| E
  SN["chart snapshots"] --> C["second copy of the loop"]
```

**After:**

```mermaid
flowchart LR
  SP["slip page"] --> W["NEW: week evaluator"]
  GO["group overview"] --> W
  LV["Live page"] --> W
  SN["chart snapshots"] --> W
  W --> F["fair reference, with implied fallback"]
```

Making the optional input required was the smaller alternative. Callers could still pass an empty value, and the second
loop would remain.

The slip review and live progress ADR left snapshot recording out of scope. This reopens that for the evaluation loop
only; sampling and play notes stay where they are.

Complexity is medium because it joins games, odds, and progress across several modules. Risk is medium because a mistake
shows wrong live numbers and records them in charts, though the math already has strong tests.
