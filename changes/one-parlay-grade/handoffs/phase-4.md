# Phase 4: Phase 4: Price bands, slip monotonicity, and tuning

## Done

### Task 8: Add `PriceBands` (leg and slip, bucketed by the Price efficiency component's letter) and `SlipMonotonic` to the eval report and markdown; update the band and markdown tests in `internal/eval` and `cmd/eval`

- Added `Report.PriceBands` (`PriceBands{LegBands, SlipBands}`) and buckets every leg and slip by the
  `price_efficiency` component's letter via `analyzer.ScoreLetter`.
- Added `Report.SlipMonotonic`, a flat-ROI monotonicity flag over the slip bands, and print it in text and markdown.
- Text and markdown reports always print a Price Bands section with leg and slip tables.
- Added `TestEvaluatePriceBandsAndSlipMonotonic` and text/markdown coverage in `cmd/eval`.

### Task 9: Run the benchmark before and after, tune `ReachPointsPerHalving`, `ReachFreeProb`, `ReachFloor`, and the `D` clamp only if a worked-numbers target or the long-shot tilt check fails, and record the band counts and flat ROI by letter in the phase handoff

- Ran `cmd/eval --rubric v2` on `internal/eval/testdata/benchmark_dataset.json` at the base commit and in the change
  worktree. No constant changed; the worked-numbers math table passes in `internal/analyzer`, and the tilt read is
  clear.
- Recorded the before/after band tables below.

## Benchmark

Command, both runs:

```sh
go run ./cmd/eval --dataset internal/eval/testdata/benchmark_dataset.json --rubric v2 --format json
```

Before is base commit `b0526c7` in a detached worktree; after is this change worktree. Each row is
`total / decided / wins-losses / flat ROI`. The before report predates `PriceBands`, so it has no price-band table.

### Leg bands, before (v2 at `b0526c7`)

| Letter | Total | Decided | W-L | Flat ROI |
| ------ | ----- | ------- | --- | -------- |
| A | 0 | 0 | 0-0 | — |
| B | 0 | 0 | 0-0 | — |
| C | 32 | 32 | 14-18 | +0.99% |
| D | 0 | 0 | 0-0 | — |
| F | 0 | 0 | 0-0 | — |
| ungraded | 204 | 204 | 83-121 | −19.20% |

### Leg bands, after

| Letter | Total | Decided | W-L | Flat ROI |
| ------ | ----- | ------- | --- | -------- |
| A | 0 | 0 | 0-0 | — |
| B | 6 | 6 | 2-4 | +84.17% |
| C | 13 | 13 | 3-10 | −40.15% |
| D | 10 | 10 | 8-2 | +23.19% |
| F | 3 | 3 | 1-2 | −61.04% |
| ungraded | 204 | 204 | 83-121 | −19.20% |

### Slip bands

Identical before and after: A-F are empty and all 70 decided slips are ungraded (17-53, −5.87% flat ROI). The
benchmark's slips are thin, so v2 grades none of them.

### Price bands, after

| Letter | Leg total | Leg W-L | Leg flat ROI | Slip total | Slip W-L | Slip flat ROI |
| ------ | --------- | ------- | ------------ | ---------- | -------- | ------------- |
| A | 0 | 0-0 | — | 0 | 0-0 | — |
| B | 6 | 2-4 | +84.17% | 0 | 0-0 | — |
| C | 13 | 3-10 | −40.15% | 0 | 0-0 | — |
| D | 10 | 8-2 | +23.19% | 0 | 0-0 | — |
| F | 3 | 1-2 | −61.04% | 0 | 0-0 | — |
| ungraded | 204 | 83-121 | −19.20% | 70 | 17-53 | −5.87% |

Price bands equal letter bands on this dataset: no script or cap row moves a graded leg, and Reach only takes 1-2
points off three B legs without changing a letter.

### Flags

| Run | `leg_monotonic` | `leg_monotonic_win` | `leg_monotonic_lift` | `slip_monotonic` |
| --- | --------------- | ------------------- | -------------------- | ---------------- |
| before | true | true | true | n/a (field absent) |
| after | false | false | false | true |

### Reading

- **Worked-numbers target:** passes. `TestPriceEfficiencyMathTable` and the Reach tests pass unchanged.
- **Long-shot tilt:** passes. Of the 32 graded legs, 18 are plus-money and all sit in B or C (scores 65-74); 14 are
  negative-money and sit in C, D, or F (scores 42-62). No plus-money leg reaches A, so the `D` ceiling stays at 2.
- **No tuning:** `ReachPointsPerHalving = −3`, `ReachFreeProb = 0.25`, `ReachFloor = −15`, and
  `PayoutDoublingMin/Max = 0.125/2` stay at their defaults.

## Deviations

### Task 9

- The design names a long-shot tilt check but defines no automated assertion. I ran it as the benchmark read the Risks
  section describes: grade every market leg, bucket by sign and payout length, and check that no plus-money leg earns
  an A. The evidence is in "Reading" above.

## Open issues

### Task 9

- The benchmark fixture assigns every graded leg the same −11% juice, so the letter tracks payout length almost
  mechanically: the B band is all plus-money (n=6, +84% ROI), C is mixed, and D/F are chalk. That is a fixture
  artifact and the samples are tiny (6/13/10/3), so the non-monotonic leg bands are not a reason to tune.
- All 70 benchmark slips are ungraded because their legs are thin, so `SlipMonotonic` is true only vacuously and slip
  price bands carry no signal.

## Next-phase notes

### Task 9

- No analyzer constant or eval code changed. The last phase-4 task can use these tables as the benchmark baseline.
- If the project wants a permanent tilt guard, add a test over the graded benchmark market legs asserting no
  plus-money leg reaches A. No such test exists today.

## Files touched

- `changes/one-parlay-grade/handoffs/phase-4.md`
- `changes/one-parlay-grade/handoffs/notes/task-9.md`
