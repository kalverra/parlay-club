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
two-word structural descriptor (Clean Build, Tight Build, Longshot, Vig Trap, Self-Sabotage, or Unverified Price) naming
what drives construction quality—price against the fair reference, script fit, and unpriced risk. The slip's **Reach**
bands the fair joint hit chance: Realistic at 25% or better, Fun shot from 10% to 25%, Long shot from 2% to 10%, and
Lottery ticket below 2%. Reach names the shot the ticket is taking, and a Long shot or Lottery ticket
**caps the letter the slip shows** at B or C by squeezing the build score into that band. The build grade stays
underneath as the price reading, a dropped letter swaps the descriptor for Wishful Build or Scratch-Off, and a cap line
names the chance ("Capped at B: 4.8% to hit. Pretty build, long walk home."). The cap roasts the bet, never blocks a
pick, and never changes the slip size limit.

`.grade-a` maps to cool teal (`--grade-clean`), `.grade-b` to slate/blue (`--grade-solid`), C to amber, and D/F to
coral/rose; `--positive` green is reserved for settled wins and Clean Hit stamps.

Across the slip panel, pick tray, highlights strip, and bet research view, `GradeView` (`internal/web/analyzer.go`)
delivers three phone-first (375px) layers:

- **Layer 1 (Glance Card)**: Shows the Build Grade and descriptor, human-first hit probability ("13% implied", tagged
  Vegas Implied) ahead of American odds, up to three clickable Signal Pills, a **Heads up** line for the strongest
  against-the-pick context note even on A grades, and an optional **Model lean** line ("Our model leans …") when the
  model differs from fair by at least 4 points. On a slip, each leg pill leads with its fit letter and a role chip, and
  the slip card adds a Reach chip ("Lottery ticket · 0.4% to hit") after the Build Grade pill; when Reach caps the shown
  letter, the slip pill shows that capped letter and its roast descriptor. A short slip adds a second muted **On pace**
  chip ("On pace: Lottery ticket · 0.5% at 6") naming where its per-leg chance lands once every member's quota is
  filled; the chips wrap at phone width. The on-pace chip hides on a full slip, on a locked or settled slip, on a slip
  with no Reach, and on a slip with no graded leg. Legs without a fair reference show a neutral "Not enough data to
  grade" pill with no letter.
