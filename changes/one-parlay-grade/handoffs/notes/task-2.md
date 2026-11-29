# Task 2: Docs: rewrite the price sections

## Done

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

- `docs/reference/odds-math.md` was not in the task's file list, but its `Price & Vig` label would have contradicted the
  renamed pillar, so I changed that one word.
- To keep `analyzer-rules.md` under its 600-line budget, I cut the sentence about `EstimateJoint` receiving
  `CalibratedProb` and the historical `SGPCorrTaxPenalty` note. The probability source is still covered under Fair
  Reference Resolution.

## Open issues

- `docs/concepts/analyzer.md` is 333 lines against a 290-line budget. It was already failing at 337, and this change
  shrinks it, but `good-vibes docs lint` still reports it. A real prune needs its own pass; Phase 2's docs task removes
  the Reach cap lines and may recover a few more.
- The docs describe the Phase 1 state: `LegGrade.Letter`/`Score` stay standalone and `LegFit` keeps its own letter and
  score. Phase 2 must update that wording with the one-grade model.
- The breakdown docs list only price, script, and cap for now.

## Next-phase notes

- Phase 2 docs: remove the Reach cap section and add Reach points in `analyzer-rules.md`; update the shown-letter and
  fit-pill lines in `analyzer.md` and `docs/concepts/slips.md`; make the `GLOSSARY.md` redefinitions listed in the
  design. Add the `reach` row to the breakdown prose at the same time.
- Keep `analyzer.md` from growing: move mechanics into the rules doc instead of here.
- The `chalk` row in the leg-fit table is now a no-cap note; keep it that way unless a later phase adds a new chalk
  rule.

## Commit

Rewrite analyzer price docs for price efficiency

The price math now scales every payout onto one doubling, so the reference and concept docs had to stop describing the
Nth root and the chalk fit cap. The new breakdown rows also needed a contract that explains why they always sum to the
score.
