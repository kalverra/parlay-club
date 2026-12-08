---
id: adr-risk-tolerance-highlights
title: Risk-tolerance mode for Cleanest builds highlights
type: decision
summary: Add a Safe, Balanced, and Longshot risk-tolerance toggle to the Cleanest builds highlights strip so members can steer auto-suggestions toward higher Hit chance or higher payout without sacrificing Price tag quality or construction hygiene.
area: analyzer
touched:
    - internal/board
    - internal/eval
    - internal/web
    - web/templates
related:
    - analyzer
    - routes
    - slips
closed: "2026-12-08"
---

# Risk-tolerance mode for Cleanest builds highlights

## Context

Today the Cleanest builds strip (`Cleanest builds on the board`, `Cleanest builds in this game`, and
`Best fits for this slip`) ranks `Good Price` legs by Price tag score, then payout, and drops candidates that add a Red
construction linter finding while lifting Green stacks to the front.

Because Price tag intentionally ignores Hit chance, the strip cannot distinguish between a group that just wants a
realistic win this week and a group looking to swing for a bigger payout. Members who want a steadier, higher-chance
slip have to scan the board by hand to find legs that hit often without falling into heavy-chalk traps.

```mermaid
flowchart LR
  Board["Cached Board Signals"] --> Filter["Good Price + No Red Conflicts"]
  Filter --> Rank["Single Ranking: Value Score -> Payout"]
  Rank --> Strip["Highlights Strip (one shape for everyone)"]
```

## Goals and non-goals

**Why now:** Hit chance and Price tag are cleanly separated, so we can let members choose the Hit-chance shape they want
while keeping Price tag quality and the Construction linter as guardrails.

**Goals:**

- Add a three-way risk-tolerance toggle to the highlights strip—**Safe**, **Balanced** (default), and
  **Longshot**—usable at phone width without adding clutter.
- In **Safe** mode ("just want a win"), prioritize `Good Price` (falling back to `Fair Price` when needed) legs with
  higher Hit chance that still avoid heavy chalk tax, and cap combo suggestions at tighter 2-leg builds to limit failure
  points and vig stack.
- In **Balanced** mode, preserve today's default ranking across middle Hit-chance legs and 2–3 leg combos.
- In **Longshot** mode ("swing for it"), prioritize longer-payout `Good Price` legs and Green-stack fits while keeping
  Red conflicts out.
- Keep **Best fits for this slip** aligned with the chosen risk mode so single-leg additions respect both slip
  construction and the viewer's risk appetite.

**Non-goals:**

- Changing how Hit chance, Price tag, Parlay grade, or Construction linter rules are scored.
- Recommending heavy-chalk `Rip Off` legs just to inflate hit rate.
- Adding sportsbook line-shopping, best-book routing, or new external API calls.
- Persisting a per-user risk preference in SQLite (a lightweight request/URL or client-side selection is enough).

## Decision

### Before

```mermaid
flowchart LR
  Signals["Cached Board Signals"] --> Selector["Highlights Selector"]
  Slip["Open Slip Legs"] --> Selector
  Selector --> Out["Single-Mode Legs & 2–3 Leg Combos"]
```

### After

```mermaid
flowchart LR
  Signals["Cached Board Signals"] --> Selector["Highlights Selector"]
  Slip["Open Slip Legs"] --> Selector
  Mode["Risk Mode: Safe / Balanced / Longshot [new]"] --> Selector
  Selector --> Out["Mode-Shaped Legs & Combos (Good Price + Linter Guardrails)"]
```

Add a stateless **Safe / Balanced / Longshot** risk-tolerance mode to the highlights selector and strip UI that filters
and ranks candidates by Hit-chance band while keeping Price tag quality and Red-conflict removal enforced.

Filtering by Hit-chance band inside the existing highlights selector beats changing the Price tag formula because Price
tag stays pure market-price quality and heavy chalk still fails the guardrail. Keeping the mode stateless via query
parameter or HTMX swap beats adding a database column because risk appetite changes from week to week and slip to slip.

`complexity: low` fits because the change extends an existing pure selection function and one HTMX highlights strip with
clear Hit-chance band filters and no cross-package state transitions. `risk: low` fits because it reads cached SQLite
signals with no schema changes, leaves all grading rules untouched, and is covered by deterministic unit and latency
tests.

## Overview

```mermaid
flowchart LR
  Toggle["Strip Toggle / ?risk= (Safe, Balanced, Longshot)"] --> Handler["GET /slips/{id}/highlights"]
  Signals["Cached Board Signals"] --> Selector["board.SelectHighlights"]
  Slip["Open Slip Legs"] --> Selector
  Handler -->|"ParseRiskMode + optional game"| Selector
  Selector -->|"Hit.Prob bands + RipOff excluded + Safe 2-leg cap"| Strip["highlights-strip (outerHTML swap preserving ?risk=)"]
```

## Consequences

- **Easier:** Members can switch between Safe, Balanced, and Longshot builds on open slips and pick-board game detail without changing analyzer rules or database schema, and `board-updated` refreshes keep the active mode.
- **Harder:** Highlight selection now branches across three mode thresholds and fallback tiers, so future ranking or combo changes must be verified across all three modes and within the 100 ms full-slate fit latency budget.
- **Revisit:** Stateless `?risk=` selection if members later ask for a saved default risk mode across sessions or devices.

## Alternatives considered

- **Relaxing `chalk_tax` in the analyzer for Safe mode:** Rejected because heavy chalk is poor parlay value; keeping `PriceTagRipOff` excluded forces Safe mode to surface well-priced favorites rather than chalk traps.
- **Folding `Hit` probability into `Price tag` scoring:** Rejected so `Price tag` stays a pure measure of market-price quality while `board.SelectHighlights` handles risk-band filtering.
- **Storing risk mode per user or slip in SQLite:** Rejected because risk appetite changes week to week and slip to slip; a stateless query parameter avoids migrations and stale state.

## Implementation notes

- `design.md` referred to `Report.Chance.Prob`, but `analyzer.LegReport` exposes it as `Report.Hit.Prob`.
- Empty `#slip-highlights` responses depend on slip state: closed or full slips return an empty body, whereas unseeded boards or empty balanced results keep the `#slip-highlights` HTMX wrapper so `board-updated` continues firing.
- Single-game slates with no `Good Price` (or Safe `Fair Price` fallback) legs in the active hit-chance band fall back to a mode-specific empty message rather than admitting `PriceTagRipOff` chalk.

## Follow-ups

None.
