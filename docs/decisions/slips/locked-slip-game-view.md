---
id: adr-locked-slip-game-view
title: Locked slip game view and line drift
type: decision
summary: Group pre-kickoff locked slip legs by game, sync unplaced book line moves into SQLite with directional indicators, and trim pre-lock chrome from the finalized ticket.
area: slips
touched:
    - internal/db
    - internal/db/migrations
    - internal/refresh
    - internal/sandbox
    - internal/web
    - web/templates
related:
    - data-refresh
    - export
    - schema
    - slips
closed: "2026-12-13"
---

# Locked slip game view and line drift

## Context

Every Sunday morning after a group locks a slip, members open the finalized ticket on their phones to review the build
and place it at FanDuel or DraftKings. Even after consolidating the locked slip into one ticket card, the view still
carries pre-lock structure and broken line-drift output:

- **Duplicate, unattributed line drift:** When both FanDuel and DraftKings have combined deep links, the export footer
  loops through both books and prints raw `Book at X · slip Y` lines without naming the book or deduplicating matches. A
  game total that moved on both books prints twice, and a moved player prop never says whether FanDuel or DraftKings
  changed it.
- **Member grouping hides game context:** Grouping locked legs by person splits same-game legs apart (for example, a
  game total under one member and a player prop from the same game under another), leaves totals like `Over 42.5`
  without a matchup header, and repeats always-full `2/2` counts and `Placed ✓` badges that already appear in the
  `Placed N of M` footer.
- **Pre-lock chrome lingers on the finalized ticket:** The full `Slip risk vibe` vote breakdown (including zero-vote
  options) occupies a strip near the top, the header subline shows setup metadata (`2 legs/member · + New slip`), each
  leg row stacks four to five equal-weight pills, and the bright green protection banner competes visually with the
  FanDuel and DraftKings launch buttons right below it.

## Goals and non-goals

**Why now:** The locked ticket is the main screen members read while placing bets. Fixing the duplicate drift text and
organizing legs by game makes the slip faster to scan on a phone and immediately matches how sportsbooks group wagers.

**Goals:**

- Group pre-kickoff locked slip legs by game in kickoff order (with matchup and kickoff-window headers, plus an
  unattached section if a manual leg has no game) and show each leg's picker with a compact avatar and first name.
- Persist consensus or single-book line moves into SQLite (recording the prior `original_line` while updating the leg's
  active line, selection, and odds) whenever pre-kickoff odds refresh and nobody has marked the slip placed yet, so the
  Live screen, auto-grader, combined odds, and Record Book reflect the line the group actually places; freeze the DB row
  once anyone marks placed or kickoff starts, and leave split-book disagreements untouched.
- Show a compact directional indicator (`↑` / `↓`) right next to any moved leg's line (from persisted `original_line` or
  live book drift when split or post-placement), removing the duplicated raw lines under the sportsbook buttons and
  keeping a quiet single-line drift count in the export footer.
- Trim pre-lock chrome on the locked ticket: replace the full risk-vibe vote bar with a compact winning-vibe badge (or
  omit it when no one voted), change the header subline from `N legs/member` to ticket totals (`N legs · M members`) and
  tuck `+ New slip` into the overflow menu when no sibling tabs are shown, soften secondary leg pills (such as
  `Research`) so the pick and odds lead, and calm the injury-protection callout so the sportsbook buttons stay the
  primary action.
- Preserve all existing capabilities on locked slips: sportsbook deep links, manual leg notes, copy-as-text, placed
  tracking, wager modal, Parlay grade, Sweat pacing, Construction linter links to legs, Share, Reopen, and Activity.

**Non-goals:**

- Changing the open-slip picking view, where grouping by member is still needed to show who owes picks and to vote on
  legs.
- Changing the Live in-game layout, public share card layout, or Record Book views.
- Changing how line drift, Parlay grade, Hit chance, Price tag, Sweat pacing, or injury protection are calculated.

## Decision

Group pre-kickoff locked slip legs by game in kickoff order, persist unplaced consensus or single-book line moves into
SQLite with a directional indicator beside each moved leg, and trim pre-lock chrome from the finalized ticket.

### Before

```mermaid
flowchart TD
  HDR["Header: Title, LOCKED, 2 legs/member · + New slip"] --> SUM["Summary: Combined odds | Parlay grade · Pacing"]
  SUM --> VIBE["Full Risk Vibe bar: Safe 1 · Balanced 0 · Longshot 0"]
  VIBE --> MEM["Member sections (2/2, duplicate Placed ✓)"]
  MEM --> LEGS["Leg rows (4-5 heavy pills, totals lack matchup)"]
  LEGS --> PROT["Bright green protection box"]
  PROT --> BOOKS["FanDuel / DraftKings / Copy"]
  BOOKS --> DRIFT["Raw duplicated Book at X · slip Y lines (no book name)"]
  DRIFT --> PLACED["Placed N of M + I placed it + Wager"]
```

