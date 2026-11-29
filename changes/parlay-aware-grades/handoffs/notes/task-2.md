# Task 2: Show the capped letter in `SlipGradeView` and the glance card and drawer

## Done

- `SlipGradeView` now reads `SlipGrade.Capped`: the pill, class, score, display grade, and descriptor all use the
  capped values, and `GradeView` carries `CapLine` plus `CapDeltaText` (shown minus build).
- The drawer renders a view-only Reach cap row (`data-diag-row="reach_cap"`) with the delta and the cap line above Slip
  Diagnostics; the glance card needed no template change because it already renders the display grade and descriptor.
- The combo highlight checks `SlipGrade.ShownLetter()`, so a three-leg A build at ~8% no longer surfaces as a
  "3-leg A-grade combo".
- Updated the guide's Hit Chance pillar note and the A, B, and C band copy in `internal/analyzer/docs.go` to say that a
  Long shot or Lottery Reach caps the shown slip letter.
- Tests: `TestSlipGradeViewShowsReachCappedLetter` (view values, glance card and drawer render, uncapped unchanged) and
  `TestSelectHighlightsKeepsReachCappedCombosOut` (capped 8% build stays out, uncapped Fun shot combo still appears).

## Deviations

- The design said the cap row would join `Grade.Factors` with `Rule: "reach_cap"`. A v2 slip drawer renders pillar rows,
  not factor rows, so `Grade.Factors` would never show it. `GradeView` gained `CapLine` and `CapDeltaText`, and the
  template renders a dedicated row marked `data-diag-row="reach_cap"`. The design line was corrected in place.
- The band copy mentions the cap on A, B, and C only; D and F can never come from a cap, and a Long shot caps at B
  (a squeeze can land B only), so no D claim was added.

## Open issues

- The drawer header still reads "Slip build grade" above a capped letter. The cap row names the cap right below it, and
  the next docs task rewrites the Reach and Build Grade prose; consider renaming the header if that task touches it.
- Eval, the Record Book, and Process vs. Outcome still read `Letter`, as designed. A capped slip shows the capped letter
  before kickoff and the build letter in the Record Book.

## Next-phase notes

- `CapLine` and `CapDeltaText` are empty for every uncapped slip, so `{{if .Grade.CapLine}}` gates the row.
- `CapDeltaText` is only set when `Capped.Score` differs from the build score; `Capped` can be set with the same letter
  and a lower score, and the row still renders.
- The cap row sits outside the `{{if .Grade.Pillars}}` block so a capped grade without pillar data still explains itself.

## Commit

Show the reach-capped letter in slip views

Display surfaces read the build letter, so a longshot slip could still show an A pill and an "A-grade combo."
`SlipGradeView`, the drawer, and the combo highlight now read `ShownLetter` so the letter never overstates the chance.
