## Done

- Replaced analyzer `ParlayGrade` with the hidden `BuildScore` (`Scored`, `Score`, `Bloat`) on `SlipReview.Build`; deleted the letter bands, verdict tables, old row builders, and `ParlayLetter` while keeping `ScoreParlay` and `TicketHoldPct` results unchanged.
- Switched highlights, optimizer, starter bases, and replay from `Letter`/`Grade` to `Build.Scored`/`Build.Score`/`Build.Bloat`; kept the chance breakdown's vig-stack flag from `Cut.Share`.
- Removed the legacy `RecordGrades.Slips` map and `SlipEntry.ParlayGrade` field, plus the old tests that read replay letters.
- Deleted the unused `ParlayGradeView`, `parlay-grade` partial, `slip-review-row` partial, and its template registration; updated the in-app docs hub copy.
- Removed `Parlay grade` from `GLOSSARY.md`; updated the odds diagram and analyzer prose in `ARCHITECTURE.md` and the remaining living docs for the cut, callout, and hidden build score. Docs lint passes and the captured suggestion snapshot still matches.

## Deviations

- The market report still needs its A-F bands until Task 12, so the old band thresholds moved from the analyzer into `internal/eval/parlays.go` as `legacyParlayLetter` instead of disappearing immediately.
- Living docs for the market report and offline eval now describe the four cut bands ahead of the Task 12 code change, so no living doc still names the Parlay grade.

## Open issues

- The market report page, JSON, `cmd/eval` output, and Web view still print A-F grade rows until Task 12 replaces them with cut bands and bumps `eval.SnapshotVersion`.
- The no-letters render test and replayed clone numbers belong to Task 12; the market report still shows `Parlay grade (A–F)` until then.
- `BuildScore` no longer tracks an ungraded-leg count; no current surface read it.

## Next-phase notes

- Use `review.Build` from `ReviewSlip`, and `.Build` on `board.ParlayHighlight` / `board.StarterBase`; the fields are `Scored`, `Score`, and `Bloat`.
- Replace `legacyParlayLetter` in `internal/eval/parlays.go` and the `eval.ParlayGradeSummary` fields with cut-band data; the shared labels live in `analyzer.CutBandLabels` and `analyzer.CutBandIndex`.
- The docs already point the market report and offline eval at cut bands; adjust wording only if Task 12's labels or outputs differ.

## Commit

refactor(analyzer): replace grade with build score

The analyzer's whole-slip letter no longer drives any surface, so keeping its verdict tables and rendering path invited stale UI and copy. The hidden build score keeps suggestion ranking identical while the cut and callout carry the slip review.
