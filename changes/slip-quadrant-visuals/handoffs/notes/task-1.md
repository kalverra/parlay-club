## Done

- Extended `ChanceStep` in `internal/analyzer/breakdown.go` with `Odds`, `PriceScore`, `PriceTag`, `PayoutShare`, `HasRedLint`, and per-leg `Band: hitBand(prob)`.
- Extended `ChanceBreakdown` with geometric-mean `AvgLegProb`, compact 4–5 step `Compounding` (`CompoundingStep`), and percentage-only `Takeaway` copy across all six priority branches.
- Added unit tests in `internal/analyzer/breakdown_test.go` covering zero/single/multi-leg fields, `HasRedLint` propagation, geometric-mean compounding windows (1, 2, 3, 4, and 6 legs), and all takeaway branches with `1 in` and lecture-word checks.

## Deviations

Kept `CumulativeProb`, `DropRatio`, `IsSteepest`, and `SteepestNote` on `ChanceStep` and `ChanceBreakdown` temporarily because `internal/web/review.go` and `internal/web/review_test.go` still read them until Task 2 replaces `ChanceWaterfallView`.

## Open issues

None.

## Next-phase notes

Task 2 can remove `CumulativeProb`, `DropRatio`, `IsSteepest`, and `SteepestNote` (and `formatSteepestNote`) from `internal/analyzer/breakdown.go` once `ChanceWaterfallView` is replaced with `SlipQuadrantView`.

## Commit

feat(analyzer): add quadrant and compounding fields to breakdown

Extend ChanceBreakdown with per-leg price, payout-share, and Red lint metadata,
geometric-mean leg-count compounding, and percentage-only takeaway copy so the
new slip quadrant card can render purely from deterministic analyzer output.
