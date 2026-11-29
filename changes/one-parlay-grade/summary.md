---
slug: one-parlay-grade
run: 20261129-133054-one-parlay-grade
outcome: done
generated: 2026-11-29T15:29:14Z
---

# Run summary: one-parlay-grade

## Outcome

- Status: done
- Branch: one-parlay-grade
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 10 of 10
- Phases: 4
- Checkpoints: 11
- Duration: 58m2s
- Cost: $1.45
- Fresh input tokens: 1730944
- Cache read tokens: 84495904
- Cache write tokens: 0
- Output tokens: 440990

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 82815058 | $1.45 |
| gemini-4-neon-medium | 3852780 | $— |

## Phases

### Phase 1: Price efficiency and the grade breakdown

Tasks:

- [x] Score Price efficiency for standalone legs, legs on a slip, and slips with the payout-doubling scaling and the `D` clamp in `V2Config`; drop the Nth root and the chalk fit cap; add `GradeComponent` and fill `Breakdown` with price, script, and cap rows that sum to `Score`; add the math table, anchor, no-cliff (chalk sweep), and sum-invariant tests; rename the price pillar label to "Price efficiency"
- [x] Docs: rewrite the price sections of `docs/reference/analyzer-rules.md` (price curve, leg fit caps, chalk row) and the matching lines of `docs/concepts/analyzer.md`, and add the **Price efficiency** term to `GLOSSARY.md`

Phase totals: 2 checkpoints, 14m57s, $0.41, 26973554 input / 117579 output / 26604612 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Score Price efficiency for standalone legs, legs on a slip, and slips with the payout-doubling scaling and the `D` clamp in `V2Config`; drop the Nth root and the chalk fit cap; add `GradeComponent` and fill `Breakdown` with price, script, and cap rows that sum to `Score`; add the math table, anchor, no-cliff (chalk sweep), and sum-invariant tests; rename the price pillar label to "Price efficiency"

- Price efficiency now scales every payout's edge onto one doubling before it hits `evToPriceScore`, for standalone
  legs, legs on a slip (via `PayoutLift`), and whole tickets (via summed leg doublings shrunk by the same-game payout
  ratio). `D` is clamped by `V2Config.PayoutDoublingMin/Max` (default 1/8 and 2), and the Nth root is gone.
- The chalk fit cap is gone from `collectLegFitSignals`; the chalk warning and its payout note still ride along as a
  heads-up.
- `GradeComponent` and `Breakdown` now exist on `LegGrade` and `SlipGrade`, in key order (price, script, cap). The cap
  row records `Score - subtotal`, so the rows always sum to `Score`; the single-leg slip copies the leg's rows.
- The price pillar label is "Price efficiency". In-app grading copy, board explorer expectations, and web tests follow
  the rename and the moved letters.
- New tests: worked-numbers math table, even-money anchor, no-cliff sweeps (odds and two hit-chance ranges), the `D`
  clamp, price order, the sum invariant over eight fixture slips (including thin, same-game, and capped), script/cap
  row presence, and a breakdown tone check.

### Task 2: Docs: rewrite the price sections of `docs/reference/analyzer-rules.md` (price curve, leg fit caps, chalk row) and the matching lines of `docs/concepts/analyzer.md`, and add the **Price efficiency** term to `GLOSSARY.md`

- Rewrote the v2 price mechanics in `docs/reference/analyzer-rules.md` around Price efficiency: the one-doubling scale,
  the `D` formulas for legs, legs on slips, and tickets, the `V2Config` clamp, and the severe-vig cap reading Price
  efficiency under 45. The Nth root is gone.
- Dropped the `chalk` fit cap from the leg-fit table and the concept doc. The chalk rule now documents that its payout
  note rides along without capping a grade.
- Documented `Breakdown`: price always, script when the stack credit paid, and a cap row that absorbs every cap and
  clamp so the rows sum to `Score`.
- Updated the price curve, leg fit formula, meter names, and score sections of `docs/concepts/analyzer.md`, shrinking
  the file from 337 to 333 lint lines.
- Added **Price efficiency** to `GLOSSARY.md` and fixed the stale `Price & Vig` label in `docs/reference/odds-math.md`.

