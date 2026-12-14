---
slug: live-prob-accuracy
status: implementing
created: "2026-12-14"
summary: Improve live hit chance accuracy using de-vigged fair-reference anchors, ESPN remaining timeouts for late-game clock bleed, blowout starter-pull dampening, and light observed-pace blending.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-14T17:25:41Z"
area: slips
complexity: medium
risk: medium
---

# More accurate live hit chances

## Context

Live leg and slip hit chances already adjust for score margin, down-and-distance expected points, game script, and late
fourth-quarter clock bleed, yet four recurring Sunday situations still fail the couch eye test:

1. **Vigged starting baselines:** Every leg anchors to raw implied odds from the leg price rather than its de-vigged
   **Fair reference**. On a five- or six-leg parlay, stacked sportsbook hold depresses the pre-game baseline by roughly
   10%–20% relative, making live deltas look artificially positive as legs settle.
2. **Timeout-blind kneel-downs:** Because remaining team timeouts are not stored on live games, victory-formation clock
   bleed waits until the final 75 seconds. A team up one score with 1:45 left and the defense out of timeouts still
   reads like a live drive instead of a near-certain finish.
3. **Fourth-quarter blowouts:** When a team leads by three or more scores in the fourth quarter and starts pulling
   starters, player props still project remaining yards and touchdowns with only a mild game-script adjustment.
4. **Pace-blind totals and yards:** A game sitting at 3–0 at halftime still projects half of the full pre-game total for
   the second half, ignoring that both offenses are stalled (and vice versa in a shootout).

```mermaid
flowchart LR
  Vig["Raw vigged leg odds"] --> Anchor["Depressed pre-game anchor"]
  NoTO["No timeout count"] --> Late["Late-Q4 bleed waits until 75s"]
  Blowout["Q4 21+ pt lead"] --> FullRate["Starters projected near normal rate"]
  Slug["Observed game pace"] -.->|"ignored"| Prior["Static pre-game rate"]
```

Members see these gaps on every live Sunday slate whenever a game hits garbage time, enters the two-minute warning, or
diverges sharply from its pre-game total.

## Goals and non-goals

**Why now:** The live hit chance chart now records and replays every swing, so inaccurate anchors and endgame artifacts
stay visible on both live and settled slips. All missing inputs (fair references and ESPN remaining timeouts) are
already available from existing free or cached data.

**Goals:**

- Anchor live leg and slip hit chances to each leg's de-vigged **Fair reference** (falling back to market baseline hold
  or raw implied chance when unavailable) so pre-game and live percentages stay consistent with the analyzer.
- Ingest and store remaining team timeouts from the free ESPN live game feed, triggering victory-formation clock bleed
  earlier when the trailing defense cannot stop the clock.
- Sharply dampen remaining player-prop expectations in fourth-quarter blowouts (three-score or larger leads) to reflect
  starters sitting or running out the clock.
- Blend a bounded share (roughly 15%–20%) of observed scoring or yardage pace with the pre-game prior after the first
  quarter so live totals and yardage projections react to real game tempo without overreacting to one drive.
- Keep all math deterministic, fast, and free of paid API calls, falling back cleanly when timeout counts or fair
  references are absent.

**Non-goals:**

- Polling live sportsbook odds or external live probability feeds.
- Training an ML model or building a historical play-by-play regression pipeline.
- Modeling exact multi-leg same-game correlation matrices or copulas.
- Changing pre-game **Price tag**, **Parlay grade**, **Construction linter**, or leg settlement rules.

## Decision

Upgrade the deterministic live progress engine with four targeted, bounded refinements powered exclusively by cached
fair references and free ESPN game state.

### Before

```mermaid
flowchart LR
  RawOdds["Raw implied leg odds"] --> Eval["Live progress engine"]
  GameState["Score · clock · situation"] --> Eval
  Box["Live box stats"] --> Eval
  Eval --> Prob["Live hit chance"]
```

### After

```mermaid
flowchart LR
  FairRef["De-vigged Fair reference (NEW)"] --> Eval["Live progress engine"]
  GameState["Score · clock · situation + timeouts (NEW)"] --> Bleed["Timeout-aware Q4 bleed (NEW)"]
  Bleed --> Eval
  GameState --> Blowout["Blowout starter-pull & pace blend (NEW)"]
  Box["Live box stats"] --> Blowout
  Blowout --> Eval
  Eval --> Prob["Calibrated live hit chance"]
```

These four fixes eliminate the most obvious real-world football discrepancies while preserving kickoff anchoring,
end-of-game convergence, and the free-tier single-instance guardrails.

- *Versus polling live sportsbook odds:* Live odds polling burns the scarce monthly Odds API credit budget and breaks
  deterministic, self-contained evaluation.
- *Versus building a full statistical correlation or ML model:* Heavy modeling adds maintenance and calibration risk for
  small accuracy gains that friends watching a Sunday parlay will not notice compared to fixing kneel-downs, vig drag,
  and garbage time.
- **Complexity (`medium`):** Coordinates ESPN timeout ingest, game persistence, analyzer fair-reference lookup, and
  bounded probability adjustments across game-line and player-prop evaluators.
- **Risk (`medium`):** Changes live hit-chance outputs and stored game fields across all active slips; pure-Go math and
  ESPN parser fixtures catch regressions cleanly, while real-world Sunday edge cases depend on fixture coverage.
