---
slug: clean-slate-grading
status: implementing
created: "2026-11-30"
summary: Replace Build grades with a colored Hit chance percent and an A–F Value grade per leg, an A–F Parlay grade with sweat pacing, and a separate construction linter, all from odds math that never grades on win probability.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-30T21:30:00Z"
area: analyzer
replaces:
    - one-parlay-grade
    - leg-fit-grades
    - market-grounded-grades
    - grading-model-v2
    - slip-build-grades
    - parlay-aware-grades
    - injury-aware-grading
    - nfelo-signals
    - market-wide-grading-eval
    - grading-results
amends:
    - architecture
    - glossary
complexity: high
risk: high
---

# Clean-slate grading: risk, value, and a construction linter

## Context

Grading grew one layer at a time, and the layers now blur together. A single leg on a slip can show a letter, a `+`/`-`
suffix, a two-word descriptor, a role chip, up to three signal pills, a Heads up line, a Model lean line, and warning
cards. The slip adds a Reach chip and an On pace chip. Nobody can say in one sentence what a letter means.

The meanings are muddied in three ways:

- **Chance leaks into quality.** Reach charges three points per halving of hit chance, so a fun `+250` leg or a six-leg
  ticket loses letters for being a longshot. That pushes people toward `-500` favorites, which are the worst parlay legs
  there are.
- **Conflicts hide inside letters.** Leg fit caps a leg at C when it fights another leg, so a bad pairing shows up as
  two mediocre letters instead of one clear "these two legs disagree."
- **A model sits behind the market.** The prop model, copula, real-line gate, nfelo, and nflverse overlays try to
  second-guess Vegas. That is not our job, and it costs a Python training pipeline, an embedded artifact, and an eval
  suite to keep honest.

Today's shape:

```mermaid
flowchart LR
  Odds[multi-book odds] --> FairRef[fair reference]
  Model[prop model + copula + gate] --> Engine
  Feeds[nfelo, nflverse, weather, injuries, game logs] --> Overlays[context overlays]
  Feeds --> Rules[18 warning rules]
  FairRef --> Engine[EngineV2: price + script + reach + cap]
  Overlays --> Engine
  Rules --> Engine
  Engine --> Fit[leg fit + roles]
  Engine --> Diag[descriptor, signal pills, context notes, nudge]
  Engine --> OnPace[Reach + On pace chips]
  Fit --> UI[one crowded leg badge]
  Diag --> UI
  OnPace --> UI
  Rules --> UI
```

### What our data supports

An audit of the feeds sets what each new factor can lean on:

- **Game lines** arrive from about nine US books per game, including LowVig and BetOnline. Two-way prices and three-book
  consensus exist for nearly every spread, total, and moneyline. Pinnacle and Circa are configured as sharp tiers but
  the free feeds do not return them.
- **Standard props** arrive two-way (over and under) from several books. Alt lines are filtered out.
- **Anytime touchdowns** are one-way only, so their hold must come from a market-type baseline.

So vig-adjusted chance, hold, and price against consensus work today for almost every leg. Only anytime touchdowns need
the fallback.

## Goals and non-goals

**Goals:**

- Each leg shows two pills: a descriptive **Hit chance** (a plain percent such as `29%`, tinted by how likely it is) and
  an evaluative **Value grade** (`A`–`F`) that answers "does this leg earn its spot on a parlay?"
