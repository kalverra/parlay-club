## Done

- Raised `DefaultAcquireWait` to `50s` and added `DefaultDrainPollInterval` (`3s`) in `internal/lease/lease.go`.
- Updated `Manager.Acquire` to track the last observed active holder, invoke `Manager.OnWait` once per holder change, and wrap `ErrLeaseHeld` with `holder` and `expires_at` on timeout.
- Decoupled drain polling in `Watcher.Run` onto a dedicated `drainPollInterval` ticker with `Watcher.SetDrainPollInterval` for fast tests.
- Added unit tests in `internal/lease/lease_test.go` for holder-annotated `ErrLeaseHeld`, `OnWait` deduplication across renewals and holder changes, and fast drain detection independent of `renewInterval`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `Manager.OnWait` has signature `func(Record)` and fires once per distinct active holder observed during `Acquire`.
