---
id: adr-live-situational-probabilities
title: Live situational probabilities
type: decision
summary: Adjust live leg probabilities for game script, endgame clock bleed, and down-and-distance field position using cached game state and ESPN situation data.
area: slips
touched:
    - internal/progress
related:
    - odds-math
closed: "2026-12-08"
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

## Overview

```mermaid
flowchart LR
  Game["db.Game: scores, period, clock, situation"] --> BaseRem["Linear RemainingFraction"]
  BaseRem --> Pct["GameProgressPct (linear)"]
  BaseRem --> Bleed["Q4 clock bleed (effectiveRemainingFraction)"]
  Game --> Bleed
  Game --> Parse["parseSituation (fail-closed + team aliases)"]
  Parse --> Bleed
  Parse --> EP["Zero-centered EP (expectedPoints)"]
  Game --> Script["Game-script multiplier (scriptMultiplier, Q2-Q4)"]
  Parse --> Boost["Red-zone and FG boosts (scoringPropBoost)"]
  Bleed --> GameEval["Game-line evaluators: SPREAD, ML, TOTAL, TEAM_TOTAL"]
  EP --> GameEval
  Bleed --> PropEval["Player-prop evaluators: Normal and Poisson"]
  Script --> PropEval
  Boost --> PropEval
  Box["espn.BoxScore"] --> PropEval
```

## Consequences

- **Easier:** Tuning EP tables, Q4 clock-bleed curves, game-script multipliers, and red-zone/FG-range thresholds in a single pure module without touching the database schema, ESPN ingest, or UI templates.
- **Easier:** Handling missing or unexpected ESPN `games.situation` phrasing, because `parseSituation` fails closed to the baseline model.
- **Harder:** Predicting exact live hit-chance shifts from linear clock time and box-score totals alone, since Q4 bleed, EP offsets, and script multipliers compound on remaining expectations and variance.
- **Revisit:** Calibrating situational constants against observed live Sunday outcomes, and incorporating defensive timeouts if `db.Game` later stores them.

## Alternatives considered

- **Polling live sportsbook odds or external live probability feeds:** Rejected because it burns scarce free-tier API credits and breaks deterministic, self-contained evaluation.
- **Adding a database migration for structured ESPN situation and timeout columns:** Rejected to avoid schema churn and ingest changes when cached `games.situation` text already supplies possession, down, distance, and yard line.
- **Replacing the Normal and Poisson models with an ML or play-by-play regression model:** Rejected because bounded adjustments on top of the pre-game anchor preserve kickoff calibration and end-of-game convergence without external training pipelines.

## Implementation notes

- **No timeout awareness:** `db.Game` does not store remaining timeouts, so one-score victory-formation bleed stays conservatively limited to `clockSec <= 75` (full effect at `<= 40s`) rather than dampening earlier when a trailing team is out of timeouts.
- **ESPN team-alias normalization:** `games.situation` can use ESPN abbreviations (`HST`, `WSH`, `LAR`, `JAC`, `BLT`, `CLV`, `ARZ`) that differ from canonical game rows, so possession and player-team comparisons must normalize both sides.
- **Late-Q4 floor:** `effectiveRemainingFraction` clamps at `minLiveRemFrac` (`0.005`) in the final seconds of Q4 to avoid zero-variance collapse.
- **Fail-closed fallback:** Unseen `downDistanceText` formats (such as PATs, kickoffs, or penalties) and unresolved player teams fall back cleanly to the baseline model (`scriptMultiplier = 1.0`, zero EP or scoring boost).

## Follow-ups

- Calibrate `expectedPoints`, `scriptMultiplier`, `scoringPropBoost`, and Q4 `bleedFactor` constants against recorded live Sunday game snapshots if any market drifts systematically.
- Ingest and store remaining team timeouts on `db.Game` so `effectiveRemainingFraction` can trigger one-score victory-formation bleed earlier when the trailing defense has no timeouts left.
