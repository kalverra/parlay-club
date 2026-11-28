---
id: analyzer
title: Analyzer
type: concept
summary: How the sharp-friend analyzer turns legs, games, weather, player stats, nfelo's model, and nflverse efficiency into plain-Go warnings and market-grounded A–F grades.
tags: [analyzer, warnings, grades, pillars, copula, overlays, banner, severity, tone, slips, weather, rules, nfelo, nflverse, model, props, player-stats]
---

# Analyzer

## Overview

The analyzer is the sharp-friend layer on every slip. It reads the picks people made and points out where they fight
each other, the weather, key numbers, price, player history, nfelo's model, or nflverse team and usage trends. It also
computes deterministic calibrated A–F quality grades for each leg and for the slip as a whole. It never blocks a pick:
every leg stays allowed.

`internal/analyzer`'s rule and grading functions (`AnalyzeSlip`, `EvaluateSlip`, `ScoreLeg`, `ScoreSlip`) are pure Go:
no I/O, no clock, no network calls, and no LLM. The active engine is `EngineV2` (with `EngineV1` kept for side-by-side
comparison and offline evals). Grading runs on every slip and tray render, and the same engine powers board-wide
A-grade highlights using cached SQLite data only. Exact thresholds, pillar weights, overlay rules, and the v1 rubric
live in [Analyzer rules](../reference/analyzer-rules.md).

```mermaid
flowchart LR
  Inputs["Legs + Games (Weather, nfelo, MarketScript, nflverse, Sharp) + PlayerStats"] --> Rules["AnalyzeSlip (18 Warnings)"]
  Inputs --> ModelV2["modelv2 (GBDT Distributions + EB Shrinkage + Calibration)"]
  Inputs --> Overlays["ContextOverlays (Injuries, Weather, Traps, ContextSignal)"]
  ModelV2 --> EngineV2["EngineV2 (4 Pillars + Copula + BuildDiagnostics)"]
  Overlays --> EngineV2
  Rules --> EngineV2
  Board["Cached Board Rows + LoadBoardSignals"] --> Highlights["board.SelectHighlights (Cleanest Builds)"]
  EngineV2 --> Highlights
  Rules --> UI["3-Layer Progressive Disclosure (Glance Card -> Drawer -> Why? Popovers)"]
  EngineV2 --> UI
  Highlights --> UI
  UI -->|"tap ? bubble"| Guide["GET /docs/grading (alias /analyzer/guide)"]
  Guide <-->|"docs switcher"| Results["GET /docs/evals (alias /analyzer/results)"]
  EngineDocs["RuleDocs() + DefaultV2Config + GradeRubric()"] --> Guide
  Cache["eval.Cache (Explaining Vegas + Beating Vegas + SlipGrades)"] --> Results
  Cache --> Record["Settled Slips & Record Book (Process vs. Outcome)"]
```

## Build Grades and 3-layer progressive disclosure

Pre-kickoff grades are **Build Grades**, not win predictions. Every letter (A–F with `+`/`-` subdivisions) pairs with a
two-word structural descriptor (Clean Build, Tight Build, Longshot, Vig Trap, Self-Sabotage, or Unverified Price) that
names what drives the ticket's construction quality—price against the fair reference, script fit, and unpriced risk.

To keep pre-kickoff grades visually distinct from settled outcomes across all three themes, `.grade-a` maps to cool teal
(`--grade-clean`) and `.grade-b` maps to slate/blue (`--grade-solid`), while C uses amber and D/F use coral/rose.
`--positive` green is reserved strictly for actual settled wins and Clean Hit outcome stamps.

Across the slip panel, pick tray, highlights strip, and bet research view, `GradeView` (`internal/web/analyzer.go`)
delivers diagnostics in three phone-first (375px) layers:

- **Layer 1 (Glance Card)**: Displays the Build Grade and two-word descriptor, human-first hit probability (e.g., "13%
  implied · ~1 in 8", tagged Vegas Implied) ahead of secondary American odds, up to three clickable Signal Pills
  (Conflicting Legs, Heavy SGP Tax, Steep Vig, Longshot Odds, Priced-In Narrative, and related structural flags), and a
  **Heads up** line (`HeadsUp`) showing the strongest `Against` context note even on A grades. Legs without a market
  fair reference show a neutral `"Not enough data to grade"` pill with no letter.
- **Layer 2 (Breakdown Drawer)**: Tapping the Build Grade or any Signal Pill opens a `.leg-sheet` `<dialog>` drawer with
  a pinned one-sentence Ground-Rule Banner, a separated **Market Reality** box (Vegas Implied, Fair No-Vig Est.,
  sportsbook hold, and on slips the neutral `"Book's cut on the whole ticket: ~N%"` fact) vs. **Slip Diagnostics**
  (Hit-Rate Realism bar from Likely Side / Coin Flip to Lottery Ticket, Leg Synergy, The Book's Cut / Correlation Tax,
  **Why the line is here** notes with `Explains` copy and a `Heads up` badge when `Against` is true, and the display
  meters for **Price & Vig**, **Script Fit**, display-only **Hit Chance**, and **Context & Traps**), plus an optional
  one-line "What would make this cleaner?" cleanup nudge.
- **Layer 3 (Inline "Why?" Popovers & Model Card)**: Inline `<details>` triggers inside Layer 2 explain Implied
  Probability, Vig / Hold, and Correlation Tax using the live slip's actual numbers, paired with a four-bullet Model
  Card ("How this grade works": market-grounded grades, leg-count neutral, why the line is here, and 100% deterministic).

## What the banner shows

The slip panel renders the Analyzer section under the legs, with a "How grading works" link to `/docs/grading`:

- **Overall slip grade**: a clickable Layer 1 Build Grade pill with a one-line sharp-friend summary, Vegas Implied
  reality, and up to three Signal Pills. Tapping the grade or any pill opens the Layer 2 Breakdown Drawer (or falls back
  to the factor list when pillars and calibrated probability are absent under `EngineV1`), with a `?` bubble to
  `/docs/grading#slip-grade`. If any leg has thin data, each gradable leg keeps its own letter while the slip shows
  `"Not enough data to grade the whole ticket"`.
- **Per-leg grade pills**: each graded leg row displays its Build Grade pill; tapping it opens the same Layer 2 drawer
  for that leg and a `?` bubble to `/docs/grading#leg-grades`. Legs with no market fair reference show `"Not enough
  data to grade"` with no letter, while legs with market `OTHER` or an unmatched game show no pill.
- **Warning cards**: with no warnings it shows a clean-build status. Otherwise it shows one card per warning, sorted
  Danger, Warn, then Info and colored red, amber, and blue. Each card carries the message, the severity, a chip for
  every leg involved with its owner's name, and a `?` bubble to `/docs/grading#rule-<id>`.

Other inline annotations carry the same `?` bubble: the `nfelo` model chip, implied chance, reference odds, live hit
chance, and the pick detail's badge row. [Docs hub](docs-hub.md#help-bubbles) lists every bubble and its target.

The banner is part of the slip panel, so it refreshes with the panel on `slip-updated` and `board-updated`. A weather or
nflverse update needs no separate wiring: the next board refresh re-renders the slip, and the rules and grades see the
new data. See [Live updates](live-updates.md).

## The pick dock's tray

The pick board's fixed dock shows your count and the combined price of your legs. Its "Slip" button opens a sheet with
`#pick-tray`, which renders the same clickable per-leg grade pills, overall slip breakdown, and the warnings
that name one of your own legs. `internal/web/pick.go` runs the analyzer over the whole slip, then keeps a warning card
when any leg it names belongs to the viewer. A heads-up about a friend's pick stays on the hub and out of your tray,
where it would only be noise while you pick. A warning that names both your leg and theirs still appears, because it
bears on the pick you are making.

The dock and the tray inside its sheet refresh with the pick board on `tray-updated` and `slip-updated`, so a new leg or
a fresh forecast brings its grade and warning without a reload. See [Slips](slips.md#the-pick-board).

## Sportsbook combination eligibility

`internal/analyzer/combo_rules.go` checks same-game leg combinations against rules that DraftKings and FanDuel reject
(`book_combo_ineligible`, Danger) or frequently restrict (`book_combo_restricted`, Warn) on parlays and SGPs. Like every
analyzer check, these rules are strictly **non-blocking**: conflicting options stay clickable on the pick board, legs
can always be added to a slip, and locks are never prevented.

These warnings surface in two places using one shared rule set: `AnalyzeSlip` emits them in the slip banner and
`#pick-tray` (filtered to the viewer's legs), and `board.ApplySignals` calls `analyzer.CheckComboConflict` to render a
compact non-blocking heads-up note (`Row.ComboWarning`) inline on the pick board. Exact combination triggers live in
[Analyzer rules](../reference/analyzer-rules.md#sportsbook-eligibility).

## Market-grounded grading (v2)

Instead of collapsing every signal into one flat additive checklist, `EngineV2` separates pricing, script correlation,
display-only hit chance, and unpriced risk (`Price & Vig`, `Script Fit`, `Hit Chance`, `Context & Traps`). A coherent
same-game stack with steep leg juice shows green Script Fit alongside red Price & Vig instead of hiding one inside the
other.

### Fair reference resolution

Every letter grade's probability comes from market prices (`FairRef`), never from nfelo, MarketScript, the prop
model, or an assumed retail vig divisor:

1. **Tier 1 / Tier 2 sharp**: Pinnacle, Circa, Bookmaker, LowVig, or BetOnline at the leg's exact line (or
   normal-shifted from a nearby game-line reference).
2. **Tier 3 consensus**: three or more traditional sportsbooks quoting both sides at the leg's exact line.
3. **Tier 4 same-book two-way**: when fewer than three books quote a line, any book posting both sides at that exact
   line is Power-devigged and aggregated by median across books.
4. **One-way estimate**: `ANYTIME_TD` has no two-sided market, so it divides implied probability by 1 + typical hold
   (0.12), caps the leg at B (84), and sets the "Unverified Price" descriptor.
5. **Thin data**: legs with no reference receive no letter and a neutral "Not enough data to grade" pill. Slips with any
   thin leg still grade each gradable leg, while the ticket shows "Not enough data to grade the whole ticket".

### Per-leg price curve, leg-count neutrality, and book cut

Price & Vig scores expected value against the fair reference using a monotone curve (`evToPriceScore`, detailed in
[Analyzer rules](../reference/analyzer-rules.md)):

- **Legs**: scores `FairRef.Prob × decimal(odds) − 1` from +8% (100) and 0% (86, A) down to −4.5% (77, B) and −25% (42, F).
- **Slips**: the copula receives each leg's fair reference to compute the joint fair probability, and the n-th root
  per-leg equivalent EV feeds the exact same curve.
- **Leg-count neutrality**: five −110 legs across independent games score the same B as one −110 leg. Parlay length
  drag, compounding-legs stability deductions, and slip-level chalk drag are removed. A same-game parlay whose book
  price undercuts its correlated fair joint still lowers per-leg EV and scores lower.
- **Book cut as a fact**: the ticket's total book cut is surfaced on the slip grade and rendered only in the drawer's
  Market Reality box as neutral text ("Book's cut on the whole ticket: ~N%"), never on the glance card.

### Distributional prop models and copula script scoring

`internal/modelv2` loads a self-contained embedded JSON artifact built offline in `ml/` with zero runtime Python or
external I/O. Flat gradient-boosted trees predict full outcome distribution parameters (zero-adjusted Gamma/Log-Normal
for yardage; Negative Binomial, Poisson, or Bernoulli for counts and TDs), with Weeks 1–5 Empirical Bayes shrinkage
toward role-archetype priors (`QB`, `WR1`, `WR2`, `TE1`, `RB1`, `RB2`).

Multi-leg tickets score game-script fit using a deterministic Gaussian copula: independent games multiply, while
same-game legs share a regime correlation matrix (heavy favorite, shootout, or neutral) evaluated over 8,192
quasi-Monte-Carlo normal vectors. The joint-to-independent ratio drives Script Fit, while Price & Vig checks whether the
book's combined SGP price undercuts that correlated joint probability.

### Extensible context and injury overlays

Weekly statistical features cannot see Sunday morning inactive reports, late weather shifts, or narrative recency traps.
`EvaluateOverlays` runs an ordered slice of pure `ContextOverlay` checks on every leg without touching model weights.
Each finding carries `Kind` (`explains` or `unpriced`) and `Against`:

- **Unpriced risk (`unpriced`)**: only the leg's own player injury status (Out, Doubtful, Questionable) and external
  `ContextSignal`s flagged `Unpriced` can cap the letter (`72` for Danger, `84` for Warn) or change the score.
- **Explained context (`explains`)**: wind, light rain, nfelo QB drag, teammate-out bumps, hooks, total key numbers,
  shrinking snap/target roles, TD spike risk, narrative streaks, and non-`Unpriced` external signals are score-neutral
  and explain why the line sits where it does under **Why the line is here** (with `Against` surfacing a glance-card
  **Heads up** line even on A grades). Model-market divergence is no longer an overlay.
- **Zero-retrain context seam**: `external_context_signals` consumes structured `ContextSignal` items on a game or
  player stats (injuries, inactives, line moves, or news).

When any active overlay flags heightened uncertainty (injuries, teammate-out bumps, shrinking roles, or uncertain
external signals), `EngineV2` shifts the market blend weight +15 pp toward the live market anchor (up to 95%) and
surfaces the "High uncertainty" badge in the UI.

### Pillar meters and rollup

`Stability & Tail Risk`, its chalk penalty, and its CV/skew deductions are removed. **Hit Chance** is a display-only
neutral meter showing fair hit probability (never moving the letter), and heavy chalk (`<= -230`) appears once as a
payout note in **Price & Vig** (`"-300 pays 1.33×"`).

Legs roll up Price & Vig (`65%`) and Context & Traps (`35%`)—or `55% / 15% / 30%` with single-leg script alignment. Slips roll up Price & Vig (`50%`), Script Fit (`30%`), and Context & Traps (`20%`). Only `unpriced` findings move Context & Traps or apply caps (`<= 72` Danger, `<= 84` Warn); exact ranges live in [Analyzer rules](../reference/analyzer-rules.md#pillar-rollup-weights-and-score-caps).

## Cleanest builds (highlights)

While a slip is open and the viewer still needs picks, `board.SelectHighlights` (`internal/board/highlights.go`)
surfaces top A-grade fair-price plays ("Cleanest builds on the board" — picks priced at or better than fair) from
cached SQLite odds using `LoadBoardSignals` and non-green Build Grade tokens, without triggering any external API calls:

- **Leg selection**: scores unpicked, non-OTHER board rows with `ScoreLeg`, keeps A-grade legs (`>= 85`, priced at or
  better than their market `FairRef`), ranks by score and payout, and caps at 1 leg per player (up to 3 legs).
- **Bounded combo generation**: evaluates conflict-free 2- and 3-leg combos from up to 12 top A-grade legs (plus up to 6
  B-grade same-game partners), keeping A-grade combos (up to 2 on the hub, or 1 same-game combo in `#pick-detail`).
- **Consistency**: because highlights run through `ActiveEngine`, adding a highlighted leg or combo lands on the slip
  with the exact same grade. When nothing reaches A, the strip hides cleanly.

## Post-game Process vs. Outcome

Once a slip settles, pre-kickoff Build Grades pair with the settled Won or Lost result on `/slips/{id}`, `/record`, and
`/record/members/{id}` to separate decision quality from variance: A–B grades yield **Clean Hit** (Won) or
**Tough Beat** (Lost), while C–F grades yield **Total Bailout** (Won) or **Book Donation** (Lost).
`ClassifyProcessOutcome` and `ClassifyProcessResult` (`internal/analyzer/diagnostics.go`) compute this 2×2 matrix from
leak-free pre-kickoff grades reconstructed by `SuiteReport.SlipGrades` (`internal/eval/metrics.go`), leaving pushed,
voided, pending, and ungraded entries unclassified.

### Offline evals and engine comparison

Both `EngineV2` (active) and `EngineV1` (additive baseline) stay registered in `BuiltInEngines` for side-by-side
evals. To prevent leakage, `internal/eval` reads nflverse rows strictly before the target week and reconstructs game
logs, injuries, rosters, and sharp benchmarks only from pre-kickoff archive payloads. Eval supports user slips
(`ModeSlips`) and market-wide replay (`ModeMarket`) across **Explaining Vegas** and **Beating Vegas (Alpha Gate)**,
and `.github/workflows/ci.yml` runs `cmd/eval` against `benchmark_dataset.json`. See
[Local development](../guides/local-dev.md#offline-grading-evals).

## Docs hub and help bubbles

Every annotation pairs with a `?` bubble that opens its standing explanation in Docs: the slip panel's "How grading
works" link points at `/docs/grading`, and inline bubbles carry `?from=` so the page can offer a way back. See
[Docs hub](docs-hub.md).

## Tone

Warnings, pillar summaries, and "Why" bullets read like a sharp friend's heads-up: short, specific, and free of
lectures. They name the people, teams, odds, and fair prices (for example, "Paying -130 vs. fair price near -105"),
never say "don't", and never expose raw "+EV %" copy.

## Inputs

`AnalyzeSlip`, `EvaluateSlip`, `ScoreLeg`, and `ScoreSlip` take `legs` (owner, game, market, team, player, side, line,
odds), `games` (teams, weather, nfelo, nflverse EPA & pace, role defense, `MarketScript`, merged injuries, Power-devigged
sharp & two-way benchmarks, `ContextSignals`), and `stats` (ESPN logs, position, role archetype, EWMA usage,
`ContextSignals`).

`LoadSlipSignals`, `LoadBoardSignals`, `LoadGameSignals`, and `LoadPlayerResearchSignals` load these maps in batched
SQLite queries, failing soft when external feeds are stale (nfelo > 72h or non-scheduled, nflverse > 7d). Legs with
market `OTHER`, an empty `GameID`, or an unmatched `GameID` are skipped cleanly, and output order is deterministic.

## Related

- [Analyzer rules](../reference/analyzer-rules.md): every warning rule, trigger, four-pillar formula, model family,
  copula threshold, overlay table, and v1 rubric reference.
- [Odds math](../reference/odds-math.md): Power and Shin de-vigging, fair EV, and live progress math.
- [Slips](slips.md): the legs, highlights, and games the banner reads.
- [Docs hub](docs-hub.md): the Docs screens and the `?` bubble targets.
- [Data refresh](data-refresh.md): where weather, nfelo, nflverse, and expected-opportunity signals come from.
