---
slug: line-movement
status: proposed
created: 2026-12-30
summary: Persist pre-game odds movement snapshots from existing fetches and show whether lines moved for or against a pick from first seen and since placement.
complexity: medium
risk: medium
area: odds-and-refresh
---

# Track and show line movement

## Context

Today, the odds store keeps only the latest price and line for each market. Historical snapshots are recorded only after
games finish, and live probability snapshots start only after kickoff. While picking or reviewing a slip, people can
only see a plain comparison between their saved slip line and the latest cached quote. They cannot see how a line moved
since we first fetched it, how it moved after they placed the bet, or whether that move helped or hurt their side.

## Goals and non-goals

**Why now:** People want clearer context on whether a line is drifting for or against their pick while building and
after placing a slip, without burning extra paid odds API credits.

**Goals:**

- Record lightweight pre-game line and price snapshots from already-scheduled or cached odds fetches (no extra paid API
  calls).
- Capture a leg's line and price when the slip is marked placed, so post-placement movement can be measured cleanly.
- Show movement direction plainly across spreads, totals, moneylines, and props — framed neutrally (for example, "Moved
  in your favor" / "Moved against you" with before/after values and hit chance as a percent).
- Surface concise movement indicators while picking, on the open slip, and on locked or placed slips using one shared
  display component.

**Non-goals:**

- Adding new scheduled polling jobs or spending extra Odds API or Parlay API credits.
- Claiming line movement guarantees wins or helps beat Vegas.
- Blocking any pick because a line moved.

## Decision

Record deduplicated pre-game odds snapshots whenever existing odds syncs write new lines, and store placement snapshots
when a bet is marked placed. Derive a single direction label (favorable, unfavorable, or neutral) from simple
deterministic rules per market type, and render that indicator uniformly on pick rows, slip legs, and placed slips.

### Before

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote only"]
  LATEST --> PICK["Pick board / slip"]
  PICK --> DRIFT["Slip-vs-now text only"]
```

### After

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote"]
  FETCH --> HIST["Pre-game line history (first seen + changes)"]
  PLACE["Mark placed"] --> SNAP["Placement snapshot"]
  LATEST --> CALC["Direction helper (for / against / flat)"]
  HIST --> CALC
  SNAP --> CALC
  CALC --> UI["Unified move badge + detail on pick & slip"]
```

**Why this beats alternatives:** Storing full tick-by-tick duplicates would bloat SQLite without adding insight, while
polling APIs more frequently would violate free-tier credit guardrails. Piggybacking on existing fetches keeps cost at
zero while capturing meaningful moves.

**Complexity (`medium`):** This adds a snapshot table, placement capture hooks, market-aware direction math, and one
shared indicator across picking and slip views while respecting existing free-tier fetch boundaries.

**Risk (`medium`):** Subtle sign-inversion bugs can mislabel a spread, total, or prop move as favorable when it moved
against the bettor, so deterministic table-driven tests across every market type are required to catch regressions.

**Philosophy check:** It helps friends understand how market prices shifted before and after they bet, framed honestly
around odds and hit chance rather than predictions. It never nudges bigger bets, explains moves in plain words, keeps
every price paired with a percent hit chance, and never blocks a pick.
