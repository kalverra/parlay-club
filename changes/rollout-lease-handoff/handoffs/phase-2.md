# Phase 2: Phase 2: Revision-aware holder IDs, non-prod lease guard, and docs

## Done

### Task 2: Update `cmd/server/main.go` so `newHolderID()` prefers `K_REVISION` over…

- Updated `newHolderID()` in `cmd/server/main.go` to prefer `K_REVISION` over `os.Hostname()`, falling back to `"unknown"` if both are empty.
- Added `newLeaseWaitLogger(w io.Writer)` and wired `mgr.OnWait` in `runLeaseAcquire()` to log the active holder and expiry to stderr when waiting on a held lease.
- Added an `APP_ENV != "prod"` guard in `newLeaseManager()` that rejects `gs://` replicas unless `ALLOW_GCS_LEASE=1` is set.
- Added unit tests in `cmd/server/main_test.go` (`TestNewHolderID`, `TestNewLeaseManagerEnvGuard`, and `TestNewLeaseWaitLogger`).

### Task 3: Update `docs/concepts/persistence.md` and `docs/runbooks/deploy.md` to reflect the…

- Updated `docs/concepts/persistence.md` to document the 50-second `DefaultAcquireWait`, holder/expiry wait logging and `ErrLeaseHeld` details, 3-second `DefaultDrainPollInterval`, `K_REVISION`-based holder IDs, and the `APP_ENV != "prod"` GCS lease guard (`ALLOW_GCS_LEASE=1` override).
- Updated `docs/runbooks/deploy.md` to reflect the 3-second drain poll tick, 50-second startup acquire wait, and troubleshooting entries for non-prod GCS lease refusal and `K_REVISION` holder diagnostics.
- Verified with `good-vibes docs lint` (0 errors, no warnings on the edited docs).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `docs/concepts/persistence.md`
- `docs/runbooks/deploy.md`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix 200ms; skipped: generate (no matching files), format (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
