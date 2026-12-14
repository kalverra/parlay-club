# Phase 1: Phase 1: Extend acquire wait, log active holder, and fast-poll drain

## Done

### Task 1: Update `internal/lease/lease.go` to set `DefaultAcquireWait = 50 * time.Second`, add…

- Raised `DefaultAcquireWait` to `50s` and added `DefaultDrainPollInterval` (`3s`) in `internal/lease/lease.go`.
- Updated `Manager.Acquire` to track the last observed active holder, invoke `Manager.OnWait` once per holder change, and wrap `ErrLeaseHeld` with `holder` and `expires_at` on timeout.
- Decoupled drain polling in `Watcher.Run` onto a dedicated `drainPollInterval` ticker with `Watcher.SetDrainPollInterval` for fast tests.
- Added unit tests in `internal/lease/lease_test.go` for holder-annotated `ErrLeaseHeld`, `OnWait` deduplication across renewals and holder changes, and fast drain detection independent of `renewInterval`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `Manager.OnWait` has signature `func(Record)` and fires once per distinct active holder observed during `Acquire`.

## Files touched

- `internal/lease/lease.go`
- `internal/lease/lease_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 900ms, format reused, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
