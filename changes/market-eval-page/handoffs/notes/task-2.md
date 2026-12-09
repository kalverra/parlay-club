## Done

- Added migration `0030_eval_snapshots.sql` creating `eval_snapshots` (`scope_key`, `watermark`, `version`, `payload_json`, `computed_at`) and updated migration tests to schema version 30.
- Implemented `db.Store.EvalWatermark`, `db.Store.EvalSnapshot`, and `db.Store.UpsertEvalSnapshot` in `internal/db/eval_snapshots.go` with unit tests in `internal/db/eval_snapshots_test.go`.
- Added `DELETE FROM eval_snapshots` to `sandbox.Clear` in `internal/sandbox/reset.go` with a test in `internal/sandbox/reset_test.go`.
- Built `eval.SnapshotCache` (`Get`, `RefreshIfStale`, `Invalidate`, `SnapshotVersion`, `MarketScopeKey`, `singleflight`) in `internal/eval/cache.go` and tests in `internal/eval/cache_test.go` covering cold-start SQLite reload, watermark/version/corrupt-JSON invalidation, and concurrent `singleflight` deduplication.
- Updated `docs/reference/schema.md` with migration `0030_eval_snapshots.sql` and the `eval_snapshots` table definition.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `eval.SnapshotCache` has a zero-value-ready constructor (`&eval.SnapshotCache{}`) and exposes `Get(ctx, store)`, `RefreshIfStale(ctx, store, now)`, and `Invalidate()`.
- `RefreshIfStale` also checks `eval_snapshots` on cold start before scanning the archive, so `Kick()` on a fresh instance skips recomputing when SQLite already holds a matching watermark and `SnapshotVersion`.

## Commit

feat(eval): add SQLite and memory eval snapshot cache

Persist market-wide evaluation reports in SQLite across Cloud Run cold starts and coalesce background refreshes via singleflight so HTTP requests never scan the archive.
