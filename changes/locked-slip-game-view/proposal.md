---
slug: locked-slip-game-view
status: implementing
created: "2026-12-13"
summary: Group pre-kickoff locked slip legs by game, sync unplaced book line moves into SQLite with directional indicators, and trim pre-lock chrome from the finalized ticket.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-13T17:33:11Z"
area: slips
complexity: medium
risk: medium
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
