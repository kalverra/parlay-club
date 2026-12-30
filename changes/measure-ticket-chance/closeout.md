# Close-out

## Overview

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    ARCHIVE[("Archived pre-kickoff slate")] --> DUP["Duplicate prop legs when no roster was archived"]
    DUP --> LEGS["Leg calibration<br/>predicted vs actual"]
    DUP --> PAIRS["Pair lifts<br/>Wilson interval, cleared-zero rows only"]
    DUP --> TICKETS["Sampled 2-6 leg tickets<br/>won or lost, no predicted chance"]
    TICKETS --> GRADES["Parlay grade report"]
    LEGS --> PAGE["Market-wide eval page"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    ARCHIVE[("Archived pre-kickoff slate")] --> CLEAN["One leg per player prop<br/>team filled in when known (changed)"]
    CLEAN --> LEGS["Leg calibration<br/>predicted vs actual"]
    CLEAN --> PAIRS["Pair estimates for every scored archetype<br/>shrunk lift, by-game intervals, chance ranges (changed)"]
    CLEAN --> SAME["Same-game tickets<br/>all Over, all Under, mixed (new)"]
    CLEAN --> CROSS["Cross-game tickets of the same kind (new)"]
    SAME --> TCAL["Ticket calibration<br/>predicted vs actual and same-game excess (new)"]
    CROSS --> TCAL
    CLEAN --> TICKETS["Parlay grade sample"] --> GRADES["Parlay grade report"]
    LEGS --> PAGE["Market-wide eval page (changed)"]
    TCAL --> PAGE
    PAIRS --> CLI["cmd/eval pair and ticket sections (changed)"]
    TCAL --> CLI
  end
```

## Consequences

- **Easier:** Deciding whether a corrected ticket chance is worth proposing. Every same-game game/size/lean row now shows its same-game gap beside a cross-game control and an interval on the difference, so leg bias and shared-game correlation no longer blur together.
- **Easier:** Reading a pair estimate for any archetype the archive can score. Every archetype with enough pairs and games gets a shrunk lift and a by-game interval, and Red/Green candidates are views of that one list rather than a filter that hides the rest.
- **Easier:** Trusting that intervals match the evidence. One leave-one-game-out jackknife method serves pairs and tickets, and ticket sampling shares the grade path's leg eligibility and week indexing.
- **Easier:** Avoiding stale reports. The `v3` snapshot bump makes a `v2` payload a clean miss for file and GCS sources instead of serving it with the new shape.
- **Harder:** Maintaining JSON consumers. `red_candidates` and `green_candidates` left the JSON; consumers read `estimates` and `shrunk_lift_pct` instead.
- **Harder:** Answering anything confidently about longer tickets or game lines. Seven weeks leave spreads, totals, and 4-6 leg rows mostly at "Too few to say", and a blank-team prop of a shared name still joins no pair.
- **Revisit:** The shrinkage and interval model after more weeks arrive. It assumes one per-relationship variance (`τ²`) and a leave-one-game-out error that does not capture season-wide drift.
- **Revisit:** Report size and review load as the archive grows. The snapshot is about 1.2 MB with about 2,500 estimates; past 3 MB the plan is to drop `CoveredCodes` or shorten names first.

## Alternatives considered

- **Correct the ticket chance first and measure later:** Rejected because we would ship a number we cannot show is better, and pre-placement same-game math needs its own decision.
- **Add a predicted chance to the existing Parlay grade sample:** Rejected because that sample mixes helping and hurting legs, has too few same-game wins, and has no control, so it could report "no problem" either way. Tickets get their own lean-split sample with cross-game tickets as control.
- **Calibrate against book prices or the group's own slips:** Rejected because a parlay price has no other side to de-vig against, and 28 wagers over five weeks cannot calibrate anything.
- **Keep the clears-zero filter and treat everything else as independent:** Rejected because it hides small real links and makes an unmeasured pair look measured. Every scored archetype now carries an estimate, shrunk toward independence.
- **Bootstrap intervals:** Rejected because they are slower and seed-dependent, and the jackknife gives the same answer deterministically.
- **Correct leg chances before multiplying, or label tickets by measured pair lift:** Rejected because the first hides the leg bias we want to report, and the second would test pair lifts on the games they came from. Ticket lean is known up front.
- **Use a minimum pair count alone:** Rejected because 30 pairs can come from two games; the 20-game minimum keeps the game as the unit of evidence.

## Implementation notes

- Player resolution runs before grouping because merged rows must share one median. Roster identity wins, then a single home/away team seen on the game's own rows fills blank teams. A name seen on both teams stays split, and a name never seen on a team keeps a blank team: it stays in leg calibration but is skipped by pair estimates. `canonicalRow` is the one place deciding whether a row becomes a leg.
- Ticket sampling calls the same `indexWeekPrimaryLegs` as the Parlay grade sample, so leg eligibility and week indexing cannot drift. It uses a separate PCG seed so the grades did not move.
- Ticket legs also require a decided `Won` or `Lost` result, so unit fixtures cannot count undecided legs as losses. `Enough` requires at least 20 games and 10 wins, and a gap without `Enough` carries no interval.
- `clusteredError` treats only games in `byGame` as contributing; cross-game observations are added to every game they touch, and the excess error is computed on the difference itself. An undefined leave-one-out value omits the estimate rather than emitting a broken interval. `EvaluatedArchetypes` counts archetypes that produced an estimate; `SeenArchetypes` counts all observed.
- Removing duplicate legs moved existing figures slightly: canonical legs fell from 67,141 to 64,438 and settled legs from 61,749 to 59,316, with small shifts in leg calibration, Price tag, and Parlay grades. Grading logic did not change.
- On the 2026-12-29 clone the report took about 20 seconds and produced 2,504 estimates from 2,915 seen archetypes. Two-leg all-Under same-game gap was +7.2% (95% CI +3.6% to +10.8%), cross-game +7.0% (+2.3% to +11.8%), excess +0.2% (-2.6% to +3.0%). Receiving yards over with the same player's receptions over had a raw lift of +15.37% and a shrunk lift of +15.29% (+14.20% to +16.37%).
- On `/docs/market-eval` the new section's chart uses a neutral bar tone because a positive excess is not good news. When the two predicted baselines differ by at least 0.05 points the `We said` cell shows both, and the bucket disclosure combines cells to fit 375px. Checked at 375px in dark and light themes with no horizontal overflow.

## Follow-ups

- When the archive has enough weeks, rerun the evaluator and check whether the same-game excess clears zero for 2-3 or 4-6 leg tickets. If it does, propose the ticket-chance correction; on the current seven-week clone the excess is +0.2% with an interval covering zero, so wait.
- Update the gitignored local `data/sgp-samples/pair_quotes.py` script to read `estimates` and `shrunk_lift_pct`; it still expects the removed `red_candidates` and `green_candidates` arrays.
- If more pre-kickoff rosters get archived, consider recovering team identity for shared-name props that still have a blank team, so they can join pair estimates instead of only leg calibration.
- Watch snapshot size as weeks accumulate. Above 3 MB, drop `CoveredCodes` or shorten archetype names before changing the reader limits.
