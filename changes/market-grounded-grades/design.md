# Design: Ground Build Grades in market facts and real data

## Context

Grading lives in `internal/analyzer`. `EngineV2` (`grade_v2.go`) scores each leg on four pillars and rolls them into a
0–100 score, then maps the score to a letter with the `RubricV1` bands (A ≥ 85, B ≥ 73, C ≥ 60, D ≥ 48).
`diagnostics.go` builds the descriptor, signal pills, Context Radar, and Process vs. Outcome labels. `internal/web`
(`analyzer.go`, `partials.html`, `analyzer_guide.html`) renders the glance card, drawer, and `/docs/grading`.
`internal/board/highlights.go` reuses the active engine to pick "Cleanest builds."

The probability that drives the letter today comes from `resolveLegProbs`:

```mermaid
flowchart TD
  Leg --> PM{"prop model for market?"}
  PM -->|yes| Pred["modelv2.PredictLeg: model ⊕ market (w=0.70) → Platt calibrator"]
  PM -->|no| GL{"game line?"}
  GL -->|yes| Blend["0.70 × sharp/consensus + 0.30 × nfelo or MarketScript"]
  GL -->|no| Retail["retail implied ÷ 1.045"]
  Pred --> Cal["CalibratedProb"]
  Blend --> Cal
  Retail --> Cal
  Cal --> EV["FairEV(CalibratedProb, retail odds)"]
  EV --> Price["Price & Vig pillar (40%)"]
  Stab["Stability (base 82, chalk −10..−18)"] --> Roll["weighted rollup"]
  Ctx["Context (base 75 + overlay deltas)"] --> Roll
  Price --> Roll
  Roll --> Letter
```

Constraints that bind the design:

- **Market anchors.** `BuildSharpBenchmarks` (`sharp.go`) de-vigs two-sided quotes by tier: Tier 1 (Pinnacle, Circa,
  Bookmaker), Tier 2 (LowVig, BetOnline), and Tier 3 (three or more traditional books). The board is DraftKings plus
  FanDuel, so most props have only two books and fall below Tier 3. A prop's anchor counts only when its line exactly
  matches the leg's line, and `ANYTIME_TD` and `YES` sides are skipped. In practice most props grade on the model alone.
- **Odds storage.** The `odds` table keeps one row per (game, book, market, team, player, side) with `line`, `price`,
  and `fetched_at`, so both sides at one book are available. `legs` has no `book` column, but it does have `created_at`.
- **The eval suite already replays real lines.** `internal/eval` market mode (`loadMarketWeek`, `BuildMarketCandidates`,
  `MarketGrader`) rebuilds pre-kickoff odds from the newest archived body fetched before kickoff. It builds candidate
  legs with board consensus lines and prices, then grades them against box scores or nflverse rows. The "Beating Vegas"
  alpha gate (n ≥ 250, log-loss skill > 0, flat ROI > 0) is computed there and shown in Grading Results, but nothing
  reads it at runtime.
- **The ML pipeline.** `ml/` trains each market's distribution on real nflverse outcomes (`data.py` via `nflreadpy`).
  `train.py:_baseline_market_grid` builds a synthetic market and synthetic lines. They drive `tune_blend_and_calibrator`
  (blend weight searched in [0.70, 0.85]), held-out metrics, the copula SGP eval lines, and `_assert_pipeline_gates`.
  `export.py` writes `internal/modelv2/artifacts/v2.json.gz`, the parity vectors, and `ml/reports/latest.md`.
  `modelv2.ArtifactBundle` embeds the artifact. Game-line training reads nflverse `games.csv`, which carries real
  closing spreads and totals.
- **Purity.** Analyzer functions stay pure: no clock, no I/O. Evals and training run offline, started by a person
  (`mise run eval-prod` restores a Litestream snapshot). No scheduled jobs, and no new credit spend.

## Approach

### 1. Fair reference: the letter's only probability

A new `FairRef` replaces `CalibratedProb` as the probability every letter computation reads. It comes only from market
prices.

