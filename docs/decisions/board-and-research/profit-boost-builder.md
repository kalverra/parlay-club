---
id: adr-profit-boost-builder
title: Profit boost builder for DK and FD promos
type: decision
summary: Add a lightweight Boost Goal mode on the pick board and optimizer so players can build, validate, and auto-suggest DraftKings or FanDuel profit-boost parlays in one flow.
area: board-and-research
touched:
    - GLOSSARY.md
    - internal/board
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - glossary
    - routes
    - slips
closed: "2026-12-29"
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

## Overview

### Before

```mermaid
flowchart LR
  PROMO["Player has DK/FD boost rules in their head"] --> BOARD["Pick board & dock (no promo awareness)"]
  BOARD --> OPT["Cleanest builds (leg count & risk only)"]
  BOARD --> PLACE["My wager dialog (manual book & boost %)"]
```

### After

```mermaid
flowchart LR
  WEEK["Week page (+ Use a profit boost)"] -->|"draft or open slip + boost params"| BAR["3-tap Boost Goal bar (book, %, shape, mins, game)"]
  BAR --> STATE["pickState & #pick-state (bb, bp, bt, bl, bo, blo, bg)"]
  STATE --> EVAL["board.EvaluateBoostGoal (rule chips, boosted return, SGP heads-up)"]
  STATE --> OPT["board.OptimizeParlays & SelectHighlights (boost constraints)"]
  EVAL --> DOCK["Dock & tray (live checklist + boosted payout)"]
  OPT --> HI["Cleanest builds (qualifying Red-conflict-free combos)"]
  DOCK -->|"sessionStorage per slip + ?book=&boost="| WAGER["My wager dialog (prefills unsaved wagers)"]
```

## Consequences

- **Easier:** Players turn a DK or FD promo token into live, book-matched eligibility checks and qualifying Cleanest builds in three taps across both solo Draft slips and open group slips, without leaving the pick board or re-entering book and boost % in My wager.
- **Easier:** Boost state lives in short query parameters and `#pick-state`, so normal pick-board URLs stay clean and no database migrations, promo tables, or extra external API calls were needed.
- **Harder:** The pick board, tray mutations, and highlights endpoints now have to preserve `#pick-state` and sync the Boost Goal bar out-of-band (`boost_sync=1`) so swaps and draft commits do not drop an active goal.
- **Harder:** Allowing multi-leg same-game plus cross-game `SGP+` combinations widens optimizer candidate evaluation and requires keeping `MinLegOdd` pruning and pool caps tight.
- **Revisit:** Revisit whether to add real book-side SGP correlation estimates if sportsbooks ever expose them cleanly; straight combined math still overstates SGP odds, so the UI relies on a cushion heads-up note instead.
- **Revisit:** Revisit URL-only state if players ask to share a Draft slip's promo goal across devices or save recurring promo presets beyond the built-in one-tap options.

## Alternatives considered

- **Dedicated "Boost slip mode" alongside Co-Op and Versus:** Rejected because a profit boost is a personal sportsbook token, not a shared club game mode. Storing it as a slip mode would complicate Versus privacy, recurring schedules, and Record Book grouping.
- **Persistent SQLite promo wallet or live promo scraping:** Rejected to stay free-tier friendly and avoid scraping or managing multi-token user inventories. Players tap their own token parameters once per slip.
- **Blocking picks that violate a Boost Goal:** Rejected to keep the app's never-blocking product rule. Every pick stays allowed; the checklist reports pass/fail status and below-floor leg labels without rejecting picks.
- **Separate `wagers.go` handler file for prefill logic:** Not used because wager handlers already live in `internal/web/slips.go`, so prefill was kept there without splitting the file.

## Implementation notes

- **Cross-phase seam fixed in final review:** Highlights initially did not run full-slate `board.OptimizeParlays` for multi-game or 4+ leg Boost Goals and skipped `DRAFT` slips. Routing those cases through `OptimizeParlays` (for both `OPEN` and `DRAFT` slips) was needed so `SGP+` and 4+ leg boosts return qualifying suggestions on the pick board.
- **Single-book nil-quote guard:** Row-to-boost conversion was unified under exported `board.RowToBoostLeg` after review caught nil-quote panics on rows missing either DK or FD pricing.
- **Tray state persistence:** Tray Sync-line, Remove, and Draft-commit actions needed explicit `#pick-state` inclusion so mutations do not drop the active Boost Goal checklist.
- **Straight math vs. book SGP pricing:** Because the app only caches straight leg prices, SGP and `SGP+` tickets that barely clear `MinCombinedOdd` in straight math may fall short once a sportsbook applies its same-game haircut. The UI warns players to leave cushion.
- **Wager prefill limits:** `sessionStorage` handoff is scoped to the browser session and only prefills `book` and `boost_pct` when the member has no saved wager yet. Opening My wager in a different tab or browser loses the prefill.
- **Out-of-band sync parameter:** Applying or clearing a Boost Goal uses a one-shot `boost_sync=1` parameter to swap `#pick-boost-bar` and `#pick-dock` out-of-band without disturbing normal search/filter swaps or polluting `Hx-Push-Url`.
- **Template escaping:** Go's `html/template` escapes `+` as `&#43;` in rendered boost labels and American odds text.

## Follow-ups

- Add an option for a user-editable preview stake in the dock/tray boosted payout preview (the evaluator already supports `EvaluateBoostGoalWithStake`).
- Consider persisting a player's most recent custom Boost Goal defaults in `sessionStorage` or local preferences if weekly promos repeat the same token shape across slips.
- Add end-to-end browser coverage for the Draft commit to My wager `sessionStorage` handoff, including switching books after commit and verifying saved wagers are never overwritten.
