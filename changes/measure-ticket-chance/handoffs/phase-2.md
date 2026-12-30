# Phase 2: Phase 2: Estimate every pair

## Done

### Task 3: Add `clusteredError` with its hand-worked and copied-pairs tests.

- Added `internal/eval/clustered.go` with the additive `sums [6]float64` type and leave-one-game-out jackknife `clusteredError`, sorting game IDs for deterministic arithmetic and returning `ok=false` below the minimum or when any leave-one-out stat is undefined.
- Added `DefaultMinPairGames = 20` in `internal/eval/types.go`.
- Added `clusteredErrorWithMin` so fixtures can lower the minimum game count without changing the production signature.
- Added `internal/eval/clustered_internal_test.go` covering the hand-worked three-game case (SE 1/3), the minimum-games boundary, an undefined leave-one-out, and doubled pairs inside each game leaving the error unchanged.

### Task 4: Replace `PairCorrelationRow` and the Wilson interval with `PairEstimate`…

- Replaced `PairCorrelationRow` and the Wilson interval with `PairEstimate`, `ChanceRange`, and a single sorted `Estimates` list on `PairDiscoverySummary`; added `MinPairGames` to `Options` and `min_games`, `seen_archetypes`, and `estimates` to the JSON summary.
- Added leave-one-game-out lift errors, per-relationship empirical-Bayes shrinkage (`τ² = max(0, mean(L²) - mean(s²))`), raw and shrunk lifts, intervals around the shrunk lift, and pooled 5th-to-95th percentile predicted-chance ranges.
- Added `RedCandidates()` and `GreenCandidates()` methods that return estimates whose intervals clear zero, strongest shrunk lift first, so the candidate lists are no longer duplicated in JSON.
- Skipped props with still-blank teams before pairing while keeping them in leg calibration, and added games/unknown-team filtering plus `MinPairGames` coverage in tests.
- Moved the existing pair tests to the new estimates API and added fixtures for shrinkage, 30 pairs over 5 games, and unknown-team props; adjusted the CLI pair table only enough to compile against the removed `Direction`, `ZScore`, and `CoveredByLinter` fields.

### Task 5: Print games and shrunk lift in the CLI's pair section, and rewrite the pair bullet in…

- The CLI pair discovery heading now prints `min_games`, and each candidate row prints its game count (`Games`) and shrunk lift (`ShrunkLift%`) beside the raw lift and 95% interval.
- Added `TestWritePairDiscovery` covering the heading and new columns.
- Rewrote the pair correlation discovery bullet in `docs/concepts/analyzer.md` to describe per-relationship shrinkage, leave-one-game-out jackknife intervals, the 20-game floor, candidate views, chance ranges, and linter coverage.

## Deviations

### Task 4

- `EvaluatedArchetypes` now counts archetypes that produced an estimate, while the new `SeenArchetypes` counts every archetype observed. The design asked for both fields but did not spell out the split.
- Added `buildPairDiscovery`'s existing `(slate, minSamples int)` entry point as a thin wrapper over the new `Options`-based context function so existing internal callers keep working.
- Updated `cmd/eval/main_test.go` for the sparse one-game fixture, which now has seen archetypes but no estimates because default `MinPairGames` is 20.

## Open issues

### Task 4

- The CLI pair table still prints raw lift and the shrunk interval without a `Games` or `ShrunkLift%` column; Task 5 should finish that printout.

## Next-phase notes

### Task 3

- `clusteredError` treats `len(byGame)` as the game count, so callers should put only games that contributed observations in the map and add each cross-game observation to every game it touches.
- Use `clusteredErrorWithMin` in fixtures that need fewer than 20 games; production callers should use `clusteredError` with `DefaultMinPairGames`.
- The existing `z95` constant in `pairs.go` is ready for the `±z95 * se` intervals.

### Task 4

- `PairEstimate.ChanceA` and `ChanceB` are `ChanceRange{LowPct, HighPct}` in percentage points; the `show-leg-correlation` reader must scale a leg's probability by 100 when checking the range.
- `ClusteredErrorWithMin` is used with `Options.MinPairGames` so lowered fixture thresholds flow through the jackknife too.
- Estimates with undefined leave-one-out jackknife values are omitted rather than emitted with a broken interval.
- JSON is deterministic: archetypes are sorted before aggregation and output, and chance percentiles use linear interpolation.

### Task 5

- `docs/concepts/analyzer.md` is 333 body lines, leaving 7 lines before the 340-line budget; Phase 3's ticket calibration bullet will need matching trims.
- The pair table's `95% CI` column is around `ShrunkLift%`, matching the `LiftCILowPct` and `LiftCIHighPct` fields.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `internal/eval/clustered.go`
- `internal/eval/clustered_internal_test.go`
- `internal/eval/eval.go`
- `internal/eval/eval_test.go`
- `internal/eval/loader_internal_test.go`
- `internal/eval/pairs.go`
- `internal/eval/types.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: gv-fix 200ms, mod 0s, lint changed: cmd/eval/main.go, test 5.7s, betterleaks 0s; skipped: generate (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
