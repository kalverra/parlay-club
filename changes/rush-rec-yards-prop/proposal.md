---
slug: rush-rec-yards-prop
status: implementing
created: "2026-11-28"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-28T17:50:29Z"
area: board-and-research
complexity: medium
risk: low
---

# Add Rush + Rec Yards player prop

## Context

The pick board and research views only show eight player prop markets: passing yards, passing touchdowns, rushing yards,
rushing attempts, receiving yards, receptions, anytime touchdowns, and kicking points. Pass-catching running backs and
gadget receivers often carry their clearest betting market in combined rushing plus receiving yards, which members
currently have to enter by hand as an ungraded `OTHER` leg with no odds, no Build Grade, no live progress, and no
sportsbook export link.

Live Parlay API coverage shows DraftKings publishes 165 NFL markets while FanDuel publishes only 14. Outside of game
lines and our existing props, Rush + Rec Yards is the only standard two-sided Over/Under market quoted by both
DraftKings and FanDuel on Parlay API and supported by The Odds API for lock-time link enrichment. Because Parlay API
bills a flat 3 credits per game for bulk props regardless of how many markets are requested, fetching Rush + Rec Yards
rides in the existing call for zero extra browsing credits.

```mermaid
flowchart LR
  Parlay["Parlay API bulk props (flat 3 credits/game)"] --> Ingest["Odds ingest (8 player props)"]
  Ingest --> Board["Dual-book pick board (DK + FD)"]
  Board --> Slip["Slip, analyzer, live progress, auto-grader"]
  Parlay -. "dropped today" .-> Combo["Rush + Rec Yards (DK + FD quoted)"]
```

## Goals and non-goals

**Goals:**

- Add Rush + Rec Yards as a first-class two-sided Over/Under player prop across odds ingest, the dual-book pick board,
  bet research, slip legs, the analyzer, live progress, auto-grading, and lock-time sportsbook export enrichment.
- Normalize DraftKings and FanDuel market aliases for Rush + Rec Yards into one canonical market with zero extra Parlay
  API credits during browsing or pre-fill.
- Keep The Odds API spend unchanged during browsing, paying 1 enrichment credit only when a locked slip actually
  contains a Rush + Rec Yards leg missing a DraftKings or US FanDuel link.
- Compute Rush + Rec Yards game logs, live progress, and final box-score grading deterministically from existing ESPN
  rushing and receiving yard totals.

**Non-goals:**

- Adding alternate lines or one-sided milestone ladders (such as alt passing or receiving yards), which require
  multi-line storage, new selection identity, and one-sided vig handling.
- Adding "Most to X in the game" leader props, which FanDuel does not publish on Parlay API and The Odds API does not
  carry at all.
- Changing database schemas, credit floors, refresh cadences, or the dual-book DK + FD pick-board rule.
- Training a new historical model artifact before shipping (existing rushing and receiving signals and fallback grading
  cover the market until the next model refresh).

## Decision

Add Rush + Rec Yards as a standard two-sided player prop that rides in the existing flat-cost Parlay API bulk prop fetch
and flows through every existing prop pipeline—board, research, analyzer, live progress, auto-grader, and lock-time link
enrichment—without changing storage schemas or browsing credit spend.

### Before

```mermaid
flowchart LR
  Parlay["Parlay API bulk props (3 cr/game)"] --> Ingest["Odds ingest (8 player markets)"]
  TOA["The Odds API (lock-only enrich)"] --> Ingest
  Ingest --> Pipeline["Board · Research · Analyzer · Live · Grader"]
```

### After

```mermaid
flowchart LR
  Parlay["Parlay API bulk props (3 cr/game, +Rush+Rec Yds)"] --> Ingest["Odds ingest (9 player markets, DK + FD aliases)"]
  TOA["The Odds API (lock-only enrich, +Rush+Rec Yds)"] --> Ingest
  ESPN["ESPN game logs & box scores (rush + rec yds)"] --> Pipeline
  Ingest --> Pipeline["Board · Research · Analyzer · Live · Grader (NEW: Rush + Rec Yds)"]
```

Adding only Rush + Rec Yards beats bundling alternate lines or "Most to X" leader props because it ships a widely quoted
dual-book market for zero extra Parlay API credits and zero schema changes, whereas alt lines require redesigning
selection identity and one-sided vig math for thin two-market FanDuel coverage, and leader props have no FanDuel or Odds
API feed at all. It also beats leaving Rush + Rec Yards as manual `OTHER` picks, since members get full Build Grades,
live stat bars, auto-grading, and deep-linked sportsbook export.

- **Complexity: medium** — The market follows the existing two-sided prop pattern, but it must stay consistent across
  odds ingest, ESPN game logs, the pick board, research, analyzer rules, live progress, auto-grading, and lock-time
  export enrichment so no seam silently drops or misgrades it.
- **Risk: low** — Blast radius is isolated to the new market with no schema migration or browsing budget change, and
  every ingest, board, analyzer, progress, and grading branch is deterministic Go covered by automated unit tests.
