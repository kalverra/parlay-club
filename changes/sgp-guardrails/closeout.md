# Close-out

## Overview

```mermaid
flowchart LR
  subgraph Before["Before"]
    B1["Multi-game slip (2 legs in 1 game)"] --> BL["Linter: no Yellow warning"]
    B1 --> BH["Best fits: promotes same-game Green stacks"]
    B1 --> BO["Optimizer: up to 2 legs/game + Green bonus"]
    BW["My wager: entered book odds"] --> BOut["Return and profit only"]
  end
  subgraph After["After"]
    A1["Multi-game slip (2 legs in 1 game)"] --> AL["Linter: Yellow same_game_parlay"]
    A1 --> A3["3+ legs in 1 game: Yellow one_game_pile"]
    A1 --> AH["Best fits: cross-game legs first"]
    A1 --> AO["Optimizer: 1 leg/game default (fallback to 2)"]
    AW["My wager: entered vs. straight odds"] --> AOut["Return, profit, and SGP haircut receipt"]
  end
```

## Consequences

- **Easier:** Catching 2-leg same-game parlays on multi-game slates without blocking picks or scolding single-game slates.
- **Easier:** Seeing the exact payout cut a sportsbook charged on a saved SGP, and whether a profit boost covered it.
- **Easier:** Keeping multi-game highlights and 2–6 leg suggested builds cross-game by default, while single-game slates and `#pick-detail` still rank Green stacks first.
- **Harder:** Maintaining `docs/concepts/analyzer.md` within its 305-line budget as new linter rules and optimizer defaults accumulate.
- **Revisit:** If sportsbooks start quoting distinct SGP prices through a free API we already use, or if members ask to see an estimated haircut range before placing a wager.

## Alternatives considered

- **Penalizing Parlay grade with a synthetic SGP hold.** Rejected because any pre-quote hold percentage is a guess, it would shift historical Record Book replay grades, and it works against the club's non-lecturing tone.
- **Predicting sportsbook SGP pricing with a copula or external API.** Rejected because it adds statistical modeling complexity or scarce API calls, whereas comparing entered wager odds to straight combined odds gives the exact cut the book actually charged.
- **Hiding Green correlation stacks everywhere.** Rejected because single-game slates (TNF, MNF, custom one-game slips) still benefit from correlation feedback when the group intentionally bets one game.

## Implementation notes

- **Optimizer short-slate fallback:** The design only called for falling back from `maxPerGame = 1` to `2` when `len(pool) < need`. In practice, short slates can have enough total rows (`len(pool) >= need`) and still yield zero DFS candidates (for example, 2 games with 3 rows each requesting 4 legs). The search also retries with `maxPerGame = 2` whenever the default multi-game pass returns zero candidates.
- **Haircut threshold rounding:** A `1e-9` float tolerance (`haircutFloatEps`) was added when comparing `CutPct` against `2.0` so exact 2% cuts (such as `4.9` vs. `5.0`) are not dropped by IEEE 754 rounding.
- **Stale book odds limit:** If book odds move after placement or a quote is absent, the straight combined comparison falls back to each leg's stored `leg.Odds` rather than failing or fetching new odds.
- **Scope:** Cuts smaller than 2%, cross-game slips, and slips without at least two counting legs in the same game omit the haircut receipt. Voided duplicate legs do not trigger it.
- **Docs budget:** Adding the new rule and optimizer defaults pushed `docs/concepts/analyzer.md` past its line cap during Phase 2 and final review; prose was trimmed back to fit the 305-line budget.

## Follow-ups

None.
