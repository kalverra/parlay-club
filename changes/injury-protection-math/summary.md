---
slug: injury-protection-math
run: 20261128-163202-injury-protection-math
outcome: done
generated: 2026-11-28T16:53:02Z
---

# Run summary: injury-protection-math

## Outcome

- Status: done
- Branch: injury-protection-math
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 3
- Checkpoints: 8
- Duration: 17m16s
- Cost: $—
- Fresh input tokens: 1168331
- Cache read tokens: 10244796
- Cache write tokens: 0
- Output tokens: 157290

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 11570417 | $— |

## Phases

### Phase 1: Add pure parlay protection math and advice

Tasks:

- [x] Add `internal/parlay/protection.go` with `DefaultProtectionFeePct`, `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` (`ProtectionVerdict`, `ProtectionLeg`, `ProtectionAdvice`), plus table-driven tests in `internal/parlay/protection_test.go` covering 0% and 3% fees, boosts, `WON`/`LOST`/`PUSH`/`VOID` settlement, voided legs, and take/borderline/skip/none verdicts.
- [x] Docs: update `docs/reference/odds-math.md` with the protection fee, outlay, effective odds, `WagerPL`, and `EvaluateProtection` formulas and API table entries.

Phase totals: 2 checkpoints, 3m44s, $—, 1159130 input / 30816 output / 1015076 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/parlay/protection.go` with `DefaultProtectionFeePct`, `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` (`ProtectionVerdict`, `ProtectionLeg`, `ProtectionAdvice`), plus table-driven tests in `internal/parlay/protection_test.go` covering 0% and 3% fees, boosts, `WON`/`LOST`/`PUSH`/`VOID` settlement, voided legs, and take/borderline/skip/none verdicts.

- Added `internal/parlay/protection.go` with `DefaultProtectionFeePct`, `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` (`ProtectionVerdict`, `ProtectionLeg`, `ProtectionAdvice`).
- Added table-driven tests in `internal/parlay/protection_test.go` covering 0% and 3% fees, profit boosts, `WON`/`LOST`/`PUSH`/`VOID`/`PENDING`/`NEEDS_GRADING` settlement, voided/pushed legs, and `none`/`skip`/`borderline`/`take` verdicts.

### Task 2: Docs: update `docs/reference/odds-math.md` with the protection fee, outlay, effective odds, `WagerPL`, and `EvaluateProtection` formulas and API table entries.

- Documented the injury-protection formulas (`ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection`) in `docs/reference/odds-math.md`.
- Added the position exit-rate table, baseline vig return formula, and verdict thresholds (`none`, `skip`, `borderline`, `take`) matching `internal/parlay/protection.go`.
- Added `ProtectionFee`, `TotalOutlay`, `NetProfit`, `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` entries to the `internal/parlay` API table and updated the doc front-matter summary and tags.

### Phase 2: Persist protection fee on wagers and settle in Record Book

Tasks:

- [x] Add `internal/db/migrations/0024_wager_protection_fee.sql` (`protection_fee_pct REAL NOT NULL DEFAULT 0`), extend `db.Wager` queries and scans in `internal/db/wagers.go`, and add `ProtectionFeePct` + `ErrWagerProtectionFeeInvalid` validation in `internal/slips/wagers.go`, with DB and service tests.
- [x] Extend `record.Wager` and `record.accumulateWagers` (`internal/record/record.go`) to compute `DollarPL` via `parlay.WagerPL`, pass `ProtectionFeePct` from `internal/web/record.go`, and add Record Book unit and handler tests for `WON`, `LOST`, and `PUSH` slips with and without protection fees.
- [x] Docs: update `docs/reference/schema.md`, `docs/concepts/record-book.md`, and `docs/concepts/slips.md` (wagers and validation errors) for `protection_fee_pct` and non-refundable fee settlement.

Phase totals: 3 checkpoints, 5m36s, $—, 3818717 input / 53136 output / 3402958 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `internal/db/migrations/0024_wager_protection_fee.sql` (`protection_fee_pct REAL NOT NULL DEFAULT 0`), extend `db.Wager` queries and scans in `internal/db/wagers.go`, and add `ProtectionFeePct` + `ErrWagerProtectionFeeInvalid` validation in `internal/slips/wagers.go`, with DB and service tests.

The worker wrote no notes.

### Task 4: Extend `record.Wager` and `record.accumulateWagers` (`internal/record/record.go`) to compute `DollarPL` via `parlay.WagerPL`, pass `ProtectionFeePct` from `internal/web/record.go`, and add Record Book unit and handler tests for `WON`, `LOST`, and `PUSH` slips with and without protection fees.

- Added `ProtectionFeePct float64` to `record.Wager` and updated `record.accumulateWagers` in `internal/record/record.go` to compute `DollarPL` via `parlay.WagerPL`.
- Passed `wager.ProtectionFeePct` into `record.Wager` in `buildRecordBook` (`internal/web/record.go`).
- Added Record Book unit tests (`TestBuildDollarPLWithAndWithoutProtectionFee` in `internal/record/record_test.go`) and handler tests (`TestRecordBookDollarPLWithAndWithoutProtectionFee` in `internal/web/record_test.go`) covering `WON`, `LOST`, and `PUSH` slips with and without protection fees, verifying `UnitsPL` is unaffected.

### Task 5: Docs: update `docs/reference/schema.md`, `docs/concepts/record-book.md`, and `docs/concepts/slips.md` (wagers and validation errors) for `protection_fee_pct` and non-refundable fee settlement.

- Updated `docs/reference/schema.md` for migration `0024_wager_protection_fee.sql` (version 24, `wagers.protection_fee_pct REAL NOT NULL DEFAULT 0`, table summary, and DDL).
- Updated `docs/concepts/record-book.md` to document `parlay.WagerPL` and `parlay.NetProfit` non-refundable protection fee settlement in Personal Dollar P/L across `WON`, `LOST`, and `PUSH` slips.
- Updated `docs/concepts/slips.md` to add `ErrWagerProtectionFeeInvalid` to the validation error table and document `protection_fee_pct` validation (`[0, 100]`, default `0`) and non-refundable settlement under Wagers.
- Verified with `good-vibes docs lint` (0 errors, 0 warnings on the three updated docs).

### Phase 3: Wire locked-slip suggestion, payout calculator, and wager form

Tasks:

- [x] Add `ProtectionAdviceView` and leg-eligibility mapping in `internal/web`, surface the take/close-call/skip injury protection callout in `exportView` (`internal/web/export.go`) and `slip-export` (`web/templates/partials.html`) on locked slips with eligible player props, with export handler tests.
- [x] Wire the `Injury protection (+3%)` toggle (`protection` query param, `change` HTMX trigger, total cost, net profit, effective odds, and protection advice) into `payoutView`/`slip-payout`, and wire the `Injury protection (+3% fee)` checkbox (`protection_fee` form field, `Protected (+3%)` pill, total cost, and net profit) into `setWager`/`wagerView`/`slip-wager`, with web handler tests.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/export.md`, and `docs/reference/routes.md` to document the locked-slip protection suggestion, payout `protection` param, and wager `protection_fee` field.

