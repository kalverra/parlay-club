# Close-out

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
