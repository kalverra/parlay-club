---
id: adr-slip-quadrant-visuals
title: Slip quadrant visuals and finalize screen breakdown
type: decision
summary: Replace the order-dependent pick-tray hit-chance line chart with a Hit chance vs. Price tag quadrant and leg-count compounding strip, and render the same pre-game visuals on the open and pre-kickoff locked slip screens.
area: slips
touched:
    - internal/analyzer
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - slips
closed: "2026-12-14"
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

## Overview

```mermaid
flowchart TD
  subgraph Before
    OldReview["Analyzer review"] --> OldTray["Pick tray<br/>order-dependent chance waterfall"]
    OldReview --> OldSlip["Open and locked slip<br/>text odds and pills only"]
  end
  subgraph After
    BD["BuildChanceBreakdown<br/>hit chance, price score,<br/>payout share, Red lint"]
    BD --> Card["slip-quadrant-card<br/>numbered dots, compounding,<br/>takeaway"]
    Card --> Tray["Pick tray<br/>card, numbered legs, bars"]
    Card --> Slip["OPEN and locked slip<br/>card, numbered legs, bars"]
    BD --> Dock["Pick dock gauge and swap<br/>(unchanged)"]
    Live["Live and GRADED slips<br/>live chart (unchanged)"]
  end
```

Every pre-game probability view now reads the same order-independent card, and the analyzer owns all of its copy.

## Consequences

- Easier: a leg's position in the pick order no longer changes its shape on the chart. All four corners of the quadrant
  mean something (`Live long shot`, `Solid anchor`, `Trap leg`, `Chalk tax`), so an overpriced favorite and a cheap long
  shot look different.
- Easier: the pick tray and the finalize screen render one shared partial, so the two surfaces cannot drift. Numbered
  dots pair with numbered leg badges and remove truncated X-axis labels on phones.
- Easier: changing takeaway or compounding copy is now an analyzer change with unit tests, not a template edit.
- Harder: the geometry is hand-rolled SVG. Bounds, midlines, and dot radii live as constants plus unit tests in
  `internal/web/review.go`, and the SVG markup in `slip-quadrant-card` must stay in step with them.
- Harder: badge numbers depend on each surface's display order. Any new slip view that renders legs must reuse
  `orderedAnalyzerLegsForSlip` and `attachSlipQuadrant`, or dots and badges disagree.
- Revisit: the quadrant plots only priced legs, so a leg with no price gets no badge and numbers can appear to skip down
  a mixed slip.
- Revisit: the `slips` decision area is at its size cap now that this change adds an ADR.

## Alternatives considered

- **Keep the line waterfall.** Rejected because the X-axis is pick order, which is arbitrary before kickoff. A balanced
  2-leg slip always drew the same steep-left cliff, later legs collapsed against the bottom axis, and labels truncate at
  phone width.
- **Plot Hit chance against payout share.** Rejected because payout share is inverse to hit chance, so every leg lands
  on one diagonal. Price tag score on the Y-axis and payout share as dot size makes all four quadrants useful.
- **Add a full leg-count by leg-chance matrix.** Rejected because the matrix plus quadrant would push the leg rows off a
  phone screen. A one-line compounding strip at the slip's average leg chance carries the same point in much less
  height.
- **Add a client-side charting library.** Rejected as a non-goal. The card is server-rendered inline SVG, so it works
  without JavaScript and costs no bundle size.
- **Number the badges in JavaScript from rendered rows.** Rejected because the server already knows display order. Doing
  it server-side keeps the no-JavaScript path intact and makes the ordering testable.

## Implementation notes

- **The plan held up.** The only adjustment was sequencing: the old waterfall fields (`CumulativeProb`, `DropRatio`,
  `IsSteepest`, `SteepestNote`) stayed on `ChanceBreakdown` through the first task because `review.go` still read them,
  then came out with `ChanceWaterfallView` in the second.
- **Axis clamping flattens extremes.** Hit chance is clamped to 5–95% and price score to 76–94, so a 2% long shot and a
  5% long shot sit on the same left edge. Collision nudging keeps the dots legible, but a dot near an edge is no longer
  an exact read of its probability. If exact placement matters later, the plot needs padding and a caption rather than a
  wider range.
- **Nudging is deliberately bounded** at 12 passes. Heavy clustering (six identical `-110` legs) separates without
  overlap, but a very large slip can still leave dots touching. Radius stays between 6.5 and 13.0 so the overlap stays
  small.
- **Numbering counts priced legs only.** `BuildChanceBreakdown` skips legs without a valid hit chance, so
  `QuadrantIndex` is `1..N` over priced legs and `0` for the rest. Badges therefore read continuously among priced legs.
- **The compounding window moves with slip size.** It shows `1..4` for three or fewer legs, `1..5` at four legs, and
  `n-3..n+1` at five or more. Only the highlighted `Current` pill is guaranteed to equal the slip's combined chance; the
  other pills are the geometric-mean projection.
- **Takeaway is one line, first match wins.** Chalk tax outranks a Rip Off leg, which outranks a dominant long shot,
  then leg-count bloat, then the balanced message. A single-leg slip gets no takeaway.
- **Verified:** `go build ./...`, `go test ./internal/analyzer/ ./internal/web/`, `go vet ./...`, and
  `good-vibes docs lint` all pass (0 errors; the remaining warnings predate this change).

## Follow-ups

- Split the `slips` decision area. It is now over the 25-ADR cap. A split between pre-game construction (pick board,
  build, finalize) and live and settled slip views would fit the existing docs.
- Decide whether mixed slips with unpriced legs need an explicit marker. Today a leg without a price silently gets no
  number, which can read as a skipped badge. Numbering every leg, or drawing a neutral dot for unpriced legs, would fix
  it.
- Review edge clamping after some real Sundays. If long shots and chalk pile up on the borders too often, widen the plot
  range or add tick marks so a dot on the edge reads as "5% or lower" rather than "5%".

## Docs checked

- `docs/concepts/slips.md`: updated — the hub and pick-board sections describe the quadrant card, numbered badges, bars,
  and where the card is omitted.
- `docs/concepts/analyzer.md`: updated — `BuildChanceBreakdown`, the quadrant, compounding strip, and takeaway are
  documented for both the panel and the tray.
- `web/templates/analyzer_guide.html`: still true — it only renders the grading and pacing rule tables and never
  described tray or panel visuals.
