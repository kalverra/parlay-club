# Close-out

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
