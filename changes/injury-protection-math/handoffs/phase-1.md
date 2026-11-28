# Phase 1: Phase 1: Add pure parlay protection math and advice

## Done

### Task 1: Add `internal/parlay/protection.go` with `DefaultProtectionFeePct`, `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` (`ProtectionVerdict`, `ProtectionLeg`, `ProtectionAdvice`), plus table-driven tests in `internal/parlay/protection_test.go` covering 0% and 3% fees, boosts, `WON`/`LOST`/`PUSH`/`VOID` settlement, voided legs, and take/borderline/skip/none verdicts.

- Added `internal/parlay/protection.go` with `DefaultProtectionFeePct`, `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` (`ProtectionVerdict`, `ProtectionLeg`, `ProtectionAdvice`).
- Added table-driven tests in `internal/parlay/protection_test.go` covering 0% and 3% fees, profit boosts, `WON`/`LOST`/`PUSH`/`VOID`/`PENDING`/`NEEDS_GRADING` settlement, voided/pushed legs, and `none`/`skip`/`borderline`/`take` verdicts.

### Task 2: Docs: update `docs/reference/odds-math.md` with the protection fee, outlay, effective odds, `WagerPL`, and `EvaluateProtection` formulas and API table entries.

- Documented the injury-protection formulas (`ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection`) in `docs/reference/odds-math.md`.
- Added the position exit-rate table, baseline vig return formula, and verdict thresholds (`none`, `skip`, `borderline`, `take`) matching `internal/parlay/protection.go`.
- Added `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` entries to the `internal/parlay` API table and updated the doc front-matter summary and tags.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `EvaluateProtection` expects callers to map market types and sides into `ProtectionLeg.Eligible` (and optional `Position` / `Result`), and returns `ProtectionNone` with empty `Headline` and `Summary` when `EligibleCount == 0`.
- `WagerPL` returns `0` (positive zero) for ungraded results or 0% fee pushes/voids, and `-ProtectionFee` when a protected ticket pushes or voids.

### Task 2

- Phase 2 can reference `docs/reference/odds-math.md` for `WagerPL` settlement rules and `TotalOutlay` / `NetProfit` definitions when wiring `protection_fee_pct` into `internal/db`, `internal/slips`, and `internal/record`.

## Files touched

- `docs/reference/odds-math.md`
- `internal/parlay/protection.go`
- `internal/parlay/protection_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: test 400ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
