## Done

- Added `ExpectedValue` and `ComputeEV(leg Leg, fair FairRef)` in `internal/analyzer/ev.go`, marking `Valid` only for `FairSourceSharp`, `FairSourceConsensus`, and `FairSourceTwoWay` with valid odds and probability (`0 < prob < 1`), and `Positive` strictly at `EVPct >= 0.5` (with `1e-9` float boundary slack).
- Wired `EV ExpectedValue` onto `analyzer.LegReport` and populated it in `GradeLeg` using the `FairRef` already resolved there, leaving `PriceTag`, `ValueGrade`, and `ParlayGrade` scoring untouched.
- Factored `hitChanceFromRef` out of `hitChanceFor` in `internal/analyzer/value.go` so `GradeLeg` calls `ResolveFairRef` once while `FairProbResolver.ForLegs` keeps the same behavior.
- Added table-driven unit tests for `ComputeEV` and `GradeLeg` EV wiring in `internal/analyzer/ev_test.go`.

## Deviations

Added a `1e-9` floating-point slack (`evBoundarySlack`) when comparing `evPct >= minPositiveEVPct` so exact mathematical boundaries like `0.50` at `+101` (`0.4999999999999982%` in IEEE 754) evaluate as `Positive: true`.

## Open issues

None.

## Next-phase notes

Consumers in `internal/research` and `internal/web` can read `report.EV` directly from `analyzer.GradeLeg` and should gate any `+EV` badge strictly on `report.EV.Positive`.