```go
type FairSource string // "sharp", "consensus", "two_way", "one_way_est", "" (none)

type FairRef struct {
    Prob     float64    // de-vigged probability for the leg's side at the leg's line
    Source   FairSource
    Label    string     // "Pinnacle", "DK + FD no-vig", "typical ATD book cut"
    Line     *float64   // line the reference was priced at
    Adjusted bool       // line-shifted from a nearby game-line reference
}
```

Resolution order, first match wins:

```mermaid
flowchart TD
  L["Leg (market, side, line, odds)"] --> S{"Tier 1/2 sharp quote?"}
  S -->|"same line"| Sharp["sharp"]
  S -->|"game line, other line"| Shift["sharp, normal line shift (existing adjustGameLineProb)"]
  S -->|no| C{"Tier 3 consensus at leg's line?"}
  C -->|yes| Cons["consensus"]
  C -->|no| T{"any book with both sides at leg's line?"}
  T -->|yes| Two["two_way: Power de-vig, median across books"]
  T -->|no| O{"one-sided market (ANYTIME_TD) with odds?"}
  O -->|yes| One["one_way_est: implied ÷ (1 + typical hold)"]
  O -->|no| None["none → Not enough data to grade"]
```

- Tier 4 (`two_way`) lives in `sharp.go`. Candidates are keyed by line as well as `SharpKey`, so a DraftKings leg at
  54.5 finds DraftKings' own 54.5 pair even when FanDuel posts 55.5. This replaces today's single-line Tier 3 pick for
  props.
- `one_way_est` uses a per-market typical hold constant in `V2Config` (ANYTIME_TD seeded at 0.12). The leg's letter is
  capped at B (`v2CapWarnMax`) with descriptor "Unverified Price", because we cannot check the price.
- `nfelo` and `MarketScript` no longer feed the letter's probability. `GameLineMarketBlend` is removed.

### 2. Price score per leg, independent of leg count

Building multi-leg slips is the point of the app, so leg count never moves the letter. The slip grade judges how well
each piece is priced and how the pieces fit, not whether to parlay.

- A leg's price score uses `ev = FairRef.Prob × decimal(odds) − 1`.
- A slip's uses the per-leg equivalent of the ticket's EV: `perLegEV = (jointFair × combinedDecimal)^(1/n) − 1`.
  - `jointFair` is the product of the legs' fair references, times the copula's `CorrMultiplier` for same-game legs. The
    copula now receives `FairRef.Prob` instead of `CalibratedProb`.
  - Taking the n-th root removes leg count: five fair-priced legs score like one fair-priced leg. A same-game parlay
    whose book price undercuts the correlated fair joint still lowers `perLegEV`, because that is a pricing fact about
    the combination, not about how many legs it has.
- Every leg-count charge goes away: the `ParlayVigDragStep` price drag, the "Compounding N legs" stability deduction,
  and the slip-level chalk drag. The Longshot descriptor is not applied to slips on leg count alone.

One monotone curve, `evToPriceScore`, serves legs and slips. Its anchors live in `V2Config` so evals can tune them:

| Per-leg EV | Score | Letter | Typical leg or slip                   |
| ---------- | ----- | ------ | ------------------------------------- |
| ≥ +2%      | 92    | A      | Beat the fair price                   |
| 0%         | 86    | A      | Fair price                            |
| −4.5%      | 77    | B      | -110 legs, any number of them         |
| −9%        | 67    | C+     | Steep juice, or a mildly taxed SGP    |
| −15%       | 55    | D      | Heavy juice or a heavily taxed SGP    |
| ≤ −25%     | 42    | F      | Junk price                            |

**The ticket's book cut moves out of the grade.** `TicketHoldPct = 1 − jointFair × combinedDecimal` is surfaced on
`SlipGrade` and shown only in the drawer's Market Reality box, next to Vegas Implied and Fair No-Vig Est.: "Book's cut
on the whole ticket: ~21%." It uses the neutral text color, gets no tone class, signal pill, or warning, and never
appears on the glance card. The "What would make this cleaner?" nudge never suggests dropping legs.

### 3. The letter as score plus explained factors

The weighted four-pillar rollup goes away. Each factor carries its points and the sentence that explains them, so the
drawer can list the points next to their reasons:

