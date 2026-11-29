# Task 9: Benchmark the one-grade model before and after

## Done

- Ran `cmd/eval --rubric v2` on `internal/eval/testdata/benchmark_dataset.json` at base commit `b0526c7` and in this
  worktree, and recorded the leg, slip, and price-band counts and flat ROI by letter in `handoffs/phase-4.md`.
- Before, every graded leg sat in C (32 legs, +0.99% flat ROI). After, the same 32 legs split into B 6 (+84.17%),
  C 13 (−40.15%), D 10 (+23.19%), and F 3 (−61.04%). All 70 slips stayed ungraded in both runs.
- Left `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp at their defaults. The worked-numbers
  math table passes and no plus-money leg reaches A, so neither tuning trigger fired.
- No production code changed.

## Deviations

- The design names a long-shot tilt check but defines no automated assertion. I ran it as the benchmark read the Risks
  section describes: all 18 plus-money legs score 65-74 in B or C, and no plus-money leg earns an A, so the ceiling
  stays at 2.

## Open issues

- The benchmark fixture gives every graded leg the same −11% juice, so bands track payout length almost mechanically
  and the leg bands are not monotonic (B +84%, C −40%, D +23%, F −61%) on samples of 6/13/10/3. That is a fixture
  artifact, not a signal to tune.
- All benchmark slips are ungraded because their legs are thin, so `SlipMonotonic` is true only vacuously and the slip
  price bands carry no signal.
- Price bands equal letter bands here because no script or cap row moves a graded leg, and Reach only takes 1-2 points
  off three B legs.

## Next-phase notes

- No analyzer constant or eval code changed; the last phase-4 task can treat the tables in `handoffs/phase-4.md` as
  the benchmark baseline.
- If a permanent tilt guard is wanted, add a test over the graded benchmark market legs asserting that no plus-money
  leg reaches A. None exists today.

## Commit

Record benchmark bands before and after

The v2 grade now crosses every band on the benchmark, so the phase handoff keeps
the before and after counts and flat ROI by letter. No tuning constant moved
because the worked numbers and the long-shot tilt read both pass.
