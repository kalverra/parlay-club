---
slug: expand-parlay-api-markets
status: implementing
created: "2026-12-19"
summary: Ingest, display, track, and grade 14 additional box-score-gradable Parlay API NFL player props at zero extra credit cost.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-19T18:55:11Z"
area: odds-and-refresh
complexity: medium
risk: medium
---

# Expand Parlay API prop markets

## Context

Parlay API bills a flat 3-credit cost per game for bulk NFL prop fetches regardless of how many markets we ask for, yet
today we request and accept only 9 player prop markets alongside the 4 game and team markets. On a single Fantasy
Footballers PrizePicks episode from November 5, 2026, 3 box-score-gradable picks (pass completions, longest rush, and
receiving targets) had to be dropped because the app neither ingests nor grades them. Club members browsing the pick
board hit the same gap: popular passing, longest-play, kicking, and defensive props that we can fetch in the same bulk
call are invisible on the board, in live tracking, and in the external picks backtester.

## Goals and non-goals

**Why now:** We just started logging weekly external picks (starting with Fantasy Footballers PrizePicks entries) and
confirmed from Parlay API's live NFL market inventory that 14 additional box-score-gradable player props can ride in our
existing flat-cost bulk call at zero extra credit spend.

**Goals:**

- Request and map the 14 remaining box-score-gradable full-game NFL player props offered on Parlay API, while leaving
  The Odds API per-event fallback and lock-time enrichment market lists unchanged to protect its 500-credit monthly cap.
- Parse the matching stats from ESPN box scores (including fractional half-sacks and passing-scoped interceptions) and
  reuse existing nflverse weekly columns where available, with no database schema migration, so every new market grades
  deterministically in live slips and offline backtests.
- Surface the new markets end to end across the dual-book pick board (adding a Defense category), live progress, Bet
  Research, manual leg entry, seed validation, and the external picks backtester.
- Update the living docs with the expanded market catalog and Parlay API alias mappings.

**Non-goals:**

- Adding these markets to The Odds API per-event fallback or lock-time enrichment requests (which bill one credit per
  returned market; unlinked legs fall back to manual export).
- Player fantasy points: scoring rules differ across DraftKings, PrizePicks, Underdog, and Sleeper (breaking cross-book
  board comparisons), FanDuel does not quote the market on Parlay API, and ESPN box scores omit two-point conversions.
- Longest passing completion (absent from ESPN's passing box score) and passing plus rushing plus receiving yards (not
  offered on Parlay API).
- First/last touchdown scorer props or partial-game period lines (quarters and halves), which require play-by-play
  scoring order or period linescores beyond standard box-score totals.
- Relaxing the DraftKings and FanDuel dual-book pick-board rule, adding SQLite schema migrations, spending extra odds
  credits, or adding scheduled background jobs.
- Adding the line-less `almost_upset` external pick format (better handled as its own small change).

## Decision

Expand Parlay API bulk prop ingestion, ESPN box-score and game-log parsing, grading, live progress, pick-board display,
and external-pick validation to cover 14 additional box-score-gradable NFL player props—passing (completions, attempts,
interceptions, passing plus rushing yards), rushing (longest rush, rushing TDs), receiving (targets, longest reception,
receiving TDs), kicking (field goals made, extra points made), and defense (sacks, solo tackles, tackles plus
assists)—while leaving The Odds API prop lists and SQLite schema untouched.

### Before

```mermaid
flowchart LR
  PARLAY["Parlay API bulk props<br/>(flat 3 credits/game)"] -->|"9 player prop markets"| ODDS["Odds store"]
  TOA["The Odds API event props<br/>(1 credit per market)"] -->|"9 player prop markets"| ODDS
  ESPN["ESPN box score"] -->|"core yard/TD/att/kick stats"| GRADER["Leg grader &amp; live progress"]
  NFLV["nflverse weekly table"] -->|"existing core columns"| EVAL["External picks backtester"]
  ODDS --> BOARD["Dual-book pick board &amp; analyzer"]
  GRADER --> BOARD
  GRADER --> EVAL
```

### After

```mermaid
flowchart LR
  PARLAY["Parlay API bulk props<br/>(flat 3 credits/game)"] -->|"23 player prop markets<br/>(+14 new)"| ODDS["Odds store"]
  TOA["The Odds API event props<br/>(1 credit per market)"] -->|"unchanged 9 markets"| ODDS
  ESPN["ESPN box score"] -->|"expanded stats<br/>(pass, rush, rec, kick, def)"| GRADER["Leg grader &amp; live progress"]
  NFLV["nflverse weekly table<br/>(no schema change)"]
  EVAL["External picks backtester"]
  NFLV -->|"reused columns (+5 markets)"| EVAL
  ODDS --> BOARD["Dual-book pick board &amp; analyzer<br/>(+Defense category)"]
  GRADER --> BOARD
  GRADER --> EVAL
```

This beats three obvious alternatives:

- **Requesting the new markets from The Odds API too:** Burns scarce credits per event on a 500-credit monthly budget
  for markets Parlay API already includes at a flat rate.
- **Adding grading-only support for external picks:** Leaves dual-book props invisible on the live pick board and
  forfeits pre-kickoff CLV tracking even though fetching them from Parlay API costs nothing extra.
- **Bundling fantasy points or longest completion:** Forces per-book scoring profiles that break cross-book board
  comparisons, or fragile play-by-play text parsing for stats absent from ESPN box scores.

`complexity` is `medium` because the change keeps one 14-market addition consistent across enumerated seams in odds
ingestion, ESPN parsing, grading, live progress, dual-book board categories, analyzer hold baselines, web views, seed
validation, and the external picks backtester. `risk` is `medium` because widening live prop ingestion and box-score
parsing (including fractional sacks and group-scoped passing interceptions) touches settlement math and live board
filtering where a bad alias or missed seam can misgrade legs or drop markets unless caught by fixture tests and review.
