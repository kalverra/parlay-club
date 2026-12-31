# Phase 5: Phase 5: Move the Record Book off letters

## Done

### Task 9: Replace the letter and score in the replay summaries with checked, callout, and cut…

- Replaced `SlipReviewSummary`'s letter and score with `Checked`, `CalloutCode`, and `CutShare`, and populated the summary for every replayed slip so unchecked slips stay unclassified.
- Changed `ClassifyProcessResult(checked, flagged, result)` (and `ClassifyProcessOutcome`) to read whether a callout fired, with the new Clean Hit, Tough Beat, Total Bailout, and Book Donation copy, covered by analyzer tests for all four cases, unchecked slips, and pushes/pending.
- Updated recap, Record Book slip history, and member leg history to show a neutral `Cut ~$N` / `Cut <$1` chip in place of the `Parlay A–F` pill, with Process vs. Outcome stamps driven by the replay check and callout; added render assertions for the recap, slip rows, and member rows.
- Updated the slump nudge input to carry `Checked` and `Flagged`, changed its tough-beat copy to "Nothing flagged on these. Every leg has to win, and that's hard.", and updated its fallback flagged copy and tests.
- Rewrote the glossary's `Process vs. Outcome` entry and analyzer-rules section, plus the matching analyzer, slips, record-book, and sandbox-replay docs.

### Task 10: Turn the grade table into the four cut bands and the matrix into flagged and…

- Replaced the Record Book transparency A–F grade table with four book-cut bands (`under $10`, `$10–19`, `$20–29`, `$30 and up`) built from checked slips' cut shares, showing all four Process vs. Outcome counts per band and leaving unchecked slips out.
- Rebuilt the Process vs. outcome matrix around flagged and not-flagged columns, with vertical placement by Won/Lost and horizontal placement inside each column by book cut; unchecked slips are hidden.
- Updated the units and member units chart popover labels to show the slip's `Cut ~$N` / `Cut <$1` chip instead of a Parlay letter or leg grade, and did the same for matrix popovers.
- Added tests for empty and unchecked transparency/matrix data, cut-band boundaries, column placement by cut, and the updated popover labels; updated `docs/concepts/record-book.md`.

### Phase review fix

- Deleted the unused `MemberBet.SlipCalloutCode` and `WeeklyCoOpSlip.CalloutCode` fields, their assignments, and their test assertions.
- Added unexported `cutDollars(share float64) int` in `internal/analyzer/cut.go` and routed `buildBookCut`, `CutShort`, and `CutBandIndex` through it.
- Removed the unreachable `grades.SlipSummaries` guard in `BuildTransparency` so the Red/clean/Green bucketing runs un-nested.
- Changed `makeSlipEntry` to take explicit `checked`, `flagged`, and `cutDollars` inputs and updated every call site.
- Rewrote the `RecordGrades.Slips` and `SlipEntry.ParlayGrade` comments to mark them as legacy-only until Phase 6 deletes them.

## Deviations

### Task 9

- The design only named `ClassifyProcessResult`; also changed its internal helper `ClassifyProcessOutcome` to `(checked, flagged, won)` so both read the same check/callout inputs.
- Named the new replay cut field `CutShare` (from `review.Cut.Share`, floored) and replaced the old `TicketHoldPct` field; transparency's average hold column now averages `CutShare`.
- `RecordGrades.Slips` and `SlipEntry.ParlayGrade` remain as legacy letter inputs for the transparency A–F table, Process matrix, and units subtitle until Task 10 moves those surfaces; the history/recap/member views no longer read them.
- The design did not give replacement copy for the slump nudge's old "graded C or worse" fallback; used "N of the last M slips had a flagged problem before kickoff."
- Changed one Week 5 sandbox leg from `LAR ML` to `Over 48.5` so the seeded clean slip no longer fires a `book_refuses` callout, preserving the four seeded Process vs. Outcome quadrants in the full sandbox history test.

### Task 10