- The ticket shows a **Parlay grade** (`A`–`F`) that answers "is this cleanly built?" plus ungraded **Sweat pacing** ("3
  Early · 2 Late · 1 SNF").
- A **construction linter** names the exact legs that fight (Red), over-concentrate (Yellow), or stack well (Green).
- No grade ever reads raw win probability. A fair `+250` leg can grade A. A `-500` leg grades poorly for adding almost
  nothing.
- Every scoring rule emits its own explanation (code, label, impact, detail), and the dropdowns render those directly,
  so the math and the copy cannot drift.
- A leg's Value grade is the same letter on the board, in research, and on the slip.
- Factual context (weather, injury status, recent game logs, matchup ranks) moves to the leg's research page as plain
  information, since the line already prices it in.

**Non-goals:**

- Predicting winners, building projections, or training any model.
- Blocking a pick or a ticket. Every surface stays advisory.
- Bankroll advice, +EV lectures, or "bet fewer legs" copy.
- New odds sources, sharp-book subscriptions, or more API credits. Price against consensus uses the books we already
  ingest.
- Persisting a history of old Build grades. Settled slips re-grade under the new rules.

## Decision

Tear the grading stack down and rebuild it as one small pure-Go engine with three outputs that never feed each other's
letters except in one place: Red conflicts drag the Parlay grade, and the drag points at the linter.

**Before:**

```mermaid
flowchart LR
  Feeds[odds + model + context feeds] --> Engine[EngineV2]
  Engine --> Badge[one badge per leg: letter, descriptor, role, pills, lean]
  Engine --> Slip[slip letter + Reach + On pace]
  Engine --> Warn[18 mixed warnings]
```

**After:**

```mermaid
flowchart LR
  Odds[multi-book odds] --> Math[odds math: implied, de-vig, hold, consensus]
  Math --> Risk[Hit chance pill - percent, tinted]:::new
  Math --> Value[Value grade pill A–F]:::new
  Value --> Parlay[Parlay grade A–F]:::new
  Lint[construction linter: Red / Yellow / Green]:::new --> Parlay
  Kickoffs[kickoff times] --> Sweat[Sweat pacing - ungraded]:::new
  Risk --> Receipt[explanation receipts]:::new
  Value --> Receipt
  Parlay --> Receipt
  Lint --> Banners[linter banners naming legs]:::new
  Context[weather, injuries, logs, ranks] --> Research[research page info]
  classDef new stroke-width:3px
```

**How each surface scores, in brief.**

- **Hit chance** shows the leg's vig-adjusted chance as a rounded percent (raw implied when only one side is quoted),
  tinted along a sequential scale from likely to long. The tint describes; it never reads as good or bad. Its receipt
  gives the chance, the payout multiplier the leg adds, and its role on the ticket. Tint breakpoints are set in the
  design.
- **Value grade** starts from a clean score and applies four factors: a heavy chalk tax for legs past about `-250`, a
  hold drag scaled from the market's real hold (or a market-type baseline when one-way), a key-number bonus or ding for
  spreads around 3 and 7, and a bonus or ding for price against consensus. Hit chance never enters.
- **Parlay grade** combines the average leg Value grade, a bloat check (many legs for a weak payout), cumulative hold
  drag across the legs, and a clear penalty for unresolved Red conflicts.
- **Sweat pacing** buckets legs by kickoff slot (Thursday, Early, Late, SNF, Monday, and others) and adds an
  informational note for a stray prime-time leg or an all-early ticket.
- **Linter** runs deterministic rules over leg pairs and groups. Red covers opposite scripts and combos the books
  refuse. Yellow covers blast radius, such as three or more legs in one game or several touchdown scorers on one team.
  Green covers correlated stacks and adds a note that books haircut same-game payouts.

**What we keep and repoint.**

| Today | Becomes |
| ----- | ------- |
| Odds math, fair reference, sharp and consensus benchmarks | Vig-adjusted chance, hold, and price vs. consensus |
| `chalk` and `hook` rules | Chalk tax and key-number factors in the Value grade |
| Correlation rules (`trailing_rb`, `total_contradiction`, `blowout_passing`, both stacks) | Linter Red and Green rules |
| Sportsbook combo rules | Linter Red ("books won't combine these") |
| Correlation tax figure | The linter's same-game haircut note |
| Grade drawer shell and A–F color tokens | The dropdown receipts |
| Cleanest builds highlights | Ranked by Value grade, filtered by the linter |
| Process vs. Outcome on the Record Book | Reads the Parlay grade |
| Research page | Gains the weather, injury, game-log, and matchup facts |

**What we delete.** Build grade, `+`/`-` subdivisions, descriptors, Reach, On pace, leg fit, leg roles, signal pills,
"Why the line is here" notes, cleanup nudges, context overlays, model lean, the real-line gate, the prop model and its
offline training pipeline, the copula, `EngineV1` and its rubric, the nfelo source, the win-prediction evals and the
Grading Results view, and every context warning (`wind`, `fake_weather`, `total_key_number`, `qb_drag`, `median_trap`,
`tough_matchup`, `shrinking_role`, `pace_clash`, `td_spike_risk`). nflverse and ESPN data stay because the research page
shows them.

**Why this beats the alternatives.** Patching the current engine (dropping Reach, relabeling roles) keeps the leg-fit
coupling and the model, so meanings would muddy again. Keeping one combined letter per leg cannot separate "is this
likely" from "is this good value," which is the core confusion. A standalone Value grade also means one letter per leg
everywhere, which removes the hardest invariant in today's code.

**Ratings.** Complexity is `high` because the engine is rebuilt from scratch while board, research, slips, highlights,
the Record Book, and the docs hub all consume it, and dead references to removed concepts are easy to leave behind. Risk
is `high` because most of the change lands in phone UI that tests only partly cover, it deletes a large body of code and
a data source, and it changes the grade every settled slip shows.

**Doc amendments.** `architecture` changes because the analyzer's responsibility shrinks to odds math plus a linter and
the model module leaves the system. `glossary` changes because Build grade, Grade breakdown, Price efficiency, Reach, On
pace, Leg fit, Leg role, Model lean, and Real-line gate are removed, Fair reference and Process vs. Outcome are
redefined, and Hit chance, Value grade, Parlay grade, Sweat pacing, and Construction linter are added. The product-rule
example in `AGENTS.md` ("22 mph winds in Buffalo") also moves to a linter example, since wind leaves the analyzer.

**Left to the design.** Hit chance tint breakpoints, factor weights, and letter bands; the hold baselines per market
type; the kickoff slot rules; how the Record Book reconstructs a pre-kickoff Parlay grade once the eval suite is gone;
and the phase order for deleting code without breaking a deploy.