```mermaid
flowchart LR
  Hold["evToPriceScore(per-leg EV vs. FairRef)"] --> Base["base score"]
  Base --> Script["+ script: untaxed stack +3..+6; Warn conflict cap 84; Danger or corr < 0.85 cap 72"]
  Script --> Risk["+ unpriced risk caps (own player status, external Unpriced signals)"]
  Risk --> Lean{"real-line gate passed for this market?"}
  Lean -->|no| Letter["letter + displayGrade"]
  Lean -->|yes| Shift["fair prob = gated blend(FairRef, model) → re-score"] --> Letter
```

The pillar meters become three display meters:

- **Price & Vig**: the score.
- **Script Fit**: correlation and conflicts.
- **Hit Chance**: the fair hit probability against the Hit-Rate Realism bar. It never moves the letter.

The Stability pillar, its chalk penalty, its CV and skew deductions, and the slip-level chalk drag all go away. Chalk
appears once, as a payout note in Price & Vig ("-300 pays 1.33×"). The Longshot descriptor stays, driven by fair hit
probability.

### 4. Why the line is here

`OverlayFinding` gains a kind and a direction. Only `unpriced` findings move the letter:

```go
type FindingKind string // "explains" | "unpriced"

type OverlayFinding struct {
    // existing fields…
    Kind    FindingKind
    Against bool // the fact cuts against this leg's side (e.g. wind vs. a passing over)
}
```

| Overlay                                 | Kind                       | Effect on letter                    |
| --------------------------------------- | -------------------------- | ----------------------------------- |
| Leg's own player Out or Doubtful        | unpriced                   | Danger cap 72                       |
| Leg's own player Questionable           | unpriced                   | Warn cap 84                         |
| External `ContextSignal` with `Unpriced` | unpriced                   | the signal's own cap                |
| Wind, fake weather, QB drag, teammate-out, hook, key number, shrinking role, TD spike, narrative streak, pace, matchup | explains | none |
| Model-market divergence                 | moves to the model lean (§5) | none                              |

`ContextNote` replaces its `Tag`/`PricedIn` fields with `Explains` (the sentence linking the fact to the price) and
`Against`. Copy follows the sharp-friend tone: "22 mph winds in Buffalo; that's why this over is priced low." The glance
card shows the strongest `Against` note as a **heads-up** line under the grade. It shows even on A grades, because a
good-looking price is when someone is least likely to check the news. The drawer section is renamed "Why the line is
here" and lists up to four notes. The `TagAlreadyInLine` and `TagLikelyPricedIn` constants and the "Already in the line"
Why popover are deleted.

A retail line that trails the sharp line is already captured in price, since the fair reference is the sharp line
shifted to the leg's number. The note names the gap and the context behind it.

### 5. Model lean behind the real-line gate

```go
type ModelLean struct {
    Market      string
    ModelProb   float64  // model's own probability for the leg's side
    FairProb    float64  // FairRef.Prob for comparison
    Source      string   // "v2 prop model" | "nfelo"
    CountsToward bool    // real-line gate passed for this market
    GateNote    string   // "Passed real-line check on 412 legs (Wk 10–14)" or "Explain-only until it beats real lines"
}
```

- `LegGrade.Lean *ModelLean` is set only when the model ran on adequate inputs. Adequate means player stats exist,
  `GamesPlayed ≥ 1`, and at least 75% of the model's features are non-NaN. Otherwise the lean is nil. Missing data never
  becomes a probability.
- The lean renders in the drawer as its own labeled block, and on the glance card only when |model − fair| ≥ 4 points:
  "Our model leans Under: 58% vs. market 52%." Copy never says "edge" or "+EV."
- When the gate passed for that market, the letter's probability becomes
  `w × FairRef.Prob + (1 − w) × calibrated model`. Here `w` is the blend weight tuned on real lines (§7), and a
  `MaxLeanShift` of 0.04 bounds how far the model can move it. A fair reference must exist, so the model never grades
  alone.
- `nfelo` becomes a lean for SPREAD and ML under gate key `nfelo:<MARKET>`, replacing the 30% blend.
- The `HeightenedUncertaintyBlendBoost` path only affects the lean now.

Gates are an embedded file next to the artifact, generated offline and committed by a person:

