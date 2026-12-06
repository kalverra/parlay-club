---
slug: compact-leg-ticket-cards
status: implementing
created: "2026-12-05"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T19:06:34Z"
area: ui-and-notifications
complexity: medium
risk: medium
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
