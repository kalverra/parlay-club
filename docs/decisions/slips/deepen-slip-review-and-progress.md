---
id: adr-deepen-slip-review-and-progress
title: Collapse slip review and live progress assembly out of web handlers
type: decision
summary: Collapse slip review and live progress assembly out of web handlers
area: slips
touched:
    - internal/analyzer
    - internal/progress
    - internal/web
closed: "2026-12-21"
builds_on:
    - adr-unified-market-catalog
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

## Overview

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
  AN["Analyzer<br/>(ReviewSlipFromStore,<br/>ForViewer, ChanceBreakdown)"]
  PROG["Live progress<br/>(EvaluateSlipFromGames,<br/>BuildSlipChartsFromSnapshots,<br/>GroupLiveGames)"]
  WEB -->|"one review call +<br/>viewer filter"| AN
  WEB -->|"evaluate slip, build charts,<br/>group live games"| PROG
  AN --> STORE[("Store")]
  WEB --> STORE
```

## Consequences

- Easier: New surfaces that show a slip review, hit-chance breakdown, live chart, or live-game list call a single entry point on `internal/analyzer` or `internal/progress` instead of re-stitching primitives in HTTP handlers.
- Easier: Unit tests in `internal/analyzer` and `internal/progress` cover viewer filtering, fail-soft box-score decoding, Eastern-time snapshot conversion, overtime quarter fills, and tie-breaking sort orders without HTTP harnesses.
- Easier: Box-score decoding and overtime math live in one place: `indexGamesAndBoxes` is shared by `EvaluateSlipFromGames` and `GroupLiveGames`, and `computeQuarters` reuses `maxOTRemFrac` from `clock.go`.
- Harder: Request timing on `buildSlipPage` and `pickDockData` now folds the in-memory `FillPositions` and `ReviewSlip` steps into the `AddDBTiming` span around `ReviewSlipFromStore`. That work takes microseconds, so `db_ms` stays accurate; `pickDockData` keeps `AddBoardTiming` around `ForViewer` and `ChanceBreakdown`.
- Revisit: `reviewForOwner` stays in `internal/web/review.go` to keep shared `Parlay` and `Pacing` banners visible when a viewer has no picks yet. If a second caller needs that empty-viewer behavior, move it into `internal/analyzer`.

## Alternatives considered

- **Split `internal/web/slips.go` into more web helper files.** Not chosen because it leaves domain orchestration inside the HTTP layer instead of the domain packages.
- **Add a new middle orchestration package.** Not chosen because `internal/analyzer` and `internal/progress` already own these models and types; another package would only add indirection.
- **Replace the existing pure primitives.** Not chosen because `internal/replay`, `internal/eval`, `internal/board`, and `internal/refresh` still call them directly.
- **Add a separate `otMaxRemFrac` constant for live-game grouping.** Not chosen because `internal/progress/clock.go` already defines `maxOTRemFrac`.

## Implementation notes

- `ReviewedSlip.ForViewer` returns a zero `ReviewedSlip` when no legs match the viewer, so `pickDockData` still relies on `reviewForOwner` in `internal/web/review.go` to keep shared ticket banners when `mine` is empty.
- `slipLiveGames` passes `legProgs` (`map[int64]progress.LegProgress`) into `buildLiveGames` because `progress.GroupLiveGames` sorts legs using progress state instead of view structs.
- `notablePlayViews` stays in `internal/web/slips.go` as a thin sentiment-to-CSS-class mapper over pre-ordered `progress.NotablePlay` slices so existing style tests stay intact.
- In `internal/web/home.go`, `buildGroupOverviewPage` renamed its local `progress` variable to `progressSummary` to avoid shadowing the `progress` package import.
- Malformed `BoxScoreJSON` fails soft in both `EvaluateSlipFromGames` and `GroupLiveGames`, and legs missing from `legProgs` default to scheduled sort order.
- Existing pure primitives in `internal/analyzer` and `internal/progress` remain exported and unchanged.

## Follow-ups

None.
