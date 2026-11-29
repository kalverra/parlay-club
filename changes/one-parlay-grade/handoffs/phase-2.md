# Phase 2: Phase 2: Reach in the score and one letter per leg and slip

## Done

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

## Deviations

### Task 3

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

### Task 4

- The design says `buildGradeView` "drops the cap path" and `FitView` drops "On its own". Task 3 had already removed the
  cap path, the `reach_cap` row, and the "On its own" block to make the package compile. This task finished the
  remaining view cleanup: the unused `shownLetter`/`shownScore` locals and the `FitView` grade copies.
- The pill and drawer use `DisplayGrade` (the letter with an optional `+`/`-` refinement) rather than the raw `Letter`.
  Both come from the same in-context grade and fall back to `Letter`, so the surface still shows one letter; this keeps
  the existing display refinement and the template tests that pin it.

### Task 5

- The task named only `analyzer-rules.md`, `analyzer.md`, `slips.md`, and `GLOSSARY.md`. I also fixed the remaining
  stale lines in `docs/reference/odds-math.md`, `docs/concepts/record-book.md`, and `slips.md`'s game-detail section,
  because they still described the Reach-capped shown letter or a fit score.
- To meet the analyzer concept-doc budget I pruned mechanics that the reference doc already owns: the numbered fair-
  reference list became one paragraph, and the prop-model, overlay, model-lean, and offline-eval sections were
  compressed. The "Docs hub and help bubbles" section was removed (its links and `?from=` detail remain in the Docs hub
  concept doc and the Related list), and the Tone section was cut to one sentence.
- `analyzer-rules.md` was pushed back over budget by the new Reach prose, so the Probability provenance bullet lost the
  duplicated `parlay.FormatImpliedReality` sentence, which `docs/reference/odds-math.md` already owns.

## Open issues

### Task 3

- The interim pill still reads "Fit X" and the drawer header still says "Slip build grade" or "Leg fit with this slip".
  Both are the next task's job.
- `FitView.DisplayGrade`, `Score`, and `Class` are now copies of `GradeView.Letter`, `Score`, and `Class`; the next task
  should drop them and show the one letter in the pill and header.
- The docs still describe `ReachCap` and the shown letter, and `analyzer.md` is still over its line budget. The Phase 2
  docs task owns both.
- `web/static/app.css` was rewritten by `go generate` (Tailwind), which is expected for the checked-in build output.

### Task 4

- `HeaderLabel` at the call sites still says "Slip build grade"/"Leg build grade". It only feeds the non-drawer
  breakdown header (research page) and is not the drawer title this task changed.
- The analyzer guide copy in `internal/web/analyzer.go` (`guidePillars`) still says Reach caps the shown letter. Phase 3
  owns the guide page rewrite.
- Docs (`analyzer.md`, `analyzer-rules.md`, `slips.md`, `GLOSSARY.md`) still describe the Reach cap and the fit pill.
  The Phase 2 docs task owns that pass.

### Task 5

- The analyzer guide copy in `internal/web/analyzer.go` (`guidePillars`) still says Reach caps the shown letter. Phase 3
  owns the guide page rewrite.
- `HeaderLabel` at the template call sites still reads "Slip build grade" / "Leg build grade" for the non-drawer
  research breakdown header. It is not the drawer title, which this run already changed.
- The drawer does not render the breakdown rows yet; Phase 3 adds the tappable rows. The docs describe the grade's
  component rows, not a row UI that does not exist.
- `good-vibes docs lint` reports no errors. Its 79 remaining warnings are pre-existing (front-matter fields on old
  runbooks, missing closed dates on ADRs). `rumdl check` still reports pre-existing MD013 reflow warnings across the
  docs tree; every line added here stays under 120 characters.

## Next-phase notes

### Task 3

- The reader task can now delete `FitView.DisplayGrade/Score/Class` and the `{{if .Grade.Fit}}` pill branch, then show
  `Grade.Letter` and the role chip. The leg drawer header should become "Leg grade"; the slip header "Slip grade".
- `grade-breakdown` no longer has the `reach_cap` block or the on-its-own block. Phase 3 adds the tappable breakdown rows
  above it, so there is no old row to remove first.
- Reach constants are live on `V2Config`; Phase 4's benchmark pass can tune them without touching the curve code.
- Before the docs pass, check `docs/reference/analyzer-rules.md` around the "Reach cap" section and the `analyzer.md`
  lines that quote `ShownLetter`.

### Task 4

- The Phase 2 docs task is the only remaining item in this phase: remove the Reach cap section, add Reach points, and
  fix the shown-letter/fit-pill lines plus the glossary entries.
- Phase 3 can build the tappable breakdown rows at the top of the drawer; the drawer header block is now a clean
  single-grade summary with just the letter, descriptor, role chip, and score.
- `data-leg-fit` stays on the pill for fit legs, and `data-leg-role` stays on the role chip; the fit reasons and ticket
  line still render in the drawer's context block.

### Task 5

- Phase 3 should render the breakdown rows in the drawer header block and rewrite `guidePillars` in
  `internal/web/analyzer.go` to describe Reach points instead of the cap.
- When the rows land, update the Layer 2 bullet in `docs/concepts/analyzer.md` and the breakdown paragraph in
  `docs/reference/analyzer-rules.md` to say the drawer shows the rows and their scroll anchors.
- The concept doc is now at its 290-line ceiling (289 counted). Any Phase 3 addition there needs an equal cut or it
  must move to `analyzer-rules.md`, which sits exactly at its own 600-line body limit.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/analyzer/diagnostics.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_fit.go`
- `internal/analyzer/grade_v2_fit_test.go`
- `internal/analyzer/grade_v2_test.go`
- `internal/analyzer/on_pace_test.go`
- `internal/analyzer/price_efficiency_math_test.go`
- `internal/analyzer/reach.go`
- `internal/analyzer/reach_cap.go`
- `internal/analyzer/reach_cap_test.go`
- `internal/analyzer/reach_score_test.go`
- `internal/analyzer/reach_test.go`
- `internal/analyzer/tone_guard_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_fit_internal_test.go`
- `internal/board/highlights_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: test 600ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
