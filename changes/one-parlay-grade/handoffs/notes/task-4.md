# Task 4: Move the readers

## Done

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

## Deviations

- The design says `buildGradeView` "drops the cap path" and `FitView` drops "On its own". Task 3 had already removed the
  cap path, the `reach_cap` row, and the "On its own" block to make the package compile. This task finished the
  remaining view cleanup: the unused `shownLetter`/`shownScore` locals and the `FitView` grade copies.
- The pill and drawer use `DisplayGrade` (the letter with an optional `+`/`-` refinement) rather than the raw `Letter`.
  Both come from the same in-context grade and fall back to `Letter`, so the surface still shows one letter; this keeps
  the existing display refinement and the template tests that pin it.

## Open issues

- `HeaderLabel` at the call sites still says "Slip build grade"/"Leg build grade". It only feeds the non-drawer
  breakdown header (research page) and is not the drawer title this task changed.
- The analyzer guide copy in `internal/web/analyzer.go` (`guidePillars`) still says Reach caps the shown letter. Phase 3
  owns the guide page rewrite.
- Docs (`analyzer.md`, `analyzer-rules.md`, `slips.md`, `GLOSSARY.md`) still describe the Reach cap and the fit pill.
  The Phase 2 docs task owns that pass.

## Next-phase notes

- The Phase 2 docs task is the only remaining item in this phase: remove the Reach cap section, add Reach points, and
  fix the shown-letter/fit-pill lines plus the glossary entries.
- Phase 3 can build the tappable breakdown rows at the top of the drawer; the drawer header block is now a clean
  single-grade summary with just the letter, descriptor, role chip, and score.
- `data-leg-fit` stays on the pill for fit legs, and `data-leg-role` stays on the role chip; the fit reasons and ticket
  line still render in the drawer's context block.

## Commit

Show one grade in the leg pill and drawer

The fit letter and score duplicated a leg's in-context grade, so the pill read "Fit B" beside a B and the drawer led
with a second letter. Folding the fit context into the one grade keeps every surface showing a single letter.
