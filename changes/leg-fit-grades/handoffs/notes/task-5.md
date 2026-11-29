# Task 5 notes

## Done

- Added `analyzer.Reach` (`Key`, `Label`, `Pct`) and `ReachFor`, banding a fair joint hit chance into Realistic (>= 25%),
  Fun shot (10-25%), Long shot (2-10%), and Lottery ticket (< 2%).
- Filled `SlipGrade.Reach` for one-leg and multi-leg slips, so an eight-leg -110 ticket reads Lottery ticket at about
  0.4%.
- Deleted the web's `computeRealism`; `GradeView` now reads `SlipGrade.Reach`, and the drawer row is titled **Reach**
  with Realistic and Lottery ticket as its scale ends.
- Added **Reach** to `GLOSSARY.md`, documented the bands in `docs/concepts/analyzer.md`, and recorded them in
  `docs/reference/analyzer-rules.md`.
- Covered the band edges and both slip sizes with tests, and updated the web assertions that named the old labels.

## Deviations

- Reach lives only on `SlipGrade`, but `LegGradeView` still shows the bar by calling `analyzer.ReachFor` on the leg's
  calibrated chance. The labels stay analyzer-owned and the leg drawer keeps its existing row until Phase 4 decides how
  legs present reach.
- A `SlipGrade` built without `Reach` (v1, tests, or a missing joint) falls back to `ReachFor` on its calibrated or
  Vegas-implied chance, preserving the old drawer behavior with the new bands.

## Open issues

- Thin slips have no fair joint, so `Reach` is empty and the drawer row hides. Phase 4 should skip the chip in that case.
- `GradeView` still names the fields `RealismLabel` and `RealismPct`. Phase 4 can rename them when it adds the glance
  chip.
- `realismBarPct` still maps the chance inversely (a lower chance fills more of the bar toward Lottery ticket). It is
  unchanged from the old bar.

## Next-phase notes

- `Reach.Pct` is the raw fair joint hit chance, ready for the percent-only formatting task (`0.004` -> `0.4%`).
- The chip copy in the design is `Lottery ticket · 0.4% to hit`, so Phase 4 can read `SlipGrade.Reach.Label` and
  `Pct` directly.

## Commit

Add slip reach bands to the analyzer

The web layer owned the hit-rate label and split it into five names that ignored the fair joint. Moving the four bands
into the analyzer gives every surface one source for a slip's shot, and leaves the letter grade untouched.
