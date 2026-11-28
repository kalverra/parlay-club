# Phase 2: Phase 2: Persist protection fee on wagers and settle in Record Book

## Done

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

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

Phase 3 can wire `protection` / `protection_fee` through `exportView`, `payout`, `setWager`, and templates; any saved `ProtectionFeePct` on a wager will automatically flow into `GET /record` and `GET /record/members/{id}` Dollar P/L.

### Task 5

Phase 3 can update `docs/concepts/slips.md` (export card, payout calculator, and wager form UI) and `docs/reference/routes.md` once the `protection` and `protection_fee` handler and template changes land.

## Files touched

- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `docs/reference/schema.md`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0024_wager_protection_fee.sql`
- `internal/db/wagers.go`
- `internal/db/wagers_test.go`
- `internal/record/record.go`
- `internal/record/record_test.go`
- `internal/slips/wagers.go`
- `internal/slips/wagers_test.go`
- `internal/web/record.go`
- `internal/web/record_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: test 700ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
