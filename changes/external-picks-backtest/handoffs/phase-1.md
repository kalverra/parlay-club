# Phase 1: Phase 1: CSV parser, registries, and payout models

## Done

### Task 1: Create `internal/eval/picks` with the source- and format-agnostic CSV parser/validator…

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

### Task 1

- Phase 2 should register the built-in `start_of_week` `ProxyMapper` in `DefaultRegistry()` (or construct it with the evaluator) and reuse `Pick`, `GameSlate`, `MappedLeg`, `Modifier.IsExcludedDFS()`, `WilsonCI95`, and the `PayoutModel` registry.
- `PrizePicksPayout.Settle` returns `ok=false` when any leg is `Pending` or `NeedsGrading`, and `StraightPayout.BreakEvenProb` / `ParlayPayout.BreakEvenProb` return `ok=false` so the evaluator computes sportsbook break-even from individual or combined odds via `parlay.ImpliedProb`.

## Files touched

- `internal/eval/picks/csv.go`
- `internal/eval/picks/csv_test.go`
- `internal/eval/picks/payout.go`
- `internal/eval/picks/payout_test.go`
- `internal/eval/picks/registry.go`
- `internal/eval/picks/registry_test.go`
- `internal/eval/picks/stats.go`
- `internal/eval/picks/stats_test.go`
- `internal/eval/picks/types.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 1.4s, mod 0s, lint reused, test 4.3s, betterleaks 300ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
