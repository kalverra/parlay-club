---
slug: external-picks-backtest
run: 20261219-174133-external-picks-backtest
outcome: done
generated: 2026-12-19T17:56:59Z
---

# Run summary: external-picks-backtest

## Outcome

- Status: done
- Branch: external-picks-backtest
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 14m31s
- Cost: $—
- Fresh input tokens: 958466
- Cache read tokens: 7732612
- Cache write tokens: 0
- Output tokens: 127734

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 7272946 | $— |
| gemini-4-neon-medium | 1545866 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 10m7s | 70% |
| Gate checks | 16s | 2% |
| Review | 3m2s | 21% |
| Other | 1m5s | 8% |

## Phases

### Phase 1: CSV parser, registries, and payout models

Tasks:

- [x] Create `internal/eval/picks` with the source- and format-agnostic CSV parser/validator (`ParseCSV`), normalized `Pick` types, `ProxyMapper` and `PayoutModel` registries, Wilson score CI helper, and built-in payout models (`prizepicks` Power 2–6 and Flex 3–6 with void/push step-downs, `straight`, `parlay`) plus unit tests.

Phase totals: 1 checkpoints, 2m31s, $—, 1094370 input / 26520 output / 999658 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Create `internal/eval/picks` with the source- and format-agnostic CSV parser/validator…

- Added `internal/eval/picks` with normalized `Pick`, `Modifier`, `GameSlate`, `SlateLeg`, `MappedLeg`, `ProxyMapper`, and `PayoutModel` types plus canonical market/side/format constants (`types.go`).
- Implemented `ParseCSV` (`csv.go`) supporting arbitrary column order, `#` comment and blank-line skipping, UTF-8 BOM stripping, `MORE`/`LESS` normalization, `YYYY-MM-DD` and RFC 3339 `posted_at`, conditional field rules, and error reporting with 1-based line numbers; extracted `parseFiniteFloat` and `parseAmericanOdds` helpers to stay under the `gocyclo` threshold.
- Added `Registry` / `DefaultRegistry` (`registry.go`) pre-populated with built-in payout models (`prizepicks`, `straight`, `start_of_week`, `parlay`).
- Implemented `PrizePicksPayout` (Power 2–6, Flex 3–6, void/push step-downs including `flex_3` -> `power_2` and `<2` active refund, exact `BreakEvenProb`), `StraightPayout`, and `ParlayPayout` (`payout.go`).
- Added `WilsonCI95` and `WilsonCI95Prob` (`stats.go`) and parallelized unit tests (`csv_test.go`, `payout_test.go`, `registry_test.go`, `stats_test.go`). Verified with `go test -race ./internal/eval/picks/...` and `good-vibes verify lint` (`0 issues.`).

### Phase 2: Dual grading, prop-proxy mapping, and CLV evaluation

Tasks:

- [x] Implement the built-in `start_of_week` position `ProxyMapper`, dual grader (archived ESPN box score primary + `nflverse_player_weeks` fallback), line and fair-probability CLV calculation, non-standard modifier exclusion, and grouped report aggregation (`Evaluate`) in `internal/eval/picks` with in-memory SQLite integration tests.

Phase totals: 1 checkpoints, 3m39s, $—, 2767623 input / 43012 output / 2411254 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Implement the built-in `start_of_week` position `ProxyMapper`, dual grader (archived…

- Added `StartOfWeekProxyMapper` in `internal/eval/picks/proxy.go` mapping `QB`, `RB`, `WR`, `TE`, and `K` line-less picks to primary (`IsAlt == false`) pre-kickoff `OVER` props with documented fallback markets, and registered it in `DefaultRegistry()`.
- Added report structures, `Options` filtering, 95% Wilson CI leg summaries, and slip summaries in `internal/eval/picks/report.go`.
- Implemented read-only `Evaluate` in `internal/eval/picks/evaluate.go` with archived roster/odds/box-score loading via `internal/replay` and `internal/grader`, `nflverse_player_weeks` fallback (with `nflverse_player_aliases` lookup), line and fair-probability CLV calculation, non-standard DFS modifier and slip exclusion, and `-110` unpriced fallback tracking.
- Added unit tests (`internal/eval/picks/proxy_test.go`) and SQLite integration tests (`internal/eval/picks/evaluate_test.go`) covering all five positions, archive-free nflverse fallback, CLV signs, modifier exclusion, filtering, and `db.OpenReadOnly` execution.

### Phase 3: CLI wiring and documentation

Tasks:

- [x] Add `--picks`, `--source`, `--picker`, and `--pick-format` flags plus text and JSON report rendering to `cmd/eval` with CLI tests, and document the CSV columns and usage in a reference doc under `docs/reference/` (updating the docs index).

Phase totals: 2 checkpoints, 7m54s, $—, 4702964 input / 54716 output / 4229075 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `--picks`, `--source`, `--picker`, and `--pick-format` flags plus text and JSON…

- Added `--picks`, `--source`, `--picker`, and `--pick-format` flags to `cmd/eval` in `cmd/eval/main.go`, validating that the filter flags require `--picks` while leaving the default market-wide eval path untouched.
- Added `cmd/eval/picks.go` to parse the CSV via `picks.ParseCSV`, run `picks.Evaluate` read-only, and render deterministic text tables (coverage, overall/grouped/market leg summaries with 95% Wilson CI and CLV, and slip payout summaries) or indented JSON.
- Added `cmd/eval/picks_test.go` covering text and JSON reports, deterministic output, archive plus `nflverse_player_weeks` fallback grading, `goblin` modifier/slip exclusion, filter flags, and flag/CSV validation errors.
- Added `docs/reference/external-picks.md` documenting CLI flags, the CSV schema, proxy mapping, payout tables, dual grading, CLV formulas, and report sections, and regenerated `docs/llms.txt` via `good-vibes docs index`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
