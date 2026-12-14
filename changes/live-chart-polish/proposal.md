---
slug: live-chart-polish
status: implementing
created: "2026-12-14"
summary: Upgrade the live slip hit chance chart with smooth curves, gradient fill, inline reference labels, movement-event markers and notes, and touch-to-scrub inspection while keeping server-rendered SVG.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-14T17:25:41Z"
area: slips
complexity: medium
risk: medium
---

# Live hit chance chart polish and scrubbing

## Context

Every Sunday during live games—and whenever members revisit a settled or shared slip—the hero hit chance chart draws a
sharp polyline over a flat 10%-opacity fill with no midpoint gridlines, no inline label on the pre-game baseline, and no
labels on compressed window breaks. The chart is also static: tapping or dragging across the curve cannot reveal what
the hit chance or game clock was at an earlier turning point, and big jumps from a cashed or busted leg appear as
unlabeled spikes.

```mermaid
flowchart LR
  Snaps["Stored hit chance snapshots"] --> Poly["Sharp polyline + flat fill"]
  Poly --> Static["Static SVG<br/>no gridlines, no baseline label,<br/>no scrub readout, no leg markers"]
```

On a phone screen, that makes the chart harder to read at a glance than it needs to be. Members have to look up to the
hero cards to decode the pre-game dashed line, guess why the curve spiked mid-afternoon, and squint when comparing a
toggled leg overlay against the slip line on the 0–100% scale.

## Goals and non-goals

**Why now:** The snapshot history, notable-play matcher, and server-rendered SVG pipeline are already in place on live,
settled, and shared slips, so visual polish, movement-event annotations, and touch inspection can ship without adding
new external feeds or changing refresh cadence.

**Goals:**

- Render smooth, clamped curves with a subtle vertical gradient fill underneath so the hero chart reads cleanly at phone
  width without overshooting 0% or 100%.
- Add light horizontal reference lines (such as the midpoint), an inline pre-game baseline label, labeled multi-window
  time breaks, and a gently pulsing live endpoint indicator (static once final).
- Capture a short movement-cause note on live snapshots from existing notable plays (touchdowns, turnovers, big yardage
  gains) and leg settlements (cashed/busted), and mark significant swings directly on the curve so spikes and drops
  explain themselves.
- Support touch-and-drag (and desktop hover) scrubbing along the chart to show a vertical crosshair and a compact clock,
  hit-chance, and movement-event readout for any recorded point.
- Improve leg-overlay contrast by dimming the slip area fill and showing an inline two-series readout when a leg is
  selected for comparison.
- Keep the chart server-rendered inline SVG with minimal vanilla JS so live partial swaps remain flicker-free and the
  bundle stays small.

**Non-goals:**

- Adding a third-party JavaScript charting library.
- Changing how live hit chances are calculated or changing snapshot polling cadence.
- Adding pre-game pick-board charts (covered in a separate proposal).
- Backfilling missing snapshots when no viewers were watching a game.

## Decision

Keep server-rendered inline SVG and enrich both the pure-Go chart geometry and a small vanilla-JS interaction layer for
smooth curves, visual cues, and touch scrubbing.

### Before

```mermaid
flowchart TD
  Snaps["Snapshot history"] --> Geom["Linear polyline builder"]
  Geom --> SVG["Static SVG<br/>flat fill · bare breaks · no markers"]
  SVG --> Toggle["Leg-chip overlay toggle only"]
```

### After

```mermaid
flowchart TD
  Snaps["Snapshot history + event notes (NEW)"] --> Geom["Smooth curve & annotation builder (NEW)"]
  Geom --> SVG["Polished SVG<br/>gradient fill · gridlines · labels ·<br/>swing & settlement markers · live dot"]
  SVG --> Interact["Touch/hover scrub with event readout (NEW)"]
```

Rendering smooth paths, gradient fills, gridlines, and milestone markers on the server keeps the markup self-contained
for HTMX partial swaps and public share links, while a thin client-side scrubber reads the rendered point metadata
without hydrating a heavy charting framework.

- *Versus adopting a client-side charting library (Chart.js, ECharts, or Lightweight Charts):* Third-party libraries add
  bundle weight, complicate theme-token styling, and cause canvas redraw flicker on 25-second live updates.
- *Versus keeping static polylines and only tweaking colors:* Colors alone do not answer "what happened at that spike?"
  or let members inspect the curve during a Sunday sweat.
- **Complexity (`medium`):** Coordinates clamped spline geometry, settlement-event alignment, and touch scrubbing across
  server-rendered SVG and client-side live-swap state.
- **Risk (`medium`):** Touches the live, settled, and shared slip hero chart; SVG geometry and annotations are verified
  by Go unit tests, while touch scrubbing and live-swap state rely partially on browser DOM behavior.
