---
slug: slip-leg-row-one-tap
status: designed
created: "2026-12-31"
summary: A slip leg row becomes one tap target that opens the leg sheet, and its edit, remove, research, and take controls move into that sheet.
depends_on:
    - price-tag-badge-explainer
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: slips
complexity: medium
risk: medium
---

# One tap per slip leg row

## Context

A leg row on the slip page carries a lot. It shows the pick, the price, the Hit chance, the outcome, and then the
controls: Edit, Delete, Research, and Add take or Edit take. A row with a line movement or a Price tag adds more. At
`412 × 915` the reference rows in the open and settled slip screenshots run two to three lines tall to fit it all, and
each row presents four separate tap targets where the person usually wants one thing.

The leg sheet already exists for exactly this. Opening a leg shows its detail, and the sheet is where a longer
explanation belongs. The row is the summary; today it is the summary and the toolbar.

## Goals and non-goals

**Why now:** the leg sheet is in place, so this is moving controls rather than building anything. Meanwhile the phone
row budget is `64px` at the reference width, and the current rows spend most of it on controls the person rarely uses.

**Goals:**

- The row's controls are gone; the whole row is one tap target that opens the leg sheet.
- Edit, Remove, Research, and the take control live in the sheet, one tap later, with the same behavior they have today.
- The row keeps the pick, the price, its Hit chance as a percent, and the outcome, with locked and graded rows keeping
  the same shape.
- Rows fit the phone row budget, and the sheet stays reachable by keyboard and assistive tech from the row.
- Nothing a person can do today stops working: every control that leaves the row arrives in the sheet.

**Non-goals:**

- No change to what the leg sheet explains, shows, or computes beyond gaining the moved controls.
- No change to analyzer findings, Hit chance, Price tags, line movement, or the construction review.
- No change to pick adding or swapping on the pick board.
- No change to Versus privacy or to what a viewer may see of another member's legs.
- No swipe gestures and no hover-only controls.

**Philosophy check:** the chance stays beside the price on the row, and the take and the research stay one tap away. The
change removes clutter, not warnings, and it hides nothing about the bet.

## Decision

Make the row one tap target and move its controls into the leg sheet.

### Before

```mermaid
flowchart LR
  ROW["Leg row<br/>pick, price, chance, outcome"] --> EDIT["Edit"]
  ROW --> DEL["Delete"]
  ROW --> RES["Research"]
  ROW --> TAKE["Add take / Edit take"]
  ROW -.->|separate target| SHEET["Leg sheet"]
```

### After

```mermaid
flowchart LR
  ROW["Leg row<br/>pick, price, chance, outcome"] -->|the whole row| SHEET["Leg sheet"]
  SHEET --> EDIT["Edit, moved"]
  SHEET --> DEL["Delete, moved"]
  SHEET --> RES["Research, moved"]
  SHEET --> TAKE["Add take / Edit take, moved"]
```

One tap per row beats the obvious alternatives:

- **Keep the controls on the row.** Rejected: four targets per row is what makes the rows tall and the intent unclear.
- **Hide the controls in a hover menu.** Rejected: phones have no hover.
- **Add swipe actions.** Rejected: a hidden gesture is undiscoverable and conflicts with the page's horizontal
  scrolling.

`complexity: medium` because the controls move between two surfaces that are rendered in different places and refreshed
by different swaps, and the take control carries its own HTMX behavior that has to keep working in the sheet.

`risk: medium` because existing tests assert the controls on the row, and a mistake would show up as a control that no
longer works, a row that no longer opens the sheet, or a sheet that closes when a moved control is used. No data model,
price, or analyzer output changes.
