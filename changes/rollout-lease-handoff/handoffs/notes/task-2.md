## Done

- Updated `newHolderID()` in `cmd/server/main.go` to prefer `K_REVISION` over `os.Hostname()`, falling back to `"unknown"` if both are empty.
- Added `newLeaseWaitLogger(w io.Writer)` and wired `mgr.OnWait` in `runLeaseAcquire()` to log the active holder and expiry to stderr when waiting on a held lease.
- Added an `APP_ENV != "prod"` guard in `newLeaseManager()` that rejects `gs://` replicas unless `ALLOW_GCS_LEASE=1` is set.
- Added unit tests in `cmd/server/main_test.go` (`TestNewHolderID`, `TestNewLeaseManagerEnvGuard`, and `TestNewLeaseWaitLogger`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(lease): identify revision holders and guard non-prod GCS locks

Cloud Run Gen2 containers share the hostname localhost, which hid which revision held the writer lock during rollouts, and non-prod runs pointed at a gs:// replica could accidentally touch the production lock. Preferring K_REVISION in holder IDs, logging the active holder while waiting, and requiring APP_ENV=prod or ALLOW_GCS_LEASE=1 prevents accidental lock contention and makes rollouts diagnosable.
