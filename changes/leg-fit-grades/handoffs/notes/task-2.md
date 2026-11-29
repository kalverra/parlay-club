# Task 2 notes

## Done

- Added a ticket price check to `internal/eval`: it compares each settled slip's `EstTicketDec` with every logged
  `wagers.odds` value and reports the median gap per largest same-game leg group.
- Carried logged wager odds through replay as `ReplayedSlip.WagerOdds`, using a new bulk `Store.WagersForSlips` query.
- Rendered the check in `cmd/eval` text, markdown, and JSON (`Report.TicketPrice`) and on Grading Results under a new
  "Ticket Price Check" section, hidden in market mode and when no wagers exist.
- Documented the check in `docs/concepts/analyzer.md` under offline evals.
- Added coverage for the accumulator, the same-game leg grouping, the CLI formatters, the bulk wager query, and the
  Grading Results section.

## Deviations

- The design said "the median gap by same-game leg count" without defining the count. The check uses the size of the
  largest same-game group on the slip, because that is the group the assumed hold prices; `1` is the cross-game control.
- Each logged wager is a sample, so a slip where several members logged different odds contributes more than once. The
  bucket still counts that slip once.
- Slips with any thin or ungraded leg are skipped, because `EstTicketDec` only covers graded legs and would understate a
  full-ticket price otherwise.

## Open issues

- `benchmark_dataset.json` carries no wager odds, so CI renders an empty check. Calibrating `SGPHoldPerLeg = 0.07`
  needs a DB-backed run against real logged wagers.
- The check compares against `wagers.odds` without `boost_pct`, which matches the base ticket price the estimate models.
- `attachWagerOdds` fails soft like the other replay enrichers: a wager query error leaves the check empty rather than
  failing the whole eval.

## Next-phase notes

- `Report.TicketPrice` is the only eval surface for this metric; `EvalTicketPriceView` and the template block can be
  reused if another view needs it.
- `ReplayedSlip.WagerOdds` is available to later phases for fit or reach audit work without another DB read.
- `sameGameLegCount` and `medianFloat64` live in `internal/eval/metrics.go` and are unit-tested there.

## Commit

Add an offline ticket price check

The assumed same-game hold had no feedback loop, so a bad `SGPHoldPerLeg` could quietly make every SGP read as
overpriced or free. Comparing the estimated ticket payout with the odds members actually logged shows the gap by
same-game leg count, so the constant can be retuned from evidence.
