---
slug: profit-boost-builder
status: implementing
created: "2026-12-29"
summary: Add a lightweight Boost Goal mode on the pick board and optimizer so players can build, validate, and auto-suggest DraftKings or FanDuel profit-boost parlays in one flow.
accepted_by:
    - adam
accepted_at: "2026-12-29T16:07:03Z"
area: board-and-research
complexity: medium
risk: medium
---

# Profit boost builder for DK and FD promos

## Context

DraftKings and FanDuel hand out profit boost tokens almost every NFL game day—things like "+25% on a 3+ leg SGP+", "+30%
on a 4+ leg parlay at +400 or longer", or "+50% on a Thursday Night SGP". Players want to use those tokens, so they open
the pick board with a handful of promo rules in their head: which sportsbook, whether the ticket must be an SGP or SGP+,
minimum leg count, minimum combined odds, optional per-leg odds floor, and sometimes a required featured game.

Today, the pick board has no way to express those rules. Players bounce between games, mentally check combined odds in
the dock, realize a leg violates a minimum-odds floor or lacks a second same-game leg for SGP+, and cannot ask Cleanest
builds to suggest qualifying tickets. Profit boosts only appear after the bet is already placed, inside the My wager
dialog.

## Goals and non-goals

**Why now:** Single-player Draft slips, dual-book pricing, and the parlay optimizer already exist. Wiring boost
constraints onto them turns a weekly manual headache into a three-tap workflow with zero extra external API calls.

**Goals:**

- Let a player set a **Boost Goal** on an open pick board or Draft slip (book, boost %, ticket shape: Any / SGP / SGP+,
  minimum legs, minimum combined odds, optional per-leg odds floor, and optional required game), with a "+ Use a profit
  boost" entry point on the week screen.
- Show a live eligibility checklist and boosted payout preview in the pick dock and tray as legs are added or removed,
  plus an upfront SGP payout haircut heads-up when legs share a game.
- Extend Cleanest builds and the parlay optimizer to generate or complete Red-conflict-free tickets that satisfy the
  active Boost Goal using that book's cached prices.
- Carry the chosen book and boost percentage into the My wager dialog when the player places the slip.

**Non-goals:**

- Scraping or syncing live sportsbook promo inventories (players tap their own token parameters).
- Blocking picks that violate a Boost Goal—every pick stays allowed, following the product's never-blocking rule.
- Adding sportsbook checkout integrations or changing how deep-link export works.
- Storing multi-token promo wallets or persistent user promo histories.

## Decision

### Before

```mermaid
flowchart LR
  PROMO["Player has DK/FD boost rules<br/>in their head"] --> BOARD["Pick board & dock<br/>(unaware of promo rules)"]
  BOARD --> OPT["Cleanest builds<br/>(leg count + risk only)"]
  BOARD --> PLACE["Place & log wager<br/>(re-enter book + boost %)"]
```

### After

```mermaid
flowchart LR
  PROMO["3-tap Boost Goal bar<br/>(book, %, SGP/SGP+, mins, game)"]
  BOARD["Pick board & dock<br/>(live checklist + boosted payout)"]
  PROMO --> BOARD
  PROMO --> OPT["Optimizer & Cleanest builds<br/>(filters & completes qualifying tickets)"]
  BOARD --> PLACE["My wager dialog<br/>(prefills book + boost %)"]
```

We will model a Boost Goal as a lightweight, stateless-friendly filter and goal bar attached to the pick board and Draft
slip flow rather than creating a new slip mode or database-heavy promo wallet. Players configure their token in three
taps (presets for common DK/FD promos plus custom values), see live pass/fail rule chips and boosted return in the dock
and tray, and get one-tap qualifying suggestions from the existing parlay optimizer.

A dedicated "Boost slip mode" stored alongside Co-Op and Versus was rejected because a profit boost is a per-person
sportsbook token, not a shared club game mode, and tying it to slip modes would complicate Versus privacy, recurring
schedules, and Record Book grouping. Keeping it as a board/draft goal bar works for both solo Draft slips and group
slips without altering slip lifecycles.

`complexity` is `medium` because the change spans the parlay optimizer's search constraints, dual-book pricing
evaluation, pick-board/tray HTMX state, and wager prefill without introducing new external integrations. `risk` is
`medium` because optimizer constraints and SGP/SGP+ eligibility math affect pick-board rendering and dock/tray
interactions where template and client state need careful end-to-end coverage.
