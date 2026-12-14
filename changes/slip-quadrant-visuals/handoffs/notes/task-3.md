## Done

- Added `Quadrant` (`SlipQuadrantView`), `ShowLegBars`, and `LegView.QuadrantIndex` in `internal/web/slips.go`, populated via `attachSlipQuadrant` and `orderedAnalyzerLegsForSlip` for `OPEN` slips (`Members` display order) and pre-kickoff `LOCKED` slips (`LockedGames` display order) while omitting them on `LiveMode` and `GRADED` slips.
- Updated both `OPEN` and pre-kickoff `LOCKED` branches of `slip-panel` in `web/templates/partials.html` to render `slip-quadrant-card`, numbered `data-quadrant-index` leg badges, and `leg-chance-bars`.
- Added `TestSlipPanelQuadrantAndLegBars` in `internal/web/slips_test.go` verifying `OPEN`, pre-kickoff `LOCKED` (with kickoff-ordered numbering), `LiveMode`, and `GRADED` behavior.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 4 can now update the living docs (`docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and `web/templates/analyzer_guide.html` where applicable) to reflect the quadrant card, compounding strip, and finalize slip screen breakdown.

## Commit

feat(web): render slip quadrant and leg bars on slip panel

Surface the pre-game Hit chance x Price tag quadrant, numbered leg badges, and
per-leg hit/payout bars on open and pre-kickoff locked slips so members see the
same risk breakdown when reviewing or finalizing a ticket as when picking. Live
and graded slips omit these pre-game visuals to keep post-kickoff views focused
on live progress.