```go
// internal/modelv2/artifacts/gates.json
type GateFile struct {
    ArtifactSHA256 string                // must equal the embedded artifact's hash
    GeneratedAt    string
    Markets        map[string]MarketGate // "REC_YDS", "nfelo:SPREAD", …
}
type MarketGate struct {
    Passed       bool
    Provenance   Provenance
    LogLossSkill float64
    BrierSkill   float64
    FlatROI      float64
}
type Provenance struct {
    DataSource string   // must be "archive" for Passed
    Samples    int
    Seasons    []int
    Weeks      []string // "2026-REG-10"…
    Books      []string
    CalWeeks   []string // weeks used to tune blend/calibrator (from the artifact)
}
```

```mermaid
stateDiagram-v2
  [*] --> ExplainOnly: no gates.json entry, or hash mismatch
  ExplainOnly --> Counts: eval-prod writes Passed=true (archive data, n ≥ 250, skill > 0, ROI > 0, eval weeks after CalWeeks)
  Counts --> ExplainOnly: artifact retrained (hash changes) or next gate run fails
  Counts --> Counts: gate re-run passes
```

`modelv2` loads the gate file at startup with the bundle. A missing, malformed, or mismatched file means every market is
explain-only. That is the safe default, and it is the state this change ships in.

### 6. Fail soft and thin data

`LegGrade` gains `ThinData bool` and a `ThinReason` string. When `FairRef.Source == ""`, the leg has no letter. It shows
a neutral "Not enough data to grade" pill with the reason ("No two-sided price at 54.5"). A slip with any thin leg gets
per-leg letters, but its ticket letter reads "Not enough data to grade the whole ticket," since the ticket's fair price
is unknown. Legs with `OTHER` or no game keep today's behavior: no pill at all.

### 7. Real lines into training and evals

```mermaid
sequenceDiagram
  participant P as Person
  participant E as cmd/eval (Go, prod snapshot)
  participant Py as ml/export.py
  participant R as repo
  P->>E: mise run eval-prod -- --mode market --export-lines lines.jsonl
  E->>E: replay weeks: newest archived odds before kickoff, MarketGrader results
  E-->>P: lines.jsonl (one row per selection × book × line, with provenance)
  P->>Py: uv run python -m ml.export --real-lines lines.jsonl
  Py->>Py: train distributions on nflverse outcomes (unchanged)
  Py->>Py: join real lines by espn_id + season/week; chronological split
  Py->>Py: tune blend + calibrator on early real weeks; validate on later real weeks
  Py-->>R: v2.json.gz with per-market provenance + report
  P->>E: mise run eval-prod -- --mode market --write-gates gates.json
  E->>E: replay ONLY weeks after artifact CalWeeks with gated-blend engine
  E-->>R: gates.json (ArtifactSHA256, per-market Passed + provenance)
```

**Export (`internal/eval`, `cmd/eval --export-lines`).** The export reuses market-mode replay but emits per-book rows
instead of board consensus. Each row carries:

- season, week, game ID, kickoff, and the snapshot's `fetched_at` (always before kickoff)
- market, ESPN player ID, player name, team, side, and line
- book, its price, and the opposite side's price at the same line when present
- the resolved `FairRef` (prob, source, label)
- the graded result: hit, miss, or push. Pushes are kept and flagged, and training drops them.

Snapshot provenance (archive key and body hash) rides along so any row can be traced to the raw response.

**Training (`ml/`).**

- `_baseline_market_grid` and every synthetic line and probability are deleted.
- With `--real-lines`, each market's real rows join the leak-free features by `espn_id` (via the nflverse players
  table), season, and week. They then split by time:
  - the first 60% of real weeks tune `market_blend_weight` (range widened to [0, 1]) and pick Platt vs. isotonic;
  - the last 40% produce that market's validation metrics.
- Each market records its `provenance` (as in the Go `Provenance` struct) plus `cal_weeks` in the artifact.
- A market with fewer than 250 real rows in its validation slice gets `real_line_status: "insufficient"`, an identity
  calibrator, and no market-comparison metric. The pipeline never substitutes synthetic data.
