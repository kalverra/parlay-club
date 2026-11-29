# Design: One grade for how a leg and a slip fit the parlay

## Context

`internal/analyzer` owns every grade. `V2Engine.scoreLegInternal` builds a leg's standalone grade, and `EvaluateSlip`
builds the slip grade and each leg's fit. Today one slip carries four scores:

```mermaid
flowchart TD
  subgraph analyzer
    LEG[scoreLegInternal] -->|"price(FairEV)"| LG["LegGrade.Letter / Score<br/>standalone price"]
    FIT[attachLegFits] -->|"price(CondProb × PayoutLift − 1)<br/>+3 stack, caps, chalk cap 84"| LF["LegGrade.Fit"]
    SLIP[buildMultiLegSlipGrade] -->|"price(Nth root of ticket EV)<br/>+3 stack, caps"| SG["SlipGrade.Letter / Score"]
    SG --> CAP[applyReachCap] --> CAPPED["SlipGrade.Capped<br/>ShownLetter()"]
  end
  LG --> BOARD[board rows, explorer, highlights A strip]
  LF --> HLFIT[highlights 'Best fits' ranking]
  LF --> PILL[leg pill + drawer]
  LG -->|"On its own"| PILL
  CAPPED --> SPILL[slip pill, combo highlight]
  SG --> EVAL[eval bands] --> RB[Record Book + Process vs. Outcome]
```

Facts the design relies on:

- **The Record Book never reads a live grade.** It reads letters from the eval cache's `SlipGrades(engine)`, which
  bucket `SlipGrade.Letter`. Whatever `Letter` means, the Record Book and Process vs. Outcome follow it.
- **Calibration is probability-based.** `calibAccum` reads `CalibratedProb`, `MarketProb`, and `RawModelProb`, never a
  letter or score, so the Brier and log-loss metrics don't move.
- **Letter bands are fixed:** A ≥ 85, B ≥ 73, C ≥ 60, D ≥ 48, F below. The caps stay: danger at 72, warn at 84, and a
  price score under 45 caps at 72.
- **`evToPriceScore` and its anchors stay** (+2% → 92, 0% → 86, −4.5% → 77, −9% → 67, −15% → 55, −25% → 42).
- **`GradingEngine` stays as it is.** `ScoreLeg` and `EvaluateSlip` keep their signatures, and the target slip size
  stays in the web layer. On pace never moves a grade.
- **`EngineV1` stays for comparison.** It emits no breakdown, and views hide the section when the breakdown is nil.
- `docs/concepts/analyzer.md` is already over its 290-line budget (337 lines). This change must shrink it, not grow it.

## Approach

### The score

Every graded leg and slip gets the same four-part score. The points add up exactly:

```text
Score = PriceEfficiency + Script + Reach + Cap      (each an int; Cap <= 0, Reach <= 0)
```

```mermaid
flowchart LR
  EV["EV vs. fair<br/>leg, leg on slip, or ticket"] --> SCALE["scale to one doubling:<br/>(1 + EV)^(1/D) − 1"]
  DUB["D = payout doublings<br/>(clamped per leg)"] --> SCALE
  SCALE --> CURVE[evToPriceScore] --> PE[Price efficiency]
  JOINT[hit chance] --> RCURVE["−3 × log2(0.25 / p)<br/>0 at ≥ 25%, floor −15"] --> RE[Reach]
  PAIRS[copula pairs, stack warnings] --> SC["Script: +3 or 0"]
  CAPS[conflict / unpriced / one-way / severe vig] --> CP["Cap: min(0, cap − subtotal)<br/>and the 0..100 clamp"]
  PE --> SUM((sum))
  RE --> SUM
  SC --> SUM
  CP --> SUM
  SUM --> LETTER[letterForScore]
```

**Price efficiency.** `D` counts how many times the leg or ticket doubles the payout:

- A leg's `D_i = clamp(log2(decimal_i), 1/8, 2)`.
- An even-money leg has `D = 1`, so it scores exactly what it scores today. That is the anchor that keeps the curve
  honest.
