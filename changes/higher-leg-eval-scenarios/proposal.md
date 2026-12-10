---
slug: higher-leg-eval-scenarios
status: implementing
created: "2026-12-10"
summary: Expand the offline market eval policy backtests to cover 4-to-6-leg parlay constructions so groups that prefer bigger tickets can see which high-leg shapes hold up best.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-10T18:48:29Z"
area: evals
complexity: low
risk: low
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
