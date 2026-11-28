## Done

- Updated `docs/concepts/slips.md` (`## Wagers`) to document the payout calculator's `Injury protection (+3%)` toggle (`?protection=`), total cost, effective odds, net profit, and protection advice callout, plus the `My wager` form's `protection_fee` field, `Protected (+3%)` pill, and total cost display.
- Updated `docs/concepts/export.md` (`## The card`) to document the locked-slip injury-protection callout (`parlay.EvaluateProtection` take/borderline/skip verdicts and eligible player-prop rules).
- Updated `docs/reference/routes.md` to document the export card's protection callout, `GET /slips/{id}/payout`'s optional `?protection=` query parameter, and `PUT /slips/{id}/wagers/me`'s optional `protection_fee` form field and 422 validation rule.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Document injury protection in slip, export, and route docs

Record the locked-slip protection callout, payout protection query parameter, and personal wager protection fee field so the living docs match the implemented UI and handlers.
