## Done

- Added `--picks`, `--source`, `--picker`, and `--pick-format` flags to `cmd/eval` in `cmd/eval/main.go`, validating that the filter flags require `--picks` while leaving the default market-wide eval path untouched.
- Added `cmd/eval/picks.go` to parse the CSV via `picks.ParseCSV`, run `picks.Evaluate` read-only, and render deterministic text tables (coverage, overall/grouped/market leg summaries with 95% Wilson CI and CLV, and slip payout summaries) or indented JSON.
- Added `cmd/eval/picks_test.go` covering text and JSON reports, deterministic output, archive plus `nflverse_player_weeks` fallback grading, `goblin` modifier/slip exclusion, filter flags, and flag/CSV validation errors.
- Added `docs/reference/external-picks.md` documenting CLI flags, the CSV schema, proxy mapping, payout tables, dual grading, CLV formulas, and report sections, and regenerated `docs/llms.txt` via `good-vibes docs index`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None. All three phases of `external-picks-backtest` are implemented.
