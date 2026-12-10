---
id: adr-higher-leg-eval-scenarios
title: Higher-leg parlay construction scenarios in market evals
type: decision
summary: Expand the offline market eval policy backtests to cover 4-to-6-leg parlay constructions so groups that prefer bigger tickets can see which high-leg shapes hold up best.
area: evals
touched:
    - cmd/eval
    - internal/eval
    - internal/web
    - web/templates
related:
    - analyzer
closed: "2026-12-10"
---

# Higher-leg parlay construction scenarios in market evals

## Context

The offline calibration eval runner and the in-app **Market-Wide Eval** screen already backtest 9 weekly parlay policies
over archived pre-kickoff odds and settled NFL outcomes. Today, those policies focus almost entirely on 2-leg and 3-leg
builds (`2-leg Safe`, `3-leg Balanced`, `3-leg Longshot`, `Cross-game 2-leg`, `Green-stack`, `Red-conflict`,
`Low-hold Game Lines`, `High-hold Props`, and `Chalk Bloat`).

Real friend groups often insist on building 4-, 5-, or 6-leg group parlays so every member gets a leg on the ticket.
Because the current policy backtests stop at 2–3 legs, neither we nor the group can see empirically how 4–6 leg
constructions compare—for example, whether a 5-leg **Safe** low-hold game-line ticket meaningfully outperforms a 5-leg
**Balanced** prop mix, or how much Green stacks vs. cross-game spreads actually shift hit rate and vig drag at higher
leg counts.

```mermaid
flowchart LR
  Archive["Archived Pre-Kickoff Odds + Outcomes"] --> Policies["Weekly Policy Backtester (mostly 2–3 legs)"]
  Policies --> EvalUI["Market-Wide Eval & CLI Report"]
  Gap["4–6 Leg Group Parlay Shapes"] -. "not backtested" .-> EvalUI
```

## Goals and non-goals

**Why now:** Groups trying to break a losing streak without cutting everyone's leg count need evidence-backed
construction guidance for the ticket sizes they actually play, not just 2-leg ideal builds.

**Goals:**

- Add deterministic 4-, 5-, and 6-leg weekly policy backtest scenarios to the offline eval runner covering realistic
  high-leg group constructions:
  - Higher-leg **Safe** vs. **Balanced** vs. **Longshot** mixes (matching the highlights strip's Hit-chance bands and
    `Good Price` guardrails).
  - Higher-leg **Low-hold Game Lines** vs. **High-hold Props** to quantify vig compounding as leg count grows.
  - Higher-leg **Cross-game** spreads vs. **Same-game / Green-stack** hybrids vs. **Red-conflict** builds.
- Surface the expanded scenario comparisons on the **Market-Wide Eval** screen and CLI report alongside existing
  policies, grouped or labeled clearly so phone readers can compare 2–3 leg and 4–6 leg builds at a glance.
- Preserve strict leak-free pre-kickoff replay, deterministic seeding, and zero external API calls.

**Non-goals:**

- Changing **Hit chance**, **Price tag**, **Parlay grade**, or **Construction linter** formulas in this change (any rule
  adjustments informed by the new eval data will be proposed separately).
- Adding predictive ML models or trying to beat closing sportsbook lines.
- Changing how raw odds are fetched or archived.

## Decision

### Before

```mermaid
flowchart LR
  Archive["Archived Pre-Kickoff Slates"] --> Small["2–3 Leg Policy Scenarios (9 policies)"]
  Small --> Report["CLI + Market-Wide Eval Report"]
```

### After

```mermaid
flowchart LR
  Archive["Archived Pre-Kickoff Slates"] --> Small["2–3 Leg Policy Scenarios"]
  Archive --> Large["4–6 Leg Group Construction Scenarios [new]"]
  Small --> Report["CLI + Market-Wide Eval Report (grouped by size)"]
  Large --> Report
```

Extend the existing deterministic weekly policy backtester with a curated set of 4-, 5-, and 6-leg construction
scenarios and present them alongside the existing 2–3 leg policies in the CLI and **Market-Wide Eval** view.

Adding targeted higher-leg policies to the existing policy backtester beats relying on the random 2–6 leg synthetic
**Parlay grade** sweep alone because random sampling mixes markets, holds, and Hit-chance bands together, whereas named
policies isolate the exact trade-offs a stubborn 5-leg group can control (game lines vs. props, Safe vs. Balanced,
cross-game vs. stacked). Running these scenarios offline first before altering analyzer or highlights rules beats
guessing at high-leg suggestions without empirical backing.

`complexity: low` fits because the change follows the established deterministic policy-backtest pattern inside the eval
package and renders additional rows on an existing report surface with no cross-package state transitions. `risk: low`
fits because it is an offline read-only archive computation with no live request or schema impact, verified directly by
deterministic unit tests.

## Overview

