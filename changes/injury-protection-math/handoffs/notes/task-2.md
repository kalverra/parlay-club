# Task 2

## Done

- Documented the injury-protection formulas (`ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection`) in `docs/reference/odds-math.md`.
- Added the position exit-rate table, baseline vig return formula, and verdict thresholds (`none`, `skip`, `borderline`, `take`) matching `internal/parlay/protection.go`.
- Added `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` entries to the `internal/parlay` API table and updated the doc front-matter summary and tags.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can reference `docs/reference/odds-math.md` for `WagerPL` settlement rules and `TotalOutlay` / `NetProfit` definitions when wiring `protection_fee_pct` into `internal/db`, `internal/slips`, and `internal/record`.

## Commit

Document injury protection math in odds reference

Record the protection fee, outlay, effective odds, wager P/L, and protection advice formulas alongside their API entries so future phases and reviewers have a single reference.
