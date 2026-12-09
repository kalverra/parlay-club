# Phase 2: Phase 2: SQLite-and-memory eval snapshot cache and background refresh

## Done

### Task 2: Add migration `0030_eval_snapshots.sql`, `db.Store` watermark and snapshot methods…

- Added migration `0030_eval_snapshots.sql` creating `eval_snapshots` (`scope_key`, `watermark`, `version`, `payload_json`, `computed_at`) and updated migration tests to schema version 30.
- Implemented `db.Store.EvalWatermark`, `db.Store.EvalSnapshot`, and `db.Store.UpsertEvalSnapshot` in `internal/db/eval_snapshots.go` with unit tests in `internal/db/eval_snapshots_test.go`.
- Added `DELETE FROM eval_snapshots` to `sandbox.Clear` in `internal/sandbox/reset.go` with a test in `internal/sandbox/reset_test.go`.
- Built `eval.SnapshotCache` (`Get`, `RefreshIfStale`, `Invalidate`, `SnapshotVersion`, `MarketScopeKey`, `singleflight`) in `internal/eval/cache.go` and tests in `internal/eval/cache_test.go` covering cold-start SQLite reload, watermark/version/corrupt-JSON invalidation, and concurrent `singleflight` deduplication.
- Updated `docs/reference/schema.md` with migration `0030_eval_snapshots.sql` and the `eval_snapshots` table definition.

### Task 3: Hook `eval.SnapshotCache.RefreshIfStale` into `refresh.Service.kick` (guarded by…

- Hooked `eval.SnapshotCache.RefreshIfStale` into `refresh.Service.kick` (after waiting for the pass's free sources or game-day prefill) and `refresh.Service.RunOnce` via `refreshEvalSnapshot` with a 45-second timeout (`evalSnapshotTimeout`) and `stopCtx` cancellation.
- Wired `eval.SnapshotCache` into `web.Dependencies` (`internal/web/routes.go`, defaulting to `&eval.SnapshotCache{}` when nil), production services in `cmd/server/main.go`, and `sandboxRuntime` in `cmd/server/sandbox.go` (invalidating the in-memory pointer on `sandbox.Clear`).
- Added integration test `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` in `internal/refresh/eval_snapshot_test.go` verifying `Kick()` returns immediately, rebuilds once when a game transitions to `FINAL` or `nflverse` syncs, and skips unchanged watermarks.
- Updated `docs/concepts/data-refresh.md` with the eval snapshot refresh step in `One pass` (`good-vibes docs lint` passes with 0 errors).

## Deviations

### Task 3

`refresh.Service.kick` previously launched `freeSourcesFor` goroutines via `s.runSources` without waiting for them before returning; changed `kick` to wait on a local `sync.WaitGroup` for its sources so `refreshEvalSnapshot` runs after `nflverse` and `espn:summary` writes commit, while `Kick()`/`KickContext()` still returns immediately. Also wired `refreshEvalSnapshot` into `RunOnce` so sandbox bootstrap and stage transitions populate `eval_snapshots`.

## Open issues

None.

## Next-phase notes

### Task 2

- `eval.SnapshotCache` has a zero-value-ready constructor (`&eval.SnapshotCache{}`) and exposes `Get(ctx, store)`, `RefreshIfStale(ctx, store, now)`, and `Invalidate()`.
- `RefreshIfStale` also checks `eval_snapshots` on cold start before scanning the archive, so `Kick()` on a fresh instance skips recomputing when SQLite already holds a matching watermark and `SnapshotVersion`.

### Task 3

`web.Dependencies.EvalCache` is wired in both production and sandbox and defaults to `&eval.SnapshotCache{}` in `web.NewWithDeps`, so Phase 3's `GET /docs/market-eval` handler can call `h.deps.EvalCache.Get(ctx, h.deps.Store)` directly.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/sandbox.go`
- `docs/concepts/data-refresh.md`
- `docs/reference/schema.md`
- `internal/db/eval_snapshots.go`
- `internal/db/eval_snapshots_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0030_eval_snapshots.sql`
- `internal/eval/cache.go`
- `internal/eval/cache_test.go`
- `internal/refresh/eval_snapshot_test.go`
- `internal/refresh/refresh.go`
- `internal/sandbox/reset.go`
- `internal/sandbox/reset_test.go`
- `internal/web/routes.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix changed: docs/concepts/data-refresh.md, generate 400ms, lint reused, changed: cmd/server/main.go, test 500ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
