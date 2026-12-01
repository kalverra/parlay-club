# Task 5 notes

## Done

- The pick tray now builds one `analyzer.ReviewSlip` over every member's legs, attaches each report to the viewer's tray legs, and renders the same `leg-review-pills` and `slip-review` partials as the slip panel.
- Construction banners are filtered to findings naming at least one of the viewer's legs through `reviewForOwner`; the Parlay grade and pacing still describe the whole ticket.
- Tray leg rows carry `id="slip-leg-<id>"`, drop the implied-chance chip and old build-grade card, and render the chance and Value pills with their receipts.
- Added handler tests for a `tray-updated` board add and a `slip-updated` research add, each asserting the tray recomputes the review after the change.
- Removed `analyzerView`, `onPaceChip`, and the now-unused `AnalyzerView` type because the tray was their last caller.

## Deviations

- Several old analyzer tests used `pick-tray` as a rendering vehicle for `build-grade-l1`. They now render the slip panel's highlights strip, the remaining surface that still uses the old grade card, so the coverage survives until that phase deletes it.
- The help-bubble test no longer treats the tray as a bubble screen or requires a `slip-grade` or `rule-` fragment; the new pills and banners carry no help links.

## Open issues

- A construction chip for a friend's leg points at `#slip-leg-<id>`, which exists in the tray only for the viewer's own legs, so that chip will not scroll from the tray. The finding still renders, and the viewer's own chips scroll.
- The tray no longer reads `GradingEngine`. Board and research still use the old engine views until their surface phases.

## Next-phase notes

- Reuse `leg-review-pills` and `slip-review` on the board and research bet page; `reviewForOwner` is the pattern for a surface that shows only one person's findings.
- Tray leg reviews come from `review.Legs[leg.ID]`; build the analyzer legs with `analyzerLegsForSlip`, call `FillPositions`, then `ReviewSlip` once per request.

## Commit

Render the pick tray from the whole-slip review

The tray and the slip panel now agree on every leg pill, the Parlay grade, pacing, and construction banners, so a friend's pick can no longer grade one way in the panel and another way in the tray.
