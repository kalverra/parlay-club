---
slug: line-movement
status: implementing
created: "2026-12-30"
summary: Persist deduplicated pre-game odds history and per-member placement snapshots from existing fetches, and show clear perspective-aware line movement across pick and slip views.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T16:35:41Z"
area: odds-and-refresh
complexity: medium
risk: medium
---

# Track and show line movement

## Context

Today, the odds store keeps only the latest price and line for each market. Historical closing lines are saved only
after games finish, and live probability snapshots start only after kickoff.

While picking or reviewing a slip, people get partial, inconsistent signals: the pick board and tray compare a saved
pick against the latest quote as plain text, open slips show no line movement at all, and pre-kickoff locked slips show
only raw numeric up/down arrows (`↑` / `↓`). A numeric arrow does not tell you whether a move helped or hurt your side
(an Under moving up is easier to hit, while an Over moving up is harder), and nobody can see how a line moved since we
first saw it or how the market shifted after they personally marked a slip placed.

## Goals and non-goals

**Why now:** People want clear context on whether a line is drifting before they pick and after they place a bet,
without burning extra paid odds API credits or adding polling jobs.

**Goals:**

- Record deduplicated pre-game line and price snapshots whenever existing odds syncs write primary markets, spending
  zero extra paid API credits and pruning settled weeks cleanly.
- Capture a per-member placement snapshot of each leg's current line, price, and Hit chance whenever a member marks a
  slip placed (directly or by logging a wager), and clear it when placement is undone or the slip changes.
- Separate pre-placement and post-placement perspectives in one deterministic helper across spreads, totals, moneylines,
  and player props:
  - **Before placing (pick board & unplaced slips):** show neutral market movement from first seen (`Opened → Now`) on
    unpicked rows, and whether the live market is better or worse to buy now than a saved unplaced pick.
  - **After placing (placed slips):** show whether the market moved in your favor or against the number you locked in,
    with before/after lines, prices, and Hit chance as a whole percent beside every price.
- Ignore tiny vig jitter below a meaningful move threshold so badges highlight real shifts instead of noise.
- Render movement through one shared display component across the pick board, open slips, and locked/placed slips
  (keeping public share pages free of per-member placement data).

**Non-goals:**

- Adding new scheduled polling jobs or spending extra Odds API or Parlay API credits.
- Recording tick-by-tick alternate prop ladders or claiming line movement predicts winners or helps beat Vegas.
- Blocking any pick because a line moved, or changing how unplaced consensus lines auto-sync before placement.

## Decision

Record deduplicated pre-game primary-market snapshots inside existing odds writes, and store per-member placement
snapshots when a member marks a slip placed or saves a wager. Feed both into one market-aware, perspective-aware
comparison helper (`better/worse to buy now` before placement; `moved in your favor / against you` after placement), and
render the result with one shared badge-and-detail component across picking and slip views.

### Before

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote only"]
  LATEST --> BOARD["Pick board / tray<br/>(saved-vs-now text only)"]
  LATEST --> OPEN["Open slip<br/>(no movement shown)"]
  LATEST --> LOCKED["Locked slip<br/>(raw numeric ↑ / ↓ only)"]
```

### After

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote"]
  FETCH --> HIST["Pre-game line history<br/>(first seen + deduplicated moves)"]
  PLACE["Member marks placed / logs wager"] --> SNAP["Per-member placement snapshot"]
  LATEST --> CALC["Market & perspective helper<br/>(buy-now vs locked-ticket)"]
  HIST --> CALC
  SNAP --> CALC
  CALC --> UI["One shared movement badge + detail<br/>(pick board, open slip, placed slip)"]
```

**Why this beats alternatives:** Storing every repeated sync tick would bloat SQLite without adding insight, and polling
APIs more often would break free-tier credit guardrails. Storing a single slip-wide placement column would break when
group members place at different times in Co-Op or on private Versus entries. Separating pre-placement and
post-placement perspectives prevents inverted labels where a line moving against a buyer is actually favorable for
someone who already placed earlier.

**Complexity (`medium`):** Coordinating deduplicated pre-game history writes, per-member placement lifecycle hooks
(place, wager save, unplace, edit clear), market-aware perspective math, and one shared UI component across pick and
slip surfaces spans storage, refresh, slips, board, and templates without crossing external API boundaries.

**Risk (`medium`):** Sign-inversion bugs across spreads, overs, unders, and price-only markets—or missed snapshot
cleanup on sandbox reset, rewind, or slip edits—could mislabel moves; table-driven unit tests across every market type
and both perspectives catch logic regressions, while visual readability on narrow phones needs a quick UI check.

**Philosophy check:** It helps friends understand how market prices shifted before and after they bet, framed honestly
around odds and Hit chance rather than predictions. It never nudges bigger bets, explains every move in plain English
with a percent Hit chance beside every price, and never blocks a pick.
