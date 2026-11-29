# Phase 4: Phase 4: Price bands, slip monotonicity, and tuning

## Done

### Task 8: Add `PriceBands` (leg and slip, bucketed by the Price efficiency component's letter) and `SlipMonotonic` to the eval report and markdown; update the band and markdown tests in `internal/eval` and `cmd/eval`

- Added `Report.PriceBands` (`PriceBands{LegBands, SlipBands}`) and buckets every leg and slip by the
  `price_efficiency` component's letter, using the new exported `analyzer.ScoreLetter`.
- Added `Report.SlipMonotonic`, a flat-ROI monotonicity flag over the slip bands, and print it in text and markdown.
- Text and markdown reports now always print a Price Bands section with leg and slip tables, even when a rubric emits no
  breakdown.
- Added `TestEvaluatePriceBandsAndSlipMonotonic` with a stub engine that gives every grade an A letter while varying only
  the price component, plus text and markdown coverage in `cmd/eval`.
- Updated the existing `TestEvaluate` empty case and the benchmark markdown/text assertions.

### Task 9: Run the benchmark before and after, tune `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp only if a worked-numbers target or the long-shot tilt check fails, and record the band counts and flat ROI by letter in the phase handoff

- Ran `cmd/eval --rubric v2` on `internal/eval/testdata/benchmark_dataset.json` at base commit `b0526c7` and in this
  worktree, and recorded the leg, slip, and price-band counts and flat ROI by letter in `handoffs/phase-4.md`.
- Before, every graded leg sat in C (32 legs, +0.99% flat ROI). After, the same 32 legs split into B 6 (+84.17%),
  C 13 (−40.15%), D 10 (+23.19%), and F 3 (−61.04%). All 70 slips stayed ungraded in both runs.
- Left `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp at their defaults. The worked-numbers
  math table passes and no plus-money leg reaches A, so neither tuning trigger fired.
- No production code changed.

### Task 10: Docs: update the eval sections of `docs/concepts/analyzer.md` for Price Bands and `SlipMonotonic`

- Updated the Offline evals section of `docs/concepts/analyzer.md` to name `Report.PriceBands` (leg and slip bands
  bucketed by the Price efficiency component's letter, printed in `cmd/eval` text and Markdown) and
  `Report.SlipMonotonic` (true when flat ROI never rises as the slip letter falls, a small-sample read, not a gate).
- Corrected the leg-fit paragraph: board rows, the explorer, and research read the standalone grade, while eval leg
  bands now bucket the in-context letter.
- Removed the same stale "eval leg bands read price" claim from `docs/reference/analyzer-rules.md` so the two docs agree.
- Kept `docs/concepts/analyzer.md` within its 290-line lint budget (`good-vibes docs lint` passes).

## Deviations

### Task 9

- The design names a long-shot tilt check but defines no automated assertion. I ran it as the benchmark read the Risks
  section describes: all 18 plus-money legs score 65-74 in B or C, and no plus-money leg earns an A, so the ceiling
  stays at 2.

### Task 10

- The design was written against a 337-line doc; at this base it was 349. The new eval sentences did not fit without
  trimming, so the concept doc drops a duplicated cross-game fit sentence that the reference doc already carries in
  full. No behavior is undocumented; the detail moved nowhere because it was already there.

## Open issues

### Task 8

- On `benchmark_dataset.json`, v2 grades every slip ungraded because its legs are thin, so `PriceBands.SlipBands` is all
  `ungraded` there. `PriceBands.LegBands` does separate the 32 graded legs. The next task's benchmark read should not
  expect populated slip price bands.
- The benchmark's leg price bands currently mirror the leg bands because reach, script, and cap are zero on those graded
  legs. They will diverge only when a non-price component moves the score.

### Task 9

- The benchmark fixture gives every graded leg the same −11% juice, so bands track payout length almost mechanically
  and the leg bands are not monotonic (B +84%, C −40%, D +23%, F −61%) on samples of 6/13/10/3. That is a fixture
  artifact, not a signal to tune.
- All benchmark slips are ungraded because their legs are thin, so `SlipMonotonic` is true only vacuously and the slip
  price bands carry no signal.
- Price bands equal letter bands here because no script or cap row moves a graded leg, and Reach only takes 1-2 points
  off three B legs.

### Task 10

- The `/docs/evals` Grading Results template still renders only leg and slip bands, not Price Bands or Slip Monotonic.
  The fields are in the JSON report and in `cmd/eval` text/Markdown; the web view is unchanged.

## Next-phase notes

### Task 8

- `PriceBands` is a field on `eval.Report`, so tuning can read `report.PriceBands.LegBands` and
  `report.PriceBands.SlipBands` directly.
- Price letters use `analyzer.ScoreLetter`, which reads `DefaultV2Config`'s fixed band thresholds, not the active
  rubric.
- Price Bands print unconditionally in both formats; gate the section later if the empty v1 tables become noise.

### Task 9

- No analyzer constant or eval code changed; the last phase-4 task can treat the tables in `handoffs/phase-4.md` as
  the benchmark baseline.
- If a permanent tilt guard is wanted, add a test over the graded benchmark market legs asserting that no plus-money
  leg reaches A. None exists today.

### Task 10

- If the closeout wants Price Bands visible on `/docs/evals`, that is a separate view change: `EvalReportView` and
  `analyzer_results.html` do not read `Report.PriceBands` or `Report.SlipMonotonic` today.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/grade_v2.go`
- `internal/eval/metrics.go`
- `internal/eval/metrics_test.go`

## Run log

- Mode: 
- Checkpoints: task-8, task-9, task-10
- Verify: verify passed: test 600ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
