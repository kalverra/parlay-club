---
id: analyzer
title: Analyzer
type: concept
summary: How the sharp-friend analyzer turns legs, games, weather, player stats, nfelo's model, and nflverse efficiency into plain-Go warnings and market-grounded A–F grades.
tags: [analyzer, warnings, grades, pillars, copula, overlays, banner, severity, tone, slips, weather, rules, nfelo, nflverse, model, props, player-stats]
budget:
  max_lines: 290
  max_spans_per_100_lines: 68
  reason: Covers every warning family, grading pillar, same-game price model, leg fit and roles, and offline eval view in one concept doc.
---

# Analyzer

## Overview

The analyzer is the sharp-friend layer on every slip. It reads the picks people made and points out where they fight
each other, the weather, key numbers, price, player history, nfelo's model, or nflverse team and usage trends. It also
computes deterministic calibrated A–F quality grades for each leg and for the slip as a whole. It never blocks a pick:
every leg stays allowed.

`internal/analyzer`'s rule and grading functions (`AnalyzeSlip`, `EvaluateSlip`, `ScoreLeg`, `ScoreSlip`) are pure Go:
no I/O, no clock, no network calls, and no LLM. The active engine is `EngineV2` (with `EngineV1` kept for side-by-side
comparison and offline evals). Grading runs on every slip and tray render, and the same engine powers board-wide A-grade
highlights using cached SQLite data only. Exact thresholds, score caps, overlay rules, and the v1 rubric live in
[Analyzer rules](../reference/analyzer-rules.md).

```mermaid
flowchart LR
  Inputs["Legs + Games (Weather, nfelo, MarketScript, nflverse, Sharp) + PlayerStats"] --> Rules["AnalyzeSlip (18 Warnings)"]
  Inputs --> ModelV2["modelv2 (GBDT Distributions + EB Shrinkage + Calibration)"]
  Inputs --> Overlays["ContextOverlays (Injuries, Weather, Traps, ContextSignal)"]
  ModelV2 --> EngineV2["EngineV2 (Price Score + 3 Meters + Copula + BuildDiagnostics)"]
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
two-word structural descriptor (Clean Build, Tight Build, Longshot, Vig Trap, Self-Sabotage, Wishful Build, Scratch-Off,
or Unverified Price) naming what drives construction quality: price against the fair reference, script fit, how long a
shot the ticket is, and unpriced risk. A leg and its slip each get one letter. The slip's **Reach** bands the fair joint
hit chance: Realistic at 25% or better, Fun shot from 10% to 25%, Long shot from 2% to 10%, and Lottery ticket below 2%.
Reach names the shot and charges points below 25%, so a slip with an A price at `4.8%` grades B with a Wishful Build
descriptor instead of an A. It roasts the bet, never blocks a pick, and never changes the slip size limit.

`.grade-a` maps to cool teal (`--grade-clean`), `.grade-b` to slate/blue (`--grade-solid`), C to amber, and D/F to
coral/rose; `--positive` green is reserved for settled wins and Clean Hit stamps.

Across the slip panel, pick tray, highlights strip, and bet research view, `GradeView` (`internal/web/analyzer.go`)
delivers three phone-first (375px) layers:

- **Layer 1 (Glance Card)**: Shows the one Build Grade and descriptor, human-first hit probability ("13% implied",
  tagged Vegas Implied) ahead of American odds, up to three clickable Signal Pills, a **Heads up** line for the
  strongest against-the-pick context note even on A grades, and an optional **Model lean** line ("Our model leans …")
  when the model differs from fair by at least 4 points. On a slip, every leg pill leads with the same letter its one
  grade gives it, plus a role chip, and the slip card adds a Reach chip ("Lottery ticket · 0.4% to hit") after the
  Build Grade pill. A short slip adds a second muted **On pace** chip ("On pace: Lottery ticket · 0.5% at 6") naming
  where its per-leg chance lands once every member's quota is filled; the chips wrap at phone width. The on-pace chip
  hides on a full slip, on a locked or settled slip, on a slip with no Reach, and on a slip with no graded leg. Legs
  without a fair reference show a neutral "Not enough data to grade" pill with no letter.
- **Layer 2 (Breakdown Drawer)**: Opens a `.leg-sheet` dialog drawer headed **Slip grade** or **Leg grade**. The top
  block lists the four score rows (Price efficiency, Script, Reach, Cap) with signed points and one line each; tapping a
  row scrolls to its detail section. Then come a Ground-Rule Banner, a slip leg's **Why it fits this slip** reasons and
  ticket line ("Adds 1.10× to a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not 4.8%."), a **Market
  Reality** box (Vegas Implied, Fair No-Vig Est., hold, and the neutral "Book's cut on the whole ticket: ~N%" fact) vs.
  **Slip Diagnostics** (Reach bar with its full **On pace** line underneath ("On pace for a Lottery ticket: about 0.5%
  at 6 legs. Somebody grab a favorite."), Leg Synergy, Correlation Tax, **Why the line is here** notes with Heads up
  badges, a **Model lean** block labeled "Explain-only until it beats real lines" or the passed gate's sample note, and
  three display meters for **Price efficiency**, **Script Fit**, and display-only **Hit Chance**), plus a cleanup nudge.
- **Layer 3 (Inline "Why?" Popovers & Model Card)**: Inline `<details>` triggers explain Implied Probability, Vig /
  Hold, and Correlation Tax using live slip numbers, paired with a four-bullet Model Card ("How this grade works").

## What the banner shows

The slip panel renders the Analyzer section under the legs, with a "How grading works" link to `/docs/grading`:

- **Overall slip grade**: clickable Layer 1 Build Grade pill with a one-line summary, Vegas Implied reality, and up to
  three Signal Pills opening the Layer 2 drawer (with `?` bubble to `/docs/grading#slip-grade`). If any leg has thin
  data, gradable legs keep their letters while the slip shows "Not enough data to grade the whole ticket".