### After

```mermaid
flowchart TD
  HDR["Header: Title, LOCKED, winning vibe, N legs · M members"]
  SUM["Summary: Combined odds | Parlay grade · Pacing"]
  HDR --> SUM
  SUM --> GAMES["Game sections sorted by kickoff (Matchup · Window)"]
  GAMES --> LEGS["Leg rows: live line + ↑/↓ drift indicator, odds, picker avatar/name, lighter Research"]
  LEGS --> PROT["Calm single-line protection callout"]
  PROT --> BOOKS["FanDuel / DraftKings / Copy (+ quiet N lines moved note)"]
  BOOKS --> PLACED["Placed N of M + I placed it + Wager"]
```

Grouping by game beats keeping member grouping with a toggle because a locked ticket has one primary job—verifying
matchups and placing the bet—and a toggle adds chrome on narrow phone screens without fixing orphaned totals or
duplicate `Placed ✓` badges. Showing book-attributed drift inline on the leg beats keeping a collapsible drift block in
the export footer alone because members check each leg's line right next to the pick they locked, while a quiet count in
the footer still flags drift before tapping a sportsbook button.

Complexity is `medium` because the change spans slip view-model grouping, cross-book line-drift merging, and template
coordination across inline and standalone export modes without breaking leg anchor links or SSE partial refreshes. Risk
is `medium` because it reshapes the primary locked-slip HTML where server tests verify grouping, attribution, and
anchors, while phone-width spacing and visual hierarchy rely on targeted UI checks.

## Overview

```mermaid
flowchart TD
  subgraph UI["Pre-kickoff locked slip card"]
    HDR["Header: title, LOCKED, optional risk-vibe chip, N legs · M members"]
    GAMES["Game groups sorted by kickoff (game lines before props, Other legs last)"]
    LEGS["Leg row: live line + ↑/↓ drift pill, odds, picker avatar/name, light Research link"]
    EXP["Calm protection callout -> FanDuel / DraftKings / Copy + quiet moved-line count"]
    HDR --> GAMES --> LEGS --> EXP
  end

  subgraph SYNC["Unplaced line sync"]
    ODDS["Odds refresh in SQLite"] --> GUARD{"Pre-kickoff and Placed == 0?"}
    GUARD -- Yes --> PLAN{"FD/DK agree or single-book quote?"}
    PLAN -- Yes --> DB["Update line, selection, odds; set or clear original_line"]
    PLAN -- No --> LIVE["Leave DB row frozen; show live book drift"]
    GUARD -- No --> LIVE
  end
```

## Consequences

- Easier: Scanning a locked ticket on a phone and matching legs at FanDuel or DraftKings, since same-game picks sit together under one matchup header with live lines and inline directional drift.
- Easier: Keeping Live tracking, auto-grading, combined odds, and Record Book accurate when lines move before anyone marks placed, without manual edits.
- Harder: Reasoning about drift state across two sources—persisted `original_line` moves in SQLite and live `export.Plan` diffs for split-book or post-placement moves.
- Revisit: Freezing DB line updates as soon as the first member marks placed; if one member places early, later consensus moves show as inline indicators but do not update the graded line for the rest of the group.

## Alternatives considered

- **Keep member grouping with a view toggle:** Rejected because a locked ticket's main job is verifying matchups and placing bets, and a toggle adds phone-width chrome without removing orphaned totals or duplicate `Placed ✓` badges.
- **Display-only line drift without updating SQLite:** Rejected because leaving `legs.line` at the lock-time number causes the Live screen, auto-grader, and Record Book to score against a line nobody placed.
- **Sync lines until kickoff regardless of placement:** Rejected because mutating `legs` after a member marks placed would silently change a ticket someone already bought.
- **Keep a collapsible drift block in the export footer only:** Rejected because members verify each leg's line beside the pick itself; inline `↑`/`↓` indicators paired with a single footer count remove duplicated per-book lines while keeping drift visible before launch.

## Implementation notes

- `export.Plan` returns an empty plan for `SlipOpen` slips, so `syncUnplacedLegLines` passes a `SlipLocked` copy when syncing unplaced open slips alongside locked ones.
- `PendingLegsOnFinalGames` lists leg columns explicitly rather than sharing `legColumns`, so future `legs` columns must be added in both places.
- `Store.UpdateLeg` clears `original_line` to `NULL` so manual pick edits do not retain stale drift indicators from an earlier line.
- Selection text updates rely on standalone line-token replacement and leave split-book disagreements untouched in SQLite, falling back to live book-attributed indicators (`FD`, `DK`) in the UI.

## Follow-ups

None.