- Without `--real-lines`, every market is `insufficient`.
- The model-vs-market log-loss and Brier gates in `_assert_pipeline_gates` apply only to `sufficient` markets.
- A new **outcome-fit** gate compares each distribution's held-out NLL on real nflverse outcomes against a naive
  baseline (a family distribution centered on the shrunk EWMA anchor). It is labeled as outcome fit, not market skill.
- The copula keeps correlations estimated from real outcome co-movement. Its SGP check evaluates on real same-game line
  pairs when there are at least 100, and is otherwise recorded as `insufficient`.
- `ml/reports/latest.md` gains a provenance column for every metric.

**Gate writer (`--write-gates`).** It runs market mode with a gated-blend engine variant over weeks strictly after the
artifact's `cal_weeks`. Per market, it computes the existing alpha-gate metrics against `FairRef` and writes
`gates.json`. Weeks overlapping `cal_weeks` are excluded, and the run fails if no later weeks exist.

**Provenance guards (tests that run in CI):**

- `gates.json` parses and its `ArtifactSHA256` matches the embedded artifact, or the file is absent.
- Every `Passed` entry has `DataSource == "archive"`, `Samples ≥ 250`, positive log-loss skill and flat ROI, and weeks
  disjoint from and later than `CalWeeks`.
- Every artifact market metric that claims market comparison has `real_line_status == "sufficient"` with archive
  provenance.
- A Python unit test asserts no code path produces `p_market` or lines without a real-line source.

### 8. Post-game honesty and line movement

`ClassifyProcessOutcome` keeps its four keys and labels but softens the summaries:

| Label         | New summary                                  |
| ------------- | -------------------------------------------- |
| Clean Hit     | "Fair price, and it paid."                   |
| Tough Beat    | "Fair price, didn't land. That's variance."  |
| Total Bailout | "Steep price, but it hit."                   |
| Book Donation | "Steep price, and it didn't land."           |

A per-leg **line move** metric joins the eval suite for slips mode. It compares the leg's price at `legs.created_at`
with the newest archived pre-kickoff price for the same book (when the book matches one row) or the consensus, at the
same line. The suite reports the average implied-probability move by grade band. It shows in Grading Results, not on
slips. Grading Results also prints each section's provenance (data source, sample count, weeks).

### Rejected options

- **Keep pillars, retune the weights.** The constants (Stability 82, Context 75) would still flatten the scores, and the
  model would still drive letters through Price & Vig.
- **Drop the model.** It powers the "above his median" explanations and can earn letter weight through the gate.
- **Buy historical prop odds.** That spends scarce credits on data the archive gathers for free each week.
- **Fit the gate inside Python.** Go market replay is the code path that matches production signals and is already
  leak-free, so the gate that unlocks letters must come from the same engine that serves them.
- **Score against "fair" from a single opposite side at a different book.** Mixing books' sides understates the hold.
  Pairs must come from the same book.

## Verification

Standard checks: `go generate ./...`, `golangci-lint run ./...`, `go test ./...`, `uv run pytest` in `ml/`,
`good-vibes docs lint`.

Behavioral tests (table-driven, through `EvaluateSlip`):

- **Spread across game lines.** A fair -110 spread grades B (≈77); the same leg at +100 grades A; at -125 vs. a fair 50%
  it grades C. Single legs at -300 and +250, each priced at fair, grade A and differ only in descriptor or Hit Chance.
- **Leg count is neutral.** One, two, three, and five -110 legs across games all grade the same B. `TicketHoldPct` reads
  about 4.5, 9, 13, and 21, and appears only in the drawer's Market Reality box with no tone class. Adding a fair-priced
  leg to a slip never lowers its letter. A same-game parlay priced below its correlated fair joint still scores lower
  than the same legs across games.
- **Props without a sharp quote.** A DraftKings Over at 54.5 with DraftKings' own Under at 54.5 uses `two_way`. Moving
  the leg line 10 yards with matching two-way prices changes the letter only through price. The audit's A↔F swing must
  not reproduce.
- **Thin data.** A prop with no opposite side and no sharp quote is `ThinData` with no letter. A prop with no player
  stats has a nil lean and grades purely on price. A slip containing a thin leg has no ticket letter.
