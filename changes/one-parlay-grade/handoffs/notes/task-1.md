# Task 1: Price efficiency and the grade breakdown

## Done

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

## Deviations

- The 0..100 clamp cannot bind today: the price curve tops out at 92, so a slip subtotal peaks at 95. The cap row still
  absorbs a clamp by construction, but no fixture exercises a pure clamp.
- `internal/web/record_test.go`'s "Tough Beat" fixture changed from a 4-leg same-game chalk slip to a 1-leg fair-priced
  slip. Four same-game legs at -110 now grade F (the same-game cut shrinks `D`), which is the intended new behavior;
  the Process vs. Outcome copy is untouched because Phase 3 owns that rewording.
- The severe-vig cap (price < 45 → 72) is inert, as it was before this change, because the base score is already below
  72 whenever the rule fires. No design text changed.

## Open issues

- Phase 2 must add the Reach row (including its zero row) and move the fit grade onto `LegGrade`. Until then a leg's
  `Breakdown` describes the standalone grade even when `Fit` exists.
- The cap note order in `buildSlipBreakdown`/`buildMultiLegSlipGrade` mirrors the old cap priority; Phase 2 only adds
  Reach above it, so the order stays valid.

## Next-phase notes

- Keep rows in price → script → reach → cap order; `ComponentKeyReach`/`ComponentLabelReach`/`ComponentAnchorHitRate`
  are defined but unused so the row lands in the right slot.
- Fill the math table's unasserted `wantScore` values once Reach exists: 8×-300 → 70 C, 2×+150 → 81 B, 8×-110 → 61 C,
  +2000 ATD → 56 D, fixed slots → 74 B and 79 B. Their price values already assert (75, 83, 76, 64, 75, 83).
- `TestPriceEfficiencyEvenMoneyAnchor` and `TestPriceEfficiencyNoCliffs` live in package `analyzer`; keep them there so
  they can read the private curve.
- The Reach marginal for a leg on a slip needs `WithoutProb`, which `attachFitTicketContext` already fills on the slip.

## Commit

Grade price efficiency on one payout doubling

Every leg, leg-on-slip, and slip now scales its edge to one payout doubling, so a long ticket no longer hides how
expensive each doubling is. The grade also carries price, script, and cap rows that sum to its score, giving the
drawer a breakdown it can trust.
