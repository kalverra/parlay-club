---
id: adr-board-research-dropdown
title: Add quick research dropdown to game pick board
type: decision
summary: Reuse the existing inline bet-preview endpoint and lazy-loaded disclosure pattern on pick-board rows instead of navigating directly to the full research page.
area: board-and-research
touched:
    - internal/web
    - web/templates
related:
    - routes
    - slips
closed: "2026-12-03"
---

# Add quick research dropdown to game pick board

## Context

On the game-by-game pick board, every prop and game-line row renders a "Research →" link that navigates straight to the
full bet research page. Slip leg rows already use an inline quick-dropdown that lazy-loads line drivers in place and
links to the full research page from inside the drawer. On the pick board, tapping "Research →" pulls the user off the
board and loses their place just to check whether a leg has a strong driver behind it.

## Goals and non-goals

Goals:

- Give pick-board rows (single rows, paired over/under rows, and board highlights) an inline quick-research dropdown
  that lazy-loads line drivers on demand and includes a link to the full research page.
- Keep the interaction phone-first, matching the existing slip-row dropdown behavior and using cached data with zero
  extra paid API calls.

Non-goals:

- Changing what the inline preview displays or redesigning the full bet research page.
- Adding quick-dropdowns to non-board surfaces that already have them or have no bet research view.

## Decision

Reuse the existing inline bet-preview endpoint and lazy-loaded disclosure pattern on pick-board rows instead of
navigating directly to the full research page.

### Before

```mermaid
flowchart LR
  BOARD["Pick-board row"] -->|"Research → (full page nav)"| PAGE["Full bet research page"]
```

### After

```mermaid
flowchart LR
  BOARD["Pick-board row"] -->|"Research ▾ (HTMX lazy-load)"| DROP["Inline driver dropdown"]
  DROP -->|"Full research →"| PAGE["Full bet research page"]
```

Reusing the disclosure-based inline preview beats building a modal or slide-over sheet because it avoids custom overlay
and focus-management code, keeps the user anchored to the exact row on phone width, and stays consistent with slip leg
rows.

- **Complexity (`low`):** The change follows the established slip-row inline preview pattern across the pick-board view
  builder and templates with no new state transitions or cross-package invariants.
- **Risk (`medium`):** Blast radius is confined to pick-board row presentation, while automated Go and template tests do
  not exercise live browser disclosure toggles and HTMX swaps end-to-end.

## Overview

```mermaid
flowchart LR
  BOARD["Pick-board row (single, paired O/U, or highlight)"] -->|"Research ▾ (HTMX lazy-load)"| CONTROL["Shared bet-research-control"]
  CONTROL -->|"First tap: GET /research/bet/preview"| DRAWER["Inline drivers drawer"]
  DRAWER -->|"Full research →"| FULL["Full bet research page (/research/bet)"]
  CONTROL -.->|"No preview URL fallback"| FULL
```

## Consequences

- **Easier:** Checking line drivers directly from single options, paired Over/Under rows, and highlight rows without losing scroll position, while maintaining one shared research disclosure across slip rows and the pick board.
- **Harder:** Preserving open preview drawers across board updates, since HTMX swaps on `#pick-body` (from filters or `+ Add`) reset `<details>` state to closed.
- **Revisit:** Adding browser-level tests for `<details>` toggling, `open:basis-full` wrapping at phone width, and HTMX `click once` swaps if the board interaction grows more complex.

## Alternatives considered

- **Keep direct `/research/bet` links:** Navigating away from the board for every quick driver check broke the user's place on phone screens.
- **Modal or slide-over sheet:** Custom overlay and focus-management code would add complexity and diverge from the `<details>` disclosure pattern already used on slip rows.
- **Per-template `<details>` markup:** Copying the disclosure into each board row variant would invite drift; extracting a shared partial with a pill styling flag avoided duplication.

## Implementation notes

- The design named `PickOptionView`, `pick-row`, `pick-paired-row`, and `pick-highlights`, whereas the codebase uses `PickRowView`, `LegHighlightView`, `pick-option`, `pick-ou-option`, and `highlights-strip`.
- Automated tests cover rendered HTML, empty-preview fallback, and the `GET /research/bet/preview` response, but do not run live browser `<details>` toggles or HTMX swaps.

## Follow-ups

None.
