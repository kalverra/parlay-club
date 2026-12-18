## Done

- Returned `swapped bool` from `pairArchetype` and tracked canonicalized `wonA`/`wonB` counts on `pairAccum` in `internal/eval/pairs.go`, switching `buildPairDiscovery` to use empirical independence `HitA * HitB` as the baseline (falling back to `expectedSum / n` when `indep <= 0 || indep >= 1`).
- Updated `buildLinterCorrelations` in `internal/eval/eval.go` to include `LintYellow` findings alongside `LintRed` and `LintGreen`, align `wonA`/`wonB` via `pairArchetype`, and compute expected joint rate and lift against `HitA * HitB` with the same `0`/`1` fallback.
- Updated `TestEvaluateSlatePairDiscovery` in `internal/eval/eval_test.go` and `TestBuildCanonicalLegsPairClassificationSameTeamAndOpp` in `internal/eval/loader_internal_test.go` so their fixtures reflect true independence and balanced marginals under the marginal baseline.
- Added `TestPairDiscoveryMarginalBaselineFiltersSkewAndKeepsTrueCorrelation` and `TestEvaluateSlateLinterCorrelationsYellowAndMarginalBaseline` in `internal/eval/eval_test.go`.

## Deviations

Updated the Task 7 fixture `TestBuildCanonicalLegsPairClassificationSameTeamAndOpp` from 24 games (18/24 joint hits) to 32 games (24/32 joint hits) because with 24 games the Wilson 95% lower bound (`0.551`) sits just below `0.75 * 0.75 = 0.5625`.

## Open issues

None.

## Next-phase notes

All Phase 4 tasks are complete. Run full verification (`go test -race ./...`, `golangci-lint run ./...`, and `good-vibes docs lint`) and review `cmd/eval` output on a prod snapshot when closing the change.
