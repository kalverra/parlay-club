## Done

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

None.
