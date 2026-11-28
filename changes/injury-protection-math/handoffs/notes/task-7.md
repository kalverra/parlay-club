## Done

- Extended `PayoutView`, `payout`, `payoutView`, and `slip-payout` (`internal/web/slips.go`, `web/templates/partials.html`) with the `Injury protection (+3%)` checkbox (`protection` query param), `change` HTMX trigger, total cost, net profit, effective odds, and `ProtectionAdviceView` callout.
- Extended `WagerView`, `setWager`, `wagerView`, and `slip-wager` (`internal/web/slips.go`, `web/templates/partials.html`) with the `Injury protection (+3% fee)` checkbox (`protection_fee` form field), `Protected (+3%)` pill, total cost, and net profit, and added `slips.ErrWagerProtectionFeeInvalid` to `ruleErrors`.
- Added `TestSlipPayoutWithInjuryProtection` (`internal/web/slips_test.go`) and `TestMyWagerWithProtectionFee` plus invalid `protection_fee` validation cases (`internal/web/wagers_test.go`), and updated `TestSlipPageShowsTheSlip` for the new `#slip-payout` `hx-trigger`.

## Deviations

Added `ProtectionFee` and `ProtectionFeePct` fields to `PayoutView` and `WagerView` alongside `TotalCost` so templates can format both the dollar fee (`$0.30 fee`) and percentage pill (`Protected (+3%)`) cleanly.

## Open issues

None.

## Next-phase notes

Task 8 can update `docs/concepts/slips.md` and `docs/reference/routes.md` to document the `protection` query parameter, `protection_fee` form field, and injury protection UI across `slip-export`, `slip-payout`, and `slip-wager`.

## Commit

Wire injury protection into payout and wager views

Members need to preview how the non-refundable 3% injury protection fee changes their total outlay, effective odds, and net profit before locking a bet, and record that fee on personal wagers so Record Book Dollar P/L settles accurately.
