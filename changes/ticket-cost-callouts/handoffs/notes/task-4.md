## Done

- Added `Cut` (`analyzer.BookCut`) to `board.StarterBase`, `board.ParlayHighlight`, and the web suggestion views, populated from `ReviewSlip.Cut`; suggestion `Reason` text now uses `Cut.Headline` instead of the grade verdict.
- Replaced the `parlay-grade` partial on Quick Picks, Finish my slip, starter bases, the game stack card, and hub highlight parlays with a new `book-cut-short` partial that renders only the neutral short chip (`Cut ~$17` / `Cut <$1`) with no receipt or callout.
- Rewrote the research fit text around the book's cut: `Book's cut goes from about $14 to about $17 of every $100`, with a start variant for an empty slip, `less than $1` for sub-dollar cuts, no positive tone from the cut change, and no line when the dollar cut is unchanged.
- Added tests for each surface and the fit text, including render checks that the five suggestion surfaces show the short chip and no `data-parlay-grade` or receipt, and updated the Quick Pick/analyzer/slips glossary and concept doc wording.

## Deviations

- Only `board.ParlayHighlight` carried a grade-verdict `Reason` (Quick Picks and starter bases use static taglines and have no reason field). Both highlight and optimizer paths now set `Reason` to `review.Cut.Headline`; the other cards lose the verdict with the `parlay-grade` receipt.
- Removed the now-unused `parlayGradeView` helper so lint passes, but kept `ParlayGradeView` and the `parlay-grade` partial for Phase 6 to delete.
- The design only gave the transition fit wording; used `Book's cut starts at about $5 of every $100` for an empty slip and `less than $1` for a sub-dollar cut.

## Open issues

- The `parlay-grade` partial and `ParlayGradeView` are now unused by the app but remain until Phase 6 removes the old grade types and partial.
- `ParlayGrade` remains on `board.StarterBase` and `board.ParlayHighlight` for ranking until the `BuildScore` phase; the captured suggestion snapshot still passes unchanged.
- The grading guide still has the old Parlay grade section and catalog rows for the next task.

## Next-phase notes

- Short-chip marker is `data-book-cut-short`, carried with `data-book-cut="{{.Dollars}}"` and no `data-book-cut-receipt`.
- `board.StarterBase.Cut`, `board.ParlayHighlight.Cut`, `web.BuildAutoFinishView.Cut`, and `web.BookCutView` on the suggestion views are ready for the guide task and later Build/Record Book work.
- `buildFitImpact` now carries `BaseCut`, `AfterCut`, `HasBaseCut`, and `HasAfterCut`; its cut sentence is produced by `fitCutDollars`.

## Commit

feat(web): show book's cut on suggestion cards

Suggestion cards should lead with the book's real cut instead of an opaque grade, and their fit copy should read in the same terms. The short chip, cut-based reason text, and cut-based research fit keep Quick Picks, Finish my slip, starter bases, stacks, and Best fits aligned with the slip panel.
