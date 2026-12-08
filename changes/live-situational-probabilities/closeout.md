# Close-out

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
