---
slug: type-scale-roles
status: implemented
created: "2026-12-31"
summary: Page titles, section labels, and card titles become three named type roles, with a distinct small uppercase section label, so long pages stop reading as one flat stack of equally weighted cards.
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: ui-and-notifications
amends:
    - architecture
complexity: medium
risk: medium
---

# Three type roles for every screen

## Context

Three kinds of text carry the structure of a page, and today they sit within one step of each other. A page title is
`text-lg` or `text-xl` semibold, a section heading such as "Recent slips" is `text-base` semibold, and a card title is
`text-sm` semibold. Body copy is `text-xs`. So a screen is a column of cards with a heading above each, and the eye
cannot tell a group of cards from a single card that happens to look the same.

The app already has a better pattern in one place. The group list labels its sections `SELECT MODE` and
`MULTIPLAYER · YOUR GROUPS` in a small uppercase monospace style, and that page reads faster because the labels are
distinct from the cards under them. Every other screen uses plain semibold headings.

## Goals and non-goals

**Why now:** it is the cheapest broad improvement available. It changes no layout, no data, and no interaction, and it
gives every screen a readable rhythm before larger restructures land.

**Goals:**

- Three named roles in the shared component layer: page title, section label, card title.
- Section label is the small uppercase tracked style the group list already proves, on a surface it passes contrast on.
- Every screen uses the roles for its structure, and nothing else pretends to be a section heading.
- A contract test pins the role classes the way the other phone primitives are pinned.
- The legibility floor holds: no text drops below `11px`, prices and chances stay at `12px` or more, and row and
  first-item budgets do not move.

**Non-goals:**

- No new font family, and no change to the display, body, or mono faces each theme uses.
- No change to prices, Hit chance, or any other number's size.
- No density change: padding, gaps, and row heights stay as they are.
- No change to chart text, which is sized by its chart.

**Philosophy check:** clearer structure makes the chance and the warnings easier to find. It adds no prompt to bet and
changes no number.

## Decision

Define the three roles once in the component layer, then convert section headings screen by screen, keeping the sizes
that already satisfy the phone budget.

### Before

```mermaid
flowchart LR
  PAGE["Page title<br/>text-lg / text-xl semibold"] --> SEC["Section heading<br/>text-base semibold"]
  SEC --> CARD["Card title<br/>text-sm semibold"]
  CARD --> BODY["Body<br/>text-xs"]
```

### After

```mermaid
flowchart LR
  PAGE["Page title role"] --> SEC["NEW: section label role<br/>small, uppercase, tracked"]
  SEC --> CARD["Card title role"]
  CARD --> BODY["Body, unchanged"]
  TEST["NEW: contract test pins the three roles"] -.-> PAGE
```

Three named roles beat the obvious alternatives:

- **Leave type to each template.** Rejected: that is how the three roles drifted within one step of each other.
- **Change the type sizes globally.** Rejected: it would move row heights and the first-item budget that the phone
  contract measures.
- **Add more heading levels.** Rejected: more levels make the system harder to apply, not easier.

`complexity: medium` because the conversion spans every template that has a section heading, and each one has to keep
its row and first-item budgets and its minimum text size while adopting the role.

`risk: medium` because it touches every screen and the automated coverage is partial: the contract tests and the phone
audit catch a text size below the floor or a budget overrun, but they do not catch a screen where the roles are applied
inconsistently, which only a screenshot review shows.

The architecture doc's phone layout section records the three type roles as part of the shared density system, since
that is a cross-cutting rule a later change has to respect.
