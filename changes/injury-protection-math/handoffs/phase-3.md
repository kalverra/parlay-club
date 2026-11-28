# Phase 3: Phase 3: Wire locked-slip suggestion, payout calculator, and wager form

## Done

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

## Deviations

### Task 7

Added `ProtectionFee` and `ProtectionFeePct` fields to `PayoutView` and `WagerView` alongside `TotalCost` so templates can format both the dollar fee (`$0.30 fee`) and percentage pill (`Protected (+3%)`) cleanly.

## Open issues

None.

## Next-phase notes

### Task 6

Task 7 can reuse `ProtectionAdviceView`, `protectionAdviceView`, and `protectionLegs` from `internal/web/protection.go` directly in `payoutView`.

### Task 7

Task 8 can update `docs/concepts/slips.md` and `docs/reference/routes.md` to document the `protection` query parameter, `protection_fee` form field, and injury protection UI across `slip-export`, `slip-payout`, and `slip-wager`.

## Files touched

- `docs/concepts/export.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/export.go`
- `internal/web/export_test.go`
- `internal/web/protection.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/wagers_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, task-8
- Verify: verify passed: test 500ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
