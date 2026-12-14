---
id: adr-pick-board-prob-visuals
title: Pre-game hit chance visuals on the pick board
type: decision
summary: Add pre-game hit chance visualizations to the pick board—a tray chance waterfall with add/swap preview, per-leg chance-vs-payout bars, a dock probability gauge, and subtle board cell meters—powered by existing analyzer outputs.
area: board-and-research
touched:
    - internal/analyzer
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
closed: "2026-12-14"
---

# Pre-game hit chance visuals on the pick board

## Context

While building a parlay on the pick board, members only see a single text line in the sticky dock
(`Vegas Implied 14% · 6.8x`) and per-leg pills inside the pick tray. Nothing visually explains how a ticket's combined
**Hit chance** shrinks as legs stack up, which single leg is responsible for most of the risk, or how sportsbook hold
and **Construction linter** findings shape the ticket before kickoff.

```mermaid
flowchart LR
  Analyzer["Analyzer review<br/>Hit chance · Payout · Vig · Lints"] --> Text["Text pills & dock line"]
  Text --> Gap["Hard to see which leg tanks<br/>the ticket or why chance is low"]
```

On a phone screen, friends routinely add a heavy favorite (`-450`) that barely moves the payout or a long-shot touchdown
prop that cuts the ticket's chance by three-quarters without realizing the shift until after the slip locks. The live
page already gives members an intuitive visual language for hit chance; the pre-game pick flow should share that
clarity.

## Goals and non-goals

**Why now:** The analyzer already computes every number needed—each leg's **Hit chance**, de-vigged **Fair reference**,
payout share, ticket hold, and Red/Yellow/Green **Construction linter** findings—so pre-game visuals require no new data
sources or grading logic.

**Goals:**

- Render a compact inline-SVG **Hit chance waterfall** in the pick tray showing the parlay's combined hit chance
  stepping down leg by leg (`100% → 52% → 27% → 14% → 5%`) so the steepest drop-off is obvious at a glance.
- Show a dashed preview step on the waterfall (or in the add/swap sheet) so members see how a candidate leg moves the
  ticket's hit chance before adding it.
