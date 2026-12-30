# Task 4 note

## Done

- Replaced `PairCorrelationRow` and the Wilson interval with `PairEstimate`, `ChanceRange`, and a single sorted `Estimates` list on `PairDiscoverySummary`; added `MinPairGames` to `Options` and `min_games`, `seen_archetypes`, and `estimates` to the JSON summary.
- Added leave-one-game-out lift errors, per-relationship empirical-Bayes shrinkage (`τ² = max(0, mean(L²) - mean(s²))`), raw and shrunk lifts, intervals around the shrunk lift, and pooled 5th-to-95th percentile predicted-chance ranges.
- Added `RedCandidates()` and `GreenCandidates()` methods that return estimates whose intervals clear zero, strongest shrunk lift first, so the candidate lists are no longer duplicated in JSON.
- Skipped props with still-blank teams before pairing while keeping them in leg calibration, and added games/unknown-team filtering plus `MinPairGames` coverage in tests.
- Moved the existing pair tests to the new estimates API and added fixtures for shrinkage, 30 pairs over 5 games, and unknown-team props; adjusted the CLI pair table only enough to compile against the removed `Direction`, `ZScore`, and `CoveredByLinter` fields.

## Deviations

- `EvaluatedArchetypes` now counts archetypes that produced an estimate, while the new `SeenArchetypes` counts every archetype observed. The design asked for both fields but did not spell out the split.
- Added `buildPairDiscovery`'s existing `(slate, minSamples int)` entry point as a thin wrapper over the new `Options`-based context function so existing internal callers keep working.
- Updated `cmd/eval/main_test.go` for the sparse one-game fixture, which now has seen archetypes but no estimates because default `MinPairGames` is 20.

## Open issues

- The CLI pair table still prints raw lift and the shrunk interval without a `Games` or `ShrunkLift%` column; Task 5 should finish that printout.

## Next-phase notes

- `PairEstimate.ChanceA` and `ChanceB` are `ChanceRange{LowPct, HighPct}` in percentage points; the `show-leg-correlation` reader must scale a leg's probability by 100 when checking the range.
- `ClusteredErrorWithMin` is used with `Options.MinPairGames` so lowered fixture thresholds flow through the jackknife too.
- Estimates with undefined leave-one-out jackknife values are omitted rather than emitted with a broken interval.
- JSON is deterministic: archetypes are sorted before aggregation and output, and chance percentiles use linear interpolation.

## Commit

feat(eval): shrink pair lift estimates

Pair discovery now keeps a by-game interval and shrunk lift for every scored archetype instead of only candidates whose Wilson interval clears zero. Shrinkage and clustered errors stop the report from both hiding small real links and overstating noisy ones.
