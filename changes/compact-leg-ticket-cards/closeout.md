# Close-out

## Overview

```mermaid
flowchart TD
  SURFACES["Leg surfaces<br/>Pick board · Highlights · Research · Tray · Slip · Share"]
  TCARD["Divided ticket card (.ui-ticket-card)<br/>header + hairline-divided rows (.ui-ticket-rows)"]
  GRID["Market / leg row (.ui-ticket-ou-grid / .ui-ticket-single-grid)"]
  LEFT["Left cell: label, line, Research toggle"]
  CELLS["Tinted option cells (.ui-ticket-cell)<br/>odds + leg-review-inline (Hit % · Price tag)"]
  SUB["Optional full-width sub-strips<br/>split-book badge · drift notice · combo warning"]
  DRAWER["Lazy Research drawer ([data-bet-preview-drawer])<br/>thesis · L5 bar · per-leg ImpliedChance"]

  SURFACES --> TCARD --> GRID
  GRID --> LEFT
  GRID --> CELLS
  GRID -.-> SUB
  LEFT -.->|"[data-ticket-research-toggle]"| DRAWER
```

## Consequences

- **Easier:** Comparing multiple player props on phone viewports without heavy scrolling, since divided ticket cards remove nested button borders and external pill rows.
- **Easier:** Maintaining consistent leg presentation across the pick board, highlights, Research explorer, pick tray, and active or shared slips via shared `.ui-ticket-*` CSS primitives and `pick-ticket-cell` / `highlight-leg-row` template helpers.
- **Harder:** Refactoring row markup without updating test and live-update selectors, because HTMX targets (`closest .pick-line-group`), SSE `data-live-key` hooks, and Go HTML tests couple to specific classes and attributes.
- **Harder:** Offering inline help-bubble receipts on pick-board cells, because `<button>` elements cannot wrap interactive `<details>`; pick cells use non-interactive `leg-review-inline` and defer detailed math to the Research drawer or slip/tray rows.
- **Revisit:** The 3-column mobile grid (`minmax(5.75rem, 0.9fr) 1fr 1fr`) and compact `Good` / `Fair` / `Rip Off` cell labels if future markets introduce longer names or three-way outcomes.

## Alternatives considered

- **Folding Hit chance and Price tag into existing rounded buttons:** Rejected because keeping nested borders, outer margins, and separate pill rows would not reclaim enough vertical height on mobile and would leave slips, highlights, and Research results uncompacted.
- **Hiding markets behind section-level stat tabs:** Rejected because tabs add extra taps when scanning a player's slate and do not compact slips, highlights, or Research feeds.
- **Using CSS `display: contents` on `<details>` for 3-column O/U Research drawers:** Rejected due to WebKit/Safari layout bugs with `display: contents` on `<details>`/`<summary>`; replaced with a small delegated `[data-ticket-research-toggle]` click handler in `web/static/app.js` toggling `hidden` on `[data-bet-preview-drawer]`.
- **Dropping `data-chance-pill` and `data-value-pill` attributes inside `<button>` cells:** Rejected because keeping those hooks on `leg-review-inline` spans preserves analyzer and grading test contracts across pick cells and slip rows.
- **Adding `ui-ticket-row` to `.pick-line-group` elements:** In Phase 2, `.ui-ticket-rows > .pick-line-group` was styled directly in `web/tailwind/input.css` instead of modifying the `class` attribute on `.pick-line-group`, preserving exact `class="pick-line-group"` matches in existing pick and player tests.

## Implementation notes

- Beyond the initial `.ui-ticket-ou-grid` plan, non-O/U game lines, single-option Anytime TD rows, and "Group by Grade" rows required `.ui-ticket-single-grid` and `.ui-ticket-cell--flush` in `web/tailwind/input.css`.
- Styling `.ui-ticket-rows > .pick-line-group` alongside `.ui-ticket-row` keeps HTMX `closest .pick-line-group` swaps and existing test assertions intact without duplicating row HTML.
- Automated Go tests verify rendered ticket-card markup, compiled CSS classes, `data-preview-implied` hooks, and omission of per-leg `implied` text from compact primary rows, but visual spacing and narrow-viewport wrapping across `paper-turf`, `redzone`, and `almanac` are not asserted by unit tests.

## Follow-ups

None.