- **ANYTIME_TD.** It gets `one_way_est`, is capped at B, and shows the "Unverified Price" descriptor.
- **Why the line is here.**
  - Wind of 22 mph on a passing Over yields a heads-up note with `Against`, and the score is unchanged with or without
    the wind.
  - The leg's own player Questionable caps at 84; Out caps at 72.
  - No output string contains "Already in the line" or "Likely Priced In".
- **Lean gating.** With no `gates.json`, a lean shows and the letter equals the no-model letter. With a fixture gate
  file whose hash matches, the letter moves by at most `MaxLeanShift`. With a mismatched hash, it behaves as no gates.
- **Highlights.** "Cleanest builds" selects only legs whose fair price is at or better than fair. A model-favored leg
  with a worse-than-fair price never appears.
- **Eval export.** A fixture archive yields rows whose `fetched_at` precedes kickoff, and the rows carry per-book
  prices, opposite prices, and results. A snapshot after kickoff is never used.
- **Python pipeline.**
  - Given a fixture real-lines file, training records `sufficient` or `insufficient` correctly and the calibration weeks
    precede the validation weeks.
  - Without the file, every market is `insufficient` and the model-vs-market gates are skipped, not faked.
  - Parity vectors still match between Go and Python.
- **Gate writer.** It refuses to run when the eval weeks overlap `CalWeeks`, and it writes `Passed=false` below 250
  samples.
- **UI.** Phone-width (375px) checks via the run skill or the sandbox:
  - the glance card shows the grade and a heads-up, with no book-cut line;
  - the drawer's Market Reality box shows the ticket's book cut in neutral text;
  - the drawer shows Price & Vig, Script Fit, Hit Chance, Why the line is here, and the Model lean block labeled
    "Explain-only";
  - the thin-data pill renders neutrally in all three themes.
- **Real-data smoke.** `mise run eval-prod -- --all --mode market` on a prod snapshot. Record the letter distribution
  per market (expect a spread, not a wall of B), the share of props by `FairSource`, and the A-band hit rate against
  fair probability. Attach the output to the phase handoff.

## Risks

- **Letters shift for everyone.** Props graded by the model alone move the most, and prices better than fair now reach
  A. The model card and the `/docs/grading` intro explain the change. Watch bug reports and the letter distribution from
  the real-data smoke run.
- **Leg count sneaking back in.** A later tweak (a slip-level longshot cap, a nudge to drop legs) could penalize parlay
  size again. The leg-count-neutral test guards the letter, and the drawer test guards the book cut's neutral styling.
- **Two-way coverage could be worse than expected.** If Parlay API often lists one side only, many props become thin
  data. The smoke run reports the `FairSource` mix. If more than about 30% of props are thin, the design falls back to
  `one_way_est` with a measured per-market hold before shipping.
- **Price-curve anchors are judgment calls.** They live in `V2Config` and the eval suite reports band calibration, so
  tuning stays data-driven later.
- **Leakage in the gate.** If gate weeks overlapped calibration weeks, a market could pass on data it was tuned on. The
  CI provenance test and the writer's refusal check catch this.
- **Artifact retrain with no real lines.** Every market becomes explain-only. That is safe by construction, and the
  report says so plainly.
- **Join misses between the archive and nflverse IDs** shrink the real-line sample. The export reports joined vs.
  dropped counts, and the training report repeats them.
- **Copula stays in the letter for same-game legs.** Its correlations come from real outcomes, not market prices.
  Correlation is the one modeled input left in the letter. It's documented, and its SGP check gets real-line provenance.
- **Highlights may go empty** when nothing is priced at fair. The strip already hides cleanly.

## TODO

### Phase 1: Market-only fair reference and leg-count-neutral price

Complexity: high (replaces the probability every letter reads and the slip rollup, touching sharp tiers, copula inputs,
diagnostics, highlights, and the grade view while keeping v1 comparisons working)

Risk: medium (every slip, tray, and highlight letter changes; unit tests cover the math but phone-width rendering and
real coverage need manual and eval checks)

