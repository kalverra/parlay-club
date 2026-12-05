---
id: adr-market-grounded-grades
title: Ground Build Grades in market facts and real data
type: decision
summary: Build Grades score only what the market and the slip can show, the prop model speaks as a labeled lean until it beats real sportsbook lines, and every model metric names the real data behind it.
area: analyzer
touched:
    - GLOSSARY.md
    - cmd/eval
    - internal/analyzer
    - internal/board
    - internal/eval
    - internal/modelv2
    - internal/modelv2/artifacts
    - internal/modelv2/testdata
    - internal/web
    - ml
    - ml/reports
    - ml/tests
    - web/static
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - docs-hub
    - glossary
    - local-dev
    - odds-math
    - record-book
    - slips
closed: "2026-11-29"
---

# Ground Build Grades in market facts and real data

## Context

The Build Grade is meant to help friends pick good legs and parlays and explain why. It is not meant to beat Vegas yet.
The glossary says so: a Build Grade "measures structural quality, not predictive edge over Vegas." The engine does the
opposite. The letter mostly turns on whether our prop model's hit chance beats the posted price, and that model has
never been tested against a real sportsbook line.

An audit that ran ordinary legs through the active engine found five problems.

**1. Prop letters are model-vs-book bets.** For a receiver averaging 60 receiving yards with no sharp line at the same
number, the grade swings from A to F as the line moves 10 yards:

| Line | Over -115 | Under -115 |
| ---- | --------- | ---------- |
| 44.5 | B 79      | C 63       |
| 54.5 | D 52      | A 87       |
| 59.5 | F 47      | A 87       |

The copy says "Paying -115 vs. fair price near +350 — steep juice," which states the model's opinion as a price fact.
The "Cleanest builds" highlights pick A-grade legs, so the app pushes these model-edge plays first.

**2. The model's "beats market" claim rests on a made-up market.** The distribution models train on real nflverse
outcomes, and that part is sound. But the market baseline, the prop lines used for evaluation, the market blend weight,
and the calibrator all come from a synthetic market. That market is a curve built from the same recent-usage averages
the model uses as inputs, at lines set to 0.72×, 1.0×, and 1.32× of the player's average. The reported win (log loss
0.604 vs. 0.625) shows the model beating a simpler copy of itself. All seven markets' blend weights landed on 0.70, the
bottom of the allowed range, so the tuner wanted less market weight than it was allowed. The real-line check that
matters, the eval suite's "Beating Vegas" gate (250 or more settled samples with positive log-loss skill and positive
flat ROI), does not stop the model from moving letters.

**3. Missing data grades as an F.** A prop leg with no player stats still gets a model prediction (about 24% for a
typical receiving over). Its Price & Vig pillar falls to 0, and the leg reads "F · Vig Trap."

**4. Game-line grades barely move.** A fair -110 spread, the same spread at +100, a -300 favorite, and a +250 underdog
all grade B 76–81. Three pillars rarely leave their defaults (Stability 82, Script Fit 75, Context 75), and together
they set about 60% of the score. Leg count also leaks in through a parlay drag and a "Compounding legs" stability
penalty, even though multi-leg slips are the point of the app.

**5. Context fights itself.** The Context Radar tags wind, high totals, and matchups as "Already in the line." The
Context pillar still subtracts for them (wind up to -18, a hook -10, a key number -5). The drawer says the line already
accounts for them, yet the grade penalizes them anyway. Worse, the tag tells people to stop thinking about exactly what
they should notice. Someone who sees a cheap passing over and misses the 22 mph wind forecast is the person the analyzer
exists to warn.

The same tension spills into post-game labels. A lost C–F slip reads "Book Donation: The exact trap we flagged hit," and
since nearly every normal ticket grades B, nearly every loss reads "Good process, bad variance." Nothing on real results
backs either claim.

```mermaid
flowchart LR
  Synth["Synthetic market (built from model inputs)"] -->|"blend weight, calibrator, 'beats market' gate"| Model["Prop model"]
  Model -->|"model hit chance vs. retail price"| Price["Price & Vig pillar"]
  Ctx["Weather, hooks, matchups"] -->|"deducts, tagged 'Already in the line'"| CtxP["Context pillar"]
  Price --> Letter["Build Grade letter"]
  CtxP --> Letter
  Defaults["Stability 82 / Script 75 defaults"] --> Letter
  Letter --> Highlights["Cleanest builds"]
  Letter --> PvO["Process vs. Outcome labels"]
```

## Goals and non-goals

The model and its training pipeline are new, the response archive has held real prop prices since early November 2026,
and the grade shows on every slip, tray, and highlight. Fixing the foundation now costs less than explaining wrong
letters all season.

**Goals:**

- **The letter rests on facts we can explain and check.** Those facts are:
  - each leg's price against the sharp or consensus fair price, or the book's own two sides with the vig removed;
  - correlation, script conflicts, and same-game parlay pricing;
  - risk the line may not reflect yet, such as a status change after the line was set or a retail line that lags a sharp
    move.

  Every point the letter gains or loses maps to a sentence a friend can read. Leg count never moves the letter: a
  five-leg slip of well-priced legs grades as well as one well-priced leg. Building parlays is the point of the app, so
  the grade judges how well each piece is priced and how the pieces fit, not whether to parlay at all.

