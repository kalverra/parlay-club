---
slug: grading-calibration-evals
run: 20261208-223855-grading-calibration-evals
outcome: done
generated: 2026-12-08T23:04:02Z
---

# Run summary: grading-calibration-evals

## Outcome

- Status: done
- Branch: grading-calibration-evals
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 8
- Duration: 24m18s
- Cost: $—
- Fresh input tokens: 1328464
- Cache read tokens: 16571473
- Cache write tokens: 0
- Output tokens: 206571

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 13278432 | $— |
| gemini-4-neon-medium | 4828076 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 19m35s | 81% |
| Gate checks | 6s | 0% |
| Review | 3m4s | 13% |
| Other | 1m33s | 6% |

## Phases

### Phase 1: Replay summaries and pure Record Book transparency rollups

Tasks:

- [x] Extend `replay.RecordGrades` in `internal/replay/record.go` to retain per-slip `SlipReviewSummary` (Parlay letter, score, ticket hold, Red/Green finding codes) and per-leg `LegReviewSummary` (Price tag, Hit chance prob/band, NoVig flag) from `analyzer.ReviewSlip`, keeping existing `Slips` and `Legs` maps unchanged, with unit tests in `internal/replay/record_test.go`.
- [x] Add pure `TransparencySummary` aggregation in `internal/record/` rolling up settled slips and legs by Parlay grade, Price tag, Hit-chance band, and Red/Green linter findings (counts, Units P/L, average hold, expected vs. actual hit %, Process vs. Outcome counts, and `LowSample` flag), with unit tests in `internal/record/record_test.go`.

Phase totals: 2 checkpoints, 3m59s, $—, 2198100 input / 35902 output / 2005429 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Extend `replay.RecordGrades` in `internal/replay/record.go` to retain per-slip…

- Exported `TicketHoldPct` in `internal/analyzer/parlay.go` by extracting `ticketHoldStats` from `vigStackRow`, exposing the exact vig-stack ticket hold fraction without duplicating or altering scoring math.
- Added `SlipReviewSummary` and `LegReviewSummary` structs and `SlipSummaries` / `LegSummaries` maps to `replay.RecordGrades` in `internal/replay/record.go`, keeping `Slips` and `Legs` unchanged.
- Updated `replay.BuildRecordGrades` to populate `SlipSummaries` (Parlay letter, score, ticket hold, Red/Green lint codes) and `LegSummaries` (price tag, hit-chance probability/band, `NoVig` flag) from `analyzer.ReviewSlip`.
- Added unit tests in `internal/replay/record_test.go` covering `SlipSummaries`, `LegSummaries`, `NoVig` vs. implied hit chance, Red/Green finding codes, and ungraded slip/leg handling.

### Task 2: Add pure `TransparencySummary` aggregation in `internal/record/` rolling up settled…

- Added `TransparencySummary` and `BuildTransparency` in `internal/record/transparency.go` rolling up settled slips and legs from `replay.RecordGrades`.
- Aggregated Parlay grades (`A`–`F`) with slip counts, W-L-P record, Units P/L (active leg odds), average ticket hold %, and Process vs. Outcome quadrant counts (`Clean Hit`, `Tough Beat`, `Total Bailout`, `Book Donation`).
- Aggregated Price tags (`Good Price`, `Fair Price`, `Rip Off`) with decided leg count, hit %, flat-unit Units P/L, ROI %, and average leg odds.
- Aggregated Hit-chance calibration across the 4 `HitChance.Band` buckets (`65%+`, `45–65%`, `25–45%`, `<25%`) with expected vs. actual hit %, plus Red/Clean/Green construction linter buckets and the `LowSample` guard (`< 10` graded slips or `< 20` decided legs).
- Added unit tests in `internal/record/record_test.go` covering empty/ungraded filtering, all four rollup tables, hold averaging, Process vs. Outcome counts, and `LowSample` boundaries.

### Phase 2: Record Book "How the grades held up" UI

Tasks:

- [x] Wire `TransparencySummary` into `internal/web/record.go` and render the phone-first **"How the grades held up"** section in `web/templates/record.html` (grade-by-grade payout/hold/Process vs. Outcome summary, Hit-chance calibration buckets, linter conflict summary, and low-sample variance note), hiding gracefully when replay grades are absent, with handler tests in `internal/web/record_test.go`. Update `docs/concepts/record-book.md` to describe the transparency section.

Phase totals: 1 checkpoints, 3m7s, $—, 2920107 input / 25371 output / 2760324 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Wire `TransparencySummary` into `internal/web/record.go` and render the phone-first…

The worker wrote no notes.

### Phase 3: Offline market-wide calibration and linter eval CLI

Tasks:

- [x] Build `internal/eval` to load leak-free pre-kickoff market slates from `api_responses`/`api_bodies` (reusing shared archive decoders from `internal/replay`), settle canonical market lines via `internal/grader.GradeLeg` against final scores and archived ESPN boxscores, and compute Hit-chance calibration (overall and by market family), Price tag payout efficiency, Red/Green linter correlation vs. independent odds, and `DataCoverage`, with deterministic unit tests.
- [x] Add the offline `cmd/eval` CLI (`--db`, `--season`, `--from-week`, `--to-week`, `--format text|json`) with smoke tests, and document its usage and metrics in `docs/concepts/analyzer.md`.

Phase totals: 2 checkpoints, 4m53s, $—, 3600191 input / 48648 output / 3354203 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Build `internal/eval` to load leak-free pre-kickoff market slates from…

The worker wrote no notes.

### Task 5: Add the offline `cmd/eval` CLI (`--db`, `--season`, `--from-week`, `--to-week`…

- Added `cmd/eval/main.go` with `--db`, `--season`, `--from-week`, `--to-week`, and `--format text|json` flags, opening SQLite read-only via `db.OpenReadOnly` and rendering `DataCoverage`, Hit-chance calibration (overall, bands, deciles, and market families), Price tag payout efficiency, and Red/Green linter correlation tables.
- Added smoke and flag-validation tests in `cmd/eval/main_test.go` covering text and JSON reports, season/week filtering, and invalid flag/database errors.
- Documented `cmd/eval` usage and metrics in `docs/concepts/analyzer.md` and verified `good-vibes docs lint`, `good-vibes verify lint`, and `good-vibes verify test` pass.

### Phase 4: Market-pair correlation discovery and construction-policy backtesting

Tasks:

- [x] Add structural same-game market-pair correlation discovery to `internal/eval` (grouping pairs by market, side, favorite/underdog role, and same-team vs. opponent relationship, computing joint hit rate vs. `P(A)*P(B)` with `--min-samples` and 95% confidence filtering, and flagging uncovered Red/Green linter candidates) and expose it in `cmd/eval` text and JSON output, with deterministic unit tests.
- [x] Add deterministic weekly construction-policy backtesting to `internal/eval` and `cmd/eval` (simulating and settling 2-leg Safe, 3-leg Balanced, 3-leg Longshot, Red-conflict, Green-stack, low-hold vs. high-hold, and chalk-bloat policies over archived closing odds and reporting hit %, payout, hold %, and Units P/L), with unit tests and updated CLI docs in `docs/concepts/analyzer.md`.

Phase totals: 3 checkpoints, 11m57s, $—, 9053205 input / 93950 output / 8357798 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
