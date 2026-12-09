# Task 8

## Done

- Set `sync-interval: 30s` and L1 compaction interval to `15m` in `deploy/litestream.yml`.
- Changed `litestream restore` in `deploy/entrypoint.sh` from `-integrity-check full` to `-integrity-check quick`.
- Updated `docs/concepts/persistence.md` to match the new sync interval, L1 compaction level, and quick integrity check.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

perf(deploy): tune litestream sync and restore check

Reduce GCS Class A write and compaction churn by raising the Litestream sync interval to 30s and L1 compaction to 15m. Switch container startup restore from a full integrity check to a quick check to shave seconds off Cloud Run cold starts while still catching structural corruption.
