# Phase 4: Phase 4: Fix offline eval team backfill and marginal correlation lift

## Done

### Task 7: Backfill missing `Team` from `rosterLookupEntry` (scoped to the game's home/away teams)…

- Added normalized `team` to `rosterLookupEntry` in `internal/eval/loader.go` and populated it in `indexRosterPlayers`.
- Updated `buildCanonicalLegs` in `internal/eval/loader.go` to backfill empty `team` from the matched roster entry when `market != "TOTAL"`, `entry.team != ""`, and `entry.team` matches the game's home or away team, before building `canonicalKey`.
- Added an empty-team fallback in `lookupQuoteHold` (`internal/eval/loader.go`) so backfilled legs still resolve quote hold from quotes keyed with `Team: ""`.
- Added regression tests in `internal/eval/loader_internal_test.go` covering Parlay/Odds API prop deduplication, non-game team exclusion, `TOTAL` empty-team preservation, `lookupQuoteHold` fallback and precedence, and `same_team`/`opp` pair classification in `buildPairDiscovery`.

### Task 8: Switch `buildPairDiscovery` (`internal/eval/pairs.go`) and `buildLinterCorrelations`…

- Returned `swapped bool` from `pairArchetype` and tracked canonicalized `wonA`/`wonB` counts on `pairAccum` in `internal/eval/pairs.go`, switching `buildPairDiscovery` to use empirical independence `HitA * HitB` as the baseline (falling back to `expectedSum / n` when `indep <= 0 || indep >= 1`).
- Updated `buildLinterCorrelations` in `internal/eval/eval.go` to include `LintYellow` findings alongside `LintRed` and `LintGreen`, align `wonA`/`wonB` via `pairArchetype`, and compute expected joint rate and lift against `HitA * HitB` with the same `0`/`1` fallback.
- Updated `TestEvaluateSlatePairDiscovery` in `internal/eval/eval_test.go` and `TestBuildCanonicalLegsPairClassificationSameTeamAndOpp` in `internal/eval/loader_internal_test.go` so their fixtures reflect true independence and balanced marginals under the marginal baseline.
- Added `TestPairDiscoveryMarginalBaselineFiltersSkewAndKeepsTrueCorrelation` and `TestEvaluateSlateLinterCorrelationsYellowAndMarginalBaseline` in `internal/eval/eval_test.go`.

## Deviations

### Task 7

Placed the regression tests in `internal/eval/loader_internal_test.go` (`package eval`) instead of `internal/eval/eval_test.go` (`package eval_test`), following the repository's `*_internal_test.go` convention so unexported `buildCanonicalLegs` and `lookupQuoteHold` can be tested directly.

### Task 8

Updated the Task 7 fixture `TestBuildCanonicalLegsPairClassificationSameTeamAndOpp` from 24 games (18/24 joint hits) to 32 games (24/32 joint hits) because with 24 games the Wilson 95% lower bound (`0.551`) sits just below `0.75 * 0.75 = 0.5625`.

## Open issues

None.

## Next-phase notes

### Task 7

Task 8 can now switch `buildPairDiscovery` (`internal/eval/pairs.go`) and `buildLinterCorrelations` (`internal/eval/eval.go`, including `LintYellow`) to empirical marginal baselines `HitA * HitB` with fallback to `expectedSum / n` when `indep` is `0` or `1`.

### Task 8

All Phase 4 tasks are complete. Run full verification (`go test -race ./...`, `golangci-lint run ./...`, and `good-vibes docs lint`) and review `cmd/eval` output on a prod snapshot when closing the change.

## Files touched

- `internal/eval/eval.go`
- `internal/eval/eval_test.go`
- `internal/eval/loader.go`
- `internal/eval/loader_internal_test.go`
- `internal/eval/pairs.go`

## Run log

- Mode: 
- Checkpoints: task-7, task-8
- Verify: verify passed: generate 400ms, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 2
