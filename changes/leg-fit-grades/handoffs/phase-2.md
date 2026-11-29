# Phase 2: Phase 2: Leg fit and roles

## Done

### Task 3: Add `LegFit` and `LegRole`, compute leave-one-out `CondProb`, `PayoutLift`, and marginal EV through `evToPriceScore` in `EvaluateSlip`, apply the pair, conflict, combo, chalk, and unpriced caps from warnings naming the leg, assign roles in order, and write owner-naming reasons. Cover the proposal's audit rows, the cross-game fit == standalone property test, thin and single-leg cases, and tone. Document fit in `docs/concepts/analyzer.md` and its caps and role rules in `docs/reference/analyzer-rules.md`.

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

### Task 4: Amend `GLOSSARY.md`: redefine **Build grade** so that a leg's grade on a multi-leg slip is its fit with that slip and its standalone grade is its price, and add **Leg fit** and **Leg role**.

- Redefined **Build grade** so a slip's grade covers price, script, and unpriced risk while a leg's grade is its fit on a
  slip of two or more graded legs and its price on its own.
- Added **Leg fit**: the leave-one-out chance the leg hits given the rest of the slip times the payout it adds, scored on
  the same curve as a standalone price, with no fit for thin legs or one-leg slips.
- Added **Leg role**: the Odd one out, Passenger, Stack piece, Anchor, Payout kicker, and Lone wolf tags, assigned first
  match from fit signals and never changing a letter grade.
- Kept the glossary's term uniqueness and `_Avoid:_` lines; `good-vibes docs lint` reports no glossary warnings.

## Deviations

### Task 3

- The design's pair row names only `trailing_rb` and `total_contradiction`, but the role rule keys on any conflict cap.
  I also treated `blowout_passing` and `book_combo_restricted` as Warn-level conflicts so the role and the warning agree.
- `CondProb` is computed from the leg's game-group joint rather than the clamped full-ticket joint. The values are the
  same, but the group form avoids the `[0, 1]` clamp at the ticket level skewing the ratio.
- The design asks reasons to name other legs and owners, but a cross-game Lone wolf has no partner to name. Its fallback
  line describes what it adds to the ticket instead.
- Exact copy follows the design sketches but is not word-for-word; the chalk line reads "an 18%" and the pair lines name
  the partner through `ownedSelection`.

### Task 4

- None.

## Open issues

### Task 3

- Nothing reads `LegGrade.Fit` in the web layer yet; Phase 4 is the first consumer.
- `LegFit.PayoutLift` is `0` when a leg or its reduced group has no usable odds. Fit still grades from the standalone
  score, but no test covers that path because legs without odds are usually thin.
- Chalk bust percentages come from `chalkPayoutAndBust`, so the copy reads about `30%` at `-230` and `18%` at `-455`.
- The 8-leg lottery-reach assertion from the audit table belongs to Phase 3's `Reach` work; only fit is asserted here.

### Task 4

- None.

## Next-phase notes

### Task 3

- `LegRole.Label()` returns the display tags ("Odd one out", "Stack piece", and so on) for the Phase 4 chip.
- `attachLegFits` runs on both the normal multi-leg path and the thin early return. Reach can be added next to
  `buildMultiLegSlipGrade` without touching it.
- Fit is computed per leg from the graded indices, so a reordered slip keeps each `LegID`'s fit; Phase 4 and 5 can key
  on `LegID` and read `LegGrades[i].Fit`.
- The tray and highlights can recompute fit by calling `EvaluateSlip`; no new exported fit entry point is needed.

### Task 4

- Phase 4 can point user-facing copy at these terms; the definitions match `LegFit` and `LegRole.Label()` in
  `internal/analyzer`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_fit.go`
- `internal/analyzer/grade_v2_fit_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: test 11.9s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