- Added shared `analyzer.CutBandLabels` and `analyzer.CutBandIndex` helpers so Record Book cut bands and the upcoming market-report bands use the same labels and dollar rounding.
- Renamed transparency types and fields from `ParlayGradeRow`/`ParlayGrades`/`AvgTicketHoldPct` to `CutBandRow`/`CutBands`/`AvgCutPct`; the matrix cut domain is fixed at 0–50% per $100.
- Changed member Co-Op trend popovers to show the checked slip's cut chip instead of the old `Grade <LegGrade>` text.

## Open issues

### Task 9

- The transparency grade table, Process matrix chart, units curve subtitle, `RecordGrades.Slips` letter map, and `SlipEntry.ParlayGrade` still read legacy letters; Task 10 replaces the table and matrix and Phase 6 removes the letters.
- `docs/concepts/record-book.md` still describes the A–F grade table and score-based matrix; Task 10 updates those sections.
- Unchecked replay summaries are stored with `Checked: false`; their `CutShare` may be non-zero but UI slices only render a cut chip for checked slips.

### Task 10

- `RecordGrades.Slips` and `SlipEntry.ParlayGrade` remain populated for replay compatibility but Record Book views no longer read them; Phase 6 removes the legacy letter map and field.
- The market report, its JSON, web page, `cmd/eval` output, and the `eval.SnapshotVersion` bump still use A–F grades (Task 11).

## Next-phase notes

### Task 9

- `SlipEntry` now carries `Checked`, `CalloutCode`, and `CutShare`; `MemberBet` carries `SlipChecked`, `SlipCalloutCode`, and `SlipCutShare`; `record.WeeklyCoOpSlip` carries `Checked`, `CalloutCode`, and `CutShare`.
- `SlipReviewSummary` is present for every replayed slip; use `Checked` to filter unchecked slips in the cut-band table and flagged/not-flagged matrix.
- `analyzer.CutShort(share)` is the single formatter for the short `Cut ~$N` / `Cut <$1` chip label.
- `BuildTransparency` still groups by legacy letters from `grades.Slips` and calls `ClassifyProcessResult` with the summary's checked/callout fields; Task 10 can swap the grouping key to cut bands.

### Task 10

- Use `analyzer.CutBandLabels` and `analyzer.CutBandIndex(share)` for the market report's cut bands so the labels and rounding match the Record Book.
- The matrix still exposes `DividerX`, `DividerY`, quadrant counts, and `Points`; its template now labels the columns `Flagged` and `Not flagged`.
- Remaining `Parlay grade` references in Record Book code are limited to the legacy replay letter field/map and Phase 6 cleanup.

### Phase review fix

The legacy `RecordGrades.Slips` map and `SlipEntry.ParlayGrade` field are now read by no Record Book surface and are ready for Phase 6 deletion.

## Files touched

- `GLOSSARY.md`
- `cmd/server/sandbox_test.go`
- `docs/concepts/analyzer.md`
- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/sandbox-replay.md`
- `internal/analyzer/cut.go`
- `internal/analyzer/process.go`
- `internal/analyzer/process_test.go`
- `internal/analyzer/slump.go`
- `internal/analyzer/slump_test.go`
- `internal/record/charts.go`
- `internal/record/charts_test.go`
- `internal/record/recap.go`
- `internal/record/recap_test.go`
- `internal/record/record_test.go`
- `internal/record/service.go`
- `internal/record/service_test.go`
- `internal/record/transparency.go`
- `internal/replay/record.go`
- `internal/replay/record_test.go`
- `internal/sandbox/history.go`
- `internal/sandbox/history_test.go`
- `internal/web/recap.go`
- `internal/web/record.go`
- `internal/web/record_parts_test.go`
- `internal/web/record_test.go`
- `internal/web/record_unit_test.go`
- `web/templates/recap.html`
- `web/templates/record_parts.html`

## Run log

- Mode: 
- Checkpoints: task-9, task-10, phase-5-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint 23.8s, test 10s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
