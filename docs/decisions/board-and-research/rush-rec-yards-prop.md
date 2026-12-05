---
id: adr-rush-rec-yards-prop
title: Add Rush + Rec Yards player prop
type: decision
summary: Add Rush + Rec Yards player prop
area: board-and-research
touched:
    - internal/analyzer
    - internal/board
    - internal/db
    - internal/eval
    - internal/grader
    - internal/ingest/espn
    - internal/ingest/odds
    - internal/modelv2
    - internal/progress
    - internal/sandbox
    - internal/seed
    - internal/web
    - web/templates
related:
    - analyzer-rules
    - data-sources
    - odds-math
    - slips
closed: "2026-11-28"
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

## Overview

```mermaid
flowchart LR
  Parlay["Parlay API /props (flat 3 credits/game)"]
  Parlay -->|"FD: player_rush_reception_yds<br/>DK: player_rushing_+_receiving_yards"| Norm
  Norm["ingest alias normalization"]
  TOA["The Odds API (lock-only enrich)"] -->|"player_rush_reception_yds"| Norm
  Norm --> Store[("odds table<br/>no migration")]
  Norm --> Key["apiMarketKeys -> player_rush_reception_yds"]
  Store --> Board["Dual-book board<br/>Rushing chip, 120-yd scale"]
  Store --> Analyzer["Analyzer v1/v2, combo rules, copula proxies"]
  Store --> Web["Research, prop pills, protection, leg form"]
  Store --> SlipExport["Locked-slip export link enrich"]
  Key --> SlipExport
  ESPN["ESPN game logs + box scores<br/>rush yds + rec yds"] --> Research["Research chart series"]
  ESPN --> Live["Live progress (cv 0.40, non-monotonic)"]
  ESPN --> Grade["Auto-grade from box score"]
  ESPN --> Replay["Eval replay (nflverse L5 fallback)"]
  Seed["Seed / history loader allowlist"] --> Store
```

`RUSH_REC_YDS` (`Rush + Rec Yds`) shipped as a first-class two-sided player prop. DraftKings and FanDuel raw keys
collapse onto one canonical market at ingest, so the dual-book board pairs their quotes with no extra Parlay API credits
and no The Odds API spend outside the existing lock-time enrichment. Rush + receiving yard totals come from the same
ESPN game logs and box scores that already feed the other yardage markets, so research, live bars, grading, and replay
needed no new provider. Nothing changed in the schema, credit floors, or refresh cadence.

## Consequences

- Easier: members pick Rush + Rec Yds like any other prop, with Build Grade, live progress, auto-grading, and a
  sportsbook export link, instead of hand-entering an ungraded `OTHER` leg.
- Easier: browsing cost stays flat. The market rides the existing bulk `/props` call, and The Odds API is only touched
  at lock and only for a leg still missing a DraftKings or `42.*` FanDuel link.
- Easier: one canonical market key survives four raw book keys. Alias mapping at ingest is what lets DraftKings and
  FanDuel quotes meet on the board, and tests pin both directions (`propsMarkets`/`propMarketAliases` in,
  `apiMarketKeys` out).
- Easier: `espn.GameLog`, the grader, live progress, and eval replay all derive the market from `rushYds + recYds`, with
  a missing column counted as zero, so one box score feeds every downstream view.
- Harder: market support is a scattered set of enumerated seams, not one registry. A new market means touching ingest
  aliases, the sandbox mirror, `db`, ESPN, grader, progress, eval, board, analyzer, modelv2, web handlers, the leg-form
  template, and now the seed allowlist. Missing a seam either hides the market silently or rejects a leg loudly.
- Harder: a raw book key change drops the market from the dual-book board with no error. The only trace is the raw
  payload in `api_responses` / `api_bodies`.
- Revisit: `analyzer.MatchupDefenseRank` sends the market through the rush split only, so matchup and smash-spot badges
  ignore pass defense on a receiving back's combined line.
- Revisit: the v2 model has no trained tree for the market. It prices from the de-vigged anchor plus copula proxies, so
  any edge it shows is inherited from the components rather than modeled directly.
- Revisit: live progress uses `cv: 0.40`, picked between standalone rushing (`0.45`) and receiving (`0.50`). That number
  is reasoned, not fitted.

## Alternatives considered