- **Per-leg grade pills**: each graded leg displays its one in-context letter and role chip against the whole shared
  slip (`?` bubble to `/docs/grading#leg-grades`); thin-data legs show "Not enough data to grade" with no letter, and
  OTHER or unmatched games show no pill.
- **Warning cards**: sorted Danger, Warn, then Info (red, amber, blue) with message, severity, owner leg chips, and `?`
  bubble to `/docs/grading#rule-<id>`, or a clean-build status when empty.

Other inline annotations (`nfelo`, implied chance, reference odds, live hit chance, pick detail badges) link to
[Docs hub](docs-hub.md#help-bubbles). The banner refreshes on `slip-updated` and `board-updated`; see
[Live updates](live-updates.md).

## The pick dock's tray

The pick board's fixed dock shows your leg count and combined price. Its "Slip" sheet (`#pick-tray`) renders per-leg fit
pills and role chips computed against the whole shared slip (including friends' legs), the overall slip breakdown with
its Reach chip and on-pace chip, and warnings naming at least one of your own legs (`internal/web/pick.go` filters out
friend-only heads-ups). Both refresh on `tray-updated` and `slip-updated`; see [Slips](slips.md#the-pick-board).

## Sportsbook combination eligibility

`internal/analyzer/combo_rules.go` checks same-game leg combinations that DraftKings and FanDuel reject
(`book_combo_ineligible`, Danger) or restrict (`book_combo_restricted`, Warn) without ever blocking picks. `AnalyzeSlip`
surfaces them in the slip banner and `#pick-tray`, and `board.ApplySignals` calls `analyzer.CheckComboConflict` for
inline pick-board notes (`Row.ComboWarning`). See
[Analyzer rules](../reference/analyzer-rules.md#sportsbook-eligibility).

## Market-grounded grading (v2)

Instead of collapsing every signal into one flat additive checklist, `EngineV2` surfaces three display meters
(`Price efficiency`, `Script Fit`, and display-only `Hit Chance`) over a score built from four components—`Price
efficiency`, `Script`, `Reach`, and `Cap`—while handling unpriced risk through score caps and **Why the line is here**
context notes. A coherent same-game stack with steep leg juice shows green Script Fit alongside red Price efficiency
instead of hiding one inside the other.

### Fair reference resolution

Every letter grade's probability comes from market prices (`FairRef`), never from nfelo, MarketScript, the prop model,
or an assumed retail vig divisor. The engine takes a sharp book at the exact line (or normal-shifted from a nearby game
line), then three-or-more-book consensus, then a same-book two-way de-vig. A one-way `ANYTIME_TD` estimate divides
implied probability by 1 + 0.12, caps the leg at B, and reads "Unverified Price". Legs with no reference receive no
letter and a neutral "Not enough data to grade" pill; slips with any thin leg still grade each gradable leg while the
ticket says "Not enough data to grade the whole ticket".

### Price efficiency and book cut

Price efficiency scores what a leg or ticket paid against the fair reference, scaled onto one payout doubling so a 10×
ticket and a 2× ticket with the same juice earn the same score (formulas and anchors in
[Analyzer rules](../reference/analyzer-rules.md#display-meter-and-scoring-mechanics)). A leg counts
`D = clamp(log2(decimal), 1/8, 2)` doublings, so fair prices grade A, standard `-110` vig grades B, and heavy juice
drops to D or F; an even-money leg is the anchor. A slip uses the copula joint and estimated book payout, with `D` the
legs' doublings summed and shrunk by the same-game cut, so a stack that pays less scores on less. `EstTicketDec` drives
`Price efficiency`, `TicketHoldPct`, and `VegasImpliedProb`, and `CorrTaxPct` reports the gap against the independent
product (formula in [Odds math](../reference/odds-math.md#estimated-same-game-payout)). The drawer states the ticket's
total book cut as a fact; the glance card never does. Price efficiency stays leg-count neutral: five −110 legs across
independent games score the same price as one, though extra legs lower hit chance so Reach can still drop the letter.

### Leg fit and roles on a slip

`EvaluateSlip` also grades each leg by what it does for the ticket. On a ticket with two or more graded legs,
`LegGrade.Letter`, `Score`, and `Breakdown` are the leg's in-context grade: the same four components as every grade,
with Price efficiency and Reach read from the leg's marginal effect on the ticket. `LegGrade.Fit` carries only
context — role, leave-one-out chance, payout lift, reasons, and the ticket line — while `ScoreLeg` still returns the
standalone grade, so board rows, the explorer, and research keep reading price while eval leg bands bucket the
in-context letter. Fit is leave-one-out: `CondProb` and `PayoutLift` divide the ticket by the ticket without the leg,
and Price efficiency reads `CondProb × PayoutLift − 1` on `D = clamp(log2(PayoutLift), 1/8, 2)` doublings.
`WithoutProb` prices the chance without the leg, and `TicketLine` renders the payout lift, its share of the payout, and
that chance under the reasons.

Only signals naming the leg move its grade. A positive pair (`>= 0.15`) adds the single `+3` stack credit; a negative
pair or a `trailing_rb`, `total_contradiction`, `blowout_passing`, `book_combo_ineligible`, or `book_combo_restricted`
warning caps the grade at `72` (Danger) or `84` (Warn); `chalk` adds a payout note but no cap; unpriced overlay
Danger/Warn keep the standalone caps. Roles are assigned first match — Saboteur (conflict cap), Dead weight, Stack
piece, Anchor, Hail Mary, then Lone wolf — and roast the build, never the person. A slip with fewer than two graded
legs has no fit; thin legs stay out of the fit ticket while the rest fit together. Exact caps and role order live in
[Analyzer rules](../reference/analyzer-rules.md#leg-fit-and-roles).

### Distributional prop models, real-line calibration, and copula script scoring

`internal/modelv2` loads an embedded JSON artifact built offline in `ml/` with zero runtime Python or external I/O.
Flat gradient-boosted trees predict full outcome distribution parameters (zero-adjusted Gamma/Log-Normal for yardage;
Negative Binomial, Poisson, or Bernoulli for counts and TDs), with Weeks 1–5 Empirical Bayes shrinkage toward
role-archetype priors (`QB`, `WR1`, `WR2`, `TE1`, `RB1`, `RB2`). Market blending and post-hoc calibration run only
against exported pre-kickoff archive lines: early real weeks tune the blend weight and choose Platt vs. isotonic
calibration, later weeks validate the result, and a market that misses the thresholds stays marked insufficient with an
identity calibrator and no synthetic lines (see
[Analyzer rules](../reference/analyzer-rules.md#offline-real-line-calibration-and-the-insufficient-state)).

Multi-leg tickets score game-script fit using a deterministic Gaussian copula: independent games multiply, while
same-game legs share a regime correlation matrix (heavy favorite, shootout, or neutral) evaluated over 8,192
quasi-Monte-Carlo normal vectors. The joint-to-independent ratio drives Script Fit, and each per-game joint also prices
the ticket, so a coherent stack earns one `+3` build credit without paying twice for the correlation.

### Extensible context and injury overlays

Weekly statistical features cannot see Sunday morning inactive reports, late weather shifts, or narrative recency traps.
`EvaluateOverlays` runs an ordered slice of pure `ContextOverlay` checks on every leg without touching model weights,
and each finding is either `unpriced` or `explains`:

- **Unpriced risk**: only the leg's own player injury status (Out, Doubtful, Questionable) and external `ContextSignal`s
  flagged `Unpriced` can change the score or cap the letter (`72` for Danger, `84` for Warn).
- **Explained context**: wind, light rain, nfelo QB drag, teammate-out bumps, hooks, key numbers, shrinking snap/target
  roles, TD spike risk, narrative streaks, and other external signals are score-neutral and explain why the line sits
  where it does under **Why the line is here** (with `Against` surfacing a glance-card **Heads up** line even on A
  grades). Model-market divergence is no longer an overlay.
- **Zero-retrain context seam**: `external_context_signals` consumes structured `ContextSignal` items on a game or
  player stats (injuries, inactives, line moves, or news).

When any active overlay flags heightened uncertainty (injuries, teammate-out bumps, shrinking roles, or uncertain
external signals), `EngineV2` shifts the gated market blend weight +15 pp toward the live market anchor (up to 95%) and
surfaces the "High uncertainty" badge in the UI.

### Model lean and the real-line gate

Independent model probabilities stay separate from the market-grounded letter unless a market proves itself against
archived real lines:

- **Model lean and the gate**: `LegGrade.Lean` records the v2 prop model for props with adequate inputs and nfelo for
  spreads and moneylines. When a market's real-line gate passes, the letter's probability blends the calibrated model,
  clamped to at most 4 percentage points; otherwise it stays explain-only. `internal/modelv2/artifacts/gates.json`
  binds each passed market to the artifact's SHA-256, and a missing, malformed, or mismatched file leaves every market
  explain-only (the state this change ships in).

```mermaid
stateDiagram-v2
  [*] --> ExplainOnly: no gates.json entry, or hash mismatch
  ExplainOnly --> Counts: offline real-line gate passes (archive, n >= 250, skill > 0, ROI > 0, weeks after CalWeeks)
  Counts --> ExplainOnly: artifact retrained (hash changes) or next gate run fails
  Counts --> Counts: gate re-run passes
```

### Score, explained factors, and display meters

`Stability & Tail Risk`, `Context & Traps`, and weighted pillar rollups are removed. Every leg and slip scores Price
efficiency, adds a `+3` coherent-stack credit on multi-leg slips, subtracts Reach points when the chance falls below
25% (three points per halving, floored at 15), then applies any cap. Caps apply only for unpriced risk, script
conflicts, or price efficiency under 45 (exact thresholds and caps live in
[Analyzer rules](../reference/analyzer-rules.md#score-display-meters-and-score-caps)).

The drawer shows three meters: **Price efficiency**, **Script Fit**, and display-only **Hit Chance** (neutral fair hit
probability, which never moves the build letter). Heavy chalk appears once as a payout note in **Price efficiency**.

## Cleanest builds (highlights)

While a slip is open and the viewer still needs picks, `board.SelectHighlights` (`internal/board/highlights.go`)
surfaces top A-grade fair-price plays from cached SQLite odds using `LoadBoardSignals` and non-green Build Grade tokens,
without any external API calls. With no legs on the slip, the strip reads **"Cleanest builds on the board"** (or
**"Cleanest builds in this game"** in `#pick-detail`) and means picks priced at or better than fair:

- **Leg selection**: scores unpicked, non-OTHER board rows with `ScoreLeg`, keeps A-grade legs (`>= 85`, priced at or
  better than their market `FairRef`), ranks by score and payout, and caps at 1 leg per player (up to 3 legs).
- **Bounded combo generation**: evaluates conflict-free 2- and 3-leg combos from up to 12 top A-grade legs (plus up to 6
  B-grade same-game partners), keeping A-grade combos (up to 2 on the hub, or 1 same-game combo in `#pick-detail`).
- **Consistency**: because highlights run through `ActiveEngine`, adding a highlighted leg or combo lands on the slip
  with the exact same grade. When nothing reaches A, the strip hides cleanly.

Once the slip has legs, `HighlightOptions.SlipLegs` switches the strip to **"Best fits for this slip"**:

- **Prefilter**: unpicked rows with a standalone grade of B or better, excluding any leg already on the slip, capped at
  24 candidates.
- **Fit ranking**: each candidate is scored as `SlipLegs + candidate` through `EvaluateSlip`, and only A grades are
  kept, ranked by the candidate's in-context score. The card shows that one letter and the role. On a Realistic ticket,
  a cross-game candidate's grade equals its standalone price; on a longer ticket, marginal Reach can lower it. A same-game
  candidate is priced through the assumed SGP hold, so it only surfaces when its in-context grade still reaches A.
  Parlay combos stay on the no-slip path, so a combo that fights the slip's script cannot show under the fit title.
- **Cost**: the prefilter and cap bound fit scoring to at most 24 extra `EvaluateSlip` calls, and
  `TestSelectHighlightsFitLatencyBudget` holds the full-slate strip under the analyzer's 100 ms ceiling. It times the
  fastest of three runs and allows 250 ms on shared CI runners so scheduler noise cannot fail a healthy build.

## Post-game Process vs. Outcome

Once a slip settles, its pre-kickoff Build Grade pairs with the settled Won or Lost result on `/slips/{id}`, `/record`,
and `/record/members/{id}` to separate build quality from variance: `A`–`B` grades yield **Clean Hit** (Won, *"Good
build, and it paid."*) or **Tough Beat** (Lost, *"Good build, didn't land. That's variance."*), and `C`–`F` grades
yield **Total Bailout** (Won, *"Shaky build, but it hit."*) or **Book Donation** (Lost, *"Shaky build, and it didn't
land."*). `ClassifyProcessOutcome` and `ClassifyProcessResult` compute this 2×2 from leak-free grades reconstructed by
`SuiteReport.SlipGrades`, leaving pushed, voided, pending, and ungraded entries unclassified.

### Offline evals and engine comparison

Both `EngineV2` (active) and `EngineV1` (additive baseline) stay registered in `BuiltInEngines` for side-by-side evals.
To prevent leakage, `internal/eval` reads nflverse rows strictly before the target week and rebuilds game logs,
injuries, rosters, and sharp benchmarks only from pre-kickoff archives. Eval supports user slips (`ModeSlips`) and
market-wide replay (`ModeMarket`) across **Explaining Vegas** and **Beating Vegas (Alpha Gate)**, records provenance on
every Grading Results section, exports per-book pre-kickoff lines, and writes `gates.json` after calibration weeks.
Slips mode also reports per-leg **Line Move** by grade band (`BandStats.AvgLineMove`) and a **Ticket Price Check**
(`Report.TicketPrice`), the `EstTicketDec`-versus-logged median gap by largest same-game group: the assumed-hold loop.

Every eval report carries **Price Bands** (`Report.PriceBands`), leg and slip bands bucketed by the Price efficiency
component's letter; `cmd/eval` prints them in text and Markdown. **Slip Monotonic** (`Report.SlipMonotonic`) is true
when flat ROI never rises as the slip letter falls, a small-sample read, not a CI gate. CI runs `cmd/eval` on
`benchmark_dataset.json`; see [Local development](../guides/local-dev.md#offline-grading-evals).

## Inputs

`AnalyzeSlip`, `EvaluateSlip`, `ScoreLeg`, and `ScoreSlip` take `legs`, `games` (teams, weather, nfelo, nflverse EPA and
pace, role defense, `MarketScript`, injuries, sharp benchmarks, `ContextSignals`), and `stats` (ESPN logs, position,
role, EWMA usage, `ContextSignals`). `LoadSlipSignals` and its siblings load those maps in batched SQLite queries and
fail soft when feeds are stale. Legs with `OTHER` or an unmatched `GameID` are skipped cleanly, and output order is
deterministic.

## Tone

Warnings and grade copy read like a sharp friend's heads-up: short, specific, free of lectures, and never raw "+EV %".

## Related

- [Analyzer rules](../reference/analyzer-rules.md): every warning rule, trigger, scoring formula and caps, model family,
  copula threshold, overlay table, and v1 rubric reference.
- [Odds math](../reference/odds-math.md): Power and Shin de-vigging, fair EV, and live progress math.
- [Slips](slips.md): the legs, highlights, and games the banner reads.
- [Docs hub](docs-hub.md): the Docs screens and the `?` bubble targets.
- [Data refresh](data-refresh.md): where weather, nfelo, nflverse, and expected-opportunity signals come from.
