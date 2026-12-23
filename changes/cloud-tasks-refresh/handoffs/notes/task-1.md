## Done

- Raised `busy_timeout` from `5000` to `30000` in both `pragmas` and `readPragmas` in `internal/db/db.go`.
- Updated `TestOpenAppliesPragmas` in `internal/db/db_test.go` to expect `busy_timeout` of `30000`.
- Added a `PRAGMA busy_timeout` assertion expecting `30000` in `TestStoreOpensReadPoolForFileDB` to cover `readPragmas`.
- Verified `go test -short ./internal/db/...` passes.

## Deviations

None.

## Open issues

- `docs/reference/schema.md` (lines 29, 34) and `docs/concepts/persistence.md` (line 31) still state `busy_timeout(5000)` and were not listed in this task; consider updating them during the Phase 3 docs task.

## Next-phase notes

None.

## Commit

fix(db): raise SQLite busy_timeout to 30 seconds

Litestream takes a full L0 snapshot in a separate process on cold starts, which can hold a cross-process SQLite lock longer than 5 seconds and trigger SQLITE_BUSY errors. Raising busy_timeout to 30s on both read and write pools lets concurrent operations wait for the snapshot while remaining bounded by Go context deadlines.
