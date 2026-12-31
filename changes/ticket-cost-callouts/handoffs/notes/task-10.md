## Done

- Replaced the Record Book transparency A–F grade table with four book-cut bands (`under $10`, `$10–19`, `$20–29`, `$30 and up`) built from checked slips' cut shares, showing all four Process vs. Outcome counts per band and leaving unchecked slips out.
- Rebuilt the Process vs. outcome matrix around flagged and not-flagged columns, with vertical placement by Won/Lost and horizontal placement inside each column by book cut; unchecked slips are hidden.
- Updated the units and member units chart popover labels to show the slip's `Cut ~$N` / `Cut <$1` chip instead of a Parlay letter or leg grade, and did the same for matrix popovers.
- Added tests for empty and unchecked transparency/matrix data, cut-band boundaries, column placement by cut, and the updated popover labels; updated `docs/concepts/record-book.md`.

## Deviations

- Added shared `analyzer.CutBandLabels` and `analyzer.CutBandIndex` helpers so Record Book cut bands and the upcoming market-report bands use the same labels and dollar rounding.
- Renamed transparency types and fields from `ParlayGradeRow`/`ParlayGrades`/`AvgTicketHoldPct` to `CutBandRow`/`CutBands`/`AvgCutPct`; the matrix cut domain is fixed at 0–50% per $100.
- Changed member Co-Op trend popovers to show the checked slip's cut chip instead of the old `Grade <LegGrade>` text.

## Open issues

- `RecordGrades.Slips` and `SlipEntry.ParlayGrade` remain populated for replay compatibility but Record Book views no longer read them; Phase 6 removes the legacy letter map and field.
- The market report, its JSON, web page, `cmd/eval` output, and the `eval.SnapshotVersion` bump still use A–F grades (Task 11).

## Next-phase notes

- Use `analyzer.CutBandLabels` and `analyzer.CutBandIndex(share)` for the market report's cut bands so the labels and rounding match the Record Book.
- The matrix still exposes `DividerX`, `DividerY`, quadrant counts, and `Points`; its template now labels the columns `Flagged` and `Not flagged`.
- Remaining `Parlay grade` references in Record Book code are limited to the legacy replay letter field/map and Phase 6 cleanup.

## Commit

feat(record): show cut bands and flagged matrix

The Record Book still grouped slips by the removed Parlay letter and placed matrix dots by its score. Transparency now rolls checked slips up by book-cut bands, the matrix splits flagged from not-flagged slips with dots placed by cut, and chart popovers show the cut chip instead of a grade.