- [x] Add `FairRef` resolution in `internal/analyzer`.
  - Resolve in order: Tier 1/2 sharp (with game-line shift), Tier 3 consensus at the leg's line, a new line-keyed Tier 4
    same-book two-way de-vig in `sharp.go`, and a one-sided estimate for ANYTIME_TD from a `V2Config` typical hold
    (capped at B with an "Unverified Price" descriptor).
  - Stop feeding nfelo, MarketScript, the prop model, and the retail ÷ 1.045 fallback into the letter's probability.
  - Mark legs with no reference `ThinData` with no letter.
  - Tests: the game-line, prop, ANYTIME_TD, and thin-data cases from Verification.
- [x] Replace the leg and slip Price & Vig math with `evToPriceScore` over per-leg EV against fair references.
  - Feed `FairRef.Prob` into the copula for `jointFair`, and take the n-th root of the ticket's EV so leg count never
    moves the letter.
  - Remove the parlay drag step, the "Compounding N legs" stability deduction, the slip-level chalk drag, and any
    slip-level longshot cap or nudge driven by leg count alone.
  - Expose `TicketHoldPct` on slip grades, and render it only in the drawer's Market Reality box as neutral text
    ("Book's cut on the whole ticket: ~N%"), never on the glance card.
  - Render the "Not enough data to grade" pill and the slip-level thin message.
  - Tests: the leg-count-neutral case, the SGP undercut case, and render tests at the GradeView level.
- [x] Docs: rewrite the grading sections of `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` (fair
      reference order, per-leg price curve, leg-count neutrality, book cut as a fact, thin data). Update
      `docs/reference/odds-math.md` for the Tier 4 two-way de-vig. Update the `/docs/grading` guide template and
      `RuleDocs`/rubric output. Change the highlights copy to name fair-price selection.

### Phase 2: Why the line is here, unpriced risk, and Hit Chance

Complexity: medium (reclassifies every overlay and reshapes diagnostics and UI sections across analyzer and web, with
clear rules per overlay)

Risk: medium (copy and layout changes on every slip are only partly covered by render tests; letter math stays
unit-tested)

- [x] Add `Kind` (explains or unpriced) and `Against` to `OverlayFinding`, following the overlay table.
  - Only the leg's own player Out/Doubtful/Questionable and `ContextSignal`s flagged `Unpriced` may cap the letter;
    every other overlay stops changing the score.
  - Move model-market divergence out of overlays.
  - Delete the Stability pillar, its chalk penalty, and the CV/skew deductions. Add the display-only Hit Chance meter
    and the single chalk payout note in Price & Vig.
  - Tests: the wind-unchanged-score, Questionable, and Out cases.
- [x] Replace Context Radar with "Why the line is here."
  - `ContextNote` gets `Explains` and `Against` and drops its tags.
  - Add the glance-card heads-up line, showing the strongest `Against` note even on A grades.
  - Remove the "Already in the line" Why popover. Update the model card copy.
  - Tests assert no "Already in the line" or "Likely Priced In" strings remain in templates or output.
- [x] Docs: amend the glossary's **Build grade** term to say it scores price against the fair reference, script fit, and
      unpriced risk (no priced-in context). Add the **Fair reference** term. Update `docs/concepts/analyzer.md`,
      `docs/reference/analyzer-rules.md`, `docs/concepts/docs-hub.md` (bubble anchors), and `docs/concepts/slips.md` for
      the new sections.

### Phase 3: Model lean behind the real-line gate

Complexity: high (new runtime gate seam tied to artifact identity, with fail-closed loading and a bounded blend that
must not leak model influence when gates are absent)

Risk: medium (a mistake could let an unproven model move letters again; fixture gate files and hash-mismatch tests cover
the seam)

- [x] Add `ModelLean` to leg grades with the input-adequacy check (stats present, games played ≥ 1, at least 75% of features
  non-NaN).
  - Make nfelo a lean for SPREAD and ML under `nfelo:<MARKET>`.
  - Load the embedded `gates.json` in `internal/modelv2`, checking `ArtifactSHA256`; missing or mismatched means
    explain-only.
  - Apply the gated blend with `MaxLeanShift` only for passed markets.
  - Ship with no passed gates.
  - Tests: no-gate, matching-gate, and mismatched-hash fixtures; a nil lean for missing stats; a highlights test proving
    model-favored, worse-than-fair legs never surface.
