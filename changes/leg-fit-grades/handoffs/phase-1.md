# Phase 1: Phase 1: Price same-game tickets the way books do

## Done

### Task 1: Group graded legs by game, compute per-game joints and `estGroupDec` with `V2Config.SGPHoldPerLeg = 0.07`, add `SlipGrade.EstTicketDec`, and use it for the slip Price & Vig pillar, `TicketHoldPct`, `VegasImpliedProb`, and `CorrTaxPct`. Replace the SGP tax test and the `+4`/`+6` bonus with a single `+3` coherent-stack credit, and add the regression rows for the shootout stack and the spread + ML combo. Update `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md` (score caps and SGP pricing), and `docs/reference/odds-math.md` (estimated same-game payout).

- Grouped graded legs by game, priced each group through `estGroupDec` (`SGPHoldPerLeg = 0.07`), and multiplied the
  group payouts into `SlipGrade.EstTicketDec`.
- Priced the slip `Price & Vig` pillar, `TicketHoldPct`, `VegasImpliedProb`, and `CorrTaxPct` off `EstTicketDec`
  instead of the raw product of leg decimals.
- Removed the `SGPCorrTaxMinMult` / `SGPCorrTaxPenalty` test and the `+4`/`+6` bonus, replacing them with one `+3`
  coherent-stack credit (`CorrMultiplier >= 1.05` or a stack warning, no conflict).
- Added regression coverage for the shootout stack, the same-team spread + ML combo, and the neutral two-leg SGP, plus
  unit tests for `estGroupDec`.
- Updated `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md`, and `docs/reference/odds-math.md`.

### Task 2: Add the eval ticket price check that compares `EstTicketDec` with logged `wagers.odds` on settled slips, reported per same-game leg count in `cmd/eval` output and Grading Results, and document it in `docs/concepts/analyzer.md` under offline evals.

- Added a ticket price check to `internal/eval`: it compares each settled slip's `EstTicketDec` with every logged
  `wagers.odds` value and reports the median gap per largest same-game leg group.
- Carried logged wager odds through replay as `ReplayedSlip.WagerOdds`, using a new bulk `Store.WagersForSlips` query.
- Rendered the check in `cmd/eval` text, markdown, and JSON (`Report.TicketPrice`) and on Grading Results under a new
  "Ticket Price Check" section, hidden in market mode and when no wagers exist.
- Documented the check in `docs/concepts/analyzer.md` under offline evals.
- Added coverage for the accumulator, the same-game leg grouping, the CLI formatters, the bulk wager query, and the
  Grading Results section.

## Deviations

### Task 1

- The design did not say what happens to the Heavy SGP Tax pill once the penalty is gone. It now fires when the
  estimated same-game cut is at least `15%`, so a two-leg neutral SGP (13.5%) stays quiet while three-leg stacks and
  heavily correlated pairs flag.
- `CorrTaxPct` is now on both `SlipGrade` and `BuildDiagnostics`; web still reads the diagnostics value.
- Same-game combos can no longer reach an A grade, because the assumed hold pins a group's EV near the hold. Board and
  web highlight fixtures that expected A-grade SGPs were updated to expect the A-grade single legs only. Added the
  consequence to the design's Risks.

### Task 2

- The design said "the median gap by same-game leg count" without defining the count. The check uses the size of the
  largest same-game group on the slip, because that is the group the assumed hold prices; `1` is the cross-game control.
- Each logged wager is a sample, so a slip where several members logged different odds contributes more than once. The
  bucket still counts that slip once.
- Slips with any thin or ungraded leg are skipped, because `EstTicketDec` only covers graded legs and would understate a
  full-ticket price otherwise.

## Open issues

### Task 1

- `board.SelectHighlights` keeps only cross-game A combos until Phase 5's fit-based strip lands. The B-stack combo path
  is effectively dormant in production for now.
- The `TicketHoldPct`, `VegasImpliedProb`, and diagnostics `HoldPct` for a slip now use slightly different fair
  references (`jointProb` vs. the product of `MarketProb`), as they did before. Not changed here.
- The `0.07` hold is a starting value and has no eval check until the next task's ticket price comparison runs.

### Task 2

- `benchmark_dataset.json` carries no wager odds, so CI renders an empty check. Calibrating `SGPHoldPerLeg = 0.07`
  needs a DB-backed run against real logged wagers.
- The check compares against `wagers.odds` without `boost_pct`, which matches the base ticket price the estimate models.
- `attachWagerOdds` fails soft like the other replay enrichers: a wager query error leaves the check empty rather than
  failing the whole eval.

## Next-phase notes

### Task 1

- `slipJointEstimate` already carries per-game `slipGameGroup` entries with `legIdxs`, `fairJoint`, and `groupDec`.
  Phase 2 can reuse them for leave-one-out `CondProb` and `PayoutLift` without re-grouping.
- `estGroupDec` is unexported but unit-tested in `internal/analyzer/grade_v2_price_test.go` (`package analyzer`), so
  further pricing tests can use the same package.
- The single `+3` credit is `v2CoherentStackCredit`; use it for fit reasons so the factor and score agree.
- The `EstTicketDec` regression rows assert `< product` and `CorrTaxPct > 0`; keep those checks when fit and reach
  fields arrive.

### Task 2

- `Report.TicketPrice` is the only eval surface for this metric; `EvalTicketPriceView` and the template block can be
  reused if another view needs it.
- `ReplayedSlip.WagerOdds` is available to later phases for fit or reach audit work without another DB read.
- `sameGameLegCount` and `medianFloat64` live in `internal/eval/metrics.go` and are unit-tested there.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/diagnostics.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_price_test.go`
- `internal/analyzer/grade_v2_test.go`
- `internal/board/highlights_test.go`
- `internal/db/wagers.go`
- `internal/db/wagers_test.go`
- `internal/eval/metrics.go`
- `internal/eval/metrics_test.go`
- `internal/eval/replay.go`
- `internal/eval/types.go`
- `internal/web/eval_results.go`
- `internal/web/eval_results_test.go`
- `internal/web/pick_test.go`
- `internal/web/slips_test.go`
- `web/templates/analyzer_results.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate reused, lint 10.4s, test 12.1s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
