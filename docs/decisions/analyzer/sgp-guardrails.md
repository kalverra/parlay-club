---
id: adr-sgp-guardrails
title: SGP guardrails and wager haircut receipt
type: decision
summary: Flag same-game parlays on multi-game slates with a Yellow heads-up, stop prioritizing same-game combinations in multi-game highlights and optimization, and show the actual sportsbook payout haircut when a member logs an SGP wager.
area: analyzer
touched:
    - internal/analyzer
    - internal/board
    - internal/parlay
    - internal/web
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - odds-math
    - slips
closed: "2026-12-21"
---

# SGP guardrails and wager haircut receipt

## Context

Same-game parlays carry a hidden tax that traditional cross-game parlays do not. Sportsbooks price correlated legs down
and tack on extra hold, often cutting a two- or three-leg same-game payout 15% to 30% below the straight multiplied odds
of its legs. On a multi-game slate, picking two legs in one game trades away real payout when the group has plenty of
other games on the board.

Today, Sunday Parlay Club nudges friends *toward* SGPs on multi-game slates instead of warning them off:

- **Two-leg SGPs get no warning.** The crowding check only fires at three or more legs in one game, so two legs in the
  same game on a full Sunday slate pass silently.
- **Recommendations actively push SGPs.** On an open multi-game slip, **Best fits for this slip** lifts same-game
  correlated legs to the top ahead of clean cross-game `Good Price` plays. The multi-leg combo optimizer also defaults
  to up to two legs per game and rewards same-game Green stacks, steering 2–6 leg group tickets into SGP pricing.
- **The actual payout cut stays invisible at wager time.** A member who places an SGP at FanDuel or DraftKings types
  their real ticket odds into **My wager**, where the app already knows the straight combined odds of the legs, yet it
  never shows how much the sportsbook shaved off the payout—or whether a profit boost actually covered the cut.

```mermaid
flowchart LR
  Multi["Multi-game open slip"] --> Lint["Construction linter<br/>no Yellow check for 2 legs in 1 game"]
  Multi --> Recs["Best fits & Optimizer<br/>boosts Green SGP pairs ahead of cross-game legs"]
  Wager["My wager (actual book odds)"] --> Math["Straight combined odds"]
  Math -. "haircut hidden" .-> User["Member never sees SGP payout cut"]
```

Single-game slates (Thursday night, Monday night, or custom one-game slips) are different: everyone on the slip has
already chosen to bet one game, so scolding them for building an SGP would be noise. Even there, seeing the exact book
haircut when logging a wager makes the trade-off transparent.

## Goals and non-goals

**Why now:** The group already relies on the construction linter, highlights strip, multi-leg optimizer, and
**My wager** dialog every week. Right now those surfaces work against one of the sharpest rules in sports
betting—avoiding the extra SGP tax when independent games are available—while leaving the actual book haircut hidden
after placement.

**Goals:**

- Add a non-blocking Yellow construction linter heads-up whenever a slip puts two legs in the same game on a multi-game
  slate, upgrading to the existing crowding warning at three or more legs and staying quiet on single-game slates.
- Keep **Parlay grade** unchanged: the new same-game heads-up is advisory (Yellow) and does not change letter grades or
  replay scores for past slips.
- Stop recommending same-game combinations on multi-game slates:
  - In **Best fits for this slip**, stop promoting same-game Green stack partners ahead of clean cross-game `Good Price`
    legs when multiple games are eligible.
  - In the multi-leg combo optimizer, default multi-game builds to at most one leg per game so suggested 2–6 leg group
    tickets stay cross-game (while keeping single-game game-detail views and single-game slates working normally).
- When a member logs or previews **My wager** on any slip containing two or more legs in the same game, compare the
  entered sportsbook odds against the slip's straight combined odds and show a plain-language SGP haircut receipt (for
  example, the percentage payout cut and whether an entered profit boost made up for it).
- Keep the tone sharp, funny, and non-blocking, with zero "+EV" lectures, zero bankroll scolding, and zero new API
  calls.

**Non-goals:**

- Blocking same-game picks or hiding any market on the pick board.
- Penalizing **Parlay grade** for same-game parlays or changing **Price tag** rules.
- Removing Green correlation banners (they still explain when legs move together, especially on intentional single-game
  slates).
- Modeling sportsbook SGP pricing curves before placement or fetching live SGP quotes from external APIs.
- Changing offline eval policy backtests or historical Record Book standings.

## Decision

Add a scope-aware Yellow same-game heads-up to the construction linter, shift multi-game highlights and optimization to
prefer cross-game builds by default, and compute a deterministic SGP haircut note inside the wager summary from the
member's actual entered book odds versus straight combined odds.

```mermaid
flowchart LR
  subgraph Before
    B1["Multi-game slip (2 legs in 1 game)"] --> BL["Linter: no Yellow warning"]
    B1 --> BH["Best fits: promotes same-game Green stacks"]
    B1 --> BO["Optimizer: up to 2 legs/game + Green bonus"]
    BW["My wager: entered odds"] --> BOut["Payout only (no haircut read)"]
  end
  subgraph After
    A1["Multi-game slip (2 legs in 1 game)"] --> AL["Linter: Yellow SGP tax heads-up [new]"]
    A1 --> AH["Best fits: cross-game Good Price first [changed]"]
    A1 --> AO["Optimizer: 1 leg/game default on multi-game [changed]"]
    AW["My wager: entered vs. straight odds"] --> AOut["Payout + SGP haircut receipt [new]"]
  end
```

Keeping the new linter check Yellow and leaving **Parlay grade** untouched beats penalizing SGPs in the letter grade
because it avoids inventing an arbitrary synthetic SGP hold percentage before a book quotes the ticket, preserves clean
historical replays in the Record Book, and stays true to the club's non-lecturing tone. Measuring the haircut directly
from the member's entered wager odds beats trying to predict FanDuel or DraftKings SGP pricing with a copula: it needs
no statistical model, zero external calls, and reports the exact dollars-and-percent cut the book actually charged.
Defaulting multi-game recommendations to one leg per game beats hiding Green stacks everywhere because single-game
slates (TNF, MNF, and custom one-game slips) still get useful correlation feedback when the group intentionally bets one
game.

`complexity: medium` fits because the change coordinates scope-aware rules across the construction linter, highlights
fit ranking, multi-leg combo optimizer defaults, grading docs catalog, and the wager receipt while keeping single-game
slates and multi-game slates cleanly separated. `risk: low` fits because every rule is pure deterministic Go with zero
schema changes, zero external API calls, no changes to existing `Parlay grade` or `Price tag` math, and full coverage
from unit, copy-contract, and handler tests.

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