Phase totals: 3 checkpoints, 7m18s, $—, 5393366 input / 65170 output / 4891077 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, task-8 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `ProtectionAdviceView` and leg-eligibility mapping in `internal/web`, surface the take/close-call/skip injury protection callout in `exportView` (`internal/web/export.go`) and `slip-export` (`web/templates/partials.html`) on locked slips with eligible player props, with export handler tests.

- Added `ProtectionAdviceView`, `protectionAdviceView`, `protectionLegs`, `isProtectionEligibleLeg`, and `inferLegPosition` in `internal/web/protection.go`.
- Wired `ProtectionAdviceView` into `ExportView` and `exportView` in `internal/web/export.go` using `parlay.EvaluateProtection(..., parlay.DefaultProtectionFeePct)`.
- Rendered the injury-protection callout banner above the sportsbook buttons in `slip-export` (`web/templates/partials.html`) when `Protection.Show` is true.
- Added `TestExportCardProtectionAdvice` in `internal/web/export_test.go` covering skip, borderline, take, game-line/under omission, and open-slip omission.

### Task 7: Wire the `Injury protection (+3%)` toggle (`protection` query param, `change` HTMX trigger, total cost, net profit, effective odds, and protection advice) into `payoutView`/`slip-payout`, and wire the `Injury protection (+3% fee)` checkbox (`protection_fee` form field, `Protected (+3%)` pill, total cost, and net profit) into `setWager`/`wagerView`/`slip-wager`, with web handler tests.

- Extended `PayoutView`, `payout`, `payoutView`, and `slip-payout` (`internal/web/slips.go`, `web/templates/partials.html`) with the `Injury protection (+3%)` checkbox (`protection` query param), `change` HTMX trigger, total cost, net profit, effective odds, and `ProtectionAdviceView` callout.
- Extended `WagerView`, `setWager`, `wagerView`, and `slip-wager` (`internal/web/slips.go`, `web/templates/partials.html`) with the `Injury protection (+3% fee)` checkbox (`protection_fee` form field), `Protected (+3%)` pill, total cost, and net profit, and added `slips.ErrWagerProtectionFeeInvalid` to `ruleErrors`.
- Added `TestSlipPayoutWithInjuryProtection` (`internal/web/slips_test.go`) and `TestMyWagerWithProtectionFee` plus invalid `protection_fee` validation cases (`internal/web/wagers_test.go`), and updated `TestSlipPageShowsTheSlip` for the new `#slip-payout` `hx-trigger`.

### Task 8: Docs: update `docs/concepts/slips.md`, `docs/concepts/export.md`, and `docs/reference/routes.md` to document the locked-slip protection suggestion, payout `protection` param, and wager `protection_fee` field.

- Updated `docs/concepts/slips.md` (`## Wagers`) to document the payout calculator's `Injury protection (+3%)` toggle (`?protection=`), total cost, effective odds, net profit, and protection advice callout, plus the `My wager` form's `protection_fee` field, `Protected (+3%)` pill, and total cost display.
- Updated `docs/concepts/export.md` (`## The card`) to document the locked-slip injury-protection callout (`parlay.EvaluateProtection` take/borderline/skip verdicts and eligible player-prop rules).
- Updated `docs/reference/routes.md` to document the export card's protection callout, `GET /slips/{id}/payout`'s optional `?protection=` query parameter, and `PUT /slips/{id}/wagers/me`'s optional `protection_fee` form field and 422 validation rule.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
