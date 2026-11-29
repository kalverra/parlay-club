# Task 8: Price bands and slip monotonicity in evals

## Done

- Added `Report.PriceBands` (`PriceBands{LegBands, SlipBands}`) and buckets every leg and slip by the
  `price_efficiency` component's letter, using the new exported `analyzer.ScoreLetter`.
- Added `Report.SlipMonotonic`, a flat-ROI monotonicity flag over the slip bands, and print it in text and markdown.
- Text and markdown reports now always print a Price Bands section with leg and slip tables, even when a rubric emits no
  breakdown.
- Added `TestEvaluatePriceBandsAndSlipMonotonic` with a stub engine that gives every grade an A letter while varying only
  the price component, plus text and markdown coverage in `cmd/eval`.
- Updated the existing `TestEvaluate` empty case and the benchmark markdown/text assertions.

## Deviations

None.

## Open issues

- On `benchmark_dataset.json`, v2 grades every slip ungraded because its legs are thin, so `PriceBands.SlipBands` is all
  `ungraded` there. `PriceBands.LegBands` does separate the 32 graded legs. The next task's benchmark read should not
  expect populated slip price bands.
- The benchmark's leg price bands currently mirror the leg bands because reach, script, and cap are zero on those graded
  legs. They will diverge only when a non-price component moves the score.

## Next-phase notes

- `PriceBands` is a field on `eval.Report`, so tuning can read `report.PriceBands.LegBands` and
  `report.PriceBands.SlipBands` directly.
- Price letters use `analyzer.ScoreLetter`, which reads `DefaultV2Config`'s fixed band thresholds, not the active
  rubric.
- Price Bands print unconditionally in both formats; gate the section later if the empty v1 tables become noise.

## Commit

Add price bands and slip monotonicity to evals

The eval report now shows Price efficiency on its own so a grade change can be
traced to the price component, and it flags when slip flat ROI rises as the
letter falls.