- **The model speaks as a labeled lean, not a verdict.** It reads like "Our model leans Under: 58% vs. market 52%." The
  lean never moves the letter until that market passes the real-data gate below.

- **Train and evaluate only on real data, and prove it.** That means real outcomes, real archived sportsbook lines, and
  real prices.
  - Distribution models keep training on real nflverse outcomes.
  - Blend weights, calibrators, model-vs-market scores, and letter-band calibration use only real pre-kickoff lines and
    prices from the response archive, joined to real settled results.
  - A market without enough real samples gets no letter influence. The pipeline never fills the gap with synthetic data.
  - Every metric records where its data came from: seasons, weeks, books, sample count, and whether it was real. A build
    fails when a gate would compare against synthetic data.
  - Splits are always by time, inputs come only from weeks before the target, and prices only from snapshots fetched
    before kickoff. This is the eval suite's existing leak-free rule, applied to training too.

- **Context explains the line.** "Already in the line" and "Likely Priced In" go away. The section becomes a plain "Why
  the line is here" read: wind, injuries, matchup, pace, and the sharp line, each tied to the price it explains. A
  heads-up calls out what someone might miss ("22 mph winds in Buffalo; that's why this over looks cheap"). Context
  still lowers the grade when the line may not reflect it yet. It never lowers the grade for something the market has
  already moved on.

- **Grades spread and fail soft.**
  - Different game legs earn visibly different letters.
  - The ticket's total book cut stays visible as a neutral fact in the drawer's Market Reality box, next to Vegas
    Implied, with no grade, color, or warning attached.
  - A leg with thin or missing data shows "Not enough data to grade" instead of an F.
  - Chalk counts once, as a payout note.

- **Post-game labels claim only what the data shows.** Process vs. Outcome copy softens until real results show A–B
  slips beat C–F slips. The eval suite adds line movement since the pick (price at pick vs. the last archived
  pre-kickoff price) as a process measure that needs no win/loss volume.

**Non-goals:**

- Beating Vegas, or showing "+EV %" copy. The model's job this season is to explain and to earn trust on real data.
- New paid API calls or historical-odds purchases. Real lines come from the archive we already keep. Markets the archive
  has not covered long enough stay lean-only.
- New scheduled jobs. Training and evals stay offline and are started by a person, as `eval-prod` is today.
- Blocking any pick. Every grade, lean, and heads-up stays advisory.
- Rewriting the copula, the warning rules, or sportsbook combination checks beyond what the new letter needs.
- Persisting grades in SQLite.

## Decision

Build Grades score only what the market and the slip can show. The prop model speaks as a labeled lean until a market
passes a real-line gate. The Context section explains why the line sits where it does instead of telling people it is
already priced in.

### Before

```mermaid
flowchart LR
  Synth["Synthetic market"] --> Train["Offline training: blend, calibrator, gate"]
  NFL["Real nflverse outcomes"] --> Train
  Train --> Model["Prop model"]
  Model -->|"hit chance vs. retail price"| Letter["Build Grade letter"]
  Ctx["Context (tagged 'Already in the line')"] -->|"deducts"| Letter
  Letter --> UI["Glance card, drawer, highlights, Process vs. Outcome"]
```

### After

```mermaid
flowchart LR
  NFL["Real nflverse outcomes"] --> Train["Offline training"]
  Archive["Response archive: real pre-kickoff lines + prices"]:::new --> RealSet["Real-line dataset with provenance"]:::new
  Results["Settled results"] --> RealSet
  RealSet --> Train
  RealSet --> Gate{"Per-market real-line gate"}:::new
  Train --> Model["Prop model"]
  Market["Sharp / consensus / same-book no-vig price"] --> Letter["Build Grade letter (facts only)"]
  Slip["Script conflicts, SGP pricing, unpriced risk"] --> Letter
  Hold["Ticket book cut (fact only)"]:::new --> UI
  Model --> Lean["Model lean (labeled)"]:::new
  Gate -->|"passed: lean may move letter"| Letter
  Gate -->|"not passed: lean only"| Lean
  Why["Why the line is here (heads-ups)"]:::new --> UI["Glance card, drawer, highlights"]
  Letter --> UI
  Lean --> UI
  classDef new stroke-width:3px,stroke-dasharray:4 2
```

Separating facts from opinion beats retuning the current weights. Retuning would still let an unproven model decide
letters, and no weight change fixes a baseline that is synthetic. Dropping the model entirely would throw away a useful
explainer: the distribution curves are what make "this line sits above his median" possible, and an honest real-line
gate gives a market a way to earn back weight. The archive is the right source of real lines because it already holds
every pre-kickoff prop and line response at no extra credit cost. Buying historical odds would spend scarce credits on
the one thing the archive fills for free each week.

