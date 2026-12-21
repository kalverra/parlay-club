---
slug: deepen-slip-review-and-progress
status: implementing
created: "2026-12-21"
depends_on:
    - unified-market-catalog
area: slips
complexity: medium
risk: medium
---

# Collapse slip review and live progress assembly out of web handlers

## Context

Today the web handlers own multi-step domain orchestration for both slip reviews and live game tracking. Rendering a
slip page or a pick tray forces the web layer to load signals, convert stored legs, fill roster positions, run the
review, and then manually slice the legs and Construction linter findings down to the current viewer. Rendering live
progress forces the web layer to decode raw box-score payloads, evaluate each leg against its game, group recorded
hit-chance snapshots into sparklines and hero charts, and sort live games, quarter fills, and notable plays.

Every new surface that displays a Parlay grade, Hit chance, Price tag, Sweat pacing, or live sweat state has to repeat
this glue or reach into another handler's private helpers. That bloats the web handlers, blurs the line between HTTP
presentation and domain rules, and makes domain assembly harder to test without spinning up web handlers.

## Goals and non-goals

**Why now:** The slip and pick handlers have grown past thousands of lines, and recent live-tracking and pre-game
breakdown features added several layers of orchestration directly in the web layer. Moving that assembly into the domain
packages now keeps future slip and board work small and testable.

**Goals:**

- Give the analyzer a single store-backed slip review entry point and viewer-scoped filtering so web handlers stop
  stitching signals, leg conversion, position filling, and viewer slicing together by hand.
- Give the live-progress package game-based slip evaluation, snapshot-to-chart assembly, and live-game grouping with
  quarter progress and notable plays so web handlers only map domain results into template views.
- Keep all existing Hit chance, Price tag, Parlay grade, Construction linter, Sweat pacing, live chart, and live-game
  behavior unchanged.

**Non-goals:**

- Changing grading formulas, linter rules, live hit-chance math, or chart geometry.
- Altering database schemas, templates, CSS, or browser behavior.
- Refactoring background snapshot refresh, replay, or eval callers outside the web handlers.

## Decision

Move slip review orchestration and viewer-scoped filtering into the analyzer, and move game-based slip evaluation,
snapshot chart assembly, and live-game grouping into the live-progress package, leaving web handlers as thin
presentation adapters.

### Before

```mermaid
flowchart LR
  WEB["Web handlers<br/>(slip, pick tray, home)"]
  AN["Analyzer<br/>(pure primitives)"]
  PROG["Live progress<br/>(per-leg & chart primitives)"]
  WEB -->|"load signals, convert legs,<br/>fill positions, review, filter"| AN
  WEB -->|"decode box scores, evaluate legs,<br/>group snapshots, sort live games"| PROG
  WEB --> STORE[("Store")]
```

### After

```mermaid
flowchart LR
  WEB["Web handlers<br/>(thin view mappers)"]
  AN["Analyzer<br/>(store-backed review & filter)"]
  PROG["Live progress<br/>(game, snapshot & live-game assembly)"]
  WEB -->|"one slip review call +<br/>viewer filter"| AN
  WEB -->|"evaluate slip, build charts,<br/>group live games"| PROG
  AN --> STORE[("Store")]
  WEB --> STORE
```

This beats splitting the web handlers into more web helper files, which only hides domain orchestration in another file
inside the HTTP layer. It also beats adding a new middle orchestration package, which would introduce an extra
indirection layer when the analyzer and live-progress packages already own these concepts and data types. Existing pure
primitives stay intact so replay, eval, and board callers keep working unchanged.

**Complexity (`medium`):** The work spans three packages and several cross-package seams, requiring care to preserve
shared-slip grading, viewer filtering, timezone handling, and live-game sort invariants without drift.

**Risk (`medium`):** Live slip pages, pick trays, and home spotlight cards depend on these paths, and while package unit
tests cover the math well, sorting and view-mapping regressions rely on handler tests to catch.
