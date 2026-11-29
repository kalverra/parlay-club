# Task 3 notes

## Done

- Added `LegRole`, `LegFit`, and `LegGrade.Fit`. `EvaluateSlip` fills fit for every graded leg when the ticket has two
  or more graded legs, including the thin path where the gradable legs still fit against each other.
- Fit is leave-one-out: `CondProb` and `PayoutLift` come from each leg's game group (including a fresh copula call for
  the reduced group), the base score runs through `evToPriceScore(CondProb × PayoutLift − 1)`, and the single `+3`
  stack credit applies for a positive pair.
- Applied the danger/warn caps for negative pairs, `trailing_rb`, `total_contradiction`, `blowout_passing`,
  `book_combo_ineligible`, `book_combo_restricted`, `chalk`, and the leg's own unpriced overlays. Only signals that name
  the leg move its fit.
- Assigned roles in order and wrote owner-naming reasons, with a note when a thin leg was left out of the fit ticket.
- Covered the proposal's audit rows, the cross-game fit == standalone property, thin and single-leg cases, order
  determinism, and tone in `internal/analyzer/grade_v2_fit_test.go`. Documented fit in `docs/concepts/analyzer.md` and
  its caps and role rules in `docs/reference/analyzer-rules.md`.

## Deviations

- The design's pair row names only `trailing_rb` and `total_contradiction`, but the role rule keys on any conflict cap.
  I also treated `blowout_passing` and `book_combo_restricted` as Warn-level conflicts so the role and the warning agree.
- `CondProb` is computed from the leg's game-group joint rather than the clamped full-ticket joint. The values are the
  same, but the group form avoids the `[0, 1]` clamp at the ticket level skewing the ratio.
- The design asks reasons to name other legs and owners, but a cross-game Lone wolf has no partner to name. Its fallback
  line describes what it adds to the ticket instead.
- Exact copy follows the design sketches but is not word-for-word; the chalk line reads "an 18%" and the pair lines name
  the partner through `ownedSelection`.

## Open issues

- Nothing reads `LegGrade.Fit` in the web layer yet; Phase 4 is the first consumer.
- `LegFit.PayoutLift` is `0` when a leg or its reduced group has no usable odds. Fit still grades from the standalone
  score, but no test covers that path because legs without odds are usually thin.
- Chalk bust percentages come from `chalkPayoutAndBust`, so the copy reads about `30%` at `-230` and `18%` at `-455`.
- The 8-leg lottery-reach assertion from the audit table belongs to Phase 3's `Reach` work; only fit is asserted here.

## Next-phase notes

- `LegRole.Label()` returns the display tags ("Odd one out", "Stack piece", and so on) for the Phase 4 chip.
- `attachLegFits` runs on both the normal multi-leg path and the thin early return. Reach can be added next to
  `buildMultiLegSlipGrade` without touching it.
- Fit is computed per leg from the graded indices, so a reordered slip keeps each `LegID`'s fit; Phase 4 and 5 can key
  on `LegID` and read `LegGrades[i].Fit`.
- The tray and highlights can recompute fit by calling `EvaluateSlip`; no new exported fit entry point is needed.

## Commit

Grade legs by their fit on the slip

Every graded leg carried the same price-only letter on the board and on any slip, so nothing told the group which pick
helped the ticket and which fought it. Leave-one-out pricing puts a fit beside the standalone letter, and the roles and
owner-naming reasons say what the leg is doing without moving the price grade every other surface reads.
