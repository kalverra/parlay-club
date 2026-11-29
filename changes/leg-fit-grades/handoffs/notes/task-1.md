# Task 1 notes

## Done

- Grouped graded legs by game, priced each group through `estGroupDec` (`SGPHoldPerLeg = 0.07`), and multiplied the
  group payouts into `SlipGrade.EstTicketDec`.
- Priced the slip `Price & Vig` pillar, `TicketHoldPct`, `VegasImpliedProb`, and `CorrTaxPct` off `EstTicketDec`
  instead of the raw product of leg decimals.
- Removed the `SGPCorrTaxMinMult` / `SGPCorrTaxPenalty` test and the `+4`/`+6` bonus, replacing them with one `+3`
  coherent-stack credit (`CorrMultiplier >= 1.05` or a stack warning, no conflict).
- Added regression coverage for the shootout stack, the same-team spread + ML combo, and the neutral two-leg SGP, plus
  unit tests for `estGroupDec`.
- Updated `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md`, and `docs/reference/odds-math.md`.

## Deviations

- The design did not say what happens to the Heavy SGP Tax pill once the penalty is gone. It now fires when the
  estimated same-game cut is at least `15%`, so a two-leg neutral SGP (13.5%) stays quiet while three-leg stacks and
  heavily correlated pairs flag.
- `CorrTaxPct` is now on both `SlipGrade` and `BuildDiagnostics`; web still reads the diagnostics value.
- Same-game combos can no longer reach an A grade, because the assumed hold pins a group's EV near the hold. Board and
  web highlight fixtures that expected A-grade SGPs were updated to expect the A-grade single legs only. Added the
  consequence to the design's Risks.

## Open issues

- `board.SelectHighlights` keeps only cross-game A combos until Phase 5's fit-based strip lands. The B-stack combo path
  is effectively dormant in production for now.
- The `TicketHoldPct`, `VegasImpliedProb`, and diagnostics `HoldPct` for a slip now use slightly different fair
  references (`jointProb` vs. the product of `MarketProb`), as they did before. Not changed here.
- The `0.07` hold is a starting value and has no eval check until the next task's ticket price comparison runs.

## Next-phase notes

- `slipJointEstimate` already carries per-game `slipGameGroup` entries with `legIdxs`, `fairJoint`, and `groupDec`.
  Phase 2 can reuse them for leave-one-out `CondProb` and `PayoutLift` without re-grouping.
- `estGroupDec` is unexported but unit-tested in `internal/analyzer/grade_v2_price_test.go` (`package analyzer`), so
  further pricing tests can use the same package.
- The single `+3` credit is `v2CoherentStackCredit`; use it for fit reasons so the factor and score agree.
- The `EstTicketDec` regression rows assert `< product` and `CorrTaxPct > 0`; keep those checks when fit and reach
  fields arrive.

## Commit

Price same-game slips the way books do

Grading treated the product of leg decimals as the ticket price, so correlated same-game stacks looked like free money
while the separate SGP penalty double-counted the gap. The engine now prices each game group off its copula joint with
an assumed hold, and one coherent-stack credit replaces the old correlation bonus.
