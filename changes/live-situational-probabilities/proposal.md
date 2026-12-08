---
slug: live-situational-probabilities
status: implementing
created: "2026-12-07"
summary: Adjust live leg probabilities for game script, endgame clock bleed, and down-and-distance field position using cached game state and ESPN situation data.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-08T02:05:46Z"
area: slips
complexity: medium
risk: medium
---

# Live situational probabilities

## Context

Live leg and parlay hit chances currently treat every remaining minute of a football game as identical. A trailing
quarterback in the fourth quarter, a team kneeling out the clock up two scores, and a tie game on the opponent's
ten-yard line all project remaining production strictly from pre-game implied odds and linear time remaining.

```mermaid
flowchart LR
  GAME["Game state<br/>scores, period, clock"] --> TIME["Linear time remaining"]
  ODDS["Pre-game implied odds"] --> PRIOR["Pre-game rate"]
  TIME --> MATH["Normal / Poisson model"]
  PRIOR --> MATH
  STATS["Live box score stats"] --> MATH
  MATH --> PROB["Live chance"]
```

Because score margin, clock-bleed situations, and field position are ignored, live chances miss obvious football
context:

- **Game script:** Teams trailing by two scores late pass more and rush less, while teams protecting a big lead run out
  the clock.
- **Endgame clock bleed:** In the final two minutes of a decided game, effective remaining snaps drop much faster than
  the game clock.
- **Field position and down/distance:** A team with first-and-goal down two points has a much higher chance to score
  than a team facing fourth-and-long at its own twenty, yet both show the same margin projection until points hit the
  board.

## Goals and non-goals

- **Why now:** Game scores, clocks, and ESPN's situation string are already cached on each game, and live probabilities
  are now front and center on the slip and live views.
- **Goals:**
  - Adjust expected remaining team and player production based on score margin and quarter (pass-heavy trailing script
    vs. run-heavy leading script, plus conservative two-minute kneel-down/bleed dampening, leaving overtime neutral).
  - Parse the cached situation text (possession, down, distance, and yard line) to add a zero-centered expected-points
    offset for game markets (`SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`) and situational scoring boosts for props
    (`ANYTIME_TD`, `PASS_TDS`, `KICKER_PTS`).
  - Keep all calculations deterministic, fast, and free of external API calls or LLM usage, preserving kickoff anchoring
    and falling back cleanly to the current model when situation data is missing or unparseable.
- **Non-goals:**
  - No live sportsbook odds polling or external live probability feeds.
  - No ML model training or historical play-by-play regression pipeline.
  - No changes to pre-game analyzer grading, construction linting, or settlement rules.

## Decision

Layer deterministic game-script multipliers, an endgame snap-rate curve, and a lightweight expected-points lookup on top
of the existing progress math, reading only fields already stored on the game and box score.

**Before:**

```mermaid
flowchart LR
  GAME["Scores + clock"] --> REM["Linear remFrac"]
  REM --> EVAL["Progress evaluators"]
  BOX["Live box stats"] --> EVAL
```

**After:**

```mermaid
flowchart LR
  GAME["Scores + clock"] --> SCRIPT["Game-script & endgame curve"]
  SIT["Situation text<br/>down, distance, yard line"] --> EP["Expected-points & red-zone lookup"]
  SCRIPT --> EVAL["Progress evaluators"]
  EP --> EVAL
  BOX["Live box stats"] --> EVAL
```

This beats pulling live odds or adding a separate live probability feed because it preserves the free-tier credit
budget, keeps every request deterministic and self-contained, and degrades gracefully whenever ESPN omits situation
text. It also beats replacing the current Normal and Poisson models outright, because bounded adjustments on top of the
pre-game anchor preserve calibration at kickoff and convergence at game end.

- **Complexity (`medium`):** Coordinates situation-string parsing with bounded adjustments across both game-line and
  player-prop evaluators while preserving existing probability invariants.
- **Risk (`medium`):** Changes live hit-chance numbers across all live slips; unit tests verify deterministic math and
  fallback behavior, while real-world ESPN situation phrasing edge cases depend on fixture coverage.