- The floor of 1/8 stops anything shorter than about −1100 from blowing up. The ceiling of 2 means a leg past +300 gets
  no further relief, which limits how much the scaling flatters long shots.
- **Slip:** `D = Σ D_i × ln(EstTicketDec) / ln(combinedDec)`. Scaling by the same-game ratio shrinks `D` when the
  same-game cut shrinks the payout. A single-leg slip reduces to the leg formula.
- **Leg on a slip:** `D = clamp(log2(PayoutLift), 1/8, 2)` with the leave-one-out EV that fit already computes.

This replaces the Nth root in `scoreSlipPriceVigPillar` and the raw EV in `attachLegFits`. The chalk fit cap goes away.
The `chalk` warning and its payout note stay as heads-ups.

**Reach.** `Rraw(p) = −3 × log2(0.25 / p)` below 25%, and 0 at or above it. The Reach component is
`round(max(−15, Rraw))`.

- **Slip:** p is `CalibratedProb`, the same joint the Reach chip shows.
- **Standalone leg** (board, research, one-leg slip): p is the leg's own `CalibratedProb`.
- **Leg on a slip:** the leg's marginal cost, `Rraw(joint) − Rraw(WithoutProb)`. The marginal uses the unfloored curve,
  so a leg on a lottery ticket still shows its cost. Then it is clamped to `[−15, 0]`. This is the force that rewards a
  favorite in a fixed slot.

The three constants (−3 per halving, free at 25%, floor −15) go in `V2Config` as `ReachPointsPerHalving`,
`ReachFreeProb`, and `ReachFloor`, next to `PriceCurveAnchors`, so tuning is a config change.

**Script.** Same as today: +3 for a coherent stack with no conflict (slip), or for a positive pair (leg on a slip). A
standalone leg's script is 0, because its Script Fit meter has always been display-only.

**Cap.** Apply the existing danger and warn caps to the subtotal, then clamp to 0..100. The Cap row records the total
change, so the sum always holds. The cap rules are the same as today, except: the chalk cap is gone, and the severe-vig
rule now reads Price efficiency below 45.

### Worked numbers (the fixture targets)

Fair chances assume about a 4.5% two-way hold. Every number below was computed from the formulas above. Tests allow ±1
for rounding.

| Case | Hit chance | Price eff. | Reach | Score |
| ---- | ---------- | ---------- | ----- | ----- |
| Slip: 8 × −300 | 8.3% | 75 | −5 | **70 C** |
| Slip: 2 × +150 | 15.3% | 83 | −2 | **81 B** |
| Slip: 8 × −110 | 0.39% | 76 | −15 | **61 C** |
| Leg: +100, −2% EV | 49% | 82 | 0 | **82 B** (unchanged from today) |
| Leg: −300 sharp, +1% EV | 76% | 92 | 0 | **92 A** |
| Leg: −1000, −2% EV | 89% | 56 | 0 | **56 D** |
| Leg: +2000 ATD, −20% EV | 3.8% | 64 | −8 | **56 D** |
| Fixed slot on a long ticket: −300 | — | 75 | −1 | **74 B** |
| Fixed slot on a long ticket: +150 | — | 83 | −4 | **79 B** |

The Week 12 six-leg ticket (A 91 build at 4.8%) picks up about −7 from Reach and must not grade A.

### Types

```mermaid
classDiagram
  class GradeComponent {
    Key string  // price_efficiency | reach | script | cap
    Label string
    Points int
    Line string  // one roast-safe sentence
    Anchor string  // drawer detail section: book_cut | hit_rate | synergy | context
  }
  class LegGrade {
    Letter, Score  // the one grade; on a 2+ leg slip, graded in context
    Breakdown []GradeComponent
    Fit *LegFit  // context only: Role, CondProb, PayoutLift, PayoutShare, WithoutProb, TicketLine, Reasons
  }
  class SlipGrade {
    Letter, Score  // the one grade
    Breakdown []GradeComponent
    Reach Reach
  }
  LegGrade --> GradeComponent
  SlipGrade --> GradeComponent
  note for SlipGrade "removed: Capped, ShownLetter(), ReachCap"
  note for LegGrade "removed: LegFit.Letter, LegFit.Score"
```

