## Done

- Added `ProtectionFeePct float64` to `record.Wager` and updated `record.accumulateWagers` in `internal/record/record.go` to compute `DollarPL` via `parlay.WagerPL`.
- Passed `wager.ProtectionFeePct` into `record.Wager` in `buildRecordBook` (`internal/web/record.go`).
- Added Record Book unit tests (`TestBuildDollarPLWithAndWithoutProtectionFee` in `internal/record/record_test.go`) and handler tests (`TestRecordBookDollarPLWithAndWithoutProtectionFee` in `internal/web/record_test.go`) covering `WON`, `LOST`, and `PUSH` slips with and without protection fees, verifying `UnitsPL` is unaffected.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can wire `protection` / `protection_fee` through `exportView`, `payout`, `setWager`, and templates; any saved `ProtectionFeePct` on a wager will automatically flow into `GET /record` and `GET /record/members/{id}` Dollar P/L.
