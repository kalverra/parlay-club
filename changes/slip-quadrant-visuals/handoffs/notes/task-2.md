## Done

- Replaced `ChanceWaterfallView`, `ChanceWaterfallNode`, and `newChanceWaterfallView` in `internal/web/review.go` with `SlipQuadrantView`, `SlipQuadrantDot`, and `newSlipQuadrantView` (320x148 inline-SVG geometry, payout-scaled radii, Red lint rings, and 12-pass deterministic collision nudging).
- Extracted reusable `slip-quadrant-card` and `leg-chance-bars` partials in `web/templates/partials.html`, replaced the `pick-tray` waterfall with `slip-quadrant-card`, added numbered `data-quadrant-index` badges on priced tray legs, and switched `pick-dock` to read `.Quadrant`.
- Updated `PickDockView`, `TrayLegView`, `pickSwap`, and `buildDockView` in `internal/web/pick.go` to populate `Quadrant` and `QuadrantIndex`, and removed the deprecated waterfall fields (`CumulativeProb`, `DropRatio`, `IsSteepest`, `SteepestNote`, `formatSteepestNote`) from `internal/analyzer/breakdown.go`.
- Replaced waterfall unit and handler tests with quadrant geometry, collision-nudging, compounding-strip, takeaway, and numbered-badge assertions in `internal/web/review_test.go`, `internal/web/pick_test.go`, and `internal/analyzer/breakdown_test.go`.

## Deviations

Removed the deprecated waterfall fields (`CumulativeProb`, `DropRatio`, `IsSteepest`, `SteepestNote`, `formatSteepestNote`) from `internal/analyzer/breakdown.go` and `internal/analyzer/breakdown_test.go` as noted in Task 1's handoff notes.

## Open issues

None.

## Next-phase notes

Phase 2 can reuse `newSlipQuadrantView`, `slip-quadrant-card`, and `leg-chance-bars` directly in `internal/web/slips.go` and `slip-panel` by building `ChanceBreakdown` from each surface's display-ordered legs (`Members` for `OPEN`, `LockedGames` for pre-kickoff `LOCKED`).

## Commit

feat(web): replace pick-tray waterfall with slip quadrant card

Replace the order-dependent hit-chance waterfall in the pick tray with the
Hit chance x Price tag quadrant SVG, leg-count compounding strip, takeaway
line, and numbered leg badges while keeping pick-dock and swap previews intact.
