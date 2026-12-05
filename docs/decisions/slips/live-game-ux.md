---
id: adr-live-game-ux
title: Live game UX improvements
type: decision
summary: Keep the Live View active while any leg game is active, deduplicate probabilities to Before and Now, segment parlay and prop progress bars, and add quartered game timelines with notable play markers.
area: slips
touched:
    - internal/ingest/espn
    - internal/progress
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - slips
closed: "2026-12-03"
---

# Live game UX improvements

## Context

During live games, the slip screen has four gaps that make it harder to follow a parlay in real time:

```mermaid
flowchart TD
  BUST["One leg loses early"] --> GRADED["Slip becomes GRADED"]
  GRADED --> MEMBER["Falls back to member-grouped view"]
  MEMBER --> DUP["Shows 3 probabilities per leg: implied, Hit chance, live %"]
  FLAT["Flat single-color bars"] --> BLIND["No leg-by-leg or milestone breakdown"]
  GAMEBAR["Unsectioned game bar"] --> NOEVENTS["No quarter ticks or notable plays"]
```

- **Early-bust exit**: When one leg loses while other games are still live or upcoming, the slip status becomes graded
  and kicks the viewer out of the game-grouped Live View back to the member-grouped view.
- **Duplicate probabilities**: Live and settled leg cards show up to three competing numbers (`X% implied`, the pre-game
  **Hit chance** pill, and the live probability), which makes it hard to tell what the starting implied chance was
  versus the current live estimate.
- **Flat progress bars**: Both the parlay progress bar and player-prop bars are single continuous strips, hiding which
  legs hit or busted on the parlay and how close a prop is in receptions or 10-yard chunks.
- **Unsectioned game timelines**: Game progress bars do not mark quarters, and ESPN's game summary already carries
  play-by-play data that is not surfaced when a player makes a key catch or run for a parlay leg.
- **Redundant graded header**: Once a slip is graded, the top of the page stacks three separate cards
  (`NEXT: Lost / This slip is graded`, a header with `GRADED` and `Placed X of Y · N legs per member`, and a `Busted`
  progress card) that repeat the same outcome.

## Goals and non-goals

**Goals:**

- Keep the game-grouped Live View active whenever any leg's game is still live or upcoming after kickoff, even if an
  early loss already settled the parlay.
- Condense the graded view top section by removing the dead `NEXT` card and merging/deduplicating the graded status and
  result summary.
- Show only **Before** (starting implied probability) and **Now** (current estimated probability) on live/settled hero
  and leg cards.
- Render colored, sectioned progress bars: one colored segment per leg on the parlay bar, unit-based milestone segments
  on `OVER` player props (e.g., per reception or 10 yards), and budget-used segments on `UNDER` props.
- Group legs by game and kickoff time, section each game progress bar into quarters (`Q1`–`Q4` plus `OT` when active),
  and highlight notable plays for that parlay on the timeline and in a compact play feed.

**Non-goals:**

- Adding paid API calls or polling new external endpoints; play-by-play comes from the existing ESPN game summary fetch.
- Changing pre-kickoff pick, board, or research screens.
- Changing how `Hit chance` or `Price tag` work before kickoff.

## Decision

Keep the existing live evaluation pipeline and ESPN summary cache, and upgrade the live-mode gating, progress
segmentation, play matching, and templates in one cohesive pass:

**Before:**

```mermaid
flowchart LR
  LOCKED["Locked + started"] --> LIVEVIEW["Live View (flat bars, 3 probs)"]
  GRADED["Early bust (GRADED)"] --> MEMBERVIEW["Member-grouped view"]
  SUMMARY["ESPN Summary"] --> BOX["BoxScore stats only"]
```

**After:**

```mermaid
flowchart LR
  ACTIVE["Locked or early-bust GRADED<br/>with active games"] --> LIVEVIEW["Live View (grouped by game + time)"]
  SUMMARY["ESPN Summary"] --> BOX["BoxScore stats + Plays"]
  BOX --> PROG["Segmented parlay/prop bars<br/>+ notable play matcher"]
  PROG --> UI["Before/Now probs + quartered bar<br/>with play markers"]
```

Reusing the existing ESPN summary fetch avoids new API costs, external dependencies, and database migrations compared to
adding a separate play-by-play feed. Keeping `liveMode` active for early-busted slips in the web layer preserves
existing `StepDone` grading and home-page spotlight semantics without altering slip-state invariants.

`Complexity` is `medium` because the change coordinates four layers (ESPN summary parsing, pure progress segmentation
and play matching, web view-model assembly, and Tailwind templates) while preserving deterministic rules. `Risk` is
`medium` because template and live-swap changes affect phone-width layout and SSE updates, where Go unit tests cover the
math and view models while visual layout relies on CSS generation and sandbox verification.

## Overview

```mermaid
flowchart LR
  ESPN["ESPN /summary"] -->|"drives + boxscore"| BOX["BoxScore (Stats + Plays)"]
  BOX -->|"cached in games.boxscore_json"| PROG["progress (Segments + NotablePlays)"]
  SLIP["Locked or early-bust GRADED<br/>with active games"]
  SLIP --> LIVE["web LiveMode (Before/Now,<br/>segmented bars, Q1-Q4 + OT)"]
  GRADED["GRADED (all games final)"] --> COND["Condensed header +<br/>segmented bar"]
  PROG --> LIVE
  PROG --> COND
```

## Consequences

- `Easier:` Tracking early-busted parlays while other legs are still live, reading leg and prop milestones via segmented
  bars, and keeping `#slip-panel` and `slip-share-view` aligned through shared template partials.
- `Harder:` Maintaining deterministic play matching against ESPN play-text phrasing, which requires clause scoping
  (passer vs. receiver) and team disambiguation to avoid false matches.
- `Revisit:` Games whose `games.boxscore_json` was cached before `BoxScore.Plays` was added show no play markers or play
  feed until the next summary refresh.

## Alternatives considered

- **Separate play-by-play endpoint or SQLite migration:** Rejected in favor of decoding `drives.previous` and
  `drives.current` inside the existing ESPN `/summary` call and `games.boxscore_json` cache, avoiding extra API calls
  and schema changes.
- **Keeping `StepLive` active in `slips.NextStep` on early bust:** Rejected in favor of keeping `liveMode` active in the
  web layer, which preserves `StepDone` grading and home-page spotlight behavior without changing slip-state invariants.
- **Uniform 10-yard segments for `PASS_YDS`:** Rejected because 300+ yard passing lines would create 30+ slivers at
  375px phone width; 25-yard chunks (50 yards at `line >= 250`) keep segments readable.

## Implementation notes

- `NotablePlaysForLegs` scopes passing-play text to the passer or receiver clause and disambiguates by team abbreviation
  (falling back to `box.Players` when `leg.Team` is empty) to prevent QB passing TDs from matching `ANYTIME_TD` and to
  avoid cross-team last-name collisions.
- `LiveGameGroup.NotablePlays` orders plays most recent first so templates render the top 3 inline and overflow inside
  `<details>`, while positioning timeline dots across all matched plays using `GamePct`.
- Automated tests cover ESPN play parsing, segment math, play matching, view-model assembly, and rendered HTML; live
  browser inspection at 375px phone width was not part of the automated gate.

## Follow-ups

- Visually inspect quartered game bars, notable-play marker spacing, and high-segment prop bars at 375px phone width in
  `mise run sandbox`.
