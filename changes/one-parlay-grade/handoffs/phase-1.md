# Phase 1: Phase 1: Price efficiency and the grade breakdown

## Done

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

## Deviations

### Task 1

- The 0..100 clamp cannot bind today: the price curve tops out at 92, so a slip subtotal peaks at 95. The cap row still
  absorbs a clamp by construction, but no fixture exercises a pure clamp.
- `internal/web/record_test.go`'s "Tough Beat" fixture changed from a 4-leg same-game chalk slip to a 1-leg fair-priced
  slip. Four same-game legs at -110 now grade F (the same-game cut shrinks `D`), which is the intended new behavior;
  the Process vs. Outcome copy is untouched because Phase 3 owns that rewording.
- The severe-vig cap (price < 45 → 72) is inert, as it was before this change, because the base score is already below
  72 whenever the rule fires. No design text changed.

### Task 2

- `docs/reference/odds-math.md` was not in the task's file list, but its `Price & Vig` label would have contradicted the
  renamed pillar, so I changed that one word.
- To keep `analyzer-rules.md` under its 600-line budget, I cut the sentence about `EstimateJoint` receiving
  `CalibratedProb` and the historical `SGPCorrTaxPenalty` note. The probability source is still covered under Fair
  Reference Resolution.

## Open issues

### Task 1

- Phase 2 must add the Reach row (including its zero row) and move the fit grade onto `LegGrade`. Until then a leg's
  `Breakdown` describes the standalone grade even when `Fit` exists.
- The cap note order in `buildSlipBreakdown`/`buildMultiLegSlipGrade` mirrors the old cap priority; Phase 2 only adds
  Reach above it, so the order stays valid.

### Task 2

- `docs/concepts/analyzer.md` is 333 lines against a 290-line budget. It was already failing at 337, and this change
  shrinks it, but `good-vibes docs lint` still reports it. A real prune needs its own pass; Phase 2's docs task removes
  the Reach cap lines and may recover a few more.
- The docs describe the Phase 1 state: `LegGrade.Letter`/`Score` stay standalone and `LegFit` keeps its own letter and
  score. Phase 2 must update that wording with the one-grade model.
- The breakdown docs list only price, script, and cap for now.

## Next-phase notes

### Task 1

- Keep rows in price → script → reach → cap order; `ComponentKeyReach`/`ComponentLabelReach`/`ComponentAnchorHitRate`
  are defined but unused so the row lands in the right slot.
- Fill the math table's unasserted `wantScore` values once Reach exists: 8×-300 → 70 C, 2×+150 → 81 B, 8×-110 → 61 C,
  +2000 ATD → 56 D, fixed slots → 74 B and 79 B. Their price values already assert (75, 83, 76, 64, 75, 83).
- `TestPriceEfficiencyEvenMoneyAnchor` and `TestPriceEfficiencyNoCliffs` live in package `analyzer`; keep them there so
  they can read the private curve.
- The Reach marginal for a leg on a slip needs `WithoutProb`, which `attachFitTicketContext` already fills on the slip.

### Task 2

- Phase 2 docs: remove the Reach cap section and add Reach points in `analyzer-rules.md`; update the shown-letter and
  fit-pill lines in `analyzer.md` and `docs/concepts/slips.md`; make the `GLOSSARY.md` redefinitions listed in the
  design. Add the `reach` row to the breakdown prose at the same time.
- Keep `analyzer.md` from growing: move mechanics into the rules doc instead of here.
- The `chalk` row in the leg-fit table is now a no-cap note; keep it that way unless a later phase adds a new chalk
  rule.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_fit.go`
- `internal/analyzer/grade_v2_fit_test.go`
- `internal/analyzer/price_efficiency.go`
- `internal/analyzer/price_efficiency_math_test.go`
- `internal/analyzer/price_efficiency_test.go`
- `internal/board/explorer_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/record_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: test 400ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
