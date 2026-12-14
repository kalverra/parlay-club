---
slug: slip-quadrant-visuals
status: implementing
created: "2026-12-14"
summary: Replace the order-dependent pick-tray hit-chance line chart with a Hit chance vs. Price tag quadrant and leg-count compounding strip, and render the same pre-game visuals on the open and pre-kickoff locked slip screens.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-14T20:40:40Z"
area: slips
complexity: medium
risk: low
---

# Slip quadrant visuals and finalize screen breakdown

## Context

Today, the pick tray renders a line-and-area chart ("hit chance waterfall") that steps down from 100% across legs in
pick order. A line graph implies a time series, yet pre-game leg order is arbitrary: on a balanced 3-leg slip of ~50%
coin flips, the first leg always appears as a 50-point cliff (`100% -> 49%`) and gets circled as the steepest drop while
identical later legs look tiny against the bottom axis. Every parlay collapses into the same steep-left, flat-right
curve, X-axis labels truncate on phones, and the chart does not show whether a leg is well priced or how leg count
compounds risk.

Meanwhile, the finalize slip screen (an open or pre-kickoff locked slip where the group reviews, votes on, and locks or
exports the full ticket) shows none of the pre-game probability visuals—only text odds in the header and per-leg
pills—leaving members without a visual check right before locking or placing the bet.

```mermaid
flowchart LR
  Analyzer["Analyzer review<br/>Hit chance · Price tag · Payout · Lints"]
  Analyzer --> Tray["Pick tray<br/>Order-dependent line chart + leg bars"]
  Analyzer --> Slip["Finalize slip screen<br/>Text odds + pills only (no visuals)"]
```

## Goals and non-goals

**Why now:** Every metric needed for a clearer, order-independent visual—each leg's **Hit chance**, **Price tag** score,
payout share, **Fair reference** vs. book-implied combined chance, and **Construction linter** findings—already exists
in the analyzer. Fixing the visual now makes both the pick tray and the finalize screen teach smarter parlay
construction before kickoff without changing any grading rules or spending API credits.

**Goals:**

- Replace the pick-tray line waterfall with a server-rendered inline-SVG **Hit chance × Price tag quadrant**:
  - X-axis plots each leg's **Hit chance** (long shot to safe); Y-axis plots each leg's **Price tag** quality (`Rip Off`
    to `Good Price`), so all four corners are meaningful (`Live long shot`, `Solid anchor`, `Trap leg`, `Chalk tax`).
  - Dot size encodes each leg's **payout share** of the ticket multiplier, and legs with Red **Construction linter**
    findings get a clear visual ring.
  - Dots use compact numbered markers (`1`, `2`, `3`, ...) paired with matching numbered badges on the leg rows below to
    save vertical space on phones and avoid truncated chart labels.
- Pair the quadrant with a compact **leg-count compounding strip** (for example `1: 50% · 2: 25% · [3: 12%] · 4: 6%` at
  the slip's average leg **Hit chance**) alongside combined **Hit chance** (`12%`), combined odds, **Fair reference**
  vs. book-implied comparison, and one concise, friendly takeaway line (highlighting chalk tax, a single dominant long
  shot, leg-count bloat, or a balanced ticket—never blocking picks or lecturing).
- Render the same shared quadrant card right below the slip header on the finalize slip screen for both `OPEN` and
  pre-kickoff `LOCKED` slips, and show the per-leg **Hit chance** and **payout share** mini-bars on pre-game legs there
  too.
- Preserve the existing handoff to the live hit-chance hero once games kick off, and keep the pick dock gauge, swap
  preview, and board cell meters working unchanged.

**Non-goals:**

- Changing how **Hit chance**, **Price tag**, **Parlay grade**, payout share, or **Construction linter** rules are
  calculated.
- Adding client-side charting libraries, extra paid odds fetches, or any pick-blocking rules.
- Changing the live-game hit-chance line chart (where time on the X-axis is real) or settled/graded slip views.

## Decision

Replace the pick-tray line waterfall with a shared, server-rendered **Hit chance × Price tag quadrant** and
**leg-count compounding strip**, and display that card alongside per-leg **Hit chance** and **payout share** bars on
both the pick tray and pre-kickoff finalize slip screens.

### Before

```mermaid
flowchart TD
  Review["Analyzer review"] --> TrayChart["Pick tray<br/>Order-dependent line waterfall (REMOVE)"]
  Review --> TrayBars["Pick tray<br/>Per-leg Hit & Payout bars"]
  Review --> SlipScreen["Open & pre-kickoff locked slip<br/>Text odds + pills only"]
```

### After

```mermaid
flowchart TD
  SharedCard["Shared Slip Quadrant Card (NEW)<br/>Hit × Price SVG + payout dots + leg-count strip"]
  Review["Analyzer review (unchanged)"] --> SharedCard
  SharedCard --> Tray["Pick tray<br/>Quadrant card + numbered leg rows + Hit/Payout bars"]
  SharedCard --> SlipScreen["Open & pre-kickoff locked slip (NEW)<br/>Quadrant card + numbered leg rows + Hit/Payout bars"]
  Review --> Live["Live slip<br/>Time-series live hit-chance chart (unchanged)"]
```

- *Versus keeping the order-dependent line waterfall:* A line chart penalizes whichever leg appears first and hides
  later legs near the bottom axis; the quadrant is order-independent and uses both axes plus dot size to expose
  overpriced legs, chalk tax, and long shots at a glance.
- *Versus plotting Hit chance vs. Payout share on the two axes:* Payout share is mathematically inverse to
  **Hit chance**, so every leg collapses onto a single diagonal curve; using **Price tag** score on the Y-axis and
  payout share as dot size makes all four quadrants real and actionable.
- *Versus adding a separate full Leg-Count × Leg-Chance matrix:* A full matrix plus quadrant would push leg rows off a
  phone screen; a one-line compounding strip at the slip's actual average leg chance conveys the same leg-count cliff in
  a fraction of the height.
- **Complexity (`medium`):** Coordinates new analyzer breakdown and takeaway logic, deterministic pure-Go SVG quadrant
  geometry with collision-safe numbered dots, and consistent partial rendering across both the pick tray and pre-kickoff
  slip screens without disturbing live-mode transitions.
- **Risk (`low`):** Purely presentational over existing analyzer outputs with no database, refresh, or grading-rule
  changes, and both the geometry math and rendered markup are verified directly by Go unit and HTTP handler tests.
