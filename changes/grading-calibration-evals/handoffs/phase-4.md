# Phase 4: Phase 4: Market-pair correlation discovery and construction-policy backtesting

## Done

### Task 6: Add structural same-game market-pair correlation discovery to `internal/eval` (grouping…

- Added `PairCorrelationRow`, `PairDiscoverySummary`, and `Options` (`MinPairSamples`, default `30`) to `internal/eval/types.go` and `Report.PairDiscovery`.
- Implemented structural same-game market-pair correlation discovery in `internal/eval/pairs.go` and wired it into `EvaluateSlate` / `EvaluateSlateWithOptions` in `internal/eval/eval.go`, grouping canonical primary-line pairs by market, side, favorite/underdog role, and `same_team` / `opp` / `game` relationship.
- Computed empirical joint hit rate vs. `P(A)*P(B)`, Wilson 95% confidence intervals, and null z-scores, filtering to archetypes meeting `--min-samples` whose 95% CI excludes zero and flagging uncovered Red/Green `analyzer.Lint` candidates.
- Exposed `--min-samples` and `PAIR CORRELATION DISCOVERY` text and JSON output in `cmd/eval/main.go`.
- Added deterministic unit tests in `internal/eval/eval_test.go` and `cmd/eval/main_test.go`.

### Task 7: Add deterministic weekly construction-policy backtesting to `internal/eval` and…

- Added `PolicyBacktestRow` and `Report.PolicyBacktests` in `internal/eval/types.go` and wired `buildPolicyBacktests` into `EvaluateSlateWithOptions` in `internal/eval/eval.go`.
- Implemented deterministic weekly parlay assembly and settlement in `internal/eval/policies.go` across 9 policies (`2leg_safe`, `3leg_balanced`, `3leg_longshot`, `cross_game_2leg`, `green_stack`, `red_conflict`, `low_hold_game_lines`, `high_hold_props`, `chalk_bloat`), reporting slip counts, hit %, average decimal payout, average ticket hold %, Units P/L, and ROI %.
- Exposed `POLICY BACKTESTING (WEEKLY CLOSING ODDS)` in `cmd/eval/main.go` text and JSON output.
- Added deterministic unit and CLI tests in `internal/eval/eval_test.go` (`TestPolicyBacktesting`) and `cmd/eval/main_test.go`.
- Documented `--min-samples`, pair correlation discovery, and weekly policy backtesting in `docs/concepts/analyzer.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 6

Task 7 can add weekly construction-policy backtesting to `internal/eval` (`Options` and `Report`) and expose it in `cmd/eval` and `docs/concepts/analyzer.md`.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `internal/eval/eval.go`
- `internal/eval/eval_test.go`
- `internal/eval/pairs.go`
- `internal/eval/policies.go`
- `internal/eval/types.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, generate 400ms, lint reused, changed: internal/eval/eval_test.go, internal/eval/policies.go, test 600ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