```mermaid
flowchart LR
  Archive["MarketSlate archive<br/>(pre-kickoff odds, settled outcomes)"] --> Core["Core policies (9)<br/>2–3 legs"]
  Archive --> Large["Higher-leg policies (8) [new]<br/>4-, 5-, 6-leg groups"]
  Large --> Hybrid["assembleGreenHybridSlips<br/>Green pair + 3 disjoint legs"]
  Core --> Report["Report.PolicyBacktests (17)"]
  Hybrid --> Report
  Report --> Cache["eval_snapshots<br/>SnapshotVersion v2"]
  Cache --> Web["/docs/market-eval<br/>2–3 leg + 4–6 leg groups"]
  Report --> CLI["cmd/eval<br/>2-3 LEG / 4-6 LEG sections"]
```

## Consequences

- **Easier:** Groups that build 4–6 leg tickets can compare the shapes they actually play — 4/5/6-leg Safe, 5-leg
  Balanced, Longshot, Low-hold Game Lines, High-hold Props, and Green-stack Hybrid — on hit %, average payout, ticket
  hold %, Units P/L, and ROI %.
- **Easier:** The vig compounding question now has a direct comparison: 5-leg Low-hold Game Lines versus 5-leg High-hold
  Props use the same leg count, so hold and payout differences come from market mix rather than ticket size.
- **Easier:** Adding another policy is one spec entry plus a key in the report's ordering list; the hybrid helper shows
  how a same-game construct joins the cross-game backtester.
- **Harder:** Any change to the policy catalog or report semantics needs a `SnapshotVersion` bump so persisted
  `eval_snapshots` rows miss and rebuild; otherwise `/docs/market-eval` keeps serving 17-row-era data.
- **Harder:** The 2–3 leg / 4–6 leg boundary lives in both `cmd/eval` and `internal/web` (`corePolicyMaxLegs`), so the
  grouping threshold has to move in two places.
- **Revisit:** Higher-leg coverage is uneven. Only Safe spans 4, 5, and 6 legs; the other constructions exist only at 5
  legs, so leg-count effects and construction effects are partly confounded.

## Alternatives considered

- **Rely on the seeded 2–6 leg synthetic Parlay grade sweep:** Rejected because random sampling mixes markets, holds,
  and Hit-chance bands together. Named policies isolate the trade-offs a group can control.
- **Exhaustive enumeration of 4–6 leg combinations:** Rejected as intractable and dominated by overlapping legs, the
  same reason the existing eval samples rather than enumerates.
- **Adjust Hit chance, Price tag, Parlay grade, or linter rules from the new results in this change:** Deferred. The
  change adds evidence first; rule changes need their own proposal.
- **Manually purge or migrate cached snapshots:** Rejected in favor of bumping `SnapshotVersion` to `v2`, so stale rows
  miss on read and rebuild in the background with no migration step.
- **Render both groups as full tables at 375 px:** Rejected. A nine-column table cannot fit phone width, so the groups
  reuse the repo's existing phone card list below `sm` and a table above it.

## Implementation notes

- **Plan deviation:** The design called for both tables to render cleanly at 375 px. Instead each group shows phone
  cards (`Payout 3.60x`, hold, ROI, Units P/L) below `sm` and a table with a dedicated `Avg payout` column at `sm+`.
- **Bug caught in tests:** The first Green-hybrid filler checked only the current slip's games. That let a later slip
  reuse games from an earlier one in the same week; the filler now also checks the week-wide `usedGames` set, keeping
  hybrid slips disjoint.
- **Report shape:** JSON output stays one flat 17-row slice with the original 9 keys in place, so existing consumers do
  not change. Grouping happens at render time by `LegCount`, which also moves the 4-leg `chalk_bloat` control into the
  higher-leg section.
- **Limits:** Sparse or bye-heavy weeks yield zero 6-leg Safe slips rather than fabricating repeated-game tickets, so a
  zero row means the week did not have enough qualifying games. That zeros-out the weekly denominator the same way
  existing sparse policies already behave.
- **Cache behavior:** A stored `v1` snapshot misses after the bump and rebuilds in the background; until the rebuild
  finishes, the page shows its warming state instead of blocking the request.

## Follow-ups

- Run the expanded report against the production archive and review the 4–6 leg rows; if a construction clearly fails or
  succeeds, propose rule or highlight changes in a separate change.
- Fill the leg-count coverage gap by adding 4- and 6-leg Balanced, Longshot, Low-hold, High-hold, and Green-hybrid
  policies if groups actually play those shapes.
- Add a phone-width visual check for the two policy groups across themes if the responsive card layout regresses.

## Docs checked

- `docs/concepts/analyzer.md`: updated in this change to describe the 4–6 leg policy catalog, the Green-stack Hybrid
  recipe, the Chalk Bloat control, and the grouped CLI and Market-Wide Eval presentation.