- **Complexity: high.** The change crosses the analyzer, the offline Python pipeline, the eval suite, the archive
  reader, highlights, and the grade UI. It must keep leak-free time ordering across all of them, and a plausible-looking
  fix (renaming tags, lowering weights) could leave the model quietly steering letters.
- **Risk: medium.** Every slip, tray, and highlight shows the new letters, and copy tone is checked only partly by
  tests. But no persistent state changes, grading stays pure Go with strong unit coverage, and the provenance gate makes
  the training pipeline fail loudly rather than ship on fake data.

The glossary's **Build grade** entry is amended because the grade's inputs change: priced-in context goes and unpriced
risk comes in, and the "not predictive edge" promise becomes enforced by the gate rather than just stated. The change
also coins **Model lean** and **Real-line gate**, and narrows **Process vs. Outcome** to claims real results support.

## Overview

```mermaid
flowchart LR
  NFL["Real nflverse outcomes"] --> Train["Offline Python training (no synthetic market)"]
  Archive["Response archive (pre-kickoff lines)"] --> Export["cmd/eval --export-lines"]
  Export -->|"--real-lines (chronological 60/40)"| Train
  Train --> Artifact["v2.json.gz + parity vectors"]
  Archive --> GateEval["cmd/eval --write-gates (weeks > CalWeeks)"]
  Artifact -->|"ArtifactSHA256"| GateEval
  GateEval --> Gates["gates.json (shipped empty: explain-only)"]
  Market["FairRef (Tier 1-3, Tier 4 same-book two-way, ATD est)"]
  Market --> Grade["EngineV2: evToPriceScore + script + unpriced risk"]
  Market -->|"none"| Thin["ThinData (no letter)"]
  Gates -->|"passed"| Blend["Bounded MaxLeanShift blend"]
  Blend --> Grade
  Artifact --> Lean["ModelLean (explain-only until gate passes)"]
  Gates -->|"missing / failed"| Lean
  Grade --> UI["Glance card, drawer (3 meters + Book cut + Why the line is here), Highlights"]
  Lean --> UI
  Thin --> UI
```

## Consequences

- **Easier:** Every point on a Build Grade traces to a market price, script interaction, or unpriced risk with a
  plain-English sentence, multi-leg parlays no longer pay a leg-count penalty, and model claims carry explicit archive
  provenance bound to `ArtifactSHA256`.
- **Harder:** Props lacking a sharp quote or a same-book two-way pair now show `ThinData` instead of a model-derived
  letter, and unlocking model influence on letters requires exporting real archived lines, retraining, and passing an
  out-of-sample gate run of at least 250 legs strictly after `CalWeeks`.
- **Revisit:** `V2Config.PriceCurveAnchors` and `AnytimeTDTypicalHold` once production snapshot evals report real band
  hit rates, and whether one-sided prop markets need measured `one_way_est` holds if `ThinData` rates run high.

## Alternatives considered

- **Keep the four-pillar rollup and retune weights:** Rejected because fixed pillar defaults (Stability 82, Context 75)
  flattened game-line grades and left the unproven prop model steering `Price & Vig`.
- **Drop the prop model entirely:** Rejected because distributional curves power median/range explanations and can still
  earn bounded letter weight (`MaxLeanShift`) once a market clears the real-line gate.
- **Buy historical prop odds:** Rejected to avoid spending scarce API credits on data the response archive already
  captures before kickoff.
- **Fit the real-line gate in Python:** Rejected because Go market-mode replay already runs production signals and
  leak-free snapshot selection.
- **Pair opposite sides across different books for Tier 4 `two_way`:** Rejected because cross-book pairs understate the
  vig; Tier 4 de-vigs only same-book two-sided quotes at the exact line.

## Implementation notes

- Retraining ran against the local nflverse cache without `--real-lines`, so all seven prop markets currently ship as
  `insufficient` and `gates.json` ships with empty `markets` (explain-only).
- `EngineV1` and its additive `GradeRubricFor` slip factors (`parlay_drag`, `chalk_drag`) were kept intact for v1/v2
  comparison tests.
- Same-game copula correlation still derives from real nflverse outcome co-movement rather than market prices; its
  real-line SGP check requires at least 100 real same-game pairs and currently reports `insufficient`.
- The production-snapshot smoke run (`mise run eval-prod -- --all --mode market`) and live phone-width UI check against
  prod data were not executed in this worktree, so live `ThinData` share and letter spread remain unmeasured.

## Follow-ups

- Run `mise run eval-prod -- --all --mode market` on a production Litestream snapshot to measure the `FairSource` mix,
  per-market letter distribution, and A-band hit rate; if prop `ThinData` exceeds ~30%, propose measured per-market
  `one_way_est` holds.
- Run the export → train → gate pipeline (`cmd/eval --export-lines`, `ml.export --real-lines`, `cmd/eval --write-gates`)
  against the production archive once ≥ 250 settled real-line legs per market accumulate after `CalWeeks`.
- Tune `V2Config.PriceCurveAnchors` and `V2Config.AnytimeTDTypicalHold` using observed band calibration and `LineMove`
  metrics in Grading Results.
