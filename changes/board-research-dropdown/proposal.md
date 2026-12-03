---
slug: board-research-dropdown
status: implementing
created: "2026-12-02"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-03T04:21:41Z"
area: board-and-research
complexity: low
risk: medium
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
