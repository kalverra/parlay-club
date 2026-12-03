# Close-out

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
