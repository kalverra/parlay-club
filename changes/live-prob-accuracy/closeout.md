# Close-out

## Overview

```mermaid
flowchart LR
  Sharp["Cached sharp odds"] --> Resolver["FairProbResolver (de-vigged Fair reference)"]
  ESPN["ESPN scoreboard timeouts"] --> DB[("games table")]
  DB --> Bleed["Timeout-aware Q4 bleed"]
  Box["Live box stats & game state"] --> Pace["Q4 blowout dampener & post-Q1 pace blend"]
  Resolver --> Eval["EvaluateLegWithOptions"]
  Bleed --> Eval
  Pace --> Eval
  Eval --> Views["Slip page, overview spotlight, & live snapshots"]
```

## Consequences

- `Easier:` Comparing pre-game **Fair reference** expectations against live slip cards, group overview spotlight cards, and recorded snapshots, since all three share one de-vigged anchor.
- `Easier:` Reflecting late-Q4 kneel-downs, starter pulls, and stalled or shootout tempos using only free ESPN feeds and cached odds.
- `Harder:` Explaining mid-game live swings by hand, because timeout bleed, blowout dampening, and post-Q1 pace blending now adjust the pre-game prior together.
- `Revisit:` The fixed Q4 blowout multipliers and `20%` observed-pace weight cap once a full slate of settled snapshots is available to check calibration.

## Alternatives considered

- **Polling live sportsbook odds or external live probability feeds:** Rejected because it burns the scarce monthly Odds API credit budget and breaks deterministic evaluation.
- **Building a statistical correlation copula or ML play-by-play model:** Rejected because calibration and maintenance costs outweigh the gain over targeted fixes for vig drag, kneel-downs, garbage time, and game pace.
- **Skipping fair-reference lookups on the group overview spotlight card:** Initially used to avoid extra queries, then replaced by sharing a week-level `FairProbResolver` so spotlight cards match the slip page and snapshots without per-slip recomputation.

## Implementation notes

- The timeout migration landed at version `0037` rather than the planned `0036`, which was already taken.
- Timeout-aware Q4 bleed fails closed to the `75s`–`40s` baseline window when ESPN omits timeout counts, and timeout columns clear once a game reaches `FINAL`.
- Observed-pace blending is bounded to `0.4x`–`1.8x` of the pre-game prior with a `20%` max weight, and blowout dampening applies only in Q4 for margins of 21+ points (staying neutral in Q1–Q3 and OT).
- Direct callers of `EvaluateLeg` without options still fall back to raw implied leg odds.

## Follow-ups

- Audit settled `live_prob_snapshots` across a full NFL week to test whether the Q4 blowout starter-pull multipliers and `20%` observed-pace cap need tuning.