- Bundle alternate lines and one-sided milestone ladders. Rejected: alt lines need multi-line storage, new selection
  identity, and one-sided vig math, while FanDuel publishes only a thin set of markets on Parlay API, so the payoff is
  small against a large redesign.
- Add "Most to X in the game" leader props. Rejected: FanDuel does not publish them on Parlay API and The Odds API does
  not carry them at all, so there is no dual-book feed to pair.
- Leave Rush + Rec Yds as a manual `OTHER` leg. Rejected: members lose odds, Build Grade, live progress, auto-grading,
  and export links, which is the whole point of first-class market support.
- Add a dedicated "Combo" category chip. Rejected: a ninth chip crowds the 375px phone chip bar for a market mostly
  quoted on running backs. Grouping under Rushing keeps the bar compact; player and grade grouping still surface the
  WR/TE cases.
- Retrain the v2 artifact before launch. Rejected: the artifact already supports markets with no dedicated GBDT tree
  (`RUSH_ATT`, `KICKER_PTS`) through anchor pricing, copula proxies, and L5 overlays. Training can follow once archived
  `RUSH_REC_YDS` history exists.
- Treat the market as a receiving market in board signals. Rejected: the receiving branch would pair a combined-yards
  prop on the underdog team with a favorite spread, which is the wrong game script.
- Build a position-aware rush/pass matchup split for the analyzer. Rejected for now: the analyzer has no such split, and
  inventing one for a single market would be a larger, unproven change. The rush split is the documented simplification.

## Implementation notes

- The design named seams that do not exist. There is no `isRushMarket` helper in `internal/analyzer`; rush membership
  lives in `rushOver`, `MatchupDefenseRank`, `resolveLegRole`, and the v2 script-fit switch. The replay helper is
  `buildNFLversePlayerGames`, not `buildPlayerGameLog`. Both were corrected in the design during their phases.
- The seed loader keeps its own market allowlist in `internal/seed` that the design never listed. Round 1 shipped the
  market everywhere except that allowlist, so a seed or history file with a `RUSH_REC_YDS` leg failed validation with
  "is not a market the app knows". The allowlist now includes the market and `TestLoadAcceptsARushRecYdsLeg` loads a
  real leg end to end. Any future market addition must touch `knownMarket` too.
- The sandbox props fixture has no rush + rec rows, so replay proves the `/props` market filter but never exercises the
  alias pair through the board. Alias parsing is covered directly by ingest unit tests.
- Copula proxies are approximations: RB1/RB2 fall back from `RUSH_YDS` to `REC_YDS`, WR/TE use their own receiving node
  and then `RB1_RUSH_YDS`, and QB uses `GAME_TOTAL`. A same-player `RUSH_REC_YDS` plus `RUSH_YDS` pair correlates
  positively (0.5 at the current loading), which raises joint probability rather than tripping a conflict warning.
- `RUSH_REC_YDS` grades and tracks live but is non-monotonic on purpose: a negative play has to be able to pull the
  combined total back down.
- Line prominence uses a 120-yard scale, and protection treats an Over as an RB leg, matching how the existing yardage
  markets size and qualify.
- `docs/concepts/slips.md` sits at a 620-line budget after the new market row and category note, so the next addition
  there needs a trim.

## Follow-ups

- Add `RUSH_REC_YDS` rows to `internal/ingest/odds/testdata/props_sample.json` so sandbox replay covers alias
  normalization and dual-book pairing end to end, not just the market filter.
- Train or attach a dedicated v2 GBDT tree for `RUSH_REC_YDS` once a season of archived history accumulates, then drop
  the anchor-and-copula fallback assumption and re-check the `MatchupDefenseRank` simplification.
- Give the analyzer a position-aware or rush/pass blended matchup rank so a receiving back's combined line is not scored
  on rush defense alone.
- Fit the live-progress variance for the market against graded outcomes, comparing `0.40` to the `0.45`/`0.50` used by
  its components, and adjust `propSpecs` if the fitted value differs.
- Reconsider including the market in `board/signals.go` `isReceivingMarket` once a script-aware pairing exists, so
  underdog receiving backs are not forced through the rush branch.
- Watch DraftKings and FanDuel raw keys for the market in `api_responses`. If a key changes, both books still quote it
  but the dual-book board drops it silently; a periodic check that the market survives ingest would catch the drift.