- Display side-by-side **Hit chance** vs. **payout share** mini-bars on each leg in the tray so heavy chalk ("barely
  pays, can still bust you") and long shots ("carries the ticket") read visually.
- Upgrade the sticky pick dock with a thin probability bar (tinted with the existing four-band hit-chance palette) and
  compact driver indicators when high hold, Red conflicts, or Green stacks are present.
- Add a concise "what's moving your chance" summary beneath the waterfall comparing fair chance against book-implied
  chance, calling out the steepest leg drop, and linking same-game conflict/stack cues to their legs.
- Add a subtle bottom-edge hit-chance bar to pick-board option cells so members can scan risk gradients across a slate
  at phone width without converting American odds mentally.
- Keep all visuals phone-first, server-rendered inline SVG/CSS, deterministic, and strictly advisory (never blocking a
  pick).

**Non-goals:**

- Changing how **Hit chance**, **Price tag**, **Parlay grade**, or **Construction linter** rules are calculated.
- Adding extra paid odds fetches or client-side charting libraries.
- Blocking picks or introducing +EV/betting-strategy lectures.
- Altering the live-game hit chance chart or live probability engine (covered in separate proposals).

## Decision

Reuse the existing analyzer review outputs to render lightweight, server-built SVG and CSS hit-chance visuals across the
pick dock, pick tray, add/swap preview, and board option cells.

### Before

```mermaid
flowchart TD
  Review["Analyzer review"] --> Dock["Sticky dock<br/>plain text implied % + odds"]
  Review --> Tray["Pick tray<br/>leg pills + text Parlay grade"]
  Review --> Board["Pick board cells<br/>odds text only"]
```

### After

```mermaid
flowchart TD
  Review["Analyzer review (unchanged)"] --> Dock["Sticky dock<br/>chance gauge bar + factor dots (NEW)"]
  Review --> Tray["Pick tray<br/>SVG chance waterfall + chance-vs-payout bars + driver bridge (NEW)"]
  Review --> Preview["Add/swap preview<br/>dashed next-step drop (NEW)"]
  Review --> Board["Pick board cells<br/>subtle bottom hit-chance meter (NEW)"]
```

Building these visuals directly on top of the existing review model keeps pre-game and live probability cues visually
unified, avoids client-side hydration overhead on HTMX tray swaps, and keeps the pick board fast at phone width.

- *Versus adding more prose explanations to the tray:* Long text cards get skipped on mobile; a step-down waterfall and
  chance-vs-payout bars communicate the same math in two seconds.
- *Versus shipping an interactive JavaScript chart library for the pick board:* Inline SVG and CSS meters match the live
  chart's lightweight approach, theme cleanly, and update seamlessly with existing HTMX partial swaps.
- **Complexity (`medium`):** Coordinates pure-Go waterfall geometry, candidate-pick preview math, and cohesive
  phone-first visual components across the dock, tray, swap sheet, and board cells.
- **Risk (`low`):** Purely additive presentation over existing analyzer outputs with no schema, grading, or refresh
  changes; Go unit and handler tests verify geometry and rendered markup directly, and any layout issue is isolated to
  templates.

## Overview

```mermaid
flowchart TD
  Review["Analyzer SlipReview (unchanged)"] --> Breakdown["Chance breakdown and swap preview"]
  Review --> ReviewView["Hit chance and payout share views"]
  Breakdown --> Dock["Sticky dock: 3px chance gauge bar and factor dots"]
  Breakdown --> Tray["Pick tray: 320x96 SVG waterfall and driver bridge"]
  Breakdown --> Swap["Swap sheet: before-to-after bar with dashed delta"]
  ReviewView --> TrayBars["Pick tray: per-leg Hit vs. Payout bars and lint badges"]
  ReviewView --> Cells["Pick board cells: 2px bottom hit-chance meter"]
```

## Consequences

- **Easier:** Members can see which leg drives a ticket's risk, compare hit chance against payout share per leg, and preview how a swap shifts combined hit chance before committing, all within existing HTMX partial swaps.
- **Easier:** Analyzer prose (`SteepestNote`, `VigNote`) and cumulative/preview math stay in the analyzer package, keeping templates free of hardcoded grading copy.
- **Harder:** Updating pick-board visuals requires keeping pure-Go SVG waterfall geometry, compiled CSS tokens, and the dock, tray, swap, and cell templates in sync.
- **Revisit:** Revisit compacting waterfall X-axis labels to `L1`..`Ln` or adding explicit unpriced-leg markers if multi-leg slips with mixed priced and unpriced legs become common.

## Alternatives considered

- **More prose cards in the pick tray:** Rejected because dense text blocks get skipped on phone screens, whereas a step-down SVG waterfall and side-by-side Hit vs. Payout bars show the same risk math in seconds.
- **Client-side JavaScript charting library:** Rejected to avoid hydration overhead on HTMX partial swaps and to stay consistent with the live chart's server-rendered inline SVG and theme tokens.
- **New grading rules or extra odds fetches:** Rejected so pre-game visuals remain purely additive over existing analyzer outputs without spending extra API credits.

## Implementation notes

- **Shared dock builder:** Slip views already delegated dock and tray data through the shared dock builder, so no duplicate view-model wiring was needed.
- **Better-than-fair tickets:** The vig-drag warning dot fires only when book-implied chance trails fair chance past the drag threshold or `vig_stack` triggers, while the fair-vs-implied note still shows whenever probabilities diverge.
- **Improving swaps:** The swap preview anchors its solid bar at `min(Before, After)` so the dashed delta segment stays visible over the track for both drops and improvements.
- **Display thresholds:** Board cell bottom meters are omitted on unpriced options, per-leg Hit vs. Payout bars appear only on slips with at least two priced legs, and waterfall labels compact to `L1`..`Ln` above four legs.

## Follow-ups

None.
