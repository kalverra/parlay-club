---
slug: live-game-ux
status: implementing
created: "2026-12-02"
summary: Keep the Live View active while any leg game is active, deduplicate probabilities to Before and Now, segment parlay and prop progress bars, and add quartered game timelines with notable play markers.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-03T02:14:06Z"
area: slips
complexity: medium
risk: medium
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