- `Breakdown` is always in key order: price_efficiency, script, reach, cap. A component worth 0 still appears for price
  and reach; script and cap appear only when non-zero.
- **One grade per leg.** When `attachLegFits` runs (2+ graded legs), it overwrites the leg's `Letter`, `Score`, and
  `Breakdown` with the in-context grade. `ScoreLeg` keeps returning the standalone grade, so the board and research are
  unchanged in shape. The drawer's "On its own" line goes away.
- `Pillars` stays for the detail sections and the existing why bullets. The price pillar's score becomes the Price
  efficiency score, and its label becomes "Price efficiency".
- Descriptors: when Reach is the largest negative component, the descriptor is `Wishful Build` (Long shot) or
  `Scratch-Off` (Lottery ticket). Those are the reach cap's words, moved here.

### Consumers

```mermaid
flowchart LR
  EVS[EvaluateSlip] --> L[LegGrade.Letter/Score<br/>in-context]
  EVS --> S[SlipGrade.Letter/Score]
  SL[ScoreLeg] --> LS[LegGrade standalone]
  L --> PILL[leg pill + drawer breakdown]
  L --> HLF["highlights 'Best fits'<br/>rank by Score, keep A"]
  S --> SPILL[slip pill + drawer breakdown]
  S --> HLC["combo highlight<br/>Letter == A"]
  S --> EB[eval slip bands] --> RB[Record Book + Process vs. Outcome]
  L --> ELB[eval leg bands]
  S --> PB["eval price bands<br/>(Price efficiency only)"]:::new
  LS --> BOARD[board, explorer, highlights A strip]
  classDef new stroke-width:3px,stroke-dasharray:4 2
```

- **`internal/board/highlights.go`:** the fit ranking reads `grade.Score` and `grade.Letter` instead of `Fit.*`. The
  combo highlight reads `Letter` instead of `ShownLetter()`. `TestSelectHighlightsFitLatencyBudget` must still pass. The
  new math is a few logs per leg.
- **`internal/web/analyzer.go`:**
  - `buildGradeView` drops the `capped` path, `CapLine`, and `CapDeltaText`.
  - It gains `Breakdown []GradeComponentView` with signed points (`+3`, `−7`) and a `PointsText` for the base row
    (`76`).
  - `FitView` drops `DisplayGrade`, `Score`, `Class`, and `OnItsOwn`, and keeps the role, reasons, and ticket line.
- **`web/templates/partials.html`:**
  - The pill shows `Letter` everywhere, and a leg pill no longer says "Fit B".
  - The drawer header reads "Slip grade" or "Leg grade". The top block becomes the breakdown: one row per component,
    each a button that scrolls to its detail section (`data-diag-row` anchors already exist).
  - The `reach_cap` row is removed.