### Phase 2: Reach in the score and one letter per leg and slip

Tasks:

- [x] Add the Reach component (slip, standalone leg, and leg-on-slip marginal) with its `V2Config` constants and move the `Wishful Build`/`Scratch-Off` descriptors to it; remove `ReachCap`, `Capped`, `ShownLetter`, and `applyReachCap`; let `attachLegFits` write the in-context `Letter`, `Score`, and `Breakdown` onto `LegGrade` and drop `LegFit.Letter/Score`; add the order, reach no-cliff, single-grade-on-slip, and Week 12 tests
- [x] Move the readers: highlights rank and filter by `Score`/`Letter`, the combo highlight reads `Letter`, and `buildGradeView` drops the cap path while `FitView` drops its letter, score, and "On its own"; the pill shows one letter, the drawer header reads "Slip grade" or "Leg grade", and the `reach_cap` row goes away
- [x] Docs: update `docs/reference/analyzer-rules.md` (remove the Reach cap section, add Reach points), the `docs/concepts/analyzer.md` and `docs/concepts/slips.md` lines on the shown letter and fit pill, and amend `GLOSSARY.md`: redefine **Build grade** as the one grade, redefine **Leg fit** as a leg's grade on a slip from the same components, remove **Reach cap**, and drop the cap wording from **Reach**

Phase totals: 3 checkpoints, 16m46s, $0.52, 31711686 input / 151663 output / 31200396 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the Reach component (slip, standalone leg, and leg-on-slip marginal) with its `V2Config` constants and move the `Wishful Build`/`Scratch-Off` descriptors to it; remove `ReachCap`, `Capped`, `ShownLetter`, and `applyReachCap`; let `attachLegFits` write the in-context `Letter`, `Score`, and `Breakdown` onto `LegGrade` and drop `LegFit.Letter/Score`; add the order, reach no-cliff, single-grade-on-slip, and Week 12 tests

