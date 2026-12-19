## Done

- Added `internal/eval/picks` with normalized `Pick`, `Modifier`, `GameSlate`, `SlateLeg`, `MappedLeg`, `ProxyMapper`, and `PayoutModel` types plus canonical market/side/format constants (`types.go`).
- Implemented `ParseCSV` (`csv.go`) supporting arbitrary column order, `#` comment and blank-line skipping, UTF-8 BOM stripping, `MORE`/`LESS` normalization, `YYYY-MM-DD` and RFC 3339 `posted_at`, conditional field rules, and error reporting with 1-based line numbers; extracted `parseFiniteFloat` and `parseAmericanOdds` helpers to stay under the `gocyclo` threshold.
- Added `Registry` / `DefaultRegistry` (`registry.go`) pre-populated with built-in payout models (`prizepicks`, `straight`, `start_of_week`, `parlay`).
- Implemented `PrizePicksPayout` (Power 2–6, Flex 3–6, void/push step-downs including `flex_3` -> `power_2` and `<2` active refund, exact `BreakEvenProb`), `StraightPayout`, and `ParlayPayout` (`payout.go`).
- Added `WilsonCI95` and `WilsonCI95Prob` (`stats.go`) and parallelized unit tests (`csv_test.go`, `payout_test.go`, `registry_test.go`, `stats_test.go`). Verified with `go test -race ./internal/eval/picks/...` and `good-vibes verify lint` (`0 issues.`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 should register the built-in `start_of_week` `ProxyMapper` in `DefaultRegistry()` (or construct it with the evaluator) and reuse `Pick`, `GameSlate`, `MappedLeg`, `Modifier.IsExcludedDFS()`, `WilsonCI95`, and the `PayoutModel` registry.
- `PrizePicksPayout.Settle` returns `ok=false` when any leg is `Pending` or `NeedsGrading`, and `StraightPayout.BreakEvenProb` / `ParlayPayout.BreakEvenProb` return `ok=false` so the evaluator computes sportsbook break-even from individual or combined odds via `parlay.ImpliedProb`.