- [x] Render the Model lean block in the drawer and the glance-card lean line (|model − fair| ≥ 4 points).
  - Copy: "Our model leans …", labeled "Explain-only until it beats real lines" or with the passed gate's sample note.
  - Add a CI test enforcing the gate provenance rules (archive source, n ≥ 250, positive skill and ROI, weeks after
    `CalWeeks`).
- [x] Docs: add the glossary terms **Model lean** and **Real-line gate**. Document the lean, the gate file, and the gate
      lifecycle in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

### Phase 4: Real-line export and gate writer in the eval suite

Complexity: medium (extends existing leak-free market replay with per-book rows, a provenance record, and a gate writer
that must respect calibration-week boundaries)

Risk: low (offline tooling only, no request path; fixture archives and unit tests catch leakage and format drift)

- [x] Add `cmd/eval --export-lines <path>`.
  - Market-mode replay emits per-book JSONL rows: price, opposite price at the same line, `FairRef`, graded result,
    `fetched_at` before kickoff, and archive key and hash.
  - Report joined and dropped counts.
  - Tests use a fixture archive, including a post-kickoff snapshot that must be ignored.
- [x] Add `cmd/eval --write-gates <path>`.
  - Run the gated-blend engine variant over weeks strictly after the artifact's `CalWeeks` and write per-market
    `MarketGate` entries with provenance and the artifact hash.
  - Refuse overlapping or empty week ranges.
  - Add provenance (data source, samples, weeks, books) to every `SuiteReport` section and show it in Grading Results.
  - Tests: overlap refusal, the under-250 result, and report provenance rendering.
- [x] Docs: update `docs/guides/local-dev.md` (offline grading evals) with the export → train → gate workflow and
  `mise run eval-prod` flags. Update the evals ADR-linked concept text in `docs/concepts/analyzer.md`.

### Phase 5: Train and validate on real lines only

Complexity: high (reworks Python calibration, validation, and gates around a chronological real-line join while keeping
Go/Python parity and distribution training intact)

Risk: medium (a wrong join or split could overstate skill, but gates fail closed, provenance tests guard every claim,
and the runtime ignores ungated markets)

- [x] Delete the synthetic market grid from `ml/train.py`.
  - Add `--real-lines` to `ml/export.py`: join by `espn_id`/season/week, tune the blend weight (range [0, 1]) and
    calibrator on the first 60% of real weeks, and validate on the last 40%.
  - Record per-market `provenance`, `cal_weeks`, and `real_line_status`; use identity calibrators for insufficient
    markets.
  - Restrict the model-vs-market gates to sufficient markets. Add the outcome-fit gate against a naive EWMA-centered
    distribution.
  - Tests: fixture real lines, the no-real-lines path, and an assertion that no synthetic `p_market` path exists.
- [x] Extend the artifact schema in `internal/modelv2` and `ml/export.py` for per-market provenance and `cal_weeks`.
  - Evaluate the copula SGP check on real same-game pairs when there are at least 100.
  - Add a provenance column to `ml/reports/latest.md`. Regenerate parity vectors.
  - Regenerate the artifact when the nflverse cache is available; otherwise leave the artifact and note it in the
    handoff, since an unregenerated artifact is still explain-only.
- [x] Docs: update `docs/concepts/analyzer.md` (distributional models, market blending) and
  `docs/reference/analyzer-rules.md` (model families) to describe real-line calibration and the insufficient state.

### Phase 6: Post-game honesty and line movement

Complexity: low (copy changes and one eval metric following existing suite patterns)

Risk: low (record views and eval output are covered by existing render and metrics tests)

- [x] Soften the `ClassifyProcessOutcome` summaries per the design table across slips, `/record`, and member history.
  - Add the per-leg line-move metric to slips-mode evals by grade band, shown in Grading Results with provenance.
  - Tests: record render strings and line-move math (same book vs. consensus fallback, mismatched line skipped).
- [x] Docs: amend the glossary's **Process vs. Outcome** definition to describe price-based process (no claims of
      flagged traps). Update `docs/concepts/record-book.md` and the Grading Results section of
      `docs/concepts/analyzer.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-high
