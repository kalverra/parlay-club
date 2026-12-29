---
id: adr-live-chance-evaluator
title: One source for live Hit chance
type: decision
summary: Build one live evaluator from a week's games and odds, and have every surface ask it about its legs.
area: slips
touched:
    - internal/analyzer
    - internal/progress
    - internal/refresh
    - internal/web
related:
    - groups
    - odds-math
closed: "2026-12-29"
---

# One source for live Hit chance

## Context

Live Hit chance starts from the fair reference: the market's price with the book's cut removed. The code that works out
a live chance takes that reference as an optional input. Leave it out and it quietly uses the leg's own price instead.

That has gone wrong twice. The group overview left it out and was fixed. The Live page then shipped with the same gap,
and in a test one leg read 55% on Live and 50% on its slip page. The Live page was patched on 2026-12-24, but the next
caller can make the same mistake.

The group overview has a second problem. It treats a Versus slip as one parlay and multiplies every opponent's picks
together. In a test on 2026-12-24, two members with opposite 50% picks saw "Live 25%" on This week.

The code that records chart snapshots also keeps its own copy of the evaluation loop, so the chart and the number beside
it can drift apart.

## Goals and non-goals

**Why now:** The same omission shipped twice, and nothing fails when it happens.

**Goals:**

- The slip page, group overview, Live page, and chart snapshots all get live Hit chance from one evaluator.
- A caller cannot leave out the fair reference by accident.
- On This week, a Versus slip shows the viewer's own ticket, never every ticket multiplied together.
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

## Overview

### Before

```mermaid
flowchart LR
  SP["slip page"] -->|"map from review"| E["EvaluateSlipFromGames"]
  GO["group overview (all legs)"] -->|"map from resolver"| E
  LV["Live page"] -->|"must pass map"| E
  SN["snapshots (two load paths)"] -->|"map from resolver"| C["copied loop and index"]
```

### After

```mermaid
flowchart LR
  SP["slip page"] --> W["progress.Week"]
  GO["group overview (viewer ticket on Versus)"] --> W
  LV["Live page"] --> W
  SN["snapshots (one load path)"] --> W
  W --> F["lazy per-game fair reference"]
  W --> B["games and box scores"]
```

## Consequences

- **Easier:** Callers can no longer omit fair references by accident. `progress.Week` owns game indexing, box-score decoding, and lazy per-game fair-reference resolution.
- **Easier:** One parity test (`TestLiveChanceParityAcrossPagesAndSnapshots`) keeps the slip page, group overview, Live page, and recorded snapshots aligned before a score change, after a score change, and with nil odds.
- **Easier:** Snapshot recording shares one week-loading path (`loadSnapshotWeek`) and the same evaluation logic as the pages.
- **Easier:** On This week, Versus spotlight cards evaluate only the viewer's ticket instead of multiplying opponents' picks together.
- **Harder:** `progress` now imports `analyzer` to resolve fair references, adding a dependency edge between the two packages (without a cycle).
- **Harder:** `progress.Week` caches per-game fair references lazily and is not safe to share across goroutines; each request or refresh pass must construct its own.
- **Revisit:** Revisit per-request `Week` construction or caching if a single page ever evaluates most of a week repeatedly or if concurrent sharing becomes necessary.

## Alternatives considered

- **Make the fair-reference map required on `EvaluateSlipFromGames`:** Rejected because callers could still pass an empty map and quietly fall back to implied odds, and the snapshot recorder's duplicated evaluation loop would remain.
- **Keep snapshot recording out of scope:** The earlier slip review and live progress ADR left snapshots out. This change reopened it for the evaluation loop and box-score indexing only, so charts and the numbers beside them cannot drift apart. Snapshot timing, play notes, and stored snapshots stayed unchanged.
- **Keep upfront full-week odds indexing in `FairProbResolver`:** Rejected in favor of grouping odds by game once and computing benchmarks on first use, so slip pages only pay for the games they evaluate.

## Implementation notes

- All design phases shipped with no deviations.
- Before `analyzer.FairProbsFromReview` was deleted, it matched `progress.NewWeek` across all 24 legs in all 4 sandbox stages (`morning`, `early-loss`, `all-clear`, `sunday-complete`).
- Passing `nil` odds to `progress.NewWeek` is valid and means no fair reference is available this week; every leg then falls back to its own implied probability in one place.
- `BenchmarkWeekEvaluateSlipPage` measures ~4.85 ms/op (~8.0 MB/op) for 16 games (~10,496 odds rows) and 4 legs across 3 games.
- Because a `progress.Week` is mutated lazily as games are queried, it belongs to one request or refresh pass and must not be shared across goroutines.

## Follow-ups

- Rebase `slip-viewer-view` onto the `progress.Week`-based Live and group overview loaders if it lands after this change.
