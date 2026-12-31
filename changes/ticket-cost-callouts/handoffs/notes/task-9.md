## Done

- Replaced `SlipReviewSummary`'s letter and score with `Checked`, `CalloutCode`, and `CutShare`, and populated the summary for every replayed slip so unchecked slips stay unclassified.
- Changed `ClassifyProcessResult(checked, flagged, result)` (and `ClassifyProcessOutcome`) to read whether a callout fired, with the new Clean Hit, Tough Beat, Total Bailout, and Book Donation copy, covered by analyzer tests for all four cases, unchecked slips, and pushes/pending.
- Updated recap, Record Book slip history, and member leg history to show a neutral `Cut ~$N` / `Cut <$1` chip in place of the `Parlay A–F` pill, with Process vs. Outcome stamps driven by the replay check and callout; added render assertions for the recap, slip rows, and member rows.
- Updated the slump nudge input to carry `Checked` and `Flagged`, changed its tough-beat copy to "Nothing flagged on these. Every leg has to win, and that's hard.", and updated its fallback flagged copy and tests.
- Rewrote the glossary's `Process vs. Outcome` entry and analyzer-rules section, plus the matching analyzer, slips, record-book, and sandbox-replay docs.

## Deviations

- The design only named `ClassifyProcessResult`; also changed its internal helper `ClassifyProcessOutcome` to `(checked, flagged, won)` so both read the same check/callout inputs.
- Named the new replay cut field `CutShare` (from `review.Cut.Share`, floored) and replaced the old `TicketHoldPct` field; transparency's average hold column now averages `CutShare`.
- `RecordGrades.Slips` and `SlipEntry.ParlayGrade` remain as legacy letter inputs for the transparency A–F table, Process matrix, and units subtitle until Task 10 moves those surfaces; the history/recap/member views no longer read them.
- The design did not give replacement copy for the slump nudge's old "graded C or worse" fallback; used "N of the last M slips had a flagged problem before kickoff."
- Changed one Week 5 sandbox leg from `LAR ML` to `Over 48.5` so the seeded clean slip no longer fires a `book_refuses` callout, preserving the four seeded Process vs. Outcome quadrants in the full sandbox history test.

## Open issues

- The transparency grade table, Process matrix chart, units curve subtitle, `RecordGrades.Slips` letter map, and `SlipEntry.ParlayGrade` still read legacy letters; Task 10 replaces the table and matrix and Phase 6 removes the letters.
- `docs/concepts/record-book.md` still describes the A–F grade table and score-based matrix; Task 10 updates those sections.
- Unchecked replay summaries are stored with `Checked: false`; their `CutShare` may be non-zero but UI slices only render a cut chip for checked slips.

## Next-phase notes

- `SlipEntry` now carries `Checked`, `CalloutCode`, and `CutShare`; `MemberBet` carries `SlipChecked`, `SlipCalloutCode`, and `SlipCutShare`; `record.WeeklyCoOpSlip` carries `Checked`, `CalloutCode`, and `CutShare`.
- `SlipReviewSummary` is present for every replayed slip; use `Checked` to filter unchecked slips in the cut-band table and flagged/not-flagged matrix.
- `analyzer.CutShort(share)` is the single formatter for the short `Cut ~$N` / `Cut <$1` chip label.
- `BuildTransparency` still groups by legacy letters from `grades.Slips` and calls `ClassifyProcessResult` with the summary's checked/callout fields; Task 10 can swap the grouping key to cut bands.

## Commit

refactor(record): base outcomes on callouts

The Record Book still labeled settled slips with a pre-kickoff letter and score, which the new ticket check replaces with a cut and at most one callout. Replay summaries now carry a checked flag, callout code, and cut share, so Process vs. Outcome, recap, history, and the slump nudge read those instead while the letter can be removed in a later phase.
