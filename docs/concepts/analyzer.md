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

Pre-kickoff grades are **Build Grades**, not win predictions. Every letter (A–F with `+`/`-` subdivisions) pairs with a two-word structural descriptor (Clean Build, Tight Build, Longshot, Vig Trap, Self-Sabotage, or Unverified Price) naming what drives construction quality—price against the fair reference, script fit, and unpriced risk.

`.grade-a` maps to cool teal (`--grade-clean`), `.grade-b` to slate/blue (`--grade-solid`), C to amber, and D/F to coral/rose; `--positive` green is reserved for settled wins and Clean Hit stamps.

Across the slip panel, pick tray, highlights strip, and bet research view, `GradeView` (`internal/web/analyzer.go`) delivers three phone-first (375px) layers:

- **Layer 1 (Glance Card)**: Shows the Build Grade and descriptor, human-first hit probability ("13% implied · ~1 in 8", tagged Vegas Implied) ahead of American odds, up to three clickable Signal Pills, a **Heads up** line for the strongest against-the-pick context note even on A grades, and an optional **Model lean** line ("Our model leans …") when the model differs from fair by at least 4 points. Legs without a fair reference show a neutral "Not enough data to grade" pill with no letter.
- **Layer 2 (Breakdown Drawer)**: Opens a `.leg-sheet` dialog drawer with a Ground-Rule Banner, a **Market Reality** box (Vegas Implied, Fair No-Vig Est., hold, and on slips the neutral "Book's cut on the whole ticket: ~N%" fact) vs. **Slip Diagnostics** (Hit-Rate Realism bar, Leg Synergy, Correlation Tax, **Why the line is here** notes with explanation copy and Heads up badges, a **Model lean** block labeled "Explain-only until it beats real lines" or the passed gate's sample note, and display meters for **Price & Vig**, **Script Fit**, display-only **Hit Chance**, and **Context & Traps**), plus an optional cleanup nudge.
- **Layer 3 (Inline "Why?" Popovers & Model Card)**: Inline `<details>` triggers explain Implied Probability, Vig / Hold, and Correlation Tax using live slip numbers, paired with a four-bullet Model Card ("How this grade works").

## What the banner shows

The slip panel renders the Analyzer section under the legs, with a "How grading works" link to `/docs/grading`:

- **Overall slip grade**: clickable Layer 1 Build Grade pill with a one-line summary, Vegas Implied reality, and up to three Signal Pills opening the Layer 2 drawer (with `?` bubble to `/docs/grading#slip-grade`). If any leg has thin data, gradable legs keep their letters while the slip shows "Not enough data to grade the whole ticket".
- **Per-leg grade pills**: each graded leg displays its Build Grade pill (`?` bubble to `/docs/grading#leg-grades`); thin-data legs show "Not enough data to grade" with no letter, and OTHER or unmatched games show no pill.
- **Warning cards**: sorted Danger, Warn, then Info (red, amber, blue) with message, severity, owner leg chips, and `?` bubble to `/docs/grading#rule-<id>`, or a clean-build status when empty.

Other inline annotations (`nfelo`, implied chance, reference odds, live hit chance, pick detail badges) link to [Docs hub](docs-hub.md#help-bubbles). The banner refreshes on `slip-updated` and `board-updated`; see [Live updates](live-updates.md).

## The pick dock's tray

The pick board's fixed dock shows your leg count and combined price. Its "Slip" sheet (`#pick-tray`) renders per-leg grade pills, overall slip breakdown, and warnings naming at least one of your own legs (`internal/web/pick.go` filters out friend-only heads-ups). Both refresh on `tray-updated` and `slip-updated`; see [Slips](slips.md#the-pick-board).

## Sportsbook combination eligibility

`internal/analyzer/combo_rules.go` checks same-game leg combinations that DraftKings and FanDuel reject (`book_combo_ineligible`, Danger) or restrict (`book_combo_restricted`, Warn) without ever blocking picks. `AnalyzeSlip` surfaces them in the slip banner and `#pick-tray`, and `board.ApplySignals` calls `analyzer.CheckComboConflict` for inline pick-board notes (`Row.ComboWarning`). See [Analyzer rules](../reference/analyzer-rules.md#sportsbook-eligibility).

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

### Distributional prop models, real-line calibration, and copula script scoring

`internal/modelv2` loads a self-contained embedded JSON artifact built offline in `ml/` with zero runtime Python or
external I/O. Flat gradient-boosted trees predict full outcome distribution parameters (zero-adjusted Gamma/Log-Normal
for yardage; Negative Binomial, Poisson, or Bernoulli for counts and TDs), with Weeks 1–5 Empirical Bayes shrinkage
toward role-archetype priors (`QB`, `WR1`, `WR2`, `TE1`, `RB1`, `RB2`).

Offline training fits each distribution on real nflverse outcomes and checks outcome-fit NLL against a naive
EWMA-centered baseline. Market blending and post-hoc calibration run only against exported pre-kickoff archive lines
(`--real-lines`):

- **Chronological calibration**: Real lines join by ESPN player ID, season, and week. The first 60% of real weeks tune
  the market blend weight across 0 to 1 and pick Platt vs. isotonic calibration; the remaining 40% validate the blended
  probabilities.
- **Insufficient state**: When real lines are omitted, or a market has fewer than 2 real weeks, fewer than 40
  calibration rows, or fewer than 250 validation rows, the market is marked insufficient. The pipeline records an
  identity calibrator and default 0.80 blend weight, skips model-vs-market gates for that market, and never substitutes
  synthetic lines.

Multi-leg tickets score game-script fit using a deterministic Gaussian copula: independent games multiply, while
same-game legs share a regime correlation matrix (heavy favorite, shootout, or neutral) evaluated over 8,192
quasi-Monte-Carlo normal vectors. Correlation matrices come from real outcome co-movement, and offline SGP log-loss
validation runs only when at least 100 real same-game line pairs exist (otherwise recorded as insufficient). At runtime,
the joint-to-independent ratio drives Script Fit, while Price & Vig checks whether the book's combined SGP price
undercuts that correlated joint probability.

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
external signals), `EngineV2` shifts the gated market blend weight +15 pp toward the live market anchor (up to 95%)
and surfaces the "High uncertainty" badge in the UI.

### Model lean and the real-line gate

Independent model probabilities stay separate from the market-grounded letter unless a market proves itself against
archived real lines:

- **Model lean**: `LegGrade.Lean` records the v2 prop model for prop markets only when inputs are adequate (player
  stats exist, at least 1 game played, and at least 75% of features are non-NaN), and nfelo for spread and moneyline
  under `nfelo:<MARKET>`. Missing or inadequate inputs leave the lean nil rather than inventing a probability.
- **UI rendering**: the drawer renders the **Model lean** block ("Our model leans …", labeled "Explain-only until it
  beats real lines" or with the passed gate's sample note), and the glance card shows the lean line only when the model
  differs from fair by at least 4 percentage points.
- **The gate file**: `internal/modelv2/artifacts/gates.json` is embedded alongside `v2.json.gz` and bound to the
  artifact's SHA-256 hash. Missing, malformed, or hash-mismatched gate files leave every market explain-only (the state
  this change ships in, with no passed gates).
- **Bounded influence**: when a market's gate passes, the letter's probability blends the fair reference with the
  calibrated model and clamps the shift to at most `MaxLeanShift` (4 percentage points). A fair reference is still
  required, so the model never grades a leg alone.

```mermaid
stateDiagram-v2
  [*] --> ExplainOnly: no gates.json entry, or hash mismatch
  ExplainOnly --> Counts: offline real-line gate passes (archive, n >= 250, skill > 0, ROI > 0, weeks after CalWeeks)
  Counts --> ExplainOnly: artifact retrained (hash changes) or next gate run fails
  Counts --> Counts: gate re-run passes
```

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
`/record/members/{id}` to separate price-based process from variance: fair-priced `A`–`B` grades yield **Clean Hit**
(Won, *"Fair price, and it paid."*) or **Tough Beat** (Lost, *"Fair price, didn't land. That's variance."*), while
steep-priced `C`–`F` grades yield **Total Bailout** (Won, *"Steep price, but it hit."*) or **Book Donation** (Lost,
*"Steep price, and it didn't land."*). `ClassifyProcessOutcome` and `ClassifyProcessResult`
(`internal/analyzer/diagnostics.go`) compute this 2×2 matrix from leak-free pre-kickoff grades reconstructed by
`SuiteReport.SlipGrades` (`internal/eval/metrics.go`), leaving pushed, voided, pending, and ungraded entries
unclassified.

### Offline evals and engine comparison

Both `EngineV2` (active) and `EngineV1` (additive baseline) stay registered in `BuiltInEngines` for side-by-side
evals. To prevent leakage, `internal/eval` reads nflverse rows strictly before the target week and reconstructs game
logs, injuries, rosters, and sharp benchmarks only from pre-kickoff archive payloads. Eval supports user slips
(`ModeSlips`) and market-wide replay (`ModeMarket`) across **Explaining Vegas** and **Beating Vegas (Alpha Gate)**,
records provenance (data source, sample count, weeks, and books) on every suite section rendered in Grading Results
(`/docs/evals`), exports per-book pre-kickoff lines, and writes `gates.json` over weeks strictly after the embedded
artifact's calibration weeks. In slips mode (`ModeSlips`), Grading Results (`/docs/evals`) and `cmd/eval` band tables
also report per-leg **Line Move** by grade band (`BandStats.AvgLineMove` / `LineMoveCount`), comparing the leg's
implied probability at `legs.created_at` with the newest archived pre-kickoff price for the same book (when unique) or
pre-kickoff consensus at the exact same line (skipping mismatched lines); line movement is not shown on individual
slips. `.github/workflows/ci.yml` runs `cmd/eval` against `benchmark_dataset.json`. See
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
