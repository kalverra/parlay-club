---
id: adr-clean-slate-grading
title: 'Clean-slate grading: risk, value, and a construction linter'
type: decision
summary: Replace Build grades with a colored Hit chance percent and an A–F Value grade per leg, an A–F Parlay grade with sweat pacing, and a separate construction linter, all from odds math that never grades on win probability.
area: analyzer
touched:
    - .dockerignore
    - .gitattributes
    - .github/workflows
    - .gitignore
    - AGENTS.md
    - ARCHITECTURE.md
    - GLOSSARY.md
    - cmd/eval
    - cmd/server
    - good-vibes.toml
    - internal/analyzer
    - internal/auth
    - internal/board
    - internal/db
    - internal/db/migrations
    - internal/eval
    - internal/eval/testdata
    - internal/ingest/nfelo
    - internal/ingest/nfelo/testdata
    - internal/modelv2
    - internal/modelv2/artifacts
    - internal/modelv2/testdata
    - internal/parlay
    - internal/refresh
    - internal/replay
    - internal/sandbox
    - internal/web
    - mise.toml
    - ml
    - ml/reports
    - ml/tests
    - plan
    - scripts
    - web
    - web/static
    - web/tailwind
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - architecture
    - archive
    - archive-size
    - data-refresh
    - data-sources
    - docs-hub
    - glossary
    - local-dev
    - odds-math
    - record-book
    - routes
    - sandbox-replay
    - schema
    - slips
replaces:
    - adr-one-parlay-grade
    - adr-leg-fit-grades
    - adr-market-grounded-grades
    - adr-grading-model-v2
    - adr-slip-build-grades
    - adr-parlay-aware-grades
    - adr-injury-aware-grading
    - adr-nfelo-signals
    - adr-market-wide-grading-eval
    - adr-grading-results
closed: "2026-12-01"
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

## Overview

Grading is now one pure-Go pass over odds and kickoffs. The model, nfelo, and the eval suite are gone. Each leg shows a
Hit chance percent and an A–F Value grade; each slip shows an A–F Parlay grade, a sweat-pacing line, and Red, Yellow,
and Green construction banners. The Record Book replays the same review over archived pre-kickoff odds.

```mermaid
flowchart LR
  subgraph before [Before]
    OB[odds + model + nfelo + context feeds] --> EB["EngineV2 / EngineV1"]
    EB --> BD["one leg badge: letter ± suffix, descriptor, role, signal pills, model lean"]
    EB --> SB["slip letter + Reach + On pace"]
    EB --> WB["18 mixed warnings"]
    EB --> VB["eval: metrics, gates, exports, Grading Results"]
  end
  subgraph after [After]
    OA[multi-book odds + kickoffs] --> MA["odds math: implied, de-vig, hold, median book"]
    MA --> HA["Hit chance pill (tinted percent)"]
    MA --> VA["Value grade pill (A–F)"]
    HA --> RA["LegReport"]
    VA --> RA
    LA["construction linter: Red / Yellow / Green"] --> PA["Parlay grade (A–F)"]
    VA --> PA
    RA --> SA["ReviewSlip: pills, receipts, pacing line, banners"]
    PA --> SA
    PA --> RP["replay: Record Book + Process vs. Outcome"]
  end
```

## Consequences

- **Easier:** one letter per leg means the board, explorer, research page, slip, tray, highlights, and Record Book can
  never disagree about a leg. There is no reach cap or fit cap left to reconcile.
- **Easier:** math and copy have one home. A scoring row or lint finding carries its own sentence, so `review.go` maps
  fields and a missing word is a compile error rather than a copy drift.
- **Easier:** a new scoring or lint code is documented and tested by adding one `Catalog()` entry, because the
  `/docs/grading` handler test walks the same slice the engine scores from.
- **Easier:** deploys are Go-only. No Python training pipeline, no embedded model artifact, no gate files, no benchmark
  CI step, and no `cmd/eval` to keep aligned with the engine.
- **Easier:** a Record Book cache miss loads only the games, pre-kickoff odds, and roster positions `ReviewSlip` reads.
- **Harder:** every settled slip re-grades under the new rules, so past Process vs. Outcome stamps change and old Build
  grade comparisons are meaningless. That is intended, and the release note should say it.
- **Harder:** a Value letter now depends on measured market depth. A stale or one-off book price can move a letter, and
  a one-book line still earns a letter with an info-only row.
