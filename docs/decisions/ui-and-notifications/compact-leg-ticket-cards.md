---
id: adr-compact-leg-ticket-cards
title: Compact divided ticket-card layout for leg displays
type: decision
summary: Replace nested leg buttons and external pill rows with a unified divided ticket-card layout across every surface that displays legs.
area: ui-and-notifications
touched:
    - internal/web
    - web
    - web/static
    - web/tailwind
    - web/templates
closed: "2026-12-06"
---

# Compact divided ticket-card layout for leg displays

## Context

Every screen that lists legs spends too much vertical space per bet. On the game pick board, a single two-way market
takes three stacked rows: a market header, a tall two-line Over/Under button that leaves half its width empty, and a
separate pill row underneath for Hit chance, Price tag, and Research. On a phone viewport, one player with two props
fills nearly the entire screen, forcing heavy scrolling just to compare two receivers.

The same vertical sprawl repeats anywhere else legs appear—board highlights, suggested parlays, the Research explorer,
the pick tray, and open or shared slip leg lists—because each surface wraps individual legs in padded nested boxes with
stacked metadata rows.

## Goals and non-goals

Goals:

- Adopt one compact divided ticket-card layout everywhere legs are displayed: game pick board (player O/U props, game
  lines, and single-option markets like Anytime TD), board highlights and suggested parlays, Research explorer bet
  cards, pick tray, and slip leg lists (active and shared).
- Cut vertical height roughly in half on multi-prop player cards so two to three players fit on a phone screen while
  preserving comfortable thumb tap targets and the app's bold card aesthetic across all site themes.
- Eliminate nested rounded button boxes and separate external pill rows by using crisp hairline dividers inside each
  card, placing odds, Hit chance, and Price tag directly inside each selectable cell, and using soft semantic cell tints
  for `Good Price`, `Fair Price`, `Rip Off`, and picked states.
- Keep the primary row scannable by moving redundant per-leg implied chance into the inline Research drawer while
  keeping combined parlay implied chance, split-book line badges, drift notices, construction linter warnings, voting,
  and manual grading controls accessible in place.

Non-goals:

- Changing analyzer math, Hit chance calculations, Price tag thresholds, or Parlay grade rules.
- Adding new section-level stat tabs or changing how markets are grouped and filtered (those can layer on
  independently).
- Redesigning live in-game progress bars or post-game settled timelines beyond keeping their leg containers visually
  aligned with the ticket-card style.
- Adding or changing any sportsbook API calls, caching, or refresh triggers.

## Decision

Replace nested leg buttons and external pill rows with a unified divided ticket-card layout across every surface that
displays legs.

### Before

```mermaid
flowchart TD
  CARD["Outer card<br/>(Player / Game / Slip / Research)"]
  HDR["Market header + split-book badge"]
  BTNS["Nested rounded buttons<br/>Over / Under (2 lines + implied %)"]
  PILLS["External pill row<br/>Hit chance + Price tag"]
  RES["Separate Research disclosure row"]

  CARD --> HDR --> BTNS --> PILLS --> RES
```

### After

```mermaid
flowchart TD
  SURFACES["All leg surfaces<br/>Pick board · Highlights · Research · Tray · Slip"]
  TCARD["Divided ticket card<br/>header + hairline-divided rows"]
  LEFT["Market / leg cell<br/>label, line, Research toggle"]
  CELLS["Tinted option cells<br/>odds + Hit chance · Price tag"]
  SUB["Full-width strip (only when present)<br/>split-book badge · drift · warning · Research drawer"]

  SURFACES --> TCARD
  TCARD --> LEFT
  TCARD --> CELLS
  TCARD -.-> SUB
```

A divided ticket card beats merely folding Hit chance and Price tag inside the existing rounded buttons because dropping
nested borders, outer margins, and separate pill rows reclaims roughly half the vertical height and gives the app a
cleaner, printed-ticket look on phones. It also beats hiding markets behind section-level stat tabs, which would add
taps when browsing a player's full slate and would not compact slips, highlights, or Research results. Applying the same
visual grammar across every leg surface ensures a leg reads the same way whether someone is browsing a game, scanning
Research, or reviewing a shared slip.

- **Complexity (`medium`):** Unifying leg presentation across every browsing, research, tray, and slip surface requires
  coordinating shared layout patterns, theme tokens, live-update hooks, and HTMX swap targets across multiple views
  without breaking picked, swap, voting, or inline Research states.
- **Risk (`medium`):** Changes sit on every primary leg-display screen on mobile and desktop where spacing, truncation,
  and touch-target regressions are only partially caught by automated HTML tests, though mistakes affect visual layout
  rather than data integrity, grading math, or API budgets.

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
