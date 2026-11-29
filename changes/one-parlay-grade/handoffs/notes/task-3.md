# Task 3: Reach in the score and one letter per leg and slip

## Done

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

## Deviations

- The six-leg Week 12 math-table fixture cannot reproduce the design's exact "A 91 at 4.8%" with cross-game odds, so it
  pins the same shape at a 3.8% joint: price 92, Reach -8, score 84 B. The point of the test is unchanged: the price
  alone would grade A and the Reach charge must keep it out.
- Removing `Capped` made the design's next bullet ("Move the readers") partly unavoidable now. I did the compile-forced
  minimum: the highlight readers and the `buildGradeView` cap path, plus dropping `CapLine`, `CapDeltaText`, the
  `reach_cap` template block, and the "On its own" block. `FitView` keeps `DisplayGrade`/`Score`/`Class` (sourced from
  the one grade) plus the "Fit X" pill until the reader task simplifies them, so the templates stay working.
- `attachLegFits` also refreshes the leg's `Diagnostics.DisplayGrade`/`Descriptor`, which the design did not name but
  which the one-letter rule needs.
- A one-way estimated price on a leg on a slip keeps the same warn cap it has standalone, so the in-context grade never
  looks stronger than the standalone one for a book-cut estimate.

## Open issues

- The interim pill still reads "Fit X" and the drawer header still says "Slip build grade" or "Leg fit with this slip".
  Both are the next task's job.
- `FitView.DisplayGrade`, `Score`, and `Class` are now copies of `GradeView.Letter`, `Score`, and `Class`; the next task
  should drop them and show the one letter in the pill and header.
- The docs still describe `ReachCap` and the shown letter, and `analyzer.md` is still over its line budget. The Phase 2
  docs task owns both.
- `web/static/app.css` was rewritten by `go generate` (Tailwind), which is expected for the checked-in build output.

## Next-phase notes

- The reader task can now delete `FitView.DisplayGrade/Score/Class` and the `{{if .Grade.Fit}}` pill branch, then show
  `Grade.Letter` and the role chip. The leg drawer header should become "Leg grade"; the slip header "Slip grade".
- `grade-breakdown` no longer has the `reach_cap` block or the on-its-own block. Phase 3 adds the tappable breakdown rows
  above it, so there is no old row to remove first.
- Reach constants are live on `V2Config`; Phase 4's benchmark pass can tune them without touching the curve code.
- Before the docs pass, check `docs/reference/analyzer-rules.md` around the "Reach cap" section and the `analyzer.md`
  lines that quote `ShownLetter`.

## Commit

Fold reach into the one leg and slip grade

Reach now pays for a low hit chance inside the score instead of squeezing a second displayed letter through a cap. That
lets every leg and slip carry one grade and one breakdown that add up to it.