- Added the Reach component for a slip, a standalone leg, and a leg on a slip (the free-without curve, the `-3` per
  halving default, the `-15` floor, and the leg's unfloored marginal), with `ReachPointsPerHalving`, `ReachFreeProb`,
  and `ReachFloor` on `V2Config`. `Wishful Build` and `Scratch-Off` now live in `reach.go` and fire when Reach is the
  largest negative breakdown row.
- Removed `ReachCap`, `SlipGrade.Capped`, `ShownLetter`, and `applyReachCap`; the Reach row joins price, script, and cap
  in the breakdown and the rows still sum to `Score`.
- `attachLegFits` now rewrites the leg's `Letter`, `Score`, and `Breakdown` in context and drops `LegFit.Letter` and
  `LegFit.Score`. The leg's `Diagnostics.DisplayGrade` and `Descriptor` follow the in-context grade so the drawer and
  pill cannot show two letters.
- Moved the readers that removal forced: highlights rank and filter by `LegGrade.Score`/`Letter`, the combo reads
  `Letter`, and `buildGradeView` lost the cap path, `CapLine`, and `CapDeltaText`. The `reach_cap` drawer row and the
  "On its own" line are gone; `FitView` stays as context only.
- Added the order, Reach no-cliff, single-grade-on-slip, and Week 12 tests, filled the math table's total scores, and
  updated the fit, breakdown, highlight, and web tests to the one-grade model.

### Task 4: Move the readers: highlights rank and filter by `Score`/`Letter`, the combo highlight reads `Letter`, and `buildGradeView` drops the cap path while `FitView` drops its letter, score, and "On its own"; the pill shows one letter, the drawer header reads "Slip grade" or "Leg grade", and the `reach_cap` row goes away

- `FitView` now carries only ticket context (`Role`, `RoleKey`, `Reasons`, `TicketLine`); its `DisplayGrade`, `Score`,
  and `Class` copies are gone, and `buildFitView` no longer takes a letter or score.
- The grade pill renders one letter for every leg and slip, with the descriptor and role chip beside it. A leg pill no
  longer reads "Fit B", and the drawer header reads "Slip grade" or "Leg grade".
- `buildGradeView` no longer carries the cap-path locals; it returns `Letter`, `Score`, and `Class` straight from the
  one input grade.
- Highlights already ranked and filtered by the in-context `Score`/`Letter` and the combo already read `Letter`; the
  duplicate fit comparator (`compareFitLegHighlights`/`fitScore`) is removed so the fit strip sorts with the same score
  ordering as every other strip. Stale "shown letter"/Reach-cap comments are corrected.
- Web tests now assert the drawer names the one grade, a leg pill has no second "Fit X" letter, and the slip header
  reads "Slip grade"; the existing `reach_cap` and "On its own" absence checks still pass.

### Task 5: Docs: update `docs/reference/analyzer-rules.md` (remove the Reach cap section, add Reach points), the `docs/concepts/analyzer.md` and `docs/concepts/slips.md` lines on the shown letter and fit pill, and amend `GLOSSARY.md`: redefine **Build grade** as the one grade, redefine **Leg fit** as a leg's grade on a slip from the same components, remove **Reach cap**, and drop the cap wording from **Reach**

- `docs/reference/analyzer-rules.md` replaces the Reach cap section with Reach points: the `Rraw` curve, the three
  `V2Config` constants, the slip, standalone-leg, and marginal leg-on-slip charges, and the `Wishful Build` /
  `Scratch-Off` descriptors. The score table now shows Price efficiency, Script, Reach, and Cap per context, and the
  breakdown row order includes `reach` (zero rows included).
- The leg-fit material is rewritten around the one grade: `attachLegFits` overwrites `Letter`, `Score`, and
  `Breakdown`, while `LegFit` keeps only context. `ScoreLeg` still returns the standalone grade for the board, explorer,
  research, and eval bands.
- `docs/concepts/analyzer.md` drops the shown-letter and fit-pill lines, names the one letter per leg and slip, and
  describes the "Slip grade" / "Leg grade" drawer header. It also shrinks from 333 to 289 lint-counted lines, under the
  290-line budget.
- `docs/concepts/slips.md` updates the highlights path, the pick-row pill, the tray pill, and the game-detail fit strip
  to the in-context grade and score.
- `GLOSSARY.md` redefines **Build grade** as the one grade, redefines **Leg fit** as the same components read in context,
  removes **Reach cap**, and drops the cap wording from **Reach** and **On pace**.

### Phase 3: The breakdown drawer and Process vs. Outcome

Tasks:

- [x] Render the breakdown at the top of every grade drawer (slip, tray, and leg) as tappable rows with signed points and one line each, scrolling to the existing `data-diag-row` sections; update the analyzer guide page to explain the four components; cover the new lines with `TestRoastCopyNeverLectures`
- [x] Reword the Process vs. Outcome summaries from price to build wording, and update `docs/concepts/record-book.md`; amend `GLOSSARY.md`: redefine **Process vs. Outcome** to read the one grade, and add **Grade breakdown**

Phase totals: 2 checkpoints, 7m43s, $0.17, 9071153 input / 47895 output / 8862570 cache read / 0 cache write tokens

Checkpoints: task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Render the breakdown at the top of every grade drawer (slip, tray, and leg) as tappable rows with signed points and one line each, scrolling to the existing `data-diag-row` sections; update the analyzer guide page to explain the four components; cover the new lines with `TestRoastCopyNeverLectures`

- Every grade drawer (slip panel, pick tray, and leg card) now opens with the four breakdown rows: label, one-line
  reason, signed points, and a button that scrolls to the matching `data-diag-row` section. The rows render only when
  the analyzer supplies a `Breakdown`, so EngineV1 stays unchanged.
- `web.GradeView.Breakdown` carries `GradeComponentView` rows with plain price points (`86`) and signed adjustments
  (`+3`, `-7`), plus tone flags for the template.
- The analyzer guide explains Price efficiency, Script, Reach, and Cap, including the one-grade wording in the model
  card, leg section, slip section, and band descriptions.
- `TestRoastCopyNeverLectures` now covers every price, script, reach, and cap line, including the missing-price and
  marginal-reach branches.
- The analyzer concept and reference docs describe the drawer rows and their scroll anchors.

### Task 7: Reword the Process vs. Outcome summaries from price to build wording, and update `docs/concepts/record-book.md`; amend `GLOSSARY.md`: redefine **Process vs. Outcome** to read the one grade, and add **Grade breakdown**

- The four Process vs. Outcome summaries now talk about the build: "Good build, and it paid.", "Good build, didn't
  land. That's variance.", "Shaky build, but it hit.", and "Shaky build, and it didn't land."
- `docs/concepts/record-book.md` and the matching analyzer concept section quote the new summaries and say the stamp
  reads the slip's one pre-kickoff Build grade instead of a price-only process.
- `GLOSSARY.md` redefines **Process vs. Outcome** to read the one grade and adds **Grade breakdown** with the four
  components, signed points, and the sum invariant.
- The analyzer and record web tests now pin the new copy.

### Phase 4: Price bands, slip monotonicity, and tuning

Tasks:

- [x] Add `PriceBands` (leg and slip, bucketed by the Price efficiency component's letter) and `SlipMonotonic` to the eval report and markdown; update the band and markdown tests in `internal/eval` and `cmd/eval`
- [x] Run the benchmark before and after, tune `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp only if a worked-numbers target or the long-shot tilt check fails, and record the band counts and flat ROI by letter in the phase handoff
- [x] Docs: update the eval sections of `docs/concepts/analyzer.md` for Price Bands and `SlipMonotonic`

Phase totals: 4 checkpoints, 17m14s, $0.31, 17217041 input / 113955 output / 16624828 cache read / 0 cache write tokens

Checkpoints: task-8, task-9, task-10, final Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Add `PriceBands` (leg and slip, bucketed by the Price efficiency component's letter) and `SlipMonotonic` to the eval report and markdown; update the band and markdown tests in `internal/eval` and `cmd/eval`

- Added `Report.PriceBands` (`PriceBands{LegBands, SlipBands}`) and buckets every leg and slip by the
  `price_efficiency` component's letter, using the new exported `analyzer.ScoreLetter`.
- Added `Report.SlipMonotonic`, a flat-ROI monotonicity flag over the slip bands, and print it in text and markdown.
- Text and markdown reports now always print a Price Bands section with leg and slip tables, even when a rubric emits no
  breakdown.
- Added `TestEvaluatePriceBandsAndSlipMonotonic` with a stub engine that gives every grade an A letter while varying only
  the price component, plus text and markdown coverage in `cmd/eval`.
- Updated the existing `TestEvaluate` empty case and the benchmark markdown/text assertions.

### Task 9: Run the benchmark before and after, tune `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp only if a worked-numbers target or the long-shot tilt check fails, and record the band counts and flat ROI by letter in the phase handoff

- Ran `cmd/eval --rubric v2` on `internal/eval/testdata/benchmark_dataset.json` at base commit `b0526c7` and in this
  worktree, and recorded the leg, slip, and price-band counts and flat ROI by letter in `handoffs/phase-4.md`.
- Before, every graded leg sat in C (32 legs, +0.99% flat ROI). After, the same 32 legs split into B 6 (+84.17%),
  C 13 (−40.15%), D 10 (+23.19%), and F 3 (−61.04%). All 70 slips stayed ungraded in both runs.
- Left `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp at their defaults. The worked-numbers
  math table passes and no plus-money leg reaches A, so neither tuning trigger fired.
- No production code changed.

### Task 10: Docs: update the eval sections of `docs/concepts/analyzer.md` for Price Bands and `SlipMonotonic`

- Updated the Offline evals section of `docs/concepts/analyzer.md` to name `Report.PriceBands` (leg and slip bands
  bucketed by the Price efficiency component's letter, printed in `cmd/eval` text and Markdown) and
  `Report.SlipMonotonic` (true when flat ROI never rises as the slip letter falls, a small-sample read, not a gate).
- Corrected the leg-fit paragraph: board rows, the explorer, and research read the standalone grade, while eval leg
  bands now bucket the in-context letter.
- Removed the same stale "eval leg bands read price" claim from `docs/reference/analyzer-rules.md` so the two docs agree.
- Kept `docs/concepts/analyzer.md` within its 290-line lint budget (`good-vibes docs lint` passes).

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
