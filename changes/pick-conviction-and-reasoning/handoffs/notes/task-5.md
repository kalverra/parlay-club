## Done

- Added `BuildConfidenceByWeek` in `internal/record/conviction.go` with a bar per week with a rated pick, fixed ±60 axis, zero line, Vegas tick, clamped geometry with true gaps in popovers, faded weeks under 5 picks, 2-week threshold, and sideways scrolling past 12 bars.
- Added `BuildAccuracyTrend` with a rolling 20-pick window plotting Vegas's average Brier score minus the player's, the 20-pick threshold card, latest-window captions, popovers translating into both averages, and bounded coordinates.
- Wired both builders into `RecordConvictionView` and rendered them as `conviction-confidence-week` and `conviction-accuracy` cards in `web/templates/record_parts.html` under the calibration plot.
- Added builder tests for thresholds, fading, clamping, scrolling, rolling windows, tie/ahead/behind captions, filtering, and bounds; added handler tests for Co-Op, Versus, thin weeks, and accuracy thresholds.
- Updated `docs/concepts/record-book.md` with both charts and chart table rows.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `BuildGroupConvictionScatter` can reuse `convictionLegsFromInput` and `ratedLegs` in `internal/record/conviction.go`; the group comparison still needs implementing and rendering beside **Skill vs. Chalk** on `/record`.
- Exported constants for thresholds are `MinConfidenceByWeekWeeks`, `MinConfidenceWeekPicks`, `ConfidenceGapAxisMax`, `MinConvictionAccuracyPicks`, and `ConvictionAccuracyWindow`.
- The conviction section renders the weekly chart before the accuracy card and tier/reason tables; the accuracy threshold card uses `data-conviction-accuracy-threshold`.

## Commit

feat(record): add weekly conviction charts

Members can now see which weeks they were too confident and whether their rolling 20-pick accuracy is ahead of Vegas, with thin weeks faded and captions that avoid overclaiming.
