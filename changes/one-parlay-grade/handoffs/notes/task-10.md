# Task 10: Document Price Bands and Slip Monotonic

## Done

- Updated the Offline evals section of `docs/concepts/analyzer.md` to name `Report.PriceBands` (leg and slip bands
  bucketed by the Price efficiency component's letter, printed in `cmd/eval` text and Markdown) and
  `Report.SlipMonotonic` (true when flat ROI never rises as the slip letter falls, a small-sample read, not a gate).
- Corrected the leg-fit paragraph: board rows, the explorer, and research read the standalone grade, while eval leg
  bands now bucket the in-context letter.
- Removed the same stale "eval leg bands read price" claim from `docs/reference/analyzer-rules.md` so the two docs agree.
- Kept `docs/concepts/analyzer.md` within its 290-line lint budget (`good-vibes docs lint` passes).

## Deviations

- The design was written against a 337-line doc; at this base it was 349. The new eval sentences did not fit without
  trimming, so the concept doc drops a duplicated cross-game fit sentence that the reference doc already carries in
  full. No behavior is undocumented; the detail moved nowhere because it was already there.

## Open issues

- The `/docs/evals` Grading Results template still renders only leg and slip bands, not Price Bands or Slip Monotonic.
  The fields are in the JSON report and in `cmd/eval` text/Markdown; the web view is unchanged.

## Next-phase notes

- If the closeout wants Price Bands visible on `/docs/evals`, that is a separate view change: `EvalReportView` and
  `analyzer_results.html` do not read `Report.PriceBands` or `Report.SlipMonotonic` today.

## Commit

Document price bands and slip monotonicity

The eval report now separates price quality from Reach and Script and flags
slip-band drift, so the analyzer concept doc names both fields and which
format prints them. It also stops claiming eval leg bands read the standalone
price grade.