- **Process vs. Outcome:** the labels stay. The summaries change from price wording to build wording ("Good build, and
  it paid." / "Good build, didn't land. That's variance.").
- **Evals:**
  - Leg and slip bands keep bucketing by `Letter`.
  - A new `PriceBands` report buckets slips and legs by the Price efficiency component's letter, so price quality stays
    measurable on its own.
  - `SlipMonotonic` (flat ROI does not rise as the letter falls) joins the existing `LegMonotonic*` flags. It is a
    report flag, not a CI gate, because samples are small.

### Rejected options

- **Keep `LegFit.Letter` beside a standalone `Letter`:** that is two letters per leg again, which the proposal rules
  out.
- **Breakdown as `GradeFactor` rows:** factors carry v1 rubric meaning, and eval factor attribution would start counting
  Reach as a price factor.
- **Leg-on-slip Reach from the leg's own chance:** a −300 on an 8-leg ticket would show 0 Reach, hiding the exact
  trade-off this change exists to show.
- **Floored marginal Reach for legs:** on any lottery ticket every leg would show 0, for the same reason.
- **Pass the target size into the engine:** this still changes the interface for a display-only number. On pace stays in
  the web layer.

## Verification

- `go test ./...`, `golangci-lint run`, `good-vibes docs lint`, and `rumdl check` pass.
- **Math table:** a table test in `internal/analyzer` reproduces every row of the worked-numbers table (±1), building
  legs with explicit fair references.
- **Sum invariant:** a property-style test over every existing analyzer fixture slip asserts
  `sum(Breakdown.Points) == Score` for each slip and each leg, including capped, clamped, thin-adjacent, single-leg, and
  same-game slips.
- **Anchor invariant:** an even-money leg's Price efficiency equals today's `evToPriceScore(FairEV)` across EV values
  from −25% to +5%.
- **Order:** two lottery tickets with different builds get different scores. A higher build never scores lower at the
  same hit chance.
- **No cliffs:** sweeping the odds from −220 to −240 and the hit chance from 10.5% to 9.5% (and 2.1% to 1.9%) moves the
  score by at most 1 point per step.
- **Single grade on slip:** for a 2+ leg slip, each `LegGrade.Letter` equals the in-context grade, and `ScoreLeg` on the
  same leg returns the standalone grade. A cross-game leg with no signals on a Realistic ticket has the same score both
  ways.
- **Web:** template tests render a slip drawer and assert breakdown rows, signed points, row anchors, the absence of
  `data-diag-row="reach_cap"` and "On its own", and "Slip grade" in the header. A leg pill shows one letter.
- **Highlights:** the existing highlight tests are updated to the new letters, and the latency budget test passes.
- **Evals:** `cmd/eval` on `benchmark_dataset.json` prints Price Bands and `SlipMonotonic`, and the existing band tests
  are updated. A before/after run on the benchmark is attached to the phase handoff, with band counts and flat ROI by
  letter.
- **Tone:** `TestRoastCopyNeverLectures` covers the new breakdown lines.
- **Manual, phone width:** a local sandbox slip with chalk, a long shot, and a same-game stack. Tap the slip grade and a
  leg grade, and check that the rows sum and that each row scrolls to its section.

## Risks

- **Letters move almost everywhere.** Standalone chalk drops hard: a −1000 at −2% goes from B to D. Groups may read that
  as the app hating favorites. The breakdown line names the reason ("pays 1.10× for 2% juice, about 14% per doubling"),
  and the floor and ceiling on `D` are config. We'd notice through the before/after benchmark band counts and group
  feedback.
- **The long-shot tilt.** The ceiling at 2 doublings bounds it, and Reach charges long shots standalone. If the A strip
  fills with plus-money props, lower the ceiling. The benchmark's leg band counts by odds bucket would show it.
- **Missed consumer.** Removing `Capped`, `ShownLetter`, and `LegFit.Letter/Score` makes every old reader fail to
  compile instead of silently reading the wrong meaning.
- **Eval drift.** Band ROI and monotonic flags change. The Grading Results view shows the new bands at once. The
  `PriceBands` report keeps the price-only view people relied on.
- **Breakdown sum drift.** Rounding each component separately can miss by 1. The Cap row absorbs the clamp, and the
  sum-invariant test fails loudly on any gap.
- **Concept doc budget.** `analyzer.md` is already over budget. The rewrite moves mechanics to `analyzer-rules.md`
  instead of adding lines.

## TODO

### Phase 1: Price efficiency and the grade breakdown

Complexity: high (replaces the price math for legs, fits, and slips while keeping an even-money anchor, same-game
scaling, and an exact sum across caps and clamps)

Risk: medium (every letter shifts, but the math table, anchor, and sum-invariant tests catch drift; the reach cap still
sits on top, so display surfaces are unchanged this phase)

- [x] Score Price efficiency for standalone legs, legs on a slip, and slips with the payout-doubling scaling and the `D`
      clamp in `V2Config`; drop the Nth root and the chalk fit cap; add `GradeComponent` and fill `Breakdown` with
      price, script, and cap rows that sum to `Score`; add the math table, anchor, no-cliff (chalk sweep), and
      sum-invariant tests; rename the price pillar label to "Price efficiency"
- [x] Docs: rewrite the price sections of `docs/reference/analyzer-rules.md` (price curve, leg fit caps, chalk row) and
      the matching lines of `docs/concepts/analyzer.md`, and add the **Price efficiency** term to `GLOSSARY.md`

### Phase 2: Reach in the score and one letter per leg and slip

Complexity: high (folds Reach into the score with a leg-on-slip marginal, removes the two-letter model, and must move
every reader across analyzer, board, web, and evals without any of them keeping the old meaning)

Risk: medium (removed fields fail compilation in missed readers, and highlight, view, and eval tests cover the moved
readers; the drawer UI is only partly covered by template tests)

- [x] Add the Reach component (slip, standalone leg, and leg-on-slip marginal) with its `V2Config` constants and move
      the `Wishful Build`/`Scratch-Off` descriptors to it; remove `ReachCap`, `Capped`, `ShownLetter`, and
      `applyReachCap`; let `attachLegFits` write the in-context `Letter`, `Score`, and `Breakdown` onto `LegGrade` and
      drop `LegFit.Letter/Score`; add the order, reach no-cliff, single-grade-on-slip, and Week 12 tests
- [x] Move the readers: highlights rank and filter by `Score`/`Letter`, the combo highlight reads `Letter`, and
      `buildGradeView` drops the cap path while `FitView` drops its letter, score, and "On its own"; the pill shows one
      letter, the drawer header reads "Slip grade" or "Leg grade", and the `reach_cap` row goes away
- [x] Docs: update `docs/reference/analyzer-rules.md` (remove the Reach cap section, add Reach points), the
      `docs/concepts/analyzer.md` and `docs/concepts/slips.md` lines on the shown letter and fit pill, and amend
      `GLOSSARY.md`: redefine **Build grade** as the one grade, redefine **Leg fit** as a leg's grade on a slip from the
      same components, remove **Reach cap**, and drop the cap wording from **Reach**

### Phase 3: The breakdown drawer and Process vs. Outcome

Parallel: surfaces

Complexity: medium (template and view work across the slip, tray, and leg drawers following existing row patterns, plus
copy that has to pass the tone guard)

Risk: medium (UI behavior at phone width is only partly covered by template tests; no data or price math changes)

- [x] Render the breakdown at the top of every grade drawer (slip, tray, and leg) as tappable rows with signed points
      and one line each, scrolling to the existing `data-diag-row` sections; update the analyzer guide page to explain
      the four components; cover the new lines with `TestRoastCopyNeverLectures`
- [x] Reword the Process vs. Outcome summaries from price to build wording, and update `docs/concepts/record-book.md`;
      amend `GLOSSARY.md`: redefine **Process vs. Outcome** to read the one grade, and add **Grade breakdown**

### Phase 4: Price bands, slip monotonicity, and tuning

Parallel: surfaces

Complexity: medium (adds an eval report dimension and reads benchmark output to tune three Reach constants and the `D`
clamp against the fixture targets)

Risk: low (the eval report and CI benchmark tests are deterministic and fail loudly; constant changes are reverted with
one config edit)

- [x] Add `PriceBands` (leg and slip, bucketed by the Price efficiency component's letter) and `SlipMonotonic` to the
      eval report and markdown; update the band and markdown tests in `internal/eval` and `cmd/eval`
- [x] Run the benchmark before and after, tune `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp
      only if a worked-numbers target or the long-shot tilt check fails, and record the band counts and flat ROI by
      letter in the phase handoff
- [x] Docs: update the eval sections of `docs/concepts/analyzer.md` for Price Bands and `SlipMonotonic`

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
