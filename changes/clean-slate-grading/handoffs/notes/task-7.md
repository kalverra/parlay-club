# Task 7 notes

## Done

- Replaced `Row.Grade analyzer.LegGrade` with `Row.Report analyzer.LegReport`; `ScoreRows(rows, games)` now calls
  `analyzer.GradeLeg` and fills both the hit chance and the Value grade.
- Board detail sort and group read `Report.Value` for buckets, scores, line groups, player groups, and the game-card
  grade distribution.
- Board options render `leg-review-pills` in place of the old Build Grade card, and the explorer plus its related cards
  use the same pills through `ResearchCardView.Review`.
- The explorer's grade facets, grade sort, and matchup fallback now read the Value letter and score; `ValueReason` names
  the top non-zero value row for the card reason.
- Updated board and web tests for the new reports and pills, and removed the last board-side `#leg-grades` help-bubble
  requirement.

## Deviations

- `Explore` still accepts the board stats map so existing callers and tests keep their shape, but the parameter is now
  deliberately ignored. Dropping it touches every research handler call and belongs with the later research cleanup.
- The explorer reason still uses a new `ValueReason` while the per-bet page keeps `ExploreReason` on `LegGrade`; the two
  unify when that page switches in the next task.

## Open issues

- Board rows and explorer cards still print the human implied percentage ("52% implied") beside the chance pill, which
  can differ from the no-vig chance. The docs phase should decide whether one label goes away.
- The research bet page still renders `GradeView`, its Build Grade breakdown, and `ExploreReason`. Only its related-card
  strip moved to the new pills because it shares `ResearchCardView`.
- The highlights strip and its `LegHighlight.Grade` still rank with the old engine and build-grade card until the next
  task.
- Game-card grade badges now count Value letters. The `data-game-a-grade-count` hook and "A-grade" copy are unchanged.

## Next-phase notes

- Reuse `legReviewView` and `leg-review-pills` on the bet page; `analyzer.GradeLeg(analyzerLeg, game, true)` returns the
  `LegReport` those partials need.
- `ResearchCardView` no longer has `Grade`, `GradeDisplay`, `GradeDescriptor`, `GradeScore`, or `GradeClass`; use
  `Review` anywhere another template reads those fields.
- When highlights move over, replace `ExploreReason` with `ValueReason` and delete the `LegGrade` variant.

## Commit

Move board and explorer onto leg reports

Board sort, grouping, and the explorer facets now read the Value letter, so the pick board and research list agree with
the slip's value receipts. The same leg-review pills replace the old Build Grade card on both surfaces, removing the
last grading drawer from the pick board.