- **Harder:** any new analyzer leg must pass through `FillPositions` before `Lint`, or the position-based rules quietly
  stop firing. Nothing fails loudly when a position is missing.
- **Harder:** the outside-number seam is gone. If a future feature wants a projection, nfelo, or a model lean, it is a
  new source and a new design, not a field to re-enable.
- **Revisit:** whether the human implied percentage should keep sitting beside the Hit chance pill, whether thin markets
  belong in "cleanest builds", and whether highlights combos should pay for pacing they never render.

## Alternatives considered

- **Patch the old engine instead of rebuilding.** Dropping Reach and relabeling roles would keep the leg-fit coupling
  and the model, so the same three confusions would grow back. Rewriting in place also meant every caller kept importing
  `analyzer`, so imports never churned.
- **Build the new engine in a new package.** A cleaner import graph, rejected because board and research already share
  `analyzer`'s loaders and the old files could go one at a time instead.
- **Keep a `GradingEngine` interface for future versions.** Nothing needs two engines once evals are gone; the interface
  was the only reason `EngineV1` was still compiled.
- **Keep one combined letter per leg.** It cannot separate "is this likely" from "is this good value", which was the
  core complaint, and it forced the hardest invariant in the old code.
- **Freeze grades at lock time in SQLite.** It would save the replay, but the backfill needs the replay anyway, and the
  cache already absorbs repeats per group.
- **Model same-game payouts.** That needs the copula this change removes. Bloat and vig stack read the legs' own prices,
  and a Green finding plus one sentence carries the haircut instead.
- **Add a second return value to `BuildSharpLineBenchmarks` for `MarketQuote`.** Rejected for a sibling
  `BuildMarketQuotes`, which keeps every existing sharp-benchmark caller and test untouched.

## Implementation notes

- The design's arithmetic was wrong in two places and the code follows the corrected math. Stacked worst-case factors
  bottom out at 16, not 26, so no clamp row exists. Seven `+280` legs take a 12-point bloat charge; the −15 cap starts
  at eight legs.
- The `−6.5` favorite threshold is `line <= -6.5`, so exactly `−6.5` fires, and the key-number verdict names the key it
  actually sits on rather than always saying 3.
- `vig_stack` rounds a hold just over 25% up to the first charged point, so 26.5% fires instead of truncating to zero.
- Positions are copied onto analyzer legs at the construction point rather than by the loaders, because
  `LoadSlipSignals` and `LoadBoardSignals` return games and stats. Any new construction path has to do the same.
- The highlights combo pool is A Value legs only, so the old B-grade stack-partner path went away. A bare spread with no
  two-way quote now grades A on an info row, which puts thin game lines in the clean strip.
- Removing nfelo cascaded past the ingest, refresh, and store layers into the analyzer, replay, and research readers,
  because their fields could not render once the store methods were gone.
- Delivering the app still costs a full replay on a Record Book cache miss: opening one slip replays its whole group and
  season to read a letter.
- A construction chip for a friend's leg in the tray points at a leg id that only exists for your own legs, so it
  renders but does not scroll.
- Pacing copy is generic past the design's examples: one outside leg "waits for Thursday night" or "the weekend", and
  two outside legs on different days "wait for other days". A leg with no game or a zero kickoff is skipped in pacing
  but still grades, and a one-leg slip shows a 100% payout share because that leg is the ticket.

## Follow-ups

- Remove the human implied percentage from the research bet row, the board row, and the slip summary now that the Hit
  chance pill carries the same number, or state in the docs why both stay.
- Run the 375 px sandbox pass over the slip, tray, board, research page, and Record Book in light and dark themes: open
  every receipt, tap each banner chip, and confirm the four chance tints stay distinct.
- Trim the ignored `PlayerStats` parameter from `board.Explore` and update its callers and tests so the signature stops
  advertising a stats map it no longer reads.
- Give highlights combos a parlay-only path that skips pacing, keeping `TestSelectHighlightsFitLatencyBudget` green as
  the pool grows.
- Point a tray construction chip at a friend's leg, or drop the chip when that row is not on screen, so every named leg
  scrolls somewhere.
- Decide whether a one-book price should be eligible for "cleanest builds", or add a market-depth row so an A on a thin
  line is visible in the receipt.
- Clear the 76 `good-vibes docs lint` warnings that predate this change (missing ADR closed dates and the front matter
  in `history-file.md` and three runbooks), and list `0025_drop_nfelo.sql` in the schema doc's migration list.
