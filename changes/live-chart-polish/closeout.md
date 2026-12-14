# Close-out

## Overview

```mermaid
flowchart LR
  Live["Live plays & leg settlements"] --> Notes["EventNote capture (capped at 48 chars)"]
  Notes --> DB[("live_prob_snapshots + event_note")]
  DB --> Builder["Clamped Fritsch-Carlson cubic paths,<br/>midpoint/pre-game labels, swing/settlement markers"]
  Builder --> SVG["Inline SVG with slip-scoped gradient,<br/>window-break labels & pulsing live dot"]
  SVG --> Scrub["Vanilla-JS pointer/touch scrubber<br/>& overlay two-series readout"]
```

## Consequences

- `Easier:` Reading live, settled, and shared slip charts on phones; smooth clamped curves, inline `Pre XX%` and midpoint labels, and labeled window breaks remove guesswork without leaving the chart.
- `Easier:` Explaining sudden hit-chance jumps; settlement dots, swing markers, and touch/hover scrubbing show the play or leg transition behind each move.
- `Easier:` Comparing a leg against the slip in overlay mode; dropping the slip area fill and showing an inline two-series legend keeps both lines legible.
- `Harder:` Keeping inline SVG self-contained on multi-slip pages; each chart now requires a slip-scoped `<linearGradient>` ID and serialized scrub metadata that must survive `htmx:afterSwap`.
- `Revisit:` The 18px minimum marker spacing and 6-marker cap if volatile games routinely hide late swings.

## Alternatives considered

- **Client-side charting library (Chart.js, ECharts, Lightweight Charts):** Rejected because it adds bundle weight, complicates semantic theme-token styling, and causes canvas redraw flicker on 25-second HTMX live swaps.
- **Separate movement-events table:** Rejected in favor of a nullable `event_note` column on `live_prob_snapshots` so storage stays compact, existing 100 bps deduplication stays intact, and chart queries need no extra join.
- **Keep linear polylines and tweak colors only:** Rejected because static polylines still obscure what caused spikes and offer no touch inspection on phones.

## Implementation notes

- Checking whether a slip is live before loading prior snapshots avoids wasted database reads on pre-game or settled slips.
- Tracking the last non-empty `EventNote` per series suppresses alternating stale-play repeats across consecutive ticks; legacy snapshots written before `event_note` existed remain valid and render without markers or event text.
- Slip-scoped `<linearGradient>` definitions carry `StrokeClass` so gradient stops inherit the active status color rather than the parent container color.
- Touch scrubbing sets `touch-action: pan-y` on the SVG so horizontal dragging scrubs points without blocking vertical scrolling; browser DOM scrubbing and live-swap state retention rely on manual sandbox checks rather than automated headless-browser tests.

## Follow-ups

None.
