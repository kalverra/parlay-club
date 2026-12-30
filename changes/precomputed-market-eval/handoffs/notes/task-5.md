## Done

- Added `internal/db/migrations/0050_drop_eval_cache_tables.sql` to drop `eval_game_cache` and `eval_snapshots`, updated `internal/db/migrate_test.go` to schema version 50 with fresh and upgrade-path coverage, and updated `internal/db/migrate_internal_test.go` expectations.
- Deleted the dead SQLite eval cache files (`internal/db/eval_game_cache*.go`, `internal/db/eval_snapshots*.go`), the per-game cache loader and tests (`internal/eval/game_cache*.go`), and the SQLite-backed `SnapshotCache` in `internal/eval/cache*.go`, leaving only `Snapshot` and `SnapshotVersion`.
- Removed `eval_game_cache` and `eval_snapshots` from sandbox reset, prod clone rewind, and the reset test, and updated `docs/reference/schema.md` plus stale eval-cache references in `docs/reference/sandbox-replay.md`, `docs/concepts/archive.md`, and `internal/db/archive.go`.

## Deviations

- Moved `gameCoverage` and `DataCoverage.addGame` from deleted `internal/eval/game_cache.go` into `internal/eval/types.go` because `LoadMarketSlate` still uses them.
- Kept the shared eval fixture and `TestEvaluateSlateWithContextCancellation` in `internal/eval/cache_test.go` while dropping the `SnapshotCache` tests; `gameCoverage` no longer carries unused JSON tags.
- Cleaned stale eval-cache mentions outside `schema.md` (`sandbox-replay.md`, `archive.md`, `archive.go`) to avoid documenting deleted tables and functions.

## Open issues

- None.

## Next-phase notes

- Phase 4 still owns the `backup.yml` and `deploy.yml` snapshot publishing/upload steps and the `mise run eval-report` task.
- Monitoring cleanup was already completed in the Phase 2 fix pass; the HTTP 429 alert remains intact.
- `Snapshot` no longer has a `Watermark` field; `ReportCache` and `ComputeInMemory` use only `Report`, `Version`, and `ComputedAt`.

## Commit

refactor(eval): drop retired SQLite eval cache tables

Production now reads precomputed market reports from GCS, so the old SQLite eval caches were dead weight in the single-instance database. Dropping the tables and replay code reclaims space and leaves one eval storage path.
