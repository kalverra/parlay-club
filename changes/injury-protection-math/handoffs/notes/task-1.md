## Done

- Added `internal/parlay/protection.go` with `DefaultProtectionFeePct`, `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` (`ProtectionVerdict`, `ProtectionLeg`, `ProtectionAdvice`).
- Added table-driven tests in `internal/parlay/protection_test.go` covering 0% and 3% fees, profit boosts, `WON`/`LOST`/`PUSH`/`VOID`/`PENDING`/`NEEDS_GRADING` settlement, voided/pushed legs, and `none`/`skip`/`borderline`/`take` verdicts.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `EvaluateProtection` expects callers to map market types and sides into `ProtectionLeg.Eligible` (and optional `Position` / `Result`), and returns `ProtectionNone` with empty `Headline` and `Summary` when `EligibleCount == 0`.
- `WagerPL` returns `0` (positive zero) for ungraded results or 0% fee pushes/voids, and `-ProtectionFee` when a protected ticket pushes or voids.
