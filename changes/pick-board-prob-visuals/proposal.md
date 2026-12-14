---
slug: pick-board-prob-visuals
status: implementing
created: "2026-12-14"
summary: Add pre-game hit chance visualizations to the pick board—a tray chance waterfall with add/swap preview, per-leg chance-vs-payout bars, a dock probability gauge, and subtle board cell meters—powered by existing analyzer outputs.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-14T17:25:41Z"
area: board-and-research
complexity: medium
risk: low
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
