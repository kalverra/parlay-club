## Done

- Added `PairCorrelationRow`, `PairDiscoverySummary`, and `Options` (`MinPairSamples`, default `30`) to `internal/eval/types.go` and `Report.PairDiscovery`.
- Implemented structural same-game market-pair correlation discovery in `internal/eval/pairs.go` and wired it into `EvaluateSlate` / `EvaluateSlateWithOptions` in `internal/eval/eval.go`, grouping canonical primary-line pairs by market, side, favorite/underdog role, and `same_team` / `opp` / `game` relationship.
- Computed empirical joint hit rate vs. `P(A)*P(B)`, Wilson 95% confidence intervals, and null z-scores, filtering to archetypes meeting `--min-samples` whose 95% CI excludes zero and flagging uncovered Red/Green `analyzer.Lint` candidates.
- Exposed `--min-samples` and `PAIR CORRELATION DISCOVERY` text and JSON output in `cmd/eval/main.go`.
- Added deterministic unit tests in `internal/eval/eval_test.go` and `cmd/eval/main_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 7 can add weekly construction-policy backtesting to `internal/eval` (`Options` and `Report`) and expose it in `cmd/eval` and `docs/concepts/analyzer.md`.

## Commit

feat(eval): add same-game pair correlation discovery

Surface statistically significant same-game market-pair conflicts and stacks over archived pre-kickoff slates using structural archetypes, minimum-sample gating, and 95% confidence filtering so candidate Red and Green linter rules can be reviewed without team or player data-mining.