- **Layer 2 (Breakdown Drawer)**: Opens a `.leg-sheet` dialog drawer with a Ground-Rule Banner; on a slip leg,
  **Why it fits this slip** reasons come first, then a muted ticket line naming the leg's payout lift, its share of the
  payout, and the chance without it ("Adds 1.10× to a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not
  4.8%."), and the standalone Build Grade stays as one **On its own** line. Below sit a **Market Reality** box (Vegas
  Implied, Fair No-Vig Est., hold, and on slips the neutral "Book's cut on the whole ticket: ~N%" fact) vs.
  **Slip Diagnostics** (Reach bar with its full **On pace** line underneath ("On pace for a Lottery ticket: about 0.5%
  at 6 legs. Somebody grab a favorite."), a view-only **Reach cap** row with the cap line when Reach capped the shown
  letter, Leg Synergy, Correlation Tax, **Why the line is here** notes with explanation copy and Heads up badges, a
  **Model lean** block labeled "Explain-only until it beats real lines" or the passed gate's sample note, and three
  display meters for **Price & Vig**, **Script Fit**, and display-only **Hit Chance**), plus an optional cleanup nudge.
- **Layer 3 (Inline "Why?" Popovers & Model Card)**: Inline `<details>` triggers explain Implied Probability, Vig /
  Hold, and Correlation Tax using live slip numbers, paired with a four-bullet Model Card ("How this grade works").

## What the banner shows

The slip panel renders the Analyzer section under the legs, with a "How grading works" link to `/docs/grading`:

- **Overall slip grade**: clickable Layer 1 Build Grade pill with a one-line summary, Vegas Implied reality, and up to
  three Signal Pills opening the Layer 2 drawer (with `?` bubble to `/docs/grading#slip-grade`). If any leg has thin
  data, gradable legs keep their letters while the slip shows "Not enough data to grade the whole ticket".
- **Per-leg grade pills**: each graded leg displays its fit letter and role chip against the whole shared slip (`?`
  bubble to `/docs/grading#leg-grades`), with the standalone Build Grade in the drawer's **On its own** line; thin-data
  legs show "Not enough data to grade" with no letter, and OTHER or unmatched games show no pill.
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
(`Price & Vig`, `Script Fit`, and display-only `Hit Chance`) while handling unpriced risk through score caps and
**Why the line is here** context notes. A coherent same-game stack with steep leg juice shows green Script Fit alongside
red Price & Vig instead of hiding one inside the other.

### Fair reference resolution

Every letter grade's probability comes from market prices (`FairRef`), never from nfelo, MarketScript, the prop model,
or an assumed retail vig divisor:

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

Price & Vig scores expected value against the fair reference using a monotone curve (`evToPriceScore`, with exact
anchors and thresholds in [Analyzer rules](../reference/analyzer-rules.md)):

- **Legs**: scores retail odds against the leg's fair reference—fair prices grade A, standard `-110` vig grades B, and
  heavy juice drops to D or F.
- **Slips**: the copula computes the joint fair probability, and the estimated book payout feeds the same curve. A
  one-leg game group pays its decimal; two or more same-game legs pay the shorter of the independent product and the
  correlated fair price less the assumed per-leg cut (`SGPHoldPerLeg = 0.07`). `EstTicketDec` drives `Price & Vig`,
  `TicketHoldPct`, and `VegasImpliedProb`; `CorrTaxPct` reports the gap against the independent product.
- **Leg-count neutrality**: five −110 legs across independent games score the same B as one −110 leg. Parlay length
  drag, compounding-legs stability deductions, and slip-level chalk drag are removed. A same-game parlay is priced the
  way a book prices it, so its correlated fair joint and the assumed SGP cut move per-leg EV.
- **Book cut as a fact**: the ticket's total book cut is surfaced on the slip grade and rendered only in the drawer's
  Market Reality box as neutral text ("Book's cut on the whole ticket: ~N%"), never on the glance card.

### Leg fit and roles on a slip

`EvaluateSlip` also grades each leg by what it does for the ticket. `LegGrade.Fit` (`*LegFit`) sits beside the
standalone price grade; `LegGrade.Letter` and `Score` never move, so board rows, the explorer, research, and eval leg
bands keep reading price. Fit is leave-one-out, computed only when the ticket has two or more graded legs:
`CondProb = joint(ticket) / joint(ticket without the leg)`, `PayoutLift = EstTicketDec / EstTicketDec without it`, and
the fit score is `evToPriceScore(CondProb × PayoutLift − 1)`. A cross-game leg with no warnings lands on its standalone
score; same-game legs use their per-game copula group, so a correlated stack lifts less than its leg decimals and a
fight cuts deeper. `PayoutShare = 1 − 1/PayoutLift` and `WithoutProb = CalibratedProb / CondProb` price the leg's payout
share and the chance without it; `TicketLine` renders both under the reasons, says `about` for same-game estimates, and
stays empty when the leg adds no lift.

Only signals naming the leg move its fit. A positive pair (`>= 0.15`) adds the single `+3` stack credit; a negative pair
or a `trailing_rb`, `total_contradiction`, `blowout_passing`, `book_combo_ineligible`, or `book_combo_restricted`
warning caps the fit at `72` (Danger) or `84` (Warn); `chalk` caps at `84`; unpriced overlay Danger/Warn keep the
standalone caps. `LegFit.Reasons` holds one to three friendly lines that name the other legs and owners. Roles are
assigned first match: Saboteur (conflict cap), Dead weight (`CondProb >= 0.95` or `PayoutLift < 1.10`), Stack piece
(positive pair), Anchor (`CondProb >= 0.65`), Hail Mary (`PayoutLift >= 2.5`), then Lone wolf. A slip with fewer than
two graded legs has no fit, and thin legs stay out of the fit ticket while the gradable legs fit against each other.
Exact caps and role order live in
[Analyzer rules](../reference/analyzer-rules.md#leg-fit-caps-and-roles).

### Distributional prop models, real-line calibration, and copula script scoring

`internal/modelv2` loads a self-contained embedded JSON artifact built offline in `ml/` with zero runtime Python or
external I/O. Flat gradient-boosted trees predict full outcome distribution parameters (zero-adjusted Gamma/Log-Normal
for yardage; Negative Binomial, Poisson, or Bernoulli for counts and TDs), with Weeks 1–5 Empirical Bayes shrinkage
toward role-archetype priors (`QB`, `WR1`, `WR2`, `TE1`, `RB1`, `RB2`).

Offline training fits each distribution on real nflverse outcomes and checks outcome-fit NLL against a naive
EWMA-centered baseline. Market blending and post-hoc calibration run only against exported pre-kickoff archive lines
(`--real-lines`):

- **Chronological calibration**: Real lines join by ESPN player ID, season, and week. Early real weeks tune the market
  blend weight and select Platt vs. isotonic calibration; later real weeks validate the blended probabilities (see
  [Analyzer rules](../reference/analyzer-rules.md#offline-real-line-calibration-and-the-insufficient-state) for sample
  and week thresholds).
- **Insufficient state**: When real lines are omitted or a market misses those thresholds, the market is marked
  insufficient with an identity calibrator, skips model-vs-market gates, and never substitutes synthetic lines.

Multi-leg tickets score game-script fit using a deterministic Gaussian copula: independent games multiply, while
same-game legs share a regime correlation matrix (heavy favorite, shootout, or neutral) evaluated over 8,192
quasi-Monte-Carlo normal vectors. Correlation matrices come from real outcome co-movement, and offline SGP log-loss
validation runs only when at least 100 real same-game line pairs exist (otherwise recorded as insufficient). At runtime,
the joint-to-independent ratio drives Script Fit, and each per-game joint also prices the ticket, so a coherent stack
earns one `+3` build credit without paying twice for the correlation.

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
external signals), `EngineV2` shifts the gated market blend weight +15 pp toward the live market anchor (up to 95%) and
surfaces the "High uncertainty" badge in the UI.

### Model lean and the real-line gate

Independent model probabilities stay separate from the market-grounded letter unless a market proves itself against
archived real lines:

- **Model lean**: `LegGrade.Lean` records the v2 prop model for prop markets only when inputs are adequate (player stats
  exist, at least 1 game played, and at least 75% of features are non-NaN), and nfelo for spread and moneyline under
  `nfelo:<MARKET>`. Missing or inadequate inputs leave the lean nil rather than inventing a probability.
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

### Score, explained factors, and display meters

`Stability & Tail Risk`, `Context & Traps`, and weighted pillar rollups are removed. Each leg and slip starts from its
**Price & Vig** base score, adds one `+3` coherent-stack credit on multi-leg slips, and applies caps only for unpriced
risks, script conflicts, or a Long shot or Lottery ticket Reach (exact thresholds and caps live in
[Analyzer rules](../reference/analyzer-rules.md#score-display-meters-and-score-caps)).

The drawer shows three meters: **Price & Vig**, **Script Fit**, and display-only **Hit Chance** (neutral fair hit
probability, which never moves the build letter; the Reach cap only squeezes the letter the slip shows). Heavy chalk
appears once as a payout note in **Price & Vig**.

## Cleanest builds (highlights)

While a slip is open and the viewer still needs picks, `board.SelectHighlights` (`internal/board/highlights.go`)
surfaces top A-grade fair-price plays from cached SQLite odds using `LoadBoardSignals` and non-green Build Grade tokens,
without triggering any external API calls. With no legs on the slip yet, the strip reads
**"Cleanest builds on the board"** (or **"Cleanest builds in this game"** in `#pick-detail`) and means picks priced at
or better than fair:

- **Leg selection**: scores unpicked, non-OTHER board rows with `ScoreLeg`, keeps A-grade legs (`>= 85`, priced at or
  better than their market `FairRef`), ranks by score and payout, and caps at 1 leg per player (up to 3 legs).
- **Bounded combo generation**: evaluates conflict-free 2- and 3-leg combos from up to 12 top A-grade legs (plus up to 6
  B-grade same-game partners), keeping A-grade combos (up to 2 on the hub, or 1 same-game combo in `#pick-detail`).
- **Consistency**: because highlights run through `ActiveEngine`, adding a highlighted leg or combo lands on the slip
  with the exact same grade. When nothing reaches A, the strip hides cleanly.

Once the slip has legs, `HighlightOptions.SlipLegs` switches the strip to **"Best fits for this slip"**:

- **Prefilter**: unpicked rows with a standalone grade of B or better, excluding any leg already on the slip, capped at
  24 candidates.
- **Fit ranking**: each candidate is scored as `SlipLegs + candidate` through `EvaluateSlip`, and only A fits are kept,
  ranked by the candidate's `Fit` score. The card shows the fit pill and role, and the leg drawer keeps the standalone
  grade as its "On its own" line. A cross-game candidate's fit equals its standalone price; a same-game candidate is
  priced through the assumed SGP hold, so it only surfaces when its fit still reaches A. Parlay combos stay on the
  no-slip path: they are not scored against the open slip, so one that fights the slip's script cannot show under the
  fit title.
- **Cost**: the prefilter and cap bound fit scoring to at most 24 extra `EvaluateSlip` calls, and
  `TestSelectHighlightsFitLatencyBudget` holds the full-slate strip under the analyzer's 100 ms ceiling. It times the
  fastest of three runs and allows 250 ms on shared CI runners so scheduler noise cannot fail a healthy build.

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

Both `EngineV2` (active) and `EngineV1` (additive baseline) stay registered in `BuiltInEngines` for side-by-side evals.
To prevent leakage, `internal/eval` reads nflverse rows strictly before the target week and reconstructs game logs,
injuries, rosters, and sharp benchmarks only from pre-kickoff archive payloads. Eval supports user slips (`ModeSlips`)
and market-wide replay (`ModeMarket`) across **Explaining Vegas** and **Beating Vegas (Alpha Gate)**, records provenance
(data source, sample count, weeks, and books) on every suite section rendered in Grading Results (`/docs/evals`),
exports per-book pre-kickoff lines, and writes `gates.json` over weeks strictly after the embedded artifact's
calibration weeks. In slips mode (`ModeSlips`), Grading Results (`/docs/evals`) and `cmd/eval` band tables also report
per-leg **Line Move** by grade band (`BandStats.AvgLineMove` / `LineMoveCount`), comparing the leg's implied probability
at `legs.created_at` with the newest archived pre-kickoff price for the same book (when unique) or pre-kickoff consensus
at the exact same line (skipping mismatched lines); line movement is not shown on individual slips. Settled v2 slips
that carry a logged wager also report a **Ticket Price Check** (`Report.TicketPrice`) in `cmd/eval` and Grading Results:
the median gap between the slip's `EstTicketDec` and each member's `wagers.odds` (converted to decimal), bucketed by the
largest same-game leg group on the slip (`1` means no two legs share a game). A positive gap means the estimate pays
more than the logged ticket; a negative gap means `SGPHoldPerLeg` assumes more hold than the book charged. This is the
offline calibration loop for the assumed same-game hold. `.github/workflows/ci.yml` runs `cmd/eval` against
`benchmark_dataset.json`. See
[Local development](../guides/local-dev.md#offline-grading-evals).

## Docs hub and help bubbles

Every annotation pairs with a `?` bubble that opens its standing explanation in Docs: the slip panel's "How grading
works" link points at `/docs/grading`, and inline bubbles carry `?from=` so the page can offer a way back. See
[Docs hub](docs-hub.md).

## Tone

Warnings, meter summaries, and "Why" bullets read like a sharp friend's heads-up: short, specific, and free of lectures.
They name the people, teams, odds, and fair prices, never say "don't", and never expose raw "+EV %" copy.

## Inputs

`AnalyzeSlip`, `EvaluateSlip`, `ScoreLeg`, and `ScoreSlip` take `legs`, `games` (teams, weather, nfelo, nflverse EPA &
pace, role defense, `MarketScript`, merged injuries, Power-devigged benchmarks, `ContextSignals`), and `stats` (ESPN
logs, position, role archetype, EWMA usage, `ContextSignals`). `LoadSlipSignals`, `LoadBoardSignals`, `LoadGameSignals`,
and `LoadPlayerResearchSignals` load these maps in batched SQLite queries, failing soft when feeds are stale. Legs with
`OTHER` or an unmatched `GameID` are skipped cleanly, and output order is deterministic.

## Related

- [Analyzer rules](../reference/analyzer-rules.md): every warning rule, trigger, scoring formula and caps, model family,
  copula threshold, overlay table, and v1 rubric reference.
- [Odds math](../reference/odds-math.md): Power and Shin de-vigging, fair EV, and live progress math.
- [Slips](slips.md): the legs, highlights, and games the banner reads.
- [Docs hub](docs-hub.md): the Docs screens and the `?` bubble targets.
- [Data refresh](data-refresh.md): where weather, nfelo, nflverse, and expected-opportunity signals come from.
