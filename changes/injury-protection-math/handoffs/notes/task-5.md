## Done

- Updated `docs/reference/schema.md` for migration `0024_wager_protection_fee.sql` (version 24, `wagers.protection_fee_pct REAL NOT NULL DEFAULT 0`, table summary, and DDL).
- Updated `docs/concepts/record-book.md` to document `parlay.WagerPL` and `parlay.NetProfit` non-refundable protection fee settlement in Personal Dollar P/L across `WON`, `LOST`, and `PUSH` slips.
- Updated `docs/concepts/slips.md` to add `ErrWagerProtectionFeeInvalid` to the validation error table and document `protection_fee_pct` validation (`[0, 100]`, default `0`) and non-refundable settlement under Wagers.
- Verified with `good-vibes docs lint` (0 errors, 0 warnings on the three updated docs).

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can update `docs/concepts/slips.md` (export card, payout calculator, and wager form UI) and `docs/reference/routes.md` once the `protection` and `protection_fee` handler and template changes land.

## Commit

Document wager protection fee schema and settlement

Keep the schema, Record Book, and slips documentation aligned with `0024_wager_protection_fee.sql`, `ErrWagerProtectionFeeInvalid`, and `parlay.WagerPL` non-refundable fee settlement before Phase 3 wires the UI.
